// Package users manages user accounts, GitHub OAuth identity mapping,
// and role-based access control.
package users

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/neikow/nginx-ui-macos/internal/store"
)

// Role represents a user's permission level.
type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

// User represents an authenticated user.
type User struct {
	ID          string    `json:"id"`
	GitHubID    int64     `json:"github_id"`
	GitHubLogin string    `json:"github_login"`
	Name        string    `json:"name"`
	AvatarURL   string    `json:"avatar_url"`
	Role        Role      `json:"role"`
	Allowed     bool      `json:"allowed"` // whitelist flag
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Service manages users in the store.
type Service struct {
	store *store.Store
}

// NewService creates a new user Service.
func NewService(s *store.Store) *Service {
	return &Service{store: s}
}

// UpsertByGitHubID creates or updates a user identified by their GitHub user ID.
// New users are created with RoleUser and Allowed=false (pending admin approval)
// unless they are the very first user, in which case they receive RoleAdmin and Allowed=true.
func (svc *Service) UpsertByGitHubID(githubID int64, login, name, avatarURL string) (*User, error) {
	existing, err := svc.ByGitHubID(githubID)
	if err != nil && err != store.ErrNotFound {
		return nil, err
	}

	if existing != nil {
		existing.GitHubLogin = login
		existing.Name = name
		existing.AvatarURL = avatarURL
		existing.UpdatedAt = time.Now()
		return existing, svc.store.Put(store.BucketUsers, existing.ID, existing)
	}

	// First user becomes admin and is auto-approved.
	all, err := svc.List()
	if err != nil {
		return nil, err
	}
	role := RoleUser
	allowed := false
	if len(all) == 0 {
		role = RoleAdmin
		allowed = true
	}

	u := &User{
		ID:          uuid.NewString(),
		GitHubID:    githubID,
		GitHubLogin: login,
		Name:        name,
		AvatarURL:   avatarURL,
		Role:        role,
		Allowed:     allowed,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	return u, svc.store.Put(store.BucketUsers, u.ID, u)
}

// ByID returns the user with the given internal ID.
func (svc *Service) ByID(id string) (*User, error) {
	var u User
	if err := svc.store.Get(store.BucketUsers, id, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// ByGitHubID searches for a user by their GitHub integer ID.
func (svc *Service) ByGitHubID(githubID int64) (*User, error) {
	all, err := svc.List()
	if err != nil {
		return nil, err
	}
	for _, u := range all {
		if u.GitHubID == githubID {
			return u, nil
		}
	}
	return nil, store.ErrNotFound
}

// List returns all users.
func (svc *Service) List() ([]*User, error) {
	raw, err := svc.store.List(store.BucketUsers, func() any { return &User{} })
	if err != nil {
		return nil, err
	}
	users := make([]*User, 0, len(raw))
	for _, r := range raw {
		users = append(users, r.(*User))
	}
	return users, nil
}

// Update persists changes to u.
func (svc *Service) Update(u *User) error {
	u.UpdatedAt = time.Now()
	return svc.store.Put(store.BucketUsers, u.ID, u)
}

// Delete removes a user by ID.
func (svc *Service) Delete(id string) error {
	return svc.store.Delete(store.BucketUsers, id)
}

// SetRole changes the user's role and persists it.
func (svc *Service) SetRole(id string, role Role) error {
	u, err := svc.ByID(id)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}
	u.Role = role
	return svc.Update(u)
}

// SetAllowed changes the user's whitelist status and persists it.
func (svc *Service) SetAllowed(id string, allowed bool) error {
	u, err := svc.ByID(id)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}
	u.Allowed = allowed
	return svc.Update(u)
}
