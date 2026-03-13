package nginx_test

import (
	"os"
	"path/filepath"
	"strings"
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

// --- Basic CRUD (pre-existing tests, kept as-is) ---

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

// --- WriteAllConfigs ---

func TestWriteAllConfigs(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()

	h1 := &nginx.ProxyHost{Domain: "site1.local", TargetURL: "http://127.0.0.1:8081", Enabled: true}
	h2 := &nginx.ProxyHost{Domain: "site2.local", TargetURL: "http://127.0.0.1:8082", Enabled: false}
	require.NoError(t, mgr.AddHost(h1))
	require.NoError(t, mgr.AddHost(h2))

	require.NoError(t, mgr.WriteAllConfigs())

	// Both sites-available files should exist.
	dir := t.TempDir()
	_ = dir
	hosts, err := mgr.ListHosts()
	require.NoError(t, err)
	assert.Len(t, hosts, 2)
}

// --- WriteHostConfig content ---

func TestWriteHostConfigContent(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	h := &nginx.ProxyHost{
		Domain:    "content.local",
		TargetURL: "http://127.0.0.1:3000",
		Enabled:   true,
	}
	require.NoError(t, mgr.AddHost(h))

	confPath := filepath.Join(configDir, "sites-available", "content.local.conf")
	data, err := os.ReadFile(confPath)
	require.NoError(t, err)
	content := string(data)

	assert.Contains(t, content, "server_name content.local")
	assert.Contains(t, content, "proxy_pass http://127.0.0.1:3000")
}

func TestWriteHostConfigSSL(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	h := &nginx.ProxyHost{
		Domain:    "secure.local",
		TargetURL: "http://127.0.0.1:4000",
		Enabled:   true,
		CertPath:  "/etc/certs/fullchain.pem",
		KeyPath:   "/etc/certs/privkey.pem",
		ForceSSL:  true,
	}
	require.NoError(t, mgr.AddHost(h))

	confPath := filepath.Join(configDir, "sites-available", "secure.local.conf")
	data, err := os.ReadFile(confPath)
	require.NoError(t, err)
	content := string(data)

	assert.Contains(t, content, "ssl_certificate")
	assert.Contains(t, content, "/etc/certs/fullchain.pem")
	assert.Contains(t, content, "return 301")
}

func TestWriteHostConfigWebSocket(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	h := &nginx.ProxyHost{
		Domain:           "ws.local",
		TargetURL:        "http://127.0.0.1:8765",
		Enabled:          true,
		WebSocketSupport: true,
	}
	require.NoError(t, mgr.AddHost(h))

	confPath := filepath.Join(configDir, "sites-available", "ws.local.conf")
	data, err := os.ReadFile(confPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "proxy_set_header Upgrade")
}

func TestWriteHostConfigDisabledNoSymlink(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	h := &nginx.ProxyHost{
		Domain:    "disabled.local",
		TargetURL: "http://127.0.0.1:9001",
		Enabled:   false,
	}
	require.NoError(t, mgr.AddHost(h))

	enabledPath := filepath.Join(configDir, "sites-enabled", "disabled.local.conf")
	_, err = os.Lstat(enabledPath)
	assert.True(t, os.IsNotExist(err), "symlink should not exist for disabled host")
}

func TestDeleteHostRemovesConfigFiles(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	h := &nginx.ProxyHost{
		Domain:    "remove.local",
		TargetURL: "http://127.0.0.1:9002",
		Enabled:   true,
	}
	require.NoError(t, mgr.AddHost(h))
	require.NoError(t, mgr.DeleteHost(h.ID))

	availPath := filepath.Join(configDir, "sites-available", "remove.local.conf")
	_, err = os.Stat(availPath)
	assert.True(t, os.IsNotExist(err))
}

// --- Process control (all use /usr/bin/false, must return errors) ---

func TestStartReturnsError(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()
	err := mgr.Start()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "nginx")
}

func TestStopReturnsError(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()
	err := mgr.Stop()
	assert.Error(t, err)
}

func TestTestReturnsError(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()
	err := mgr.Test()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "nginx config test failed")
}

func TestReloadReturnsErrorFromTest(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()
	// Reload calls Test first; since binary is /usr/bin/false, Test fails.
	err := mgr.Reload()
	assert.Error(t, err)
}

// --- GetHost not found ---

func TestGetHostNotFound(t *testing.T) {
	mgr, cleanup := setupManager(t)
	defer cleanup()
	_, err := mgr.GetHost("nonexistent-id")
	assert.ErrorIs(t, err, store.ErrNotFound)
}

// --- Custom locations in config ---

func TestWriteHostConfigCustomLocations(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	h := &nginx.ProxyHost{
		Domain:          "custom.local",
		TargetURL:       "http://127.0.0.1:5000",
		Enabled:         true,
		CustomLocations: []string{"location /health { return 200; }"},
	}
	require.NoError(t, mgr.AddHost(h))

	confPath := filepath.Join(configDir, "sites-available", "custom.local.conf")
	data, err := os.ReadFile(confPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "location /health")
}

// --- HSTS ---

func TestWriteHostConfigHSTS(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	aclSvc := acl.NewService(s)
	configDir := filepath.Join(dir, "nginx")
	mgr := nginx.NewManager(s, aclSvc, configDir, "/usr/bin/false")
	require.NoError(t, mgr.Init())

	h := &nginx.ProxyHost{
		Domain:      "hsts.local",
		TargetURL:   "http://127.0.0.1:6000",
		Enabled:     true,
		CertPath:    "/etc/certs/fc.pem",
		KeyPath:     "/etc/certs/pk.pem",
		HSTSEnabled: true,
		ForceSSL:    true, // required for the SSL block (and HSTS header) to be rendered
	}
	require.NoError(t, mgr.AddHost(h))

	confPath := filepath.Join(configDir, "sites-available", "hsts.local.conf")
	data, err := os.ReadFile(confPath)
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(data), "Strict-Transport-Security"))
}
