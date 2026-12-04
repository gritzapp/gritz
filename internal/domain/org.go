package domain

import "time"

// Org represents an organisation that owns resources.
type Org struct {
	ID                     int64     `json:"id"`
	Name                   string    `json:"name"`
	Owner                  string    `json:"owner"`
	Archived               bool      `json:"archived"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
	GitHubInstallationID   int64     `json:"github_installation_id"`
	AtlassianWebhookSecret string    `json:"atlassian_webhook_secret"`
}

// OrgMember represents a user's membership in an organisation.
type OrgMember struct {
	OrgID     int64     `json:"org_id"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// OrgMemberWithUser is an OrgMember with user profile info for display.
type OrgMemberWithUser struct {
	OrgMember
	Email string `json:"email"`
	Name  string `json:"name"`
}
