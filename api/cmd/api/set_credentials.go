package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	redisAdapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

var (
	setCredAccountID string
	setCredUsername  string
	setCredEmail     string
	setCredKeepSess  bool
)

var setCredentialsCmd = &cobra.Command{
	Use:   "set-credentials",
	Short: "Set username, email and password for an existing account",
	Long: `Set or reset the username, email and password of an existing account.
The password is read from a TTY prompt without echo, or from stdin when piped.
Passwords are never accepted as CLI flags.

When the credentials change, every refresh token and session of the account is revoked
and, when Redis is reachable, the access tokens of those sessions are denied, so a
compromised account is locked out. If Redis is unreachable the sessions are still
revoked, but access tokens already issued stay valid until they expire. Use
--keep-sessions to leave the sessions alone. The sessions are revoked on every run, even when the credentials were already set, so a
run that failed to revoke can be repeated.`,
	SilenceUsage: true,
	RunE:         runSetCredentials,
}

func init() {
	rootCmd.AddCommand(setCredentialsCmd)
	setCredentialsCmd.Flags().StringVar(&setCredAccountID, "account-id", "", "UUID of the account to update (required)")
	setCredentialsCmd.Flags().StringVar(&setCredUsername, "username", "", "username to assign (required)")
	setCredentialsCmd.Flags().StringVar(&setCredEmail, "email", "", "email address to assign (required)")
	setCredentialsCmd.Flags().BoolVar(&setCredKeepSess, "keep-sessions", false, "do not revoke the account's sessions and refresh tokens")
	_ = setCredentialsCmd.MarkFlagRequired("account-id")
	_ = setCredentialsCmd.MarkFlagRequired("username")
	_ = setCredentialsCmd.MarkFlagRequired("email")
}

func runSetCredentials(cmd *cobra.Command, args []string) error {
	// Validate inputs before prompting for a password or opening a DB connection.
	if _, err := parseTargetAccountID(setCredAccountID); err != nil {
		return err
	}
	if _, err := domain.NormalizeUsername(setCredUsername); err != nil {
		return fmt.Errorf("invalid --username: %w", err)
	}
	if _, err := domain.NormalizeEmail(setCredEmail); err != nil {
		return fmt.Errorf("invalid --email: %w", err)
	}

	password, err := readPasswordFromInput(cmd.InOrStdin(), cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return fmt.Errorf("invalid password (must be %d to %d bytes): %w", domain.MinPasswordBytes, domain.MaxPasswordBytes, err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := postgres.New(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("failed to connect to database (%s:%d): %s", cfg.Database.Host, cfg.Database.Port, redactDBError(err, cfg.Database))
	}
	defer db.Close()

	repo := postgres.NewAccountRepository(db)

	// Redis only carries the access token denylist: without it the sessions are
	// still revoked in the database. Its own short timeout keeps an unreachable
	// Redis from eating the budget of the revocation.
	sessionService := service.NewSessionService(postgres.NewSessionRepository(db))
	accessTTL := service.NewJWTService(cfg.Auth).GetExpiry()
	var denylist *countingDenylist
	redisCtx, redisCancel := context.WithTimeout(ctx, 3*time.Second)
	redisClient, redisErr := redisAdapter.New(redisCtx, cfg.Redis)
	redisCancel()
	if redisErr != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: redis unreachable (%s): access tokens already issued stay valid up to %s\n",
			redisErr, accessTTL)
	} else {
		defer redisClient.Close()
		denylist = &countingDenylist{SessionDenylist: redisAdapter.NewCache(redisClient.Client())}
		sessionService.WithSessionDenylist(denylist, accessTTL)
	}

	revoker := newSessionRevoker(setCredKeepSess, postgres.NewRefreshTokenRepository(db), sessionService, denylist)

	res, err := applySetCredentials(ctx, repo, revoker, cfg.Auth, setCredAccountID, setCredUsername, setCredEmail, password)
	if err != nil {
		return err
	}

	return reportSetCredentials(cmd.OutOrStdout(), cmd.ErrOrStderr(), setCredAccountID, res, revoker != nil, accessTTL)
}

// reportSetCredentials prints the outcome and turns a failed revocation into an
// error: the credentials are already written, so rerunning the same command
// revokes again.
func reportSetCredentials(out, errOut io.Writer, accountID string, res *setCredentialsResult, revoked bool, accessTTL time.Duration) error {
	if res.Changed {
		fmt.Fprintf(out, "Credentials updated for account %s (username=%s, email=%s)\n", accountID, res.Username, res.Email)
	} else {
		fmt.Fprintf(out, "Credentials already up to date for account %s (username=%s, email=%s), nothing changed\n", accountID, res.Username, res.Email)
	}
	if !revoked {
		fmt.Fprintln(out, "Sessions kept (--keep-sessions)")
		return nil
	}
	if res.Revoked.Err != nil {
		return fmt.Errorf("revoking sessions failed, rerun the same command to revoke again: %w", res.Revoked.Err)
	}
	fmt.Fprintf(out, "Revoked %d session(s) and %d refresh token family(ies)\n", res.Revoked.Sessions, res.Revoked.Families)
	if res.Revoked.DenyFailures > 0 {
		fmt.Fprintf(errOut, "Warning: failed to deny %d session(s) in redis: their access tokens stay valid up to %s\n", res.Revoked.DenyFailures, accessTTL)
	}
	return nil
}

func parseTargetAccountID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid --account-id: %w", err)
	}
	if id == uuid.Nil {
		return uuid.Nil, errors.New("invalid --account-id: system account cannot be modified")
	}
	return id, nil
}

func readPasswordFromInput(in io.Reader, errOut io.Writer) (string, error) {
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fd := int(f.Fd())
		fmt.Fprint(errOut, "Password: ")
		pw, err := term.ReadPassword(fd)
		fmt.Fprintln(errOut)
		if err != nil {
			return "", fmt.Errorf("failed to read password: %w", err)
		}

		fmt.Fprint(errOut, "Confirm password: ")
		confirm, err := term.ReadPassword(fd)
		fmt.Fprintln(errOut)
		if err != nil {
			return "", fmt.Errorf("failed to read password confirmation: %w", err)
		}

		if string(pw) != string(confirm) {
			return "", errors.New("passwords do not match")
		}
		return string(pw), nil
	}

	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("failed to read password from stdin: %w", err)
	}
	line = strings.TrimSuffix(line, "\n")
	line = strings.TrimSuffix(line, "\r")
	if line == "" {
		return "", errors.New("password cannot be empty")
	}
	return line, nil
}

// sessionRevocation counts what ended with a credential change. Err is set when
// the revocation failed after the credentials were already written.
type sessionRevocation struct {
	Sessions int
	Families int
	// DenyFailures counts the access token denylist writes that failed.
	DenyFailures int
	Err          error
}

// setCredentialsResult is what applySetCredentials did. Revoked is only
// meaningful when a revoker was given.
type setCredentialsResult struct {
	Username string
	Email    string
	Changed  bool
	Revoked  sessionRevocation
}

// sessionRevoker ends every session of an account, like a password change does:
// refresh tokens deleted, sessions revoked, access tokens denied when the
// session service has a denylist.
type sessionRevoker struct {
	refreshTokens port.RefreshTokenRepository
	sessions      *service.SessionService
	denylist      *countingDenylist // nil without Redis
}

// newSessionRevoker returns nil when the sessions are to be kept.
func newSessionRevoker(keepSessions bool, refreshTokens port.RefreshTokenRepository, sessions *service.SessionService, denylist *countingDenylist) *sessionRevoker {
	if keepSessions {
		return nil
	}
	return &sessionRevoker{refreshTokens: refreshTokens, sessions: sessions, denylist: denylist}
}

// countingDenylist counts failed denials: SessionService only logs them, which
// an operator running the CLI would not see.
type countingDenylist struct {
	port.SessionDenylist
	failures atomic.Int32
}

func (d *countingDenylist) DenySession(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error {
	err := d.SessionDenylist.DenySession(ctx, sessionID, ttl)
	if err != nil {
		d.failures.Add(1)
	}
	return err
}

func (r *sessionRevoker) revokeAll(ctx context.Context, accountID uuid.UUID) sessionRevocation {
	var rev sessionRevocation
	active, err := r.sessions.ListActive(ctx, accountID)
	if err != nil {
		rev.Err = err
	}
	rev.Sessions = len(active)

	families, err := r.refreshTokens.DeleteByAccountID(ctx, accountID)
	if err != nil {
		rev.Err = errors.Join(rev.Err, fmt.Errorf("failed to delete refresh tokens: %w", err))
	}
	rev.Families = len(families)

	// Revoked even when the token delete failed, as the password change does.
	if err := r.sessions.RevokeAll(ctx, accountID, families...); err != nil {
		rev.Err = errors.Join(rev.Err, err)
	}
	if r.denylist != nil {
		rev.DenyFailures = int(r.denylist.failures.Load())
	}
	return rev
}

// applySetCredentials writes the credentials when they differ and, when revoker
// is not nil, revokes the account's sessions on every run: a rerun after a
// failed revocation finds the credentials already set and must still revoke.
// Revoking is idempotent.
func applySetCredentials(
	ctx context.Context,
	repo port.AccountRepository,
	revoker *sessionRevoker,
	authCfg config.AuthConfig,
	rawAccountID, rawUsername, rawEmail, password string,
) (*setCredentialsResult, error) {
	accountID, err := parseTargetAccountID(rawAccountID)
	if err != nil {
		return nil, err
	}

	normUsername, err := domain.NormalizeUsername(rawUsername)
	if err != nil {
		return nil, fmt.Errorf("invalid --username: %w", err)
	}

	normEmail, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return nil, fmt.Errorf("invalid --email: %w", err)
	}

	if err := domain.ValidatePassword(password); err != nil {
		return nil, fmt.Errorf("invalid password (must be %d to %d bytes): %w", domain.MinPasswordBytes, domain.MaxPasswordBytes, err)
	}

	account, err := repo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to load account: %w", err)
	}
	if account == nil {
		return nil, fmt.Errorf("account %s not found", accountID)
	}

	// Recovery keeps working for an account that already holds a reserved name;
	// only creating or renaming to one is refused.
	if domain.IsReservedUsername(normUsername) && (account.Username == nil || *account.Username != normUsername) {
		return nil, fmt.Errorf("invalid --username: %w", domain.ErrUsernameReserved)
	}

	if account.Username != nil && *account.Username == normUsername &&
		account.Email != nil && *account.Email == normEmail && account.PasswordHash != nil {
		if same, err := service.VerifyArgon2(password, *account.PasswordHash, authCfg); err == nil && same {
			res := &setCredentialsResult{Username: normUsername, Email: normEmail}
			if revoker != nil {
				res.Revoked = revoker.revokeAll(ctx, accountID)
			}
			return res, nil
		}
	}

	hash, err := service.HashArgon2(password, authCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	if err := repo.SetCredentials(ctx, accountID, normUsername, normEmail, hash); err != nil {
		if errors.Is(err, port.ErrUsernameTaken) {
			return nil, fmt.Errorf("username %q is already taken", normUsername)
		}
		if errors.Is(err, port.ErrEmailTaken) {
			return nil, fmt.Errorf("email %q is already taken", normEmail)
		}
		return nil, fmt.Errorf("failed to set credentials: %w", err)
	}

	res := &setCredentialsResult{Username: normUsername, Email: normEmail, Changed: true}
	if revoker != nil {
		res.Revoked = revoker.revokeAll(ctx, accountID)
	}
	return res, nil
}
