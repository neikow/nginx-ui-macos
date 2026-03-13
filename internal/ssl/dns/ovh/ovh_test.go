package ovh_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neikow/nginx-ui-macos/internal/ssl"
	"github.com/neikow/nginx-ui-macos/internal/ssl/dns/ovh"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteCredentials(t *testing.T) {
	dir := t.TempDir()
	cfg := ssl.DNSConfig{
		OVHEndpoint:          "ovh-eu",
		OVHApplicationKey:    "mykey",
		OVHApplicationSecret: "mysecret",
		OVHConsumerKey:       "myconsumer",
	}

	path, err := ovh.WriteCredentials("cert-123", cfg, dir)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "ovh-cert-123.ini"), path)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)

	assert.Contains(t, content, "dns_ovh_endpoint = ovh-eu")
	assert.Contains(t, content, "dns_ovh_application_key = mykey")
	assert.Contains(t, content, "dns_ovh_application_secret = mysecret")
	assert.Contains(t, content, "dns_ovh_consumer_key = myconsumer")
}

func TestWriteCredentialsDefaultEndpoint(t *testing.T) {
	dir := t.TempDir()
	cfg := ssl.DNSConfig{
		OVHApplicationKey: "k",
	}
	path, err := ovh.WriteCredentials("cert-default", cfg, dir)
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	// Endpoint should default to "ovh-eu"
	assert.Contains(t, string(data), "dns_ovh_endpoint = ovh-eu")
}

func TestWriteCredentialsFileMode(t *testing.T) {
	dir := t.TempDir()
	cfg := ssl.DNSConfig{OVHEndpoint: "ovh-eu"}
	path, err := ovh.WriteCredentials("cert-mode", cfg, dir)
	require.NoError(t, err)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestWriteCredentialsDirCreated(t *testing.T) {
	dir := t.TempDir()
	subdir := filepath.Join(dir, "nested", "creds")
	cfg := ssl.DNSConfig{OVHEndpoint: "ovh-ca"}

	path, err := ovh.WriteCredentials("c1", cfg, subdir)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(path, subdir))

	_, err = os.Stat(subdir)
	require.NoError(t, err)
}

func TestWriteCredentialsMultipleCerts(t *testing.T) {
	dir := t.TempDir()
	cfg := ssl.DNSConfig{OVHEndpoint: "ovh-eu", OVHApplicationKey: "k"}

	p1, err := ovh.WriteCredentials("c1", cfg, dir)
	require.NoError(t, err)
	p2, err := ovh.WriteCredentials("c2", cfg, dir)
	require.NoError(t, err)

	assert.NotEqual(t, p1, p2)
	_, err = os.Stat(p1)
	require.NoError(t, err)
	_, err = os.Stat(p2)
	require.NoError(t, err)
}
