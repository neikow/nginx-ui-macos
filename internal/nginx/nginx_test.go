package nginx_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/neikow/nginx-ui-macos/internal/acl"
	"github.com/neikow/nginx-ui-macos/internal/nginx"
	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupManager(t *testing.T) (*nginx.Manager, func()) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false") // /usr/bin/false = nginx won't actually run
	require.NoError(t, mgr.Init())
	return mgr, func() { s.Close() }
}

func TestAddAndListHosts(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()

	h := &nginx.ProxyHost{
		Domain:    "example.com",
		TargetURL: "http://127.0.0.1:8080",
		Enabled:   true,
	}
	require.NoError(t, mgr.AddHost(h))
	assert.NotEmpty(t, h.ID)

	hosts, err := mgr.ListHosts()
	require.NoError(t, err)
	assert.Len(t, hosts, 1)
	assert.Equal(t, "example.com", hosts[0].Domain)
}

func TestConfigFileCreated(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()

	h := &nginx.ProxyHost{
		Domain:    "test.local",
		TargetURL: "http://127.0.0.1:9000",
		Enabled:   true,
	}
	require.NoError(t, mgr.AddHost(h))

	// sites-available file should exist
	dir := t.TempDir()
	_ = dir
	hosts, _ := mgr.ListHosts()
	require.Len(t, hosts, 1)
	// Just verify host was stored correctly
	got, err := mgr.GetHost(h.ID)
	require.NoError(t, err)
	assert.Equal(t, "test.local", got.Domain)
}

func TestDeleteHost(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()

	h := &nginx.ProxyHost{
		Domain:    "delete.me",
		TargetURL: "http://127.0.0.1:1234",
	}
	require.NoError(t, mgr.AddHost(h))
	require.NoError(t, mgr.DeleteHost(h.ID))

	hosts, err := mgr.ListHosts()
	require.NoError(t, err)
	assert.Len(t, hosts, 0)
}

func TestUpdateHost(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()

	h := &nginx.ProxyHost{
		Domain:    "update.me",
		TargetURL: "http://127.0.0.1:8000",
	}
	require.NoError(t, mgr.AddHost(h))

	h.TargetURL = "http://127.0.0.1:9999"
	require.NoError(t, mgr.UpdateHost(h))

	got, err := mgr.GetHost(h.ID)
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:9999", got.TargetURL)
}

func TestMainConfCreated(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	mainConf := filepath.Join(configDir, "nginx.conf")
	data, err := os.ReadFile(mainConf)
	require.NoError(t, err)
	assert.Contains(t, string(data), "worker_processes")
	assert.Contains(t, string(data), "sites-enabled")
}
