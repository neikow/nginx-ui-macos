// Package config holds the application-level configuration loaded from a YAML
// file and managed at runtime.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"gopkg.in/yaml.v3"
)

// Values holds the plain-data fields of the configuration.
// It is safe to copy by value.
type Values struct {
	// Port is the port the web UI listens on (default 81).
	Port int `yaml:"port"`

	// NginxBin is the path to the nginx binary.
	NginxBin string `yaml:"nginx_bin"`

	// NginxConfigDir is the directory nginx-ui-macos manages.
	NginxConfigDir string `yaml:"nginx_config_dir"`

	// DataDir is where the bbolt database and certs are stored.
	DataDir string `yaml:"data_dir"`

	// JWTSecret is used to sign session tokens.
	JWTSecret string `yaml:"jwt_secret"`

	// GitHub OAuth application credentials.
	GitHubClientID     string `yaml:"github_client_id"`
	GitHubClientSecret string `yaml:"github_client_secret"`

	// AllowedOrg optionally restricts logins to members of a GitHub org.
	AllowedOrg string `yaml:"allowed_org"`
}

// Config wraps Values with a mutex for concurrent access.
type Config struct {
	mu   sync.RWMutex
	data Values
}

// DefaultConfig returns a Config populated with sensible defaults.
func DefaultConfig(dataDir string) *Config {
	return &Config{
		data: Values{
			Port:           81,
			NginxBin:       "/opt/homebrew/bin/nginx",
			NginxConfigDir: filepath.Join(dataDir, "nginx"),
			DataDir:        dataDir,
		},
	}
}

// Load reads configuration from path, falling back to defaults where values
// are unset.
func Load(path string, dataDir string) (*Config, error) {
	cfg := DefaultConfig(dataDir)

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := yaml.Unmarshal(raw, &cfg.data); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

// Save writes the current configuration to path as YAML.
func (c *Config) Save(path string) error {
	v := c.Get() // safe copy of Values (no mutex inside)
	data, err := yaml.Marshal(&v)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("mkdir config dir: %w", err)
	}
	return os.WriteFile(path, data, 0600)
}

// Get returns a copy of the current Values (thread-safe, no mutex in return type).
func (c *Config) Get() Values {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.data
}

// Update applies fn to the config Values under the write lock.
func (c *Config) Update(fn func(*Values)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(&c.data)
}
