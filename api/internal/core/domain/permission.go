package domain

// Resource represents a protected resource type in the system
type Resource string

const (
	ResourceTrigger    Resource = "trigger"
	ResourceTenant     Resource = "tenant"
	ResourceAccount    Resource = "account"
	ResourceAPIKey     Resource = "key"
	ResourceMember     Resource = "member"
	ResourceInvitation Resource = "invitation"
	ResourceGroup      Resource = "group"
)

// Action represents an operation that can be performed on a resource
type Action string

const (
	ActionRead     Action = "read"
	ActionWrite    Action = "write"
	ActionDelete   Action = "delete"
	ActionManage   Action = "manage"
	ActionAdmin    Action = "admin"
	ActionHit      Action = "hit"
	ActionStats    Action = "stats"
	ActionShare    Action = "share"
	ActionTransfer Action = "transfer"
)

// Permission represents a specific permission on a resource
type Permission struct {
	Resource Resource
	Action   Action
	Target   string // "*" for wildcard or specific UUID
	Context  string // optional: "tenant:<id>" or "public"
}

// ActionHierarchy defines which actions are implied by other actions.
// If an entity has ActionManage, it automatically has all actions in its slice.
var ActionHierarchy = map[Action][]Action{
	ActionManage: {ActionAdmin, ActionShare, ActionDelete, ActionWrite, ActionStats, ActionRead, ActionHit, ActionTransfer},
	ActionAdmin:  {ActionShare, ActionDelete, ActionWrite, ActionStats, ActionRead, ActionHit},
	ActionDelete: {ActionWrite},
	ActionWrite:  {ActionRead},
	ActionStats:  {ActionRead},
	ActionShare:  {ActionRead},
}

// ResourceActions defines valid actions for each resource type
var ResourceActions = map[Resource][]Action{
	ResourceTrigger: {ActionRead, ActionWrite, ActionDelete, ActionManage, ActionHit, ActionStats, ActionShare, ActionTransfer},
	ResourceTenant:  {ActionRead, ActionWrite, ActionDelete, ActionAdmin},
	ResourceAccount: {ActionRead, ActionWrite, ActionDelete},
	ResourceAPIKey:  {ActionRead, ActionWrite, ActionDelete, ActionManage},
	ResourceMember:  {ActionRead, ActionWrite, ActionDelete},
	ResourceGroup:   {ActionRead, ActionWrite, ActionDelete, ActionManage, ActionStats},
}

// ImpliesAction checks if having 'held' action implies having 'required' action
// For example: having ActionManage implies having ActionRead
func ImpliesAction(held, required Action) bool {
	if held == required {
		return true
	}

	implied, exists := ActionHierarchy[held]
	if !exists {
		return false
	}

	for _, action := range implied {
		if action == required {
			return true
		}
		// Recursive check for transitive implications
		if ImpliesAction(action, required) {
			return true
		}
	}

	return false
}

// IsValidAction checks if an action is valid for a given resource
func IsValidAction(resource Resource, action Action) bool {
	validActions, exists := ResourceActions[resource]
	if !exists {
		return false
	}

	for _, a := range validActions {
		if a == action {
			return true
		}
	}

	return false
}

// NewPermission creates a new Permission with validation
func NewPermission(resource Resource, action Action, target string) *Permission {
	return &Permission{
		Resource: resource,
		Action:   action,
		Target:   target,
	}
}

// NewPermissionWithContext creates a new Permission with context
func NewPermissionWithContext(resource Resource, action Action, target, context string) *Permission {
	return &Permission{
		Resource: resource,
		Action:   action,
		Target:   target,
		Context:  context,
	}
}

// String returns the string representation of a permission (scope format)
func (p *Permission) String() string {
	scope := string(p.Resource) + ":" + string(p.Action) + ":" + p.Target
	if p.Context != "" {
		scope += ":" + p.Context
	}
	return scope
}

// Matches checks if this permission matches a required permission
// Takes into account action hierarchy and wildcards
func (p *Permission) Matches(required *Permission) bool {
	// Resource must match
	if p.Resource != required.Resource {
		return false
	}

	// Check action with hierarchy
	if !ImpliesAction(p.Action, required.Action) {
		return false
	}

	// Target: wildcard matches anything, otherwise must be exact
	if p.Target != "*" && p.Target != required.Target {
		return false
	}

	// Context must match if specified in required
	if required.Context != "" && p.Context != required.Context {
		return false
	}

	return true
}

// TriggerPermissions helper functions
func TriggerReadPermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionRead, triggerID)
}

func TriggerWritePermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionWrite, triggerID)
}

func TriggerDeletePermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionDelete, triggerID)
}

func TriggerHitPermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionHit, triggerID)
}

func TriggerStatsPermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionStats, triggerID)
}

func TriggerSharePermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionShare, triggerID)
}

func TriggerManagePermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionManage, triggerID)
}

func TriggerTransferPermission(triggerID string) *Permission {
	return NewPermission(ResourceTrigger, ActionTransfer, triggerID)
}

// Tenant permissions helper functions
func TenantReadPermission(tenantID string) *Permission {
	return NewPermission(ResourceTenant, ActionRead, tenantID)
}

func TenantWritePermission(tenantID string) *Permission {
	return NewPermission(ResourceTenant, ActionWrite, tenantID)
}

func TenantDeletePermission(tenantID string) *Permission {
	return NewPermission(ResourceTenant, ActionDelete, tenantID)
}

func TenantAdminPermission(tenantID string) *Permission {
	return NewPermission(ResourceTenant, ActionAdmin, tenantID)
}

// Tenant member permissions (using member resource with tenant context)
func TenantMemberReadPermission(tenantID string) *Permission {
	return NewPermissionWithContext(ResourceMember, ActionRead, "*", "tenant:"+tenantID)
}

func TenantMemberWritePermission(tenantID string) *Permission {
	return NewPermissionWithContext(ResourceMember, ActionWrite, "*", "tenant:"+tenantID)
}

func TenantMemberDeletePermission(tenantID string) *Permission {
	return NewPermissionWithContext(ResourceMember, ActionDelete, "*", "tenant:"+tenantID)
}
