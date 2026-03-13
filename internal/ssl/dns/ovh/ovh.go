// Package ovh provides utilities for writing certbot-dns-ovh credential files.
package ovh

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/neikow/nginx-ui-macos/internal/ssl"
)

// WriteCredentials writes a certbot-dns-ovh INI credentials file and returns
// its path.  The caller is responsible for removing the file after use.
func WriteCredentials(certID string, cfg ssl.DNSConfig, dir string) (string, error) {
	if cfg.OVHEndpoint == "" {
		cfg.OVHEndpoint = "ovh-eu"
	}
	content := fmt.Sprintf(
		"dns_ovh_endpoint = %s\ndns_ovh_application_key = %s\ndns_ovh_application_secret = %s\ndns_ovh_consumer_key = %s\n",
		cfg.OVHEndpoint,
		cfg.OVHApplicationKey,
		cfg.OVHApplicationSecret,
		cfg.OVHConsumerKey,
	)
	path := filepath.Join(dir, fmt.Sprintf("ovh-%s.ini", certID))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("mkdir: %w", err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		return "", fmt.Errorf("write credentials: %w", err)
	}
	return path, nil
}
