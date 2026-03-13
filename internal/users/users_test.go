package users_test

import (
	"path/filepath"
	"testing"

	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/neikow/nginx-ui-macos/internal/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup(t *testing.T) (*users.Service, func()) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	return users.NewService(s), func() { s.Close() }
}

func TestFirstUserIsAdmin(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	u, err := svc.UpsertByGitHubID(1, "alice", "Alice", "")
	require.NoError(t, err)
	assert.Equal(t, users.RoleAdmin, u.Role)
	assert.True(t, u.Allowed)
}

func TestSecondUserIsNotAdmin(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, err := svc.UpsertByGitHubID(1, "alice", "Alice", "")
	require.NoError(t, err)

	u2, err := svc.UpsertByGitHubID(2, "bob", "Bob", "")
	require.NoError(t, err)
	assert.Equal(t, users.RoleUser, u2.Role)
	assert.False(t, u2.Allowed)
}

func TestUpsertUpdatesExisting(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	u, err := svc.UpsertByGitHubID(1, "alice", "Alice", "http://old")
	require.NoError(t, err)
	id := u.ID

	u2, err := svc.UpsertByGitHubID(1, "alice_new", "Alice New", "http://new")
	require.NoError(t, err)
	assert.Equal(t, id, u2.ID)
	assert.Equal(t, "alice_new", u2.GitHubLogin)
	assert.Equal(t, "http://new", u2.AvatarURL)
}

func TestSetRoleAndAllowed(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, _ = svc.UpsertByGitHubID(1, "a", "A", "")
	u, _ := svc.UpsertByGitHubID(2, "b", "B", "")

	require.NoError(t, svc.SetRole(u.ID, users.RoleAdmin))
	require.NoError(t, svc.SetAllowed(u.ID, true))

	got, err := svc.ByID(u.ID)
	require.NoError(t, err)
	assert.Equal(t, users.RoleAdmin, got.Role)
	assert.True(t, got.Allowed)
}

func TestDelete(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	u, _ := svc.UpsertByGitHubID(1, "a", "A", "")
	require.NoError(t, svc.Delete(u.ID))

	_, err := svc.ByID(u.ID)
	assert.ErrorIs(t, err, store.ErrNotFound)
}
