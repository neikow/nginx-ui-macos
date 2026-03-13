// Package ssl defines the provider interface for SSL certificate management
// and contains shared types used by all implementations.
package ssl

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/neikow/nginx-ui-macos/internal/store"
)

// ChallengeType identifies the ACME challenge method.
type ChallengeType string

const (
	ChallengeHTTP ChallengeType = "http"
	ChallengeDNS  ChallengeType = "dns"
)

// Status of a certificate.
type Status string

const (
	StatusPending  Status = "pending"
	StatusActive   Status = "active"
	StatusExpiring Status = "expiring"
	StatusExpired  Status = "expired"
	StatusError    Status = "error"
)

// Certificate records SSL certificate metadata.
type Certificate struct {
	ID            string        `json:"id"`
	Domain        string        `json:"domain"`
	SANs          []string      `json:"sans"`
	ChallengeType ChallengeType `json:"challenge_type"`
	DNSProvider   string        `json:"dns_provider,omitempty"` // e.g. "ovh"
	DNSConfig     DNSConfig     `json:"dns_config,omitempty"`
	CertPath      string        `json:"cert_path"`
	KeyPath       string        `json:"key_path"`
	Status        Status        `json:"status"`
	Error         string        `json:"error,omitempty"`
	IssuedAt      time.Time     `json:"issued_at,omitempty"`
	ExpiresAt     time.Time     `json:"expires_at,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

// DNSConfig holds provider-specific credentials for DNS-01 challenges.
type DNSConfig struct {
	// OVH credentials
	OVHEndpoint          string `json:"ovh_endpoint,omitempty"`
	OVHApplicationKey    string `json:"ovh_application_key,omitempty"`
	OVHApplicationSecret string `json:"ovh_application_secret,omitempty"`
	OVHConsumerKey       string `json:"ovh_consumer_key,omitempty"`
}

// Provider is the interface all SSL providers must implement.
type Provider interface {
	// Issue obtains a new certificate for the given domains.
	Issue(cert *Certificate, dataDir string) error
	// Renew renews an existing certificate.
	Renew(cert *Certificate, dataDir string) error
}

// Service manages certificates in the store.
type Service struct {
	store     *store.Store
	providers map[ChallengeType]Provider
	dataDir   string
}

// NewService creates a new certificate Service.
func NewService(s *store.Store, dataDir string, providers map[ChallengeType]Provider) *Service {
	return &Service{store: s, providers: providers, dataDir: dataDir}
}

// RequestCertificate creates a certificate record and triggers issuance.
func (svc *Service) RequestCertificate(domain string, sans []string, challengeType ChallengeType, dnsProvider string, dnsCfg DNSConfig) (*Certificate, error) {
	cert := &Certificate{
		ID:            uuid.NewString(),
		Domain:        domain,
		SANs:          sans,
		ChallengeType: challengeType,
		DNSProvider:   dnsProvider,
		DNSConfig:     dnsCfg,
		Status:        StatusPending,
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}
	if err := svc.store.Put(store.BucketCerts, cert.ID, cert); err != nil {
		return nil, err
	}

	// Copy the cert so the returned pointer and the goroutine operate on
	// separate structs, preventing a data race.
	certCopy := *cert
	go svc.issueCert(&certCopy)
	return cert, nil
}

func (svc *Service) issueCert(cert *Certificate) {
	p, ok := svc.providers[cert.ChallengeType]
	if !ok {
		cert.Status = StatusError
		cert.Error = fmt.Sprintf("unknown challenge type: %s", cert.ChallengeType)
		_ = svc.store.Put(store.BucketCerts, cert.ID, cert)
		return
	}

	if err := p.Issue(cert, svc.dataDir); err != nil {
		cert.Status = StatusError
		cert.Error = err.Error()
		cert.UpdatedAt = time.Now()
	} else {
		cert.Status = StatusActive
		cert.Error = ""
		cert.IssuedAt = time.Now()
		cert.UpdatedAt = time.Now()
	}
	_ = svc.store.Put(store.BucketCerts, cert.ID, cert)
}

// List returns all certificates.
func (svc *Service) List() ([]*Certificate, error) {
	raw, err := svc.store.List(store.BucketCerts, func() any { return &Certificate{} })
	if err != nil {
		return nil, err
	}
	certs := make([]*Certificate, 0, len(raw))
	for _, r := range raw {
		certs = append(certs, r.(*Certificate))
	}
	return certs, nil
}

// Get returns a single certificate by ID.
func (svc *Service) Get(id string) (*Certificate, error) {
	var c Certificate
	if err := svc.store.Get(store.BucketCerts, id, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Delete removes a certificate record.
func (svc *Service) Delete(id string) error {
	return svc.store.Delete(store.BucketCerts, id)
}
