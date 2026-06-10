package domain

import (
	"time"

	"github.com/google/uuid"
)

// Permission constants for trigger access
const (
	PermissionRead   = "read"   // View trigger metadata
	PermissionStats  = "stats"  // View statistics and events data
	PermissionHit    = "hit"    // Create events
	PermissionManage = "manage" // Full control (implies all other permissions)
)

// SubjectType constants
const (
	SubjectTypeAccount = "account"
	SubjectTypeAPIKey  = "api_key"
)

// TriggerAccess represents a grant of access to a trigger for a subject (account or API key)
type TriggerAccess struct {
	ID          uuid.UUID
	TriggerID   uuid.UUID
	SubjectType string    // "account" or "api_key"
	SubjectID   uuid.UUID
	Permissions []string  // ["read", "hit", "manage"]
	GrantedBy   uuid.UUID
	CreatedAt   time.Time
}

// NewTriggerAccess creates a new trigger access grant
func NewTriggerAccess(triggerID uuid.UUID, subjectType string, subjectID uuid.UUID, permissions []string, grantedBy uuid.UUID) *TriggerAccess {
	return &TriggerAccess{
		ID:          uuid.New(),
		TriggerID:   triggerID,
		SubjectType: subjectType,
		SubjectID:   subjectID,
		Permissions: permissions,
		GrantedBy:   grantedBy,
		CreatedAt:   time.Now(),
	}
}

// HasPermission checks if this access grant includes a specific permission
func (ta *TriggerAccess) HasPermission(permission string) bool {
	for _, p := range ta.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// CanRead checks if this access grants read permission
func (ta *TriggerAccess) CanRead() bool {
	return ta.HasPermission(PermissionRead)
}

// CanStats checks if this access grants stats (view data) permission
func (ta *TriggerAccess) CanStats() bool {
	return ta.HasPermission(PermissionStats)
}

// CanHit checks if this access grants hit (ingest) permission
func (ta *TriggerAccess) CanHit() bool {
	return ta.HasPermission(PermissionHit)
}

// CanManage checks if this access grants manage permission
func (ta *TriggerAccess) CanManage() bool {
	return ta.HasPermission(PermissionManage)
}

// ValidatePermissions checks if all provided permissions are valid
func ValidatePermissions(permissions []string) bool {
	validPermissions := map[string]bool{
		PermissionRead:   true,
		PermissionStats:  true,
		PermissionHit:    true,
		PermissionManage: true,
	}

	for _, p := range permissions {
		if !validPermissions[p] {
			return false
		}
	}

	return len(permissions) > 0
}

// ValidateSubjectType checks if the subject type is valid
func ValidateSubjectType(subjectType string) bool {
	return subjectType == SubjectTypeAccount || subjectType == SubjectTypeAPIKey
}
