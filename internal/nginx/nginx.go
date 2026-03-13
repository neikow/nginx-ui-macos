// Package nginx manages proxy host configuration and the nginx process.
package nginx

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"github.com/google/uuid"
	"github.com/neikow/nginx-ui-macos/internal/acl"
	"github.com/neikow/nginx-ui-macos/internal/store"
)

// ProxyHost represents an nginx reverse-proxy entry.
type ProxyHost struct {
	ID               string    `json:"id"`
	Domain           string    `json:"domain"`
	TargetURL        string    `json:"target_url"`     // e.g. "http://127.0.0.1:8080"
	CertificateID    string    `json:"certificate_id"` // empty = HTTP only
	ForceSSL         bool      `json:"force_ssl"`
	HTTP2            bool      `json:"http2"`
	HSTSEnabled      bool      `json:"hsts_enabled"`
	WebSocketSupport bool      `json:"websocket_support"`
	CustomLocations  []string  `json:"custom_locations"` // raw nginx location blocks
	Enabled          bool      `json:"enabled"`
	CertPath         string    `json:"cert_path"`
	KeyPath          string    `json:"key_path"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Manager manages nginx configuration and process lifecycle.
type Manager struct {
	store      *store.Store
	aclSvc     *acl.Service
	configDir  string
	nginxBin   string
	mainConfig string
}

// NewManager creates a new nginx Manager.
func NewManager(s *store.Store, aclSvc *acl.Service, configDir, nginxBin string) *Manager {
	return &Manager{
		store:      s,
		aclSvc:     aclSvc,
		configDir:  configDir,
		nginxBin:   nginxBin,
		mainConfig: filepath.Join(configDir, "nginx.conf"),
	}
}

// Init creates the config directory and writes a base nginx.conf.
func (m *Manager) Init() error {
	dirs := []string{
		m.configDir,
		filepath.Join(m.configDir, "sites-enabled"),
		filepath.Join(m.configDir, "sites-available"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			return fmt.Errorf("mkdir %q: %w", d, err)
		}
	}
	return m.writeMainConf()
}

// Start starts the nginx process with the managed config.
func (m *Manager) Start() error {
	return m.run("-c", m.mainConfig)
}

// Stop sends a quit signal to nginx.
func (m *Manager) Stop() error {
	return m.run("-c", m.mainConfig, "-s", "quit")
}

// Reload sends a reload signal without downtime.
func (m *Manager) Reload() error {
	if err := m.Test(); err != nil {
		return err
	}
	return m.run("-c", m.mainConfig, "-s", "reload")
}

// Test runs nginx -t to validate the configuration.
func (m *Manager) Test() error {
	out, err := exec.Command(m.nginxBin, "-c", m.mainConfig, "-t").CombinedOutput()
	if err != nil {
		return fmt.Errorf("nginx config test failed: %s", string(out))
	}
	return nil
}

// AddHost persists a ProxyHost and regenerates its config file.
func (m *Manager) AddHost(h *ProxyHost) error {
	h.ID = uuid.NewString()
	h.CreatedAt = time.Now()
	h.UpdatedAt = time.Now()
	if err := m.store.Put(store.BucketHosts, h.ID, h); err != nil {
		return err
	}
	return m.WriteHostConfig(h)
}

// UpdateHost persists changes to a host and regenerates its config file.
func (m *Manager) UpdateHost(h *ProxyHost) error {
	h.UpdatedAt = time.Now()
	if err := m.store.Put(store.BucketHosts, h.ID, h); err != nil {
		return err
	}
	return m.WriteHostConfig(h)
}

// DeleteHost removes a host and its config file.
func (m *Manager) DeleteHost(id string) error {
	h, err := m.GetHost(id)
	if err != nil {
		return err
	}
	files := []string{
		filepath.Join(m.configDir, "sites-available", h.Domain+".conf"),
		filepath.Join(m.configDir, "sites-enabled", h.Domain+".conf"),
	}
	for _, f := range files {
		_ = os.Remove(f)
	}
	return m.store.Delete(store.BucketHosts, id)
}

// GetHost retrieves a single host by ID.
func (m *Manager) GetHost(id string) (*ProxyHost, error) {
	var h ProxyHost
	if err := m.store.Get(store.BucketHosts, id, &h); err != nil {
		return nil, err
	}
	return &h, nil
}

// ListHosts returns all proxy hosts.
func (m *Manager) ListHosts() ([]*ProxyHost, error) {
	raw, err := m.store.List(store.BucketHosts, func() any { return &ProxyHost{} })
	if err != nil {
		return nil, err
	}
	hosts := make([]*ProxyHost, 0, len(raw))
	for _, r := range raw {
		hosts = append(hosts, r.(*ProxyHost))
	}
	return hosts, nil
}

// WriteAllConfigs regenerates config files for all hosts.
func (m *Manager) WriteAllConfigs() error {
	hosts, err := m.ListHosts()
	if err != nil {
		return err
	}
	for _, h := range hosts {
		if err := m.WriteHostConfig(h); err != nil {
			return err
		}
	}
	return m.writeMainConf()
}

// WriteHostConfig renders the nginx config template for a single host.
func (m *Manager) WriteHostConfig(h *ProxyHost) error {
	aclDirectives, err := m.aclSvc.NginxDirectives(h.ID)
	if err != nil {
		return fmt.Errorf("acl directives: %w", err)
	}

	data := struct {
		Host          *ProxyHost
		ACLDirectives []string
	}{Host: h, ACLDirectives: aclDirectives}

	var buf bytes.Buffer
	if err := hostConfigTemplate.Execute(&buf, data); err != nil {
		return fmt.Errorf("render template: %w", err)
	}

	availPath := filepath.Join(m.configDir, "sites-available", h.Domain+".conf")
	if err := os.WriteFile(availPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	enabledPath := filepath.Join(m.configDir, "sites-enabled", h.Domain+".conf")
	// Remove existing symlink/file.
	_ = os.Remove(enabledPath)
	if h.Enabled {
		if err := os.Symlink(availPath, enabledPath); err != nil {
			return fmt.Errorf("symlink: %w", err)
		}
	}
	return nil
}

func (m *Manager) writeMainConf() error {
	const mainConfTpl = `worker_processes auto;
events { worker_connections 1024; }

http {
    include       mime.types;
    default_type  application/octet-stream;
    sendfile      on;
    keepalive_timeout 65;

    include {{.SitesEnabled}}/*.conf;
}
`
	t := template.Must(template.New("main").Parse(mainConfTpl))
	var buf bytes.Buffer
	if err := t.Execute(&buf, map[string]string{
		"SitesEnabled": filepath.Join(m.configDir, "sites-enabled"),
	}); err != nil {
		return err
	}
	return os.WriteFile(m.mainConfig, buf.Bytes(), 0644)
}

func (m *Manager) run(args ...string) error {
	out, err := exec.Command(m.nginxBin, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("nginx %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return nil
}

// hostConfigTemplate is the nginx server-block template for a proxy host.
var hostConfigTemplate = template.Must(template.New("host").Parse(`
{{- $h := .Host -}}
{{- $acl := .ACLDirectives -}}
server {
    listen 80;
    server_name {{$h.Domain}};

{{- if and $h.ForceSSL $h.CertPath}}
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl{{if $h.HTTP2}} http2{{end}};
    server_name {{$h.Domain}};

    ssl_certificate     {{$h.CertPath}};
    ssl_certificate_key {{$h.KeyPath}};
    ssl_protocols       TLSv1.2 TLSv1.3;
    ssl_ciphers         HIGH:!aNULL:!MD5;
{{- if $h.HSTSEnabled}}
    add_header Strict-Transport-Security "max-age=63072000; includeSubDomains; preload" always;
{{- end}}
{{- end}}

    location / {
{{- range $acl}}
        {{.}}
{{- end}}
{{- if $h.WebSocketSupport}}
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
{{- end}}
        proxy_pass {{$h.TargetURL}};
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
{{- range $h.CustomLocations}}
    {{.}}
{{- end}}
}
`))
