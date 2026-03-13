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

// Config represents the top-level application configuration.
type Config struct {
	mu sync.RWMutex `yaml:"-" json:"-"`

	// Port is the port the web UI listens on (default 81).
	Port int `yaml:"port"`

	// NginxBin is the path to the nginx binary.
	NginxBin string `yaml:"nginx_bin"`

	// NginxConfig is the directory nginx-ui-macos manages.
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

// DefaultConfig returns a Config populated with sensible defaults.
func DefaultConfig(dataDir string) *Config {
	return &Config{
		Port:           81,
		NginxBin:       "/opt/homebrew/bin/nginx",
		NginxConfigDir: filepath.Join(dataDir, "nginx"),
		DataDir:        dataDir,
		JWTSecret:      "",
	}
}

// Load reads configuration from path, falling back to defaults where values
// are unset.
func Load(path string, dataDir string) (*Config, error) {
	cfg := DefaultConfig(dataDir)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

// Save writes the current configuration to path as YAML.
func (c *Config) Save(path string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("mkdir config dir: %w", err)
	}
	return os.WriteFile(path, data, 0600)
}

// Get returns a copy of the current configuration (thread-safe).
func (c *Config) Get() Config {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cp := *c
	return cp
}

// Update applies fn to the config under the write lock.
func (c *Config) Update(fn func(*Config)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(c)
}
