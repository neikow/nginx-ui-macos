// Package certbot implements the ssl.Provider interface using certbot as a
// subprocess.  It supports both HTTP-01 and DNS-01 (OVH) challenge types.
package certbot

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/neikow/nginx-ui-macos/internal/ssl"
)

// Provider implements ssl.Provider via certbot subprocess invocations.
type Provider struct {
	// CertbotBin is the path to the certbot binary (default: "certbot").
	CertbotBin string
	// Email is the ACME account email.
	Email string
	// Staging switches certbot to the Let's Encrypt staging environment.
	Staging bool
}

// New creates a new certbot Provider.
func New(email, certbotBin string, staging bool) *Provider {
	if certbotBin == "" {
		certbotBin = "/opt/homebrew/bin/certbot"
	}
	return &Provider{CertbotBin: certbotBin, Email: email, Staging: staging}
}

// Issue obtains a new certificate.
func (p *Provider) Issue(cert *ssl.Certificate, dataDir string) error {
	args := p.baseArgs(cert, dataDir)
	args = append(args, "certonly")
	args = append(args, p.challengeArgs(cert)...)
	args = append(args, p.domainArgs(cert)...)

	return p.run(args)
}

// Renew renews an existing certificate.
func (p *Provider) Renew(cert *ssl.Certificate, dataDir string) error {
	args := p.baseArgs(cert, dataDir)
	args = append(args, "renew", "--cert-name", cert.Domain)
	return p.run(args)
}

func (p *Provider) baseArgs(cert *ssl.Certificate, dataDir string) []string {
	configDir := filepath.Join(dataDir, "letsencrypt")
	args := []string{
		"--config-dir", configDir,
		"--work-dir", filepath.Join(dataDir, "letsencrypt-work"),
		"--logs-dir", filepath.Join(dataDir, "letsencrypt-logs"),
		"--non-interactive",
		"--agree-tos",
		"--email", p.Email,
	}
	if p.Staging {
		args = append(args, "--staging")
	}
	// Set output paths on cert so the nginx config builder can reference them.
	live := filepath.Join(configDir, "live", cert.Domain)
	cert.CertPath = filepath.Join(live, "fullchain.pem")
	cert.KeyPath = filepath.Join(live, "privkey.pem")
	return args
}

func (p *Provider) challengeArgs(cert *ssl.Certificate) []string {
	switch cert.ChallengeType {
	case ssl.ChallengeHTTP:
		return []string{"--standalone"}
	case ssl.ChallengeDNS:
		return p.dnsArgs(cert)
	default:
		return []string{"--standalone"}
	}
}

func (p *Provider) dnsArgs(cert *ssl.Certificate) []string {
	switch strings.ToLower(cert.DNSProvider) {
	case "ovh":
		return []string{
			"--dns-ovh",
			"--dns-ovh-credentials", ovhCredentialsFlag(cert),
			"--dns-ovh-propagation-seconds", "60",
		}
	default:
		return []string{"--standalone"}
	}
}

func ovhCredentialsFlag(cert *ssl.Certificate) string {
	// certbot-dns-ovh expects a credentials file path. We embed the env-var
	// approach: write an ini file to a temp location.
	// In practice the caller should write the ini file; here we build the flag.
	return fmt.Sprintf("/tmp/ovh-%s.ini", cert.ID)
}

func (p *Provider) domainArgs(cert *ssl.Certificate) []string {
	domains := append([]string{cert.Domain}, cert.SANs...)
	args := make([]string, 0, len(domains)*2)
	for _, d := range domains {
		args = append(args, "-d", d)
	}
	return args
}

func (p *Provider) run(args []string) error {
	cmd := exec.Command(p.CertbotBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("certbot: %w\n%s", err, string(out))
	}
	return nil
}
