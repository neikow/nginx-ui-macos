package auth_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/neikow/nginx-ui-macos/internal/auth"
	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/neikow/nginx-ui-macos/internal/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testJWTSecret = "test-secret-that-is-at-least-32-chars!!"

func setupAuth(t *testing.T) (*auth.Service, *users.Service, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })

	userSvc := users.NewService(s)
	svc := auth.NewService(
		"client_id", "client_secret",
		testJWTSecret,
		"http://localhost/auth/github/callback",
		"",
		userSvc,
		s,
	)
	return svc, userSvc, s
}

// --- TokenAuth ---

func TestTokenAuthNotNil(t *testing.T) {
	svc, _, _ := setupAuth(t)
	assert.NotNil(t, svc.TokenAuth())
}

// --- AuthorizeURL ---

func TestAuthorizeURL(t *testing.T) {
	svc, _, _ := setupAuth(t)
	rawURL, err := svc.AuthorizeURL()
	require.NoError(t, err)
	assert.Contains(t, rawURL, "github.com/login/oauth/authorize")
	assert.Contains(t, rawURL, "client_id=client_id")

	u, err := url.Parse(rawURL)
	require.NoError(t, err)
	assert.NotEmpty(t, u.Query().Get("state"))
}

func TestAuthorizeURLDifferentStateEachCall(t *testing.T) {
	svc, _, _ := setupAuth(t)
	url1, err := svc.AuthorizeURL()
	require.NoError(t, err)
	url2, err := svc.AuthorizeURL()
	require.NoError(t, err)
	assert.NotEqual(t, url1, url2)
}

func TestAuthorizeURLStoresStateInStore(t *testing.T) {
	svc, _, s := setupAuth(t)
	_, err := svc.AuthorizeURL()
	require.NoError(t, err)
	_, err = svc.AuthorizeURL()
	require.NoError(t, err)

	// At least two state keys should have been written.
	items, err := s.List(store.BucketSessions, func() any {
		var v int64
		return &v
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(items), 2)
}

// --- Cookie helpers ---

func TestSetAndReadTokenCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	auth.SetTokenCookie(rec, "my.jwt.token", false)

	resp := rec.Result()
	cookies := resp.Cookies()
	require.Len(t, cookies, 1)
	assert.Equal(t, "my.jwt.token", cookies[0].Value)
	assert.True(t, cookies[0].HttpOnly)
	assert.False(t, cookies[0].Secure)
	assert.True(t, cookies[0].Expires.After(time.Now()))
}

func TestSetTokenCookieSecure(t *testing.T) {
	rec := httptest.NewRecorder()
	auth.SetTokenCookie(rec, "tok", true)
	resp := rec.Result()
	assert.True(t, resp.Cookies()[0].Secure)
}

func TestClearTokenCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	auth.ClearTokenCookie(rec)
	resp := rec.Result()
	cookies := resp.Cookies()
	require.Len(t, cookies, 1)
	assert.Equal(t, "", cookies[0].Value)
	assert.Equal(t, -1, cookies[0].MaxAge)
}

func TestTokenFromCookiePresent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "nginx_ui_session", Value: "abc.def.ghi"})
	assert.Equal(t, "abc.def.ghi", auth.TokenFromCookie(req))
}

func TestTokenFromCookieAbsent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	assert.Equal(t, "", auth.TokenFromCookie(req))
}

// --- Claims helpers ---

func TestUserIDFromClaims(t *testing.T) {
	claims := map[string]any{"sub": "user-123"}
	assert.Equal(t, "user-123", auth.UserIDFromClaims(claims))
}

func TestUserIDFromClaimsMissing(t *testing.T) {
	assert.Equal(t, "", auth.UserIDFromClaims(map[string]any{}))
}

func TestUserIDFromClaimsWrongType(t *testing.T) {
	assert.Equal(t, "", auth.UserIDFromClaims(map[string]any{"sub": 42}))
}

func TestRoleFromClaims(t *testing.T) {
	claims := map[string]any{"role": "admin"}
	assert.Equal(t, users.RoleAdmin, auth.RoleFromClaims(claims))
}

func TestRoleFromClaimsUser(t *testing.T) {
	claims := map[string]any{"role": "user"}
	assert.Equal(t, users.RoleUser, auth.RoleFromClaims(claims))
}

func TestRoleFromClaimsDefault(t *testing.T) {
	assert.Equal(t, users.RoleUser, auth.RoleFromClaims(map[string]any{}))
}

func TestMarshalClaimsJSON(t *testing.T) {
	claims := map[string]any{"sub": "u1", "role": "user"}
	b := auth.MarshalClaimsJSON(claims)
	assert.Contains(t, string(b), `"sub"`)
	assert.Contains(t, string(b), `"u1"`)
}

func TestMarshalClaimsJSONEmpty(t *testing.T) {
	b := auth.MarshalClaimsJSON(map[string]any{})
	assert.Equal(t, "{}", string(b))
}

// --- ClaimsFromContext ---

func TestClaimsFromContextNoToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	claims := auth.ClaimsFromContext(req)
	// Without a valid JWT in context, jwtauth returns an empty map (not nil).
	assert.Empty(t, claims)
}
