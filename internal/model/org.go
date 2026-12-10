package model

import (
	"fmt"
	"time"
)

// OrgRole is a member's role in an org.
type OrgRole string

const (
	OrgRoleOwner  OrgRole = "owner"
	OrgRoleAdmin  OrgRole = "admin"
	OrgRoleMember OrgRole = "member"
)

// ParseOrgRole returns the role named s, or an error for any other value.
func ParseOrgRole(s string) (OrgRole, error) {
	switch r := OrgRole(s); r {
	case OrgRoleOwner, OrgRoleAdmin, OrgRoleMember:
		return r, nil
	}
	return "", fmt.Errorf("invalid org role %q", s)
}

// rank orders the roles: owner > admin > member.
func (r OrgRole) rank() int {
	switch r {
	case OrgRoleOwner:
		return 3
	case OrgRoleAdmin:
		return 2
	case OrgRoleMember:
		return 1
	}
	panic(fmt.Sprintf("model: invalid org role %q", string(r)))
}

// AtLeast reports whether r ranks at or above min (owner > admin > member).
func (r OrgRole) AtLeast(min OrgRole) bool {
	return r.rank() >= min.rank()
}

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

// OrgMembership is an org together with one user's role in it.
type OrgMembership struct {
	Org  Org
	Role OrgRole
}

// OrgMember represents a user's membership in an organisation.
type OrgMember struct {
	OrgID     int64     `json:"org_id"`
	UserID    string    `json:"user_id"`
	Role      OrgRole   `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// OrgMemberWithUser is an OrgMember with user profile info for display.
type OrgMemberWithUser struct {
	OrgMember
	Email string `json:"email"`
	Name  string `json:"name"`
}
