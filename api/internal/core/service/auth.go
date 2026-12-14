package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

var (
	ErrInvalidCredentials   = errors.New("invalid credentials")
	ErrUsernameTaken        = errors.New("username already taken")
	ErrRegistrationConflict = errors.New("registration conflict")
	ErrInvalidRefreshToken  = errors.New("invalid refresh token")
	ErrRefreshTokenReuse    = errors.New("refresh token reuse detected")
	ErrAccountNotFound      = errors.New("account not found")
	ErrPasswordAlreadySet   = errors.New("password already set")
)

// dummyArgon2Hash is a valid Argon2id hash used to prevent timing attacks.
// This ensures consistent timing whether an account exists or not.
// The hash is for password "dummy" with valid base64-encoded salt and hash.
// Salt: 16 bytes of zeros (base64: AAAAAAAAAAAAAAAAAAAAAA)
// Hash: 32 bytes of zeros (base64: AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA)
const dummyArgon2Hash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// AuthService handles authentication operations
type AuthService struct {
	accountRepo      port.AccountRepository
	refreshTokenRepo port.RefreshTokenRepository
	jwtService       *JWTService
	cfg              config.AuthConfig
	// Optional dependencies for usage tracking
	triggerRepo port.TriggerRepository
	eventRepo   port.EventRepository
	// Optional dependencies for session tracking and the login audit log.
	// Both are best-effort: a tracking failure never blocks authentication.
	sessions    *SessionService
	loginEvents *LoginEventService
	// Optional dependencies used to revoke a deleted account's live
	// credentials: cached API keys, unexpired JWTs, and open SSE streams.
	apiKeyCache port.APIKeyCachePurger
	denylist    port.AccountDenylist
	streams     port.StreamRegistry
	// plansDisabled reports unlimited usage maxima (community edition).
	plansDisabled bool
	// identities lists the linked external identities (GET /auth/me).
	identities port.AuthIdentityRepository
}

// NewAuthService creates a new auth service
func NewAuthService(
	accountRepo port.AccountRepository,
	refreshTokenRepo port.RefreshTokenRepository,
	jwtService *JWTService,
	cfg config.AuthConfig,
) *AuthService {
	return &AuthService{
		accountRepo:      accountRepo,
		refreshTokenRepo: refreshTokenRepo,
		jwtService:       jwtService,
		cfg:              cfg,
	}
}

// RegisterResult contains the result of a registration.
type RegisterResult struct {
	AccountID    uuid.UUID `json:"account_id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresIn    int64     `json:"expires_in"` // seconds
}

// Register creates a new account with username, email and password, and logs
// the user in immediately by issuing access and refresh tokens.
func (s *AuthService) Register(ctx context.Context, username, email, password string, client domain.ClientInfo) (*RegisterResult, error) {
	result, err := s.register(ctx, username, email, password, client)
	if err != nil {
		telemetry.RecordRegister(telemetry.RegisterError)
	} else {
		telemetry.RecordRegister(telemetry.RegisterOK)
	}
	return result, err
}

func (s *AuthService) register(ctx context.Context, username, email, password string, client domain.ClientInfo) (*RegisterResult, error) {
	normUsername, err := domain.ValidateNewUsername(username)
	if err != nil {
		return nil, err
	}
	normEmail, err := domain.NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return nil, err
	}

	hash, err := HashArgon2(password, s.cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	account := domain.NewAccount(normUsername, normEmail, &hash)
	if err := s.accountRepo.CreateBootstrap(ctx, account); err != nil {
		if errors.Is(err, port.ErrUsernameTaken) {
			return nil, ErrUsernameTaken
		}
		if errors.Is(err, port.ErrEmailTaken) {
			// The unique indexes do not say which one fires first when both are
			// taken: username wins, so the answer never depends on the email alone.
			taken, lookupErr := s.accountRepo.UsernameExists(ctx, normUsername)
			if lookupErr != nil {
				return nil, fmt.Errorf("failed to check username: %w", lookupErr)
			}
			if taken {
				return nil, ErrUsernameTaken
			}
			return nil, ErrRegistrationConflict
		}
		return nil, fmt.Errorf("failed to create account: %w", err)
	}

	refreshToken, refreshHash, err := GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	rt := domain.NewRefreshToken(
		account.ID,
		refreshHash,
		time.Now().Add(s.cfg.RefreshExpiry),
	)

	accessToken, err := s.jwtService.GenerateForSession(account.ID, account.Plan, rt.FamilyID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}
	if err := s.refreshTokenRepo.Create(ctx, rt); err != nil {
		return nil, fmt.Errorf("failed to store refresh token: %w", err)
	}

	s.trackLogin(ctx, account.ID, rt.FamilyID, refreshHash, client, rt.ExpiresAt)
	s.recordLoginEvent(ctx, account.ID, domain.LoginEventRegister, true, client)

	return &RegisterResult{
		AccountID:    account.ID,
		Username:     normUsername,
		Email:        normEmail,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.jwtService.GetExpiry().Seconds()),
	}, nil
}

// LoginResult contains the result of a login
type LoginResult struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"` // seconds
}

// Login authenticates an account by username or email plus password and returns tokens.
func (s *AuthService) Login(ctx context.Context, identifier, password string, client domain.ClientInfo) (*LoginResult, error) {
	result, err := s.login(ctx, identifier, password, client)
	switch {
	case err == nil:
		telemetry.RecordLogin(telemetry.LoginOK)
	case errors.Is(err, ErrInvalidCredentials):
		telemetry.RecordLogin(telemetry.LoginBadCredentials)
	default:
		telemetry.RecordLogin(telemetry.LoginError)
	}
	return result, err
}

func (s *AuthService) login(ctx context.Context, identifier, password string, client domain.ClientInfo) (*LoginResult, error) {
	id := strings.ToLower(strings.TrimSpace(identifier))

	var (
		account *domain.Account
		err     error
	)
	if id != "" {
		if strings.Contains(id, "@") {
			account, err = s.accountRepo.GetByEmail(ctx, id)
		} else {
			account, err = s.accountRepo.GetByUsername(ctx, id)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to lookup account: %w", err)
		}
	}

	// Timing-constant authentication: every path performs exactly one Argon2id
	// verification. Missing accounts and SSO-only accounts (nil PasswordHash)
	// verify against dummyArgon2Hash so login timing never leaks existence.
	hashToVerify := dummyArgon2Hash
	if account != nil && account.HasPassword() {
		hashToVerify = *account.PasswordHash
	}

	valid, _ := VerifyArgon2(password, hashToVerify, s.cfg)

	// Reject missing accounts, the reserved system account (uuid.Nil), SSO-only
	// accounts without a password, wrong passwords, and accounts pending deletion
	// with the same error so nothing is revealed.
	if account == nil || account.ID == uuid.Nil || !account.HasPassword() || !valid || account.IsPendingDeletion() {
		return nil, ErrInvalidCredentials
	}

	result, err := s.issueSession(ctx, account, client)
	if err != nil {
		return nil, err
	}
	s.recordLoginEvent(ctx, account.ID, domain.LoginEventLogin, true, client)
	return result, nil
}

// issueSession starts a session for an authenticated account: a refresh token
// family, the access token bound to it, and the tracked device session. The
// caller has already checked the credentials and records the login event.
func (s *AuthService) issueSession(ctx context.Context, account *domain.Account, client domain.ClientInfo) (*LoginResult, error) {
	refreshToken, refreshHash, err := GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	rt := domain.NewRefreshToken(
		account.ID,
		refreshHash,
		time.Now().Add(s.cfg.RefreshExpiry),
	)

	// Generate JWT, bound to the session the refresh token starts
	accessToken, err := s.jwtService.GenerateForSession(account.ID, account.Plan, rt.FamilyID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	// Store refresh token
	if err := s.refreshTokenRepo.Create(ctx, rt); err != nil {
		return nil, fmt.Errorf("failed to store refresh token: %w", err)
	}

	s.trackLogin(ctx, account.ID, rt.FamilyID, refreshHash, client, rt.ExpiresAt)

	return &LoginResult{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.jwtService.GetExpiry().Seconds()),
	}, nil
}

// Refresh generates a new access token and rotates the refresh token
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*LoginResult, error) {
	var outcome string
	result, err := s.refresh(ctx, refreshToken, &outcome)
	if outcome == "" {
		switch {
		case err == nil:
			outcome = telemetry.RefreshOK
		case errors.Is(err, ErrRefreshTokenReuse):
			outcome = telemetry.RefreshReuse
		case errors.Is(err, ErrInvalidRefreshToken), errors.Is(err, ErrAccountNotFound):
			outcome = telemetry.RefreshInvalid
		default:
			outcome = telemetry.RefreshError
		}
	}
	telemetry.RecordRefresh(outcome)
	return result, err
}

// refresh does the work of Refresh. It sets *outcome only when the error alone
// does not tell the telemetry result (an expired token).
func (s *AuthService) refresh(ctx context.Context, refreshToken string, outcome *string) (*LoginResult, error) {
	// Hash the provided token
	hash := HashSHA256(refreshToken)

	// Find the refresh token
	rt, err := s.refreshTokenRepo.GetByHash(ctx, hash)
	if err != nil {
		return nil, fmt.Errorf("failed to get refresh token: %w", err)
	}
	if rt == nil {
		return nil, ErrInvalidRefreshToken
	}

	// Check if token is valid (not expired, not revoked, not already rotated)
	if !rt.IsValid() {
		// SECURITY: Token was already rotated - potential theft!
		// Revoke entire family to invalidate attacker's stolen token
		if rt.IsRotated() {
			return s.handleRotatedReplay(ctx, rt)
		}

		// Token was revoked (family revocation happened)
		if rt.IsRevoked() {
			return nil, ErrInvalidRefreshToken
		}

		// Token is expired - cleanup
		*outcome = telemetry.RefreshExpired
		_ = s.refreshTokenRepo.DeleteByID(ctx, rt.ID)
		return nil, ErrInvalidRefreshToken
	}

	// A session revoked concurrently may still leave the token row readable
	// (revoke deletes it, but this request already loaded it). Reject before
	// issuing a new token so a revoked device cannot keep refreshing.
	revoked, err := s.isSessionFamilyRevoked(ctx, rt.FamilyID)
	if err != nil {
		return nil, err
	}
	if revoked {
		return nil, ErrInvalidRefreshToken
	}

	// Get account
	account, err := s.accountRepo.GetByID(ctx, rt.AccountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return nil, ErrAccountNotFound
	}

	// Generate new JWT, same session as the token being rotated
	accessToken, err := s.jwtService.GenerateForSession(account.ID, account.Plan, rt.FamilyID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	// ROTATION: Generate new refresh token
	newToken, newHash, err := GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	// Create rotated token (inherits family, increments generation)
	newRT := domain.NewRotatedRefreshToken(
		rt,
		newHash,
		time.Now().Add(s.cfg.RefreshExpiry),
	)

	// Atomically mark the old token rotated (kept for reuse detection) and store
	// its child. Of two concurrent refreshes of the same token only one wins; the
	// loser must not fork the family with a second child.
	rotated, err := s.refreshTokenRepo.Rotate(ctx, rt.ID, newRT)
	if err != nil {
		return nil, fmt.Errorf("failed to rotate refresh token: %w", err)
	}
	if !rotated {
		return s.refreshLostRace(ctx, hash)
	}

	// Move the session onto the new token and refresh its last-seen time.
	s.trackRefresh(ctx, hash, newHash, newRT.ExpiresAt)

	return &LoginResult{
		AccessToken:  accessToken,
		RefreshToken: newToken, // Return NEW token
		ExpiresIn:    int64(s.jwtService.GetExpiry().Seconds()),
	}, nil
}

// handleRotatedReplay runs when an already-rotated token is presented: inside
// the grace window with a live child it yields an access token only, otherwise
// it is reuse and the whole family is revoked.
func (s *AuthService) handleRotatedReplay(ctx context.Context, rt *domain.RefreshToken) (*LoginResult, error) {
	// Concurrent refresh (two tabs, a retry): the token was rotated a moment
	// ago and its child is still live. Grant an access token only.
	result, err := s.refreshWithinGrace(ctx, rt)
	if err != nil {
		return nil, err
	}
	if result != nil {
		return result, nil
	}

	// SECURITY: Token was already rotated - potential theft!
	// Revoke entire family to invalidate attacker's stolen token
	if err := s.refreshTokenRepo.RevokeFamily(ctx, rt.FamilyID); err != nil {
		return nil, fmt.Errorf("revoke family after reuse: %w: %w", ErrRefreshTokenReuse, err)
	}
	// The session of the token family is compromised too: the replayed
	// hash was already rotated away, so revoke by the stable family.
	s.revokeSessionFamily(ctx, rt.FamilyID)
	return nil, ErrRefreshTokenReuse
}

// refreshLostRace handles a refresh that read the token valid but lost the
// atomic rotation to a concurrent request. The token is reloaded to see what
// the winner did, then treated like any replay of a rotated token.
func (s *AuthService) refreshLostRace(ctx context.Context, hash string) (*LoginResult, error) {
	rt, err := s.refreshTokenRepo.GetByHash(ctx, hash)
	if err != nil {
		return nil, fmt.Errorf("failed to get refresh token: %w", err)
	}
	if rt == nil || !rt.IsRotated() || rt.IsRevoked() {
		return nil, ErrInvalidRefreshToken
	}
	return s.handleRotatedReplay(ctx, rt)
}

// refreshWithinGrace handles the replay of a just-rotated refresh token. It
// returns a result carrying a new access token and NO refresh token when the
// replay falls inside RefreshReuseGrace, the direct child of the rotated token
// is still live and the session is not revoked. It returns nil, nil when the
// grace does not apply, and the caller then runs reuse detection.
//
// The child is stored hashed, so its raw value cannot be handed out again: the
// caller keeps the child delivered by the first response.
func (s *AuthService) refreshWithinGrace(ctx context.Context, rt *domain.RefreshToken) (*LoginResult, error) {
	if s.cfg.RefreshReuseGrace <= 0 || rt.RotatedAt == nil || rt.IsRevoked() {
		return nil, nil
	}
	// RotatedAt is stamped by the database clock: a negative age is skew, not
	// a fresh rotation, and does not qualify.
	age := time.Since(*rt.RotatedAt)
	if age < 0 || age > s.cfg.RefreshReuseGrace {
		return nil, nil
	}

	if !s.rotatedChildIsLive(ctx, rt) {
		return nil, nil
	}

	revoked, err := s.isSessionFamilyRevoked(ctx, rt.FamilyID)
	if err != nil {
		return nil, err
	}
	if revoked {
		return nil, ErrInvalidRefreshToken
	}

	account, err := s.accountRepo.GetByID(ctx, rt.AccountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return nil, ErrAccountNotFound
	}

	accessToken, err := s.jwtService.GenerateForSession(account.ID, account.Plan, rt.FamilyID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	// Re-check right before handing the token out: a logout or family
	// revocation landing during the lookups above must not be outlived by more
	// than the access token already in flight.
	if !s.rotatedChildIsLive(ctx, rt) {
		return nil, nil
	}
	revoked, err = s.isSessionFamilyRevoked(ctx, rt.FamilyID)
	if err != nil {
		return nil, err
	}
	if revoked {
		return nil, ErrInvalidRefreshToken
	}

	slog.Warn("refresh token replayed within grace window, access token only",
		"family_id", rt.FamilyID,
		"account_id", rt.AccountID,
		"generation", rt.Generation,
		"age_ms", age.Milliseconds(),
	)

	return &LoginResult{
		AccessToken: accessToken,
		ExpiresIn:   int64(s.jwtService.GetExpiry().Seconds()),
	}, nil
}

// rotatedChildIsLive reports whether the direct child of a rotated token (same
// family, next generation) exists and is still usable. A lookup error counts as
// not live so the caller falls back to the strict reuse path.
func (s *AuthService) rotatedChildIsLive(ctx context.Context, rt *domain.RefreshToken) bool {
	child, err := s.refreshTokenRepo.GetByFamilyGeneration(ctx, rt.FamilyID, rt.Generation+1)
	return err == nil && child != nil && child.IsValid()
}

// Logout invalidates a refresh token
func (s *AuthService) Logout(ctx context.Context, refreshToken string, client domain.ClientInfo) error {
	hash := HashSHA256(refreshToken)

	rt, err := s.refreshTokenRepo.GetByHash(ctx, hash)
	if err != nil {
		return fmt.Errorf("failed to get refresh token: %w", err)
	}
	if rt == nil {
		return nil // Token doesn't exist, nothing to do
	}

	if err := s.refreshTokenRepo.DeleteByID(ctx, rt.ID); err != nil {
		return err
	}

	// By family, not by hash: the session row may hold a stale hash when its
	// rotation tracking failed, and the access token is bound to the family.
	s.revokeSessionFamily(ctx, rt.FamilyID)
	s.recordLoginEvent(ctx, rt.AccountID, domain.LoginEventLogout, true, client)
	return nil
}

// LogoutAll invalidates all refresh tokens for an account
func (s *AuthService) LogoutAll(ctx context.Context, accountID uuid.UUID, client domain.ClientInfo) error {
	families, err := s.refreshTokenRepo.DeleteByAccountID(ctx, accountID)
	// Sessions are revoked even when the token delete failed: the caller asked
	// to end them all.
	s.revokeAllSessions(ctx, accountID, families)
	if err != nil {
		return err
	}

	telemetry.RecordLogoutAll()
	s.recordLoginEvent(ctx, accountID, domain.LoginEventLogout, true, client)
	return nil
}

// GetAccount returns account information
func (s *AuthService) GetAccount(ctx context.Context, accountID uuid.UUID) (*domain.Account, error) {
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return nil, ErrAccountNotFound
	}
	return account, nil
}

// ChangePassword verifies currentPassword, updates the account's password hash,
// revokes all refresh tokens and active sessions, and records an audit event.
func (s *AuthService) ChangePassword(ctx context.Context, accountID uuid.UUID, currentPassword, newPassword string, client domain.ClientInfo) error {
	if accountID == uuid.Nil {
		return ErrInvalidCredentials
	}

	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return ErrAccountNotFound
	}

	if !account.HasPassword() {
		return ErrInvalidCredentials
	}
	valid, err := VerifyArgon2(currentPassword, *account.PasswordHash, s.cfg)
	if err != nil || !valid {
		return ErrInvalidCredentials
	}

	if err := domain.ValidatePassword(newPassword); err != nil {
		return err
	}

	hash, err := HashArgon2(newPassword, s.cfg)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	if err := s.accountRepo.UpdatePasswordHash(ctx, accountID, hash); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	families, err := s.refreshTokenRepo.DeleteByAccountID(ctx, accountID)
	// The password is already changed: end the sessions even when the token
	// delete failed, and still report that failure.
	s.revokeAllSessions(ctx, accountID, families)
	if err != nil {
		return fmt.Errorf("failed to revoke refresh tokens: %w", err)
	}

	// Best effort from here: password and refresh-token revocation are committed.
	telemetry.RecordPasswordChange()
	s.recordLoginEvent(ctx, accountID, domain.LoginEventPasswordChange, true, client)

	return nil
}

// SetFirstPassword sets the password of an account that has none (an SSO-only
// account), then revokes every session like ChangePassword. The caller must have
// proved the action (OIDCService.RequireConfirmation). A password set in the
// meantime is never overwritten: ErrPasswordAlreadySet.
func (s *AuthService) SetFirstPassword(ctx context.Context, accountID uuid.UUID, newPassword string, client domain.ClientInfo) error {
	if accountID == uuid.Nil {
		return ErrInvalidCredentials
	}

	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return ErrAccountNotFound
	}

	if err := domain.ValidatePassword(newPassword); err != nil {
		return err
	}

	hash, err := HashArgon2(newPassword, s.cfg)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	set, err := s.accountRepo.SetFirstPasswordHash(ctx, accountID, hash)
	if err != nil {
		return fmt.Errorf("failed to set password: %w", err)
	}
	if !set {
		return ErrPasswordAlreadySet
	}

	families, err := s.refreshTokenRepo.DeleteByAccountID(ctx, accountID)
	// The password is already set: end the sessions even when the token delete
	// failed, and still report that failure.
	s.revokeAllSessions(ctx, accountID, families)
	if err != nil {
		return fmt.Errorf("failed to revoke refresh tokens: %w", err)
	}

	telemetry.RecordPasswordChange()
	s.recordLoginEvent(ctx, accountID, domain.LoginEventPasswordChange, true, client)

	return nil
}

// WithUsageRepos adds repositories needed for usage tracking
func (s *AuthService) WithUsageRepos(triggerRepo port.TriggerRepository, eventRepo port.EventRepository) *AuthService {
	s.triggerRepo = triggerRepo
	s.eventRepo = eventRepo
	return s
}

// WithSessionService enables active session tracking on login, refresh and logout.
// WithPlansDisabled makes GetUsage report no maximum (0 means unlimited).
func (s *AuthService) WithPlansDisabled() *AuthService {
	s.plansDisabled = true
	return s
}

func (s *AuthService) WithSessionService(sessions *SessionService) *AuthService {
	s.sessions = sessions
	return s
}

// WithIdentityRepository enables ListIdentities.
func (s *AuthService) WithIdentityRepository(identities port.AuthIdentityRepository) *AuthService {
	s.identities = identities
	return s
}

// ListIdentities returns the external identities linked to the account.
func (s *AuthService) ListIdentities(ctx context.Context, accountID uuid.UUID) ([]domain.AuthIdentity, error) {
	if s.identities == nil {
		return nil, nil
	}
	identities, err := s.identities.ListByAccount(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("service.ListIdentities: %w", err)
	}
	return identities, nil
}

// WithLoginEventService enables login history recording.
func (s *AuthService) WithLoginEventService(events *LoginEventService) *AuthService {
	s.loginEvents = events
	return s
}

// WithCredentialRevocation enables purging cached API keys and denying
// unexpired JWTs when an account is deleted.
func (s *AuthService) WithCredentialRevocation(apiKeyCache port.APIKeyCachePurger, denylist port.AccountDenylist) *AuthService {
	s.apiKeyCache = apiKeyCache
	s.denylist = denylist
	return s
}

// WithStreamRegistry enables closing the account's open SSE streams when it is
// deleted.
func (s *AuthService) WithStreamRegistry(streams port.StreamRegistry) *AuthService {
	s.streams = streams
	return s
}

// trackLogin creates the session bound to a freshly issued refresh token.
// Failures are ignored on purpose: the user is authenticated either way.
func (s *AuthService) trackLogin(ctx context.Context, accountID, familyID uuid.UUID, refreshTokenHash string, client domain.ClientInfo, expiresAt time.Time) {
	if s.sessions == nil {
		return
	}
	_ = s.sessions.TrackLogin(ctx, accountID, familyID, refreshTokenHash, client, expiresAt)
}

// isSessionFamilyRevoked reports whether the session of a token family was
// revoked. Without a session service, sessions are not tracked and nothing is
// considered revoked.
func (s *AuthService) isSessionFamilyRevoked(ctx context.Context, familyID uuid.UUID) (bool, error) {
	if s.sessions == nil {
		return false, nil
	}
	revoked, err := s.sessions.IsFamilyRevoked(ctx, familyID)
	if err != nil {
		return false, fmt.Errorf("failed to check session revocation: %w", err)
	}
	return revoked, nil
}

// trackRefresh rotates the session onto the new refresh token hash.
func (s *AuthService) trackRefresh(ctx context.Context, oldHash, newHash string, expiresAt time.Time) {
	if s.sessions == nil {
		return
	}
	_ = s.sessions.TrackRefresh(ctx, oldHash, newHash, expiresAt)
}

// revokeSessionFamily revokes the session of a refresh token family.
func (s *AuthService) revokeSessionFamily(ctx context.Context, familyID uuid.UUID) {
	if s.sessions == nil {
		return
	}
	_ = s.sessions.RevokeByFamily(ctx, familyID)
}

// revokeAllSessions revokes every session of an account.
func (s *AuthService) revokeAllSessions(ctx context.Context, accountID uuid.UUID, tokenFamilies []uuid.UUID) {
	if s.sessions == nil {
		return
	}
	_ = s.sessions.RevokeAll(ctx, accountID, tokenFamilies...)
}

// recordLoginEvent appends an audit entry. Credentials are never passed here.
func (s *AuthService) recordLoginEvent(ctx context.Context, accountID uuid.UUID, eventType domain.LoginEventType, success bool, client domain.ClientInfo) {
	if s.loginEvents == nil {
		return
	}
	_ = s.loginEvents.Record(ctx, accountID, eventType, success, client)
}

// UsageStats represents account usage statistics
type UsageStats struct {
	Period       string
	TriggerCount int
	TriggerMax   int
	EventCount   int64
	EventMax     int64
	MaxRPM       int
}

// GetUsage returns usage statistics for an account
func (s *AuthService) GetUsage(ctx context.Context, accountID uuid.UUID) (*UsageStats, error) {
	// Check if usage repos are configured
	if s.triggerRepo == nil || s.eventRepo == nil {
		return nil, errors.New("usage tracking not configured")
	}

	// Get account
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return nil, ErrAccountNotFound
	}

	limits := account.GetLimits()
	eventMax := domain.GetEventMaxForPlan(account.Plan)
	if s.plansDisabled {
		limits = domain.UnlimitedLimits()
		eventMax = 0
	}

	// Count triggers
	triggerCount, err := s.triggerRepo.CountByAccountID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to count triggers: %w", err)
	}

	// Calculate current period (beginning of month to now)
	now := time.Now()
	period := now.Format("2006-01")
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	// Count events in period
	eventCount, err := s.eventRepo.CountByAccountIDInPeriod(ctx, accountID, startOfMonth, now)
	if err != nil {
		return nil, fmt.Errorf("failed to count events: %w", err)
	}

	return &UsageStats{
		Period:       period,
		TriggerCount: triggerCount,
		TriggerMax:   limits.MaxTriggers,
		EventCount:   eventCount,
		EventMax:     eventMax,
		MaxRPM:       limits.GetUnifiedRPM(),
	}, nil
}
