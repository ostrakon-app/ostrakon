package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// Errors of the device grant. The token ones are the RFC 8628 error codes, the
// handler answers them as 400 {error}.
var (
	ErrDeviceCodeNotFound         = errors.New("device_code_not_found")
	ErrDeviceSessionRequired      = errors.New("session_required")
	ErrDeviceAuthorizationPending = errors.New("authorization_pending")
	ErrDeviceSlowDown             = errors.New("slow_down")
	ErrDeviceExpired              = errors.New("expired_token")
	ErrDeviceAccessDenied         = errors.New("access_denied")
)

const (
	// DeviceGrantTTL is how long a device code and its user code stay valid.
	DeviceGrantTTL = 10 * time.Minute
	// DeviceInterval is the minimum time between two polls of the token endpoint.
	DeviceInterval = 5 * time.Second

	// deviceUserCodeAlphabet has no vowels and no look-alikes (RFC 8628 6.1).
	deviceUserCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"
	deviceUserCodeLen      = 8
	// deviceCleanupTimeout bounds the release or deletion of a claimed grant.
	deviceCleanupTimeout = 3 * time.Second
	// deviceUserAgentMax bounds the user agent kept in Redis.
	deviceUserAgentMax = 256
)

// DeviceCode is what the CLI gets when it starts a device flow.
type DeviceCode struct {
	DeviceCode string
	// UserCode is displayed as XXXX-XXXX.
	UserCode  string
	ExpiresIn int64 // seconds
	Interval  int64 // seconds
}

// DeviceGrantService runs the device authorization grant: the CLI asks for a
// code, a logged-in user approves it in the web app, the CLI polls for a session.
type DeviceGrantService struct {
	store    port.DeviceGrantStore
	accounts port.AccountRepository
	tokens   port.RefreshTokenRepository
	auth     *AuthService
	events   *LoginEventService
	now      func() time.Time
}

// NewDeviceGrantService creates the service. events may be nil (no audit log).
func NewDeviceGrantService(
	store port.DeviceGrantStore,
	accounts port.AccountRepository,
	refreshTokens port.RefreshTokenRepository,
	auth *AuthService,
	events *LoginEventService,
) *DeviceGrantService {
	return &DeviceGrantService{
		store:    store,
		accounts: accounts,
		tokens:   refreshTokens,
		auth:     auth,
		events:   events,
		now:      time.Now,
	}
}

// Create starts a flow for the CLI that sent the request.
func (s *DeviceGrantService) Create(ctx context.Context, client domain.ClientInfo) (*DeviceCode, error) {
	deviceCode, err := deviceRandomToken()
	if err != nil {
		return nil, fmt.Errorf("device.Create: %w", err)
	}
	userCode, err := newDeviceUserCode()
	if err != nil {
		return nil, fmt.Errorf("device.Create: %w", err)
	}
	ua := client.UserAgent
	if len(ua) > deviceUserAgentMax {
		ua = ua[:deviceUserAgentMax]
	}
	now := s.now()
	grant := port.DeviceGrant{
		Status:    port.DeviceStatusPending,
		IP:        client.IP,
		UserAgent: ua,
		CreatedAt: now,
		ExpiresAt: now.Add(DeviceGrantTTL),
	}
	if err := s.store.Create(ctx, HashSHA256(deviceCode), HashSHA256(userCode), grant, DeviceGrantTTL); err != nil {
		return nil, fmt.Errorf("device.Create: %w", err)
	}
	return &DeviceCode{
		DeviceCode: deviceCode,
		UserCode:   userCode[:4] + "-" + userCode[4:],
		ExpiresIn:  int64(DeviceGrantTTL.Seconds()),
		Interval:   int64(DeviceInterval.Seconds()),
	}, nil
}

// Lookup returns the pending request behind a user code, or ErrDeviceCodeNotFound
// when the code is malformed, unknown, expired or already decided.
func (s *DeviceGrantService) Lookup(ctx context.Context, userCode string) (*port.DeviceGrant, error) {
	norm, ok := NormalizeDeviceUserCode(userCode)
	if !ok {
		return nil, ErrDeviceCodeNotFound
	}
	grant, err := s.store.PeekByUserCode(ctx, HashSHA256(norm))
	if err != nil {
		return nil, fmt.Errorf("device.Lookup: %w", err)
	}
	if grant == nil {
		return nil, ErrDeviceCodeNotFound
	}
	return grant, nil
}

// Decide approves or denies a request. The caller must hold the live session
// sessionID of accountID: a stolen access token alone is not enough, the refresh
// cookie of the same session has to come with it.
func (s *DeviceGrantService) Decide(ctx context.Context, accountID, sessionID uuid.UUID, rawRefresh, userCode string, approve bool) error {
	if err := s.checkSession(ctx, accountID, sessionID, rawRefresh); err != nil {
		return err
	}
	account, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("device.Decide: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return ErrAccountNotFound
	}
	norm, ok := NormalizeDeviceUserCode(userCode)
	if !ok {
		return ErrDeviceCodeNotFound
	}
	status := port.DeviceStatusDenied
	if approve {
		status = port.DeviceStatusApproved
	}
	decided, err := s.store.Decide(ctx, HashSHA256(norm), status, accountID)
	if err != nil {
		return fmt.Errorf("device.Decide: %w", err)
	}
	if !decided {
		return ErrDeviceCodeNotFound
	}
	return nil
}

// checkSession verifies the refresh cookie belongs to the live session the
// access token is bound to.
func (s *DeviceGrantService) checkSession(ctx context.Context, accountID, sessionID uuid.UUID, rawRefresh string) error {
	if accountID == uuid.Nil || sessionID == uuid.Nil || rawRefresh == "" {
		return ErrDeviceSessionRequired
	}
	rt, err := s.tokens.GetByHash(ctx, HashSHA256(rawRefresh))
	if err != nil {
		return fmt.Errorf("device.checkSession: %w", err)
	}
	if rt == nil || !rt.IsValid() {
		return ErrDeviceSessionRequired
	}
	revoked, err := s.auth.isSessionFamilyRevoked(ctx, rt.FamilyID)
	if err != nil {
		return fmt.Errorf("device.checkSession: %w", err)
	}
	if revoked || rt.AccountID != accountID || rt.FamilyID != sessionID {
		return ErrDeviceSessionRequired
	}
	return nil
}

// Token answers a poll of the CLI. It returns the session once the request is
// approved, minted for the CLI (client is the CLI's IP and user agent, never the
// browser's), and one of the Err* RFC 8628 errors otherwise.
func (s *DeviceGrantService) Token(ctx context.Context, deviceCode string, client domain.ClientInfo) (*LoginResult, error) {
	hash := HashSHA256(deviceCode)
	grant, slowDown, err := s.store.Poll(ctx, hash, DeviceInterval)
	if err != nil {
		return nil, fmt.Errorf("device.Token: %w", err)
	}
	if grant == nil {
		return nil, ErrDeviceExpired
	}
	switch grant.Status {
	case port.DeviceStatusDenied:
		return nil, ErrDeviceAccessDenied
	case port.DeviceStatusApproved:
		return s.issue(ctx, hash, grant.AccountID, client)
	}
	if slowDown { // pending, or issuing under another poller
		return nil, ErrDeviceSlowDown
	}
	return nil, ErrDeviceAuthorizationPending
}

// issue mints the session of a claimed grant. The grant is deleted only once the
// session exists: a failure puts it back so the next poll retries.
func (s *DeviceGrantService) issue(ctx context.Context, deviceHash string, accountID uuid.UUID, client domain.ClientInfo) (*LoginResult, error) {
	result, err := s.mint(ctx, accountID, client)
	// The cleanup must survive a cancelled request: a grant left issuing would
	// block the next polls until it expires.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), deviceCleanupTimeout)
	defer cancel()
	if err != nil {
		if errors.Is(err, ErrDeviceAccessDenied) {
			_ = s.store.Finish(cleanup, deviceHash)
		} else if relErr := s.store.Release(cleanup, deviceHash); relErr != nil {
			slog.Error("device grant release failed", "error", relErr)
		}
		return nil, err
	}
	if err := s.store.Finish(cleanup, deviceHash); err != nil {
		slog.Warn("device grant cleanup failed, it expires on its own", "error", err)
	}
	return result, nil
}

func (s *DeviceGrantService) mint(ctx context.Context, accountID uuid.UUID, client domain.ClientInfo) (*LoginResult, error) {
	account, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("device.Token: %w", err)
	}
	if account == nil || account.ID == uuid.Nil || account.IsPendingDeletion() {
		return nil, ErrDeviceAccessDenied
	}
	result, err := s.auth.issueSession(ctx, account, client)
	if err != nil {
		return nil, fmt.Errorf("device.Token: %w", err)
	}
	if s.events != nil {
		_ = s.events.RecordWithMetadata(ctx, account.ID, domain.LoginEventLogin, true, client,
			map[string]string{"method": "device", "client": "ostra"})
	}
	return result, nil
}

// NormalizeDeviceUserCode uppercases a typed user code and strips spaces and
// hyphens. It reports false when the result is not 8 characters of the alphabet.
func NormalizeDeviceUserCode(raw string) (string, bool) {
	code := strings.NewReplacer(" ", "", "-", "").Replace(strings.ToUpper(raw))
	if len(code) != deviceUserCodeLen {
		return "", false
	}
	for _, r := range code {
		if !strings.ContainsRune(deviceUserCodeAlphabet, r) {
			return "", false
		}
	}
	return code, true
}

// newDeviceUserCode draws 8 characters of the alphabet without modulo bias.
func newDeviceUserCode() (string, error) {
	// 240 is the largest multiple of 20 under 256: higher bytes are redrawn.
	const maxUnbiased = 240
	out := make([]byte, 0, deviceUserCodeLen)
	buf := make([]byte, 16)
	for len(out) < deviceUserCodeLen {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("random user code: %w", err)
		}
		for _, b := range buf {
			if b >= maxUnbiased || len(out) == deviceUserCodeLen {
				continue
			}
			out = append(out, deviceUserCodeAlphabet[int(b)%len(deviceUserCodeAlphabet)])
		}
	}
	return string(out), nil
}

func deviceRandomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random device code: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
