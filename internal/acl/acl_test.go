package acl_test

import (
	"path/filepath"
	"testing"

	"github.com/neikow/nginx-ui-macos/internal/acl"
	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup(t *testing.T) (*acl.Service, func()) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	return acl.NewService(s), func() { s.Close() }
}

func TestAddAndList(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	r, err := svc.Add("", "192.168.1.0/24", acl.RuleAllow, "LAN")
	require.NoError(t, err)
	assert.NotEmpty(t, r.ID)

	rules, err := svc.List()
	require.NoError(t, err)
	assert.Len(t, rules, 1)
	assert.Equal(t, "192.168.1.0/24", rules[0].CIDR)
}

func TestAddBareIP(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, err := svc.Add("", "10.0.0.1", acl.RuleDeny, "")
	require.NoError(t, err)
}

func TestAddInvalidCIDR(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, err := svc.Add("", "not-an-ip", acl.RuleAllow, "")
	assert.Error(t, err)
}

func TestDelete(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	r, _ := svc.Add("", "10.0.0.0/8", acl.RuleAllow, "")
	require.NoError(t, svc.Delete(r.ID))
	rules, _ := svc.List()
	assert.Len(t, rules, 0)
}

func TestAllowedNoRules(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	ok, err := svc.Allowed("host1", "1.2.3.4")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestDenyRuleBlocks(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, _ = svc.Add("host1", "1.2.3.0/24", acl.RuleDeny, "")
	ok, err := svc.Allowed("host1", "1.2.3.100")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestAllowWhitelistBlocksOthers(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, _ = svc.Add("host1", "10.0.0.0/8", acl.RuleAllow, "")
	// Outside the whitelist range should be denied.
	ok, err := svc.Allowed("host1", "1.2.3.4")
	require.NoError(t, err)
	assert.False(t, ok)

	// Inside the whitelist range should be allowed.
	ok, err = svc.Allowed("host1", "10.0.1.1")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestDenyTakesPriorityOverAllow(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, _ = svc.Add("", "10.0.0.0/8", acl.RuleAllow, "allow all 10.x")
	_, _ = svc.Add("", "10.0.0.1/32", acl.RuleDeny, "block specific")

	ok, err := svc.Allowed("", "10.0.0.1")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestNginxDirectives(t *testing.T) {
	svc, cleanup := setup(t)
	defer cleanup()

	_, _ = svc.Add("h1", "10.0.0.0/8", acl.RuleAllow, "")
	_, _ = svc.Add("h1", "192.168.1.1/32", acl.RuleDeny, "")

	dirs, err := svc.NginxDirectives("h1")
	require.NoError(t, err)
	assert.Contains(t, dirs, "allow 10.0.0.0/8;")
	assert.Contains(t, dirs, "deny 192.168.1.1/32;")
	assert.Contains(t, dirs, "deny all;")
}
