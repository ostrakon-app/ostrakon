package dto

// GrantAccessRequest represents a request to grant access to a trigger
type GrantAccessRequest struct {
	AccountID   string   `json:"account_id" validate:"required,uuid"`
	Permissions []string `json:"permissions" validate:"required,min=1,dive,oneof=read stats hit manage"` // read=metadata, stats=data, hit=events, manage=all
}

// TriggerAccessResponse represents an access grant
type TriggerAccessResponse struct {
	ID          string   `json:"id"`
	TriggerID   string   `json:"trigger_id"`
	AccountID   string   `json:"account_id"`
	Permissions []string `json:"permissions"`
	GrantedBy   string   `json:"granted_by"`
	GrantedAt   string   `json:"granted_at"`
}

// CreateInvitationRequest represents a request to create a sharing invitation
type CreateInvitationRequest struct {
	Permissions    []string `json:"permissions" validate:"required,min=1,dive,oneof=read stats hit manage"`                               // read=metadata, stats=data, hit=events, manage=all
	ExpiresInHours int      `json:"expires_in_hours,omitempty" validate:"omitempty,min=1,max=720" minimum:"1" maximum:"720" example:"24"` // in hours, 1 to 720 (30 days), default 24
}

// InvitationResponse represents a sharing invitation
type InvitationResponse struct {
	ID           string   `json:"id"`
	TriggerID    string   `json:"trigger_id"`
	Token        string   `json:"token,omitempty"`         // Only returned at creation time
	TokenPreview string   `json:"token_preview,omitempty"` // First 8 chars for listing
	Permissions  []string `json:"permissions"`
	ExpiresAt    string   `json:"expires_at"`
	Used         bool     `json:"used"`
	UsedBy       *string  `json:"used_by,omitempty"`
	UsedAt       *string  `json:"used_at,omitempty"`
	CreatedAt    string   `json:"created_at"`
}

// AcceptInvitationRequest represents a request to accept an invitation
type AcceptInvitationRequest struct {
	Token string `json:"token" validate:"required"`
}

// AccessListResponse represents a list of access grants
type AccessListResponse struct {
	Accesses []TriggerAccessResponse `json:"accesses"`
}

// InvitationListResponse represents a list of invitations
type InvitationListResponse struct {
	Invitations []InvitationResponse `json:"invitations"`
}
