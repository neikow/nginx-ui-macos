package ssl_test

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/neikow/nginx-ui-macos/internal/ssl"
	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockProvider is a controllable ssl.Provider for testing.
type mockProvider struct {
	mu      sync.Mutex
	issued  []*ssl.Certificate
	err     error // if non-nil, Issue returns this error
	renewed []*ssl.Certificate
}

func (m *mockProvider) Issue(cert *ssl.Certificate, dataDir string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.issued = append(m.issued, cert)
	return nil
}

func (m *mockProvider) Renew(cert *ssl.Certificate, dataDir string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.renewed = append(m.renewed, cert)
	return nil
}

func setupSSL(t *testing.T) (*ssl.Service, *mockProvider, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })

	mock := &mockProvider{}
	providers := map[ssl.ChallengeType]ssl.Provider{
		ssl.ChallengeHTTP: mock,
		ssl.ChallengeDNS:  mock,
	}
	svc := ssl.NewService(s, dir, providers)
	return svc, mock, s
}

// waitForStatus polls the service until the cert reaches a non-pending status
// or the timeout elapses.
func waitForStatus(t *testing.T, svc *ssl.Service, id string, timeout time.Duration) *ssl.Certificate {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c, err := svc.Get(id)
		require.NoError(t, err)
		if c.Status != ssl.StatusPending {
			return c
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for certificate status change")
	return nil
}

// --- RequestCertificate ---

func TestRequestCertificateCreatesRecord(t *testing.T) {
	svc, _, _ := setupSSL(t)
	cert, err := svc.RequestCertificate("example.com", nil, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err)
	assert.NotEmpty(t, cert.ID)
	assert.Equal(t, "example.com", cert.Domain)
	assert.Equal(t, ssl.StatusPending, cert.Status)
}

func TestRequestCertificateIssuedAsync(t *testing.T) {
	svc, mock, _ := setupSSL(t)
	cert, err := svc.RequestCertificate("async.example.com", []string{"www.async.example.com"}, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err)

	got := waitForStatus(t, svc, cert.ID, 2*time.Second)
	assert.Equal(t, ssl.StatusActive, got.Status)
	assert.Empty(t, got.Error)

	mock.mu.Lock()
	assert.Len(t, mock.issued, 1)
	mock.mu.Unlock()
}

func TestRequestCertificateProviderError(t *testing.T) {
	svc, mock, _ := setupSSL(t)
	mock.err = errors.New("certbot failed")

	cert, err := svc.RequestCertificate("fail.example.com", nil, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err) // RequestCertificate itself succeeds; issuance is async

	got := waitForStatus(t, svc, cert.ID, 2*time.Second)
	assert.Equal(t, ssl.StatusError, got.Status)
	assert.Contains(t, got.Error, "certbot failed")
}

func TestRequestCertificateUnknownChallengeType(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	defer s.Close()

	// No providers registered.
	svc := ssl.NewService(s, dir, map[ssl.ChallengeType]ssl.Provider{})
	cert, err := svc.RequestCertificate("x.example.com", nil, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err)

	got := waitForStatus(t, svc, cert.ID, 2*time.Second)
	assert.Equal(t, ssl.StatusError, got.Status)
	assert.Contains(t, got.Error, "unknown challenge type")
}

// --- List ---

func TestListEmpty(t *testing.T) {
	svc, _, _ := setupSSL(t)
	certs, err := svc.List()
	require.NoError(t, err)
	assert.Empty(t, certs)
}

func TestListReturnsAll(t *testing.T) {
	svc, _, _ := setupSSL(t)
	_, err := svc.RequestCertificate("a.example.com", nil, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err)
	_, err = svc.RequestCertificate("b.example.com", nil, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err)

	certs, err := svc.List()
	require.NoError(t, err)
	assert.Len(t, certs, 2)
}

// --- Get ---

func TestGetNotFound(t *testing.T) {
	svc, _, _ := setupSSL(t)
	_, err := svc.Get("nonexistent")
	assert.ErrorIs(t, err, store.ErrNotFound)
}

func TestGetFound(t *testing.T) {
	svc, _, _ := setupSSL(t)
	cert, err := svc.RequestCertificate("get.example.com", nil, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err)

	got, err := svc.Get(cert.ID)
	require.NoError(t, err)
	assert.Equal(t, cert.ID, got.ID)
	assert.Equal(t, "get.example.com", got.Domain)
}

// --- Delete ---

func TestDelete(t *testing.T) {
	svc, _, _ := setupSSL(t)
	cert, err := svc.RequestCertificate("del.example.com", nil, ssl.ChallengeHTTP, "", ssl.DNSConfig{})
	require.NoError(t, err)

	require.NoError(t, svc.Delete(cert.ID))

	_, err = svc.Get(cert.ID)
	assert.ErrorIs(t, err, store.ErrNotFound)
}

// --- DNS challenge ---

func TestRequestCertificateDNSChallenge(t *testing.T) {
	svc, mock, _ := setupSSL(t)
	dnsCfg := ssl.DNSConfig{
		OVHEndpoint:          "ovh-eu",
		OVHApplicationKey:    "key",
		OVHApplicationSecret: "secret",
		OVHConsumerKey:       "consumer",
	}
	cert, err := svc.RequestCertificate("dns.example.com", nil, ssl.ChallengeDNS, "ovh", dnsCfg)
	require.NoError(t, err)

	got := waitForStatus(t, svc, cert.ID, 2*time.Second)
	assert.Equal(t, ssl.StatusActive, got.Status)

	mock.mu.Lock()
	assert.Len(t, mock.issued, 1)
	assert.Equal(t, ssl.ChallengeDNS, mock.issued[0].ChallengeType)
	mock.mu.Unlock()
}
