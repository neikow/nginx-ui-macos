package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/neikow/nginx-ui-macos/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultConfig(t *testing.T) {
	cfg := config.DefaultConfig("/tmp/data")
	assert.Equal(t, 81, cfg.Get().Port)
	assert.Equal(t, "/opt/homebrew/bin/nginx", cfg.Get().NginxBin)
}

func TestLoadMissing(t *testing.T) {
	cfg, err := config.Load("/nonexistent/path/config.yaml", "/tmp/data")
	require.NoError(t, err)
	assert.Equal(t, 81, cfg.Get().Port) // falls back to default
}

func TestLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	// Write a YAML file.
	require.NoError(t, os.WriteFile(path, []byte("port: 9090\ngithub_client_id: abc\n"), 0600))

	cfg, err := config.Load(path, dir)
	require.NoError(t, err)
	assert.Equal(t, 9090, cfg.Get().Port)
	assert.Equal(t, "abc", cfg.Get().GitHubClientID)

	// Save and reload.
	cfg.Update(func(c *config.Values) { c.Port = 1234 })
	require.NoError(t, cfg.Save(path))

	cfg2, err := config.Load(path, dir)
	require.NoError(t, err)
	assert.Equal(t, 1234, cfg2.Get().Port)
}
