package domain

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

type Account struct {
	ID                   uuid.UUID `json:"id"`
	PassphraseHash       string    `json:"-"` // Never expose hash
	PassphraseBlindIndex *string   `json:"-"` // SHA256(osp) for O(1) lookup, never expose
	Plan                 PlanTier  `json:"plan"`
	CreatedAt            time.Time `json:"created_at"`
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

func NewAccount(passphraseHash string, blindIndex *string) *Account {
	return &Account{
		ID:                   uuid.New(),
		PassphraseHash:       passphraseHash,
		PassphraseBlindIndex: blindIndex,
		Plan:                 PlanFree,
		CreatedAt:            time.Now(),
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
