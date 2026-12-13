package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

var (
	setCredAccountID string
	setCredUsername  string
	setCredEmail     string
)

var setCredentialsCmd = &cobra.Command{
	Use:   "set-credentials",
	Short: "Set username, email and password for an existing account",
	Long: `Set or reset the username, email and password of an existing account.
The password is read from a TTY prompt without echo, or from stdin when piped.
Passwords are never accepted as CLI flags.`,
	SilenceUsage: true,
	RunE:         runSetCredentials,
}

func init() {
	rootCmd.AddCommand(setCredentialsCmd)
	setCredentialsCmd.Flags().StringVar(&setCredAccountID, "account-id", "", "UUID of the account to update (required)")
	setCredentialsCmd.Flags().StringVar(&setCredUsername, "username", "", "username to assign (required)")
	setCredentialsCmd.Flags().StringVar(&setCredEmail, "email", "", "email address to assign (required)")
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
	username, email, err := applySetCredentials(ctx, repo, cfg.Auth, setCredAccountID, setCredUsername, setCredEmail, password)
	if err != nil {
		return err
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Credentials updated for account %s (username=%s, email=%s)\n", setCredAccountID, username, email)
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

func applySetCredentials(
	ctx context.Context,
	repo port.AccountRepository,
	authCfg config.AuthConfig,
	rawAccountID, rawUsername, rawEmail, password string,
) (string, string, error) {
	accountID, err := parseTargetAccountID(rawAccountID)
	if err != nil {
		return "", "", err
	}

	normUsername, err := domain.NormalizeUsername(rawUsername)
	if err != nil {
		return "", "", fmt.Errorf("invalid --username: %w", err)
	}

	normEmail, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return "", "", fmt.Errorf("invalid --email: %w", err)
	}

	if err := domain.ValidatePassword(password); err != nil {
		return "", "", fmt.Errorf("invalid password (must be %d to %d bytes): %w", domain.MinPasswordBytes, domain.MaxPasswordBytes, err)
	}

	account, err := repo.GetByID(ctx, accountID)
	if err != nil {
		return "", "", fmt.Errorf("failed to load account: %w", err)
	}
	if account == nil {
		return "", "", fmt.Errorf("account %s not found", accountID)
	}

	// Recovery keeps working for an account that already holds a reserved name;
	// only creating or renaming to one is refused.
	if domain.IsReservedUsername(normUsername) && (account.Username == nil || *account.Username != normUsername) {
		return "", "", fmt.Errorf("invalid --username: %w", domain.ErrUsernameReserved)
	}

	hash, err := service.HashArgon2(password, authCfg)
	if err != nil {
		return "", "", fmt.Errorf("failed to hash password: %w", err)
	}

	if err := repo.SetCredentials(ctx, accountID, normUsername, normEmail, hash); err != nil {
		if errors.Is(err, port.ErrUsernameTaken) {
			return "", "", fmt.Errorf("username %q is already taken", normUsername)
		}
		if errors.Is(err, port.ErrEmailTaken) {
			return "", "", fmt.Errorf("email %q is already taken", normEmail)
		}
		return "", "", fmt.Errorf("failed to set credentials: %w", err)
	}

	return normUsername, normEmail, nil
}
