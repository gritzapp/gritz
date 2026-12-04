package domain

import "time"

// User represents a registered user, provisioned on first login.
type User struct {
	ID                 string    `json:"id"`
	Email              string    `json:"email"`
	Name               string    `json:"name"`
	GitHubUserID       int64     `json:"github_user_id"`
	GitHubUsername     string    `json:"github_username"`
	AtlassianAccountID string    `json:"atlassian_account_id"`
	AtlassianUsername  string    `json:"atlassian_username"`
	DefaultOrgID       int64     `json:"default_org_id"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// HasGitHub returns true if the user has a linked GitHub account.
func (u *User) HasGitHub() bool {
	return u.GitHubUserID != 0
}

// HasAtlassian returns true if the user has a linked Atlassian account.
func (u *User) HasAtlassian() bool {
	return u.AtlassianAccountID != ""
}
