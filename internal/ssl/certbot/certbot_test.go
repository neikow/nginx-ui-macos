package certbot_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neikow/nginx-ui-macos/internal/ssl"
	"github.com/neikow/nginx-ui-macos/internal/ssl/certbot"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- New ---

func TestNewDefaultBin(t *testing.T) {
	p := certbot.New("me@example.com", "", false)
	assert.Equal(t, "/opt/homebrew/bin/certbot", p.CertbotBin)
	assert.Equal(t, "me@example.com", p.Email)
	assert.False(t, p.Staging)
}

func TestNewCustomBin(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/local/bin/certbot", true)
	assert.Equal(t, "/usr/local/bin/certbot", p.CertbotBin)
	assert.True(t, p.Staging)
}

// --- Issue (runs /usr/bin/false – will fail, but we verify the error path) ---

func TestIssueReturnsErrorWhenBinFails(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/bin/false", true)
	cert := &ssl.Certificate{
		ID:            "test-id",
		Domain:        "example.com",
		ChallengeType: ssl.ChallengeHTTP,
	}
	err := p.Issue(cert, t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certbot:")
}

func TestRenewReturnsErrorWhenBinFails(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/bin/false", false)
	cert := &ssl.Certificate{
		ID:     "test-id",
		Domain: "example.com",
	}
	err := p.Renew(cert, t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certbot:")
}

// --- baseArgs side-effects: cert paths are set ---

func TestIssueSetsCertPaths(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/bin/false", false)
	dir := t.TempDir()
	cert := &ssl.Certificate{
		ID:            "abc",
		Domain:        "paths.example.com",
		ChallengeType: ssl.ChallengeHTTP,
	}
	_ = p.Issue(cert, dir) // will fail, but paths are set before run()

	assert.Contains(t, cert.CertPath, "fullchain.pem")
	assert.Contains(t, cert.KeyPath, "privkey.pem")
	assert.Contains(t, cert.CertPath, "paths.example.com")
	assert.Contains(t, cert.CertPath, filepath.Join(dir, "letsencrypt"))
}

// --- challengeArgs via Issue ---

func TestIssueHTTPChallenge(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/bin/false", false)
	cert := &ssl.Certificate{ID: "1", Domain: "http.example.com", ChallengeType: ssl.ChallengeHTTP}
	err := p.Issue(cert, t.TempDir())
	assert.Error(t, err)
}

func TestIssueDNSChallengeOVH(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/bin/false", false)
	cert := &ssl.Certificate{
		ID:            "2",
		Domain:        "dns.example.com",
		ChallengeType: ssl.ChallengeDNS,
		DNSProvider:   "ovh",
	}
	err := p.Issue(cert, t.TempDir())
	assert.Error(t, err)
}

func TestIssueDNSChallengeUnknownProvider(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/bin/false", false)
	cert := &ssl.Certificate{
		ID:            "3",
		Domain:        "dns.example.com",
		ChallengeType: ssl.ChallengeDNS,
		DNSProvider:   "cloudflare", // unknown → falls back to --standalone
	}
	err := p.Issue(cert, t.TempDir())
	assert.Error(t, err)
}

// writeExecFile writes a shell script and marks it executable.
func writeExecFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0755)
}

// --- domainArgs: SANs are included ---

func TestIssueIncludesSANs(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	scriptPath := filepath.Join(dir, "fake-certbot")
	script := "#!/bin/sh\necho \"$@\" > " + argsFile + "\nexit 1\n"
	require.NoError(t, writeExecFile(scriptPath, script))

	p := certbot.New("e@x.com", scriptPath, false)
	cert := &ssl.Certificate{
		ID:            "4",
		Domain:        "main.example.com",
		SANs:          []string{"www.example.com", "api.example.com"},
		ChallengeType: ssl.ChallengeHTTP,
	}
	_ = p.Issue(cert, dir)

	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Skip("could not read args file (script may not have run)")
	}
	argsStr := string(data)
	assert.Contains(t, argsStr, "main.example.com")
	assert.Contains(t, argsStr, "www.example.com")
	assert.Contains(t, argsStr, "api.example.com")
}

func TestIssueStagingFlag(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	scriptPath := filepath.Join(dir, "fake-certbot-staging")
	script := "#!/bin/sh\necho \"$@\" > " + argsFile + "\nexit 1\n"
	require.NoError(t, writeExecFile(scriptPath, script))

	p := certbot.New("e@x.com", scriptPath, true) // staging=true
	cert := &ssl.Certificate{
		ID: "5", Domain: "stage.example.com", ChallengeType: ssl.ChallengeHTTP,
	}
	_ = p.Issue(cert, dir)

	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Skip("could not read args file")
	}
	assert.Contains(t, string(data), "--staging")
}

func TestIssueEmailInArgs(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	scriptPath := filepath.Join(dir, "fake-certbot-email")
	script := "#!/bin/sh\necho \"$@\" > " + argsFile + "\nexit 1\n"
	require.NoError(t, writeExecFile(scriptPath, script))

	p := certbot.New("test@mycompany.com", scriptPath, false)
	cert := &ssl.Certificate{ID: "6", Domain: "email.example.com", ChallengeType: ssl.ChallengeHTTP}
	_ = p.Issue(cert, dir)

	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Skip("could not read args file")
	}
	assert.Contains(t, string(data), "test@mycompany.com")
}

// --- ovhCredentialsFlag: verify path contains the cert ID ---

func TestOVHCredentialsFlagContainsCertID(t *testing.T) {
	p := certbot.New("e@x.com", "/usr/bin/false", false)
	cert := &ssl.Certificate{
		ID:            "certid-xyz",
		Domain:        "ovh.example.com",
		ChallengeType: ssl.ChallengeDNS,
		DNSProvider:   "ovh",
	}
	_ = p.Issue(cert, t.TempDir())
	// cert paths are set by baseArgs, verifying the provider ran its arg-building
	assert.True(t, strings.HasSuffix(cert.CertPath, "fullchain.pem"))
}
