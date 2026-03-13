package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/jwtauth/v5"
	"github.com/neikow/nginx-ui-macos/internal/acl"
	"github.com/neikow/nginx-ui-macos/internal/auth"
	"github.com/neikow/nginx-ui-macos/internal/config"
	"github.com/neikow/nginx-ui-macos/internal/nginx"
	"github.com/neikow/nginx-ui-macos/internal/server"
	"github.com/neikow/nginx-ui-macos/internal/ssl"
	"github.com/neikow/nginx-ui-macos/internal/ssl/certbot"
	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/neikow/nginx-ui-macos/internal/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testJWTSecret = "test-jwt-secret-that-is-long-enough-32"

func setupServer(t *testing.T) (*server.Server, *store.Store, *users.Service) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })

	userSvc := users.NewService(s)
	aclSvc := acl.NewService(s)
	sslProviders := map[ssl.ChallengeType]ssl.Provider{
		ssl.ChallengeHTTP: certbot.New("test@example.com", "/usr/bin/false", true),
		ssl.ChallengeDNS:  certbot.New("test@example.com", "/usr/bin/false", true),
	}
	sslSvc := ssl.NewService(s, dir, sslProviders)
	nginxMgr := nginx.NewManager(s, aclSvc, filepath.Join(dir, "nginx"), "/usr/bin/false")
	_ = nginxMgr.Init()

	authSvc := auth.NewService(
		"client_id", "client_secret",
		testJWTSecret,
		"http://localhost/auth/github/callback",
		"",
		userSvc,
		s,
	)

	srv := server.New(authSvc, userSvc, nginxMgr, aclSvc, sslSvc, config.DefaultConfig(dir), "", "", "http://localhost")
	return srv, s, userSvc
}

// issueToken creates a user in the store and returns a signed JWT Bearer token
// that can be passed as the Authorization header in test requests.
func issueToken(t *testing.T, userSvc *users.Service, githubID int64, login string, role users.Role) string {
	t.Helper()
	u, err := userSvc.UpsertByGitHubID(githubID, login, "Test User", "")
	require.NoError(t, err)
	if role == users.RoleAdmin {
		require.NoError(t, userSvc.SetRole(u.ID, users.RoleAdmin))
	}
	require.NoError(t, userSvc.SetAllowed(u.ID, true))
	u, err = userSvc.ByID(u.ID)
	require.NoError(t, err)

	ta := jwtauth.New("HS256", []byte(testJWTSecret), nil)
	claims := map[string]any{
		"sub":   u.ID,
		"role":  string(u.Role),
		"login": u.GitHubLogin,
		"exp":   time.Now().Add(24 * time.Hour).Unix(),
		"iat":   time.Now().Unix(),
	}
	_, tokenStr, err := ta.Encode(claims)
	require.NoError(t, err)
	return tokenStr
}

// authReq creates an HTTP request with a Bearer token in the Authorization header.
func authReq(method, path, token string, body []byte) *http.Request {
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

// ---- Unauthenticated route tests ----

func TestListHostsUnauthorized(t *testing.T) {
	srv, _, _ := setupServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hosts", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestCreateAndListACLRule(t *testing.T) {
	srv, s, userSvc := setupServer(t)
	_ = s

	// Create first user (becomes admin, auto-approved).
	u, err := userSvc.UpsertByGitHubID(1, "admin", "Admin", "")
	require.NoError(t, err)
	assert.True(t, u.Allowed)

	// We can't easily get a JWT without a real GitHub OAuth flow in tests,
	// so we test the ACL service layer directly instead.
	aclSvc := acl.NewService(s)
	rule, err := aclSvc.Add("", "10.0.0.0/8", acl.RuleAllow, "test")
	require.NoError(t, err)
	assert.NotEmpty(t, rule.ID)

	rules, err := aclSvc.List()
	require.NoError(t, err)
	assert.Len(t, rules, 1)

	// Test that the server routes are wired.
	body, _ := json.Marshal(map[string]any{
		"cidr": "192.168.0.0/16",
		"type": "allow",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/acl", bytes.NewReader(body))
	srv.Handler().ServeHTTP(rec, req)
	// Expect 401 since we have no JWT.
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestLogoutRoute(t *testing.T) {
	srv, _, _ := setupServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestGitHubLoginRedirects(t *testing.T) {
	srv, _, _ := setupServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/auth/github", nil)
	srv.Handler().ServeHTTP(rec, req)
	// Should redirect to GitHub (or return 500 if client_id is empty - either is fine for test).
	assert.True(t, rec.Code == http.StatusTemporaryRedirect || rec.Code == http.StatusInternalServerError)
}

// ---- Authenticated route tests ----

func TestGetMeAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 10, "regularuser", users.RoleUser)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodGet, "/api/me", token, nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "regularuser", resp["github_login"])
}

func TestListHostsAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 20, "hostuser", users.RoleUser)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodGet, "/api/hosts", token, nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	var hosts []any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&hosts))
	assert.Empty(t, hosts)
}

func TestCreateHostAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 21, "hostcreator", users.RoleUser)

	body, _ := json.Marshal(map[string]any{
		"domain":     "test.local",
		"target_url": "http://127.0.0.1:8080",
		"enabled":    true,
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/hosts", token, body))
	assert.Equal(t, http.StatusOK, rec.Code)

	var host map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&host))
	assert.Equal(t, "test.local", host["domain"])
	assert.NotEmpty(t, host["id"])
}

func TestGetHostNotFound(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 22, "hostlookup", users.RoleUser)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodGet, "/api/hosts/nonexistent", token, nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestDeleteHostAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 23, "hostdeleter", users.RoleUser)

	// Create a host first.
	body, _ := json.Marshal(map[string]any{
		"domain":     "del.local",
		"target_url": "http://127.0.0.1:9090",
		"enabled":    false,
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/hosts", token, body))
	require.Equal(t, http.StatusOK, rec.Code)
	var host map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&host))
	id := host["id"].(string)

	// Now delete it.
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authReq(http.MethodDelete, "/api/hosts/"+id, token, nil))
	assert.Equal(t, http.StatusNoContent, rec2.Code)
}

func TestListCertsAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 30, "certuser", users.RoleUser)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodGet, "/api/certs", token, nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	var certs []any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&certs))
	assert.Empty(t, certs)
}

func TestCreateAndGetCertAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 31, "certcreator", users.RoleUser)

	body, _ := json.Marshal(map[string]any{
		"domain":         "cert.local",
		"challenge_type": "http",
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/certs", token, body))
	assert.Equal(t, http.StatusOK, rec.Code)

	var cert map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&cert))
	id := cert["id"].(string)
	assert.NotEmpty(t, id)

	// Get it back.
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authReq(http.MethodGet, "/api/certs/"+id, token, nil))
	assert.Equal(t, http.StatusOK, rec2.Code)
}

func TestDeleteCertAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 32, "certdeleter", users.RoleUser)

	body, _ := json.Marshal(map[string]any{
		"domain":         "del-cert.local",
		"challenge_type": "http",
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/certs", token, body))
	require.Equal(t, http.StatusOK, rec.Code)
	var cert map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&cert))
	id := cert["id"].(string)

	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authReq(http.MethodDelete, "/api/certs/"+id, token, nil))
	assert.Equal(t, http.StatusNoContent, rec2.Code)
}

func TestListACLAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 40, "acluser", users.RoleUser)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodGet, "/api/acl", token, nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	var rules []any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&rules))
	assert.Empty(t, rules)
}

func TestCreateACLRuleAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 41, "aclcreator", users.RoleUser)

	body, _ := json.Marshal(map[string]any{
		"cidr": "10.0.0.0/8",
		"type": "allow",
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/acl", token, body))
	assert.Equal(t, http.StatusOK, rec.Code)

	var rule map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&rule))
	assert.Equal(t, "10.0.0.0/8", rule["cidr"])
}

func TestDeleteACLRuleAuthenticated(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	token := issueToken(t, userSvc, 42, "acldeleter", users.RoleUser)

	// Create a rule.
	body, _ := json.Marshal(map[string]any{
		"cidr": "172.16.0.0/12",
		"type": "deny",
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/acl", token, body))
	require.Equal(t, http.StatusOK, rec.Code)
	var rule map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&rule))
	id := rule["id"].(string)

	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authReq(http.MethodDelete, "/api/acl/"+id, token, nil))
	assert.Equal(t, http.StatusNoContent, rec2.Code)
}

// ---- Admin-only route tests ----

func TestGetSettingsAdminOnly(t *testing.T) {
	srv, _, userSvc := setupServer(t)

	// Create admin first (first user auto-becomes admin).
	adminToken := issueToken(t, userSvc, 51, "settingsadmin", users.RoleAdmin)

	// Second user is non-admin.
	userToken := issueToken(t, userSvc, 50, "settingsuser", users.RoleUser)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodGet, "/api/settings", userToken, nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Admin gets 200.
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authReq(http.MethodGet, "/api/settings", adminToken, nil))
	assert.Equal(t, http.StatusOK, rec2.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec2.Body).Decode(&resp))
	assert.Contains(t, resp, "port")
}

func TestUpdateSettingsAdmin(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	adminToken := issueToken(t, userSvc, 52, "settingsupdater", users.RoleAdmin)

	body, _ := json.Marshal(map[string]any{
		"port":        9090,
		"nginx_bin":   "/usr/local/bin/nginx",
		"allowed_org": "myorg",
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPut, "/api/settings", adminToken, body))
	assert.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, float64(9090), resp["port"])
	assert.Equal(t, "/usr/local/bin/nginx", resp["nginx_bin"])
	assert.Equal(t, "myorg", resp["allowed_org"])
}

func TestNginxTestAdminOnly(t *testing.T) {
	srv, _, userSvc := setupServer(t)

	// Create admin first, then a regular user.
	adminToken := issueToken(t, userSvc, 61, "nginxadmin", users.RoleAdmin)
	userToken := issueToken(t, userSvc, 60, "nginxuser", users.RoleUser)

	// Non-admin gets 403.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/nginx/test", userToken, nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Admin gets a response (will be 400 since /usr/bin/false fails nginx -t, but not 401/403).
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authReq(http.MethodPost, "/api/nginx/test", adminToken, nil))
	assert.NotEqual(t, http.StatusUnauthorized, rec2.Code)
	assert.NotEqual(t, http.StatusForbidden, rec2.Code)
}

func TestNginxReloadAdminOnly(t *testing.T) {
	srv, _, userSvc := setupServer(t)

	// Create admin first, then a regular user.
	_ = issueToken(t, userSvc, 62, "reloaduseradmin", users.RoleAdmin)
	userToken := issueToken(t, userSvc, 63, "reloaduser", users.RoleUser)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPost, "/api/nginx/reload", userToken, nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestListUsersAdminOnly(t *testing.T) {
	srv, _, userSvc := setupServer(t)

	// Create admin first, then a regular user.
	adminToken := issueToken(t, userSvc, 71, "listusersadmin", users.RoleAdmin)
	userToken := issueToken(t, userSvc, 70, "listusersuser", users.RoleUser)

	// Non-admin gets 403.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodGet, "/api/users", userToken, nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Admin gets 200.
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authReq(http.MethodGet, "/api/users", adminToken, nil))
	assert.Equal(t, http.StatusOK, rec2.Code)

	var list []any
	require.NoError(t, json.NewDecoder(rec2.Body).Decode(&list))
	assert.NotEmpty(t, list)
}

func TestUpdateUserAdminOnly(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	adminToken := issueToken(t, userSvc, 72, "updateuseradmin", users.RoleAdmin)

	// Create a target user.
	target, err := userSvc.UpsertByGitHubID(999, "target", "Target User", "")
	require.NoError(t, err)

	body, _ := json.Marshal(map[string]any{"allowed": true})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodPatch, "/api/users/"+target.ID, adminToken, body))
	assert.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, true, resp["allowed"])
}

func TestDeleteUserAdminOnly(t *testing.T) {
	srv, _, userSvc := setupServer(t)
	adminToken := issueToken(t, userSvc, 73, "deluseradmin", users.RoleAdmin)

	target, err := userSvc.UpsertByGitHubID(998, "deltarget", "Del Target", "")
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authReq(http.MethodDelete, "/api/users/"+target.ID, adminToken, nil))
	assert.Equal(t, http.StatusNoContent, rec.Code)
}
