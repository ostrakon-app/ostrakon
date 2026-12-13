package domain

import (
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

type Account struct {
	ID           uuid.UUID `json:"id"`
	Username     *string   `json:"username,omitempty"`
	Email        *string   `json:"email,omitempty"`
	PasswordHash *string   `json:"-"` // Never expose hash
	Plan         PlanTier  `json:"plan"`
	CreatedAt    time.Time `json:"created_at"`
	// DeletionRequestedAt is set once the owner asked for the account to be
	// deleted: access is cut at once, the data is purged in the background.
	DeletionRequestedAt *time.Time `json:"-"`
	// DisplayName is the optional name shown to the members of the tenants the
	// account shares and to the people it invites. Only loaded by GetByID.
	DisplayName *string `json:"-"`
}

// IsPendingDeletion reports whether the account is being deleted and must no
// longer authenticate.
func (a *Account) IsPendingDeletion() bool {
	return a.DeletionRequestedAt != nil
}

// HasPassword reports whether the account can sign in with a password. An
// account created through an identity provider has none (NULL hash); an empty
// hash counts as none too.
func (a *Account) HasPassword() bool {
	return a.PasswordHash != nil && *a.PasswordHash != ""
}

func NewAccount(username, email string, passwordHash *string) *Account {
	var u, e *string
	if username != "" {
		u = &username
	}
	if email != "" {
		e = &email
	}
	return &Account{
		ID:           uuid.New(),
		Username:     u,
		Email:        e,
		PasswordHash: passwordHash,
		Plan:         PlanFree,
		CreatedAt:    time.Now(),
	}
}

func (a *Account) GetLimits() PlanLimits {
	return GetPlanLimits(a.Plan)
}

func (a *Account) CanCreateTrigger(currentCount int) bool {
	limits := a.GetLimits()
	if limits.IsUnlimited {
		return true
	}
	return currentCount < limits.MaxTriggers
}

// CanCreateTenant checks if this account can create a new tenant given current count
func (a *Account) CanCreateTenant(currentCount int) bool {
	limits := a.GetLimits()
	if limits.MaxTenants < 0 { // -1 means unlimited
		return true
	}
	return currentCount < limits.MaxTenants
}

// MaxDisplayNameLength is the maximum length of an account display name, in
// characters (runes, not bytes). The single place to change the limit.
const MaxDisplayNameLength = 20

// ErrInvalidDisplayName is returned when a display name is empty after
// trimming, too long, or holds a character outside the allowed set.
var ErrInvalidDisplayName = errors.New("invalid display name")

// NormalizeDisplayName trims the surrounding spaces of name and checks it: at
// most MaxDisplayNameLength characters, only letters, digits, space, '-', '_'
// and '.'. It returns ErrInvalidDisplayName otherwise, including when nothing
// is left after trimming. Clearing a name is not validation, the caller handles
// it before.
func NormalizeDisplayName(name string) (string, error) {
	name = strings.Trim(name, " ")
	if name == "" || utf8.RuneCountInString(name) > MaxDisplayNameLength {
		return "", ErrInvalidDisplayName
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_' && r != '.' {
			return "", ErrInvalidDisplayName
		}
	}
	return name, nil
}

const (
	MinUsernameLength = 3
	MaxUsernameLength = 32
	MaxEmailLength    = 254
	MinPasswordBytes  = 10
	MaxPasswordBytes  = 128
)

var (
	ErrInvalidUsername  = errors.New("invalid username")
	ErrUsernameReserved = errors.New("username reserved")
	ErrInvalidEmail     = errors.New("invalid email")
	ErrInvalidPassword  = errors.New("invalid password")
)

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

// reservedUsernames are names that clash with routes or roles. Existing accounts
// keep theirs; only new names (register, rename, SSO derivation) are checked.
var reservedUsernames = map[string]struct{}{
	"admin": {}, "administrator": {}, "root": {}, "system": {}, "support": {},
	"help": {}, "api": {}, "auth": {}, "login": {}, "logout": {}, "register": {},
	"signup": {}, "settings": {}, "account": {}, "ostrakon": {},
	"null": {}, "undefined": {}, "www": {}, "mail": {}, "security": {},
	"docs": {}, "status": {},
}

// IsReservedUsername reports whether a username is reserved (case-insensitive).
func IsReservedUsername(name string) bool {
	_, ok := reservedUsernames[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// NormalizeUsername trims whitespace, lowercases, and validates a username:
// 3 to 32 ASCII characters from [a-z0-9._-], starting and ending with [a-z0-9].
// It is format-only so reading a stored name never fails on the reserved list;
// use ValidateNewUsername when a name is being created or changed.
func NormalizeUsername(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) < MinUsernameLength || len(s) > MaxUsernameLength {
		return "", ErrInvalidUsername
	}
	if !isASCIIAlphaNum(s[0]) || !isASCIIAlphaNum(s[len(s)-1]) {
		return "", ErrInvalidUsername
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !isASCIIAlphaNum(b) && b != '.' && b != '_' && b != '-' {
			return "", ErrInvalidUsername
		}
	}
	return s, nil
}

// ValidateNewUsername normalizes a username that is about to be created or
// changed to: NormalizeUsername plus the reserved list (ErrUsernameReserved).
func ValidateNewUsername(raw string) (string, error) {
	s, err := NormalizeUsername(raw)
	if err != nil {
		return "", err
	}
	if IsReservedUsername(s) {
		return "", ErrUsernameReserved
	}
	return s, nil
}

// NormalizeEmail trims whitespace, lowercases, and validates a bare email
// address (no display name, contains @ and a dot in the domain, max 254 chars).
func NormalizeEmail(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || len(s) > MaxEmailLength {
		return "", ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Name != "" || addr.Address != s {
		return "", ErrInvalidEmail
	}
	at := strings.LastIndexByte(addr.Address, '@')
	if at <= 0 || at == len(addr.Address)-1 {
		return "", ErrInvalidEmail
	}
	domainPart := addr.Address[at+1:]
	if !strings.Contains(domainPart, ".") ||
		strings.HasPrefix(domainPart, ".") ||
		strings.HasSuffix(domainPart, ".") ||
		strings.Contains(domainPart, "..") {
		return "", ErrInvalidEmail
	}
	return addr.Address, nil
}

// ValidatePassword checks that raw is between MinPasswordBytes and
// MaxPasswordBytes in length (UTF-8 allowed, not trimmed).
func ValidatePassword(raw string) error {
	if len(raw) < MinPasswordBytes || len(raw) > MaxPasswordBytes {
		return ErrInvalidPassword
	}
	return nil
}
