package domain

import (
	"time"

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
