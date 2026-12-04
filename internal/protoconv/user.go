package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// UserToGitHubAccountProto converts the user's GitHub info to its protobuf
// representation, and returns nil if the user has no linked GitHub account.
func UserToGitHubAccountProto(u *domain.User) *gritzv1.GitHubAccount {
	if !u.HasGitHub() {
		return nil
	}
	return &gritzv1.GitHubAccount{
		GithubUserId:   u.GitHubUserID,
		GithubUsername: u.GitHubUsername,
		CreatedAt:      timestamppb.New(u.CreatedAt),
	}
}

// UserToAtlassianAccountProto converts the user's Atlassian info to its
// protobuf representation, and returns nil if the user has no linked Atlassian
// account.
func UserToAtlassianAccountProto(u *domain.User) *gritzv1.AtlassianAccount {
	if !u.HasAtlassian() {
		return nil
	}
	return &gritzv1.AtlassianAccount{
		AtlassianAccountId: u.AtlassianAccountID,
		AtlassianUsername:  u.AtlassianUsername,
		CreatedAt:          timestamppb.New(u.CreatedAt),
	}
}
