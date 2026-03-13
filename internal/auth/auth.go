// Package auth handles GitHub OAuth 2.0 login and JWT session management.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/jwtauth/v5"
	gogithub "github.com/google/go-github/v60/github"
	"golang.org/x/oauth2"
	githuboauth "golang.org/x/oauth2/github"

	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/neikow/nginx-ui-macos/internal/users"
)

const (
	sessionCookieName = "nginx_ui_session"
	stateTTL          = 10 * time.Minute
	tokenTTL          = 24 * time.Hour
)

// Service manages OAuth flows and JWT sessions.
type Service struct {
	oauthCfg   *oauth2.Config
	tokenAuth  *jwtauth.JWTAuth
	userSvc    *users.Service
	store      *store.Store
	allowedOrg string
}

// NewService creates an auth Service.
func NewService(clientID, clientSecret, jwtSecret, callbackURL, allowedOrg string, userSvc *users.Service, s *store.Store) *Service {
	oa := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     githuboauth.Endpoint,
		RedirectURL:  callbackURL,
		Scopes:       []string{"read:user", "read:org"},
	}
	return &Service{
		oauthCfg:   oa,
		tokenAuth:  jwtauth.New("HS256", []byte(jwtSecret), nil),
		userSvc:    userSvc,
		store:      s,
		allowedOrg: allowedOrg,
	}
}

// TokenAuth returns the JWTAuth instance for use with chi middleware.
func (svc *Service) TokenAuth() *jwtauth.JWTAuth {
	return svc.tokenAuth
}

// AuthorizeURL returns the GitHub OAuth redirect URL and stores the state.
func (svc *Service) AuthorizeURL() (string, error) {
	state, err := generateState()
	if err != nil {
		return "", err
	}
	expiry := time.Now().Add(stateTTL).Unix()
	if err := svc.store.Put(store.BucketSessions, "state:"+state, expiry); err != nil {
		return "", err
	}
	return svc.oauthCfg.AuthCodeURL(state, oauth2.AccessTypeOnline), nil
}

// HandleCallback exchanges the code for a token, fetches the GitHub user, and
// returns a signed JWT for the authenticated user.
func (svc *Service) HandleCallback(ctx context.Context, state, code string) (string, *users.User, error) {
	if err := svc.validateState(state); err != nil {
		return "", nil, err
	}

	token, err := svc.oauthCfg.Exchange(ctx, code)
	if err != nil {
		return "", nil, fmt.Errorf("exchange token: %w", err)
	}

	ghClient := gogithub.NewClient(svc.oauthCfg.Client(ctx, token))
	ghUser, _, err := ghClient.Users.Get(ctx, "")
	if err != nil {
		return "", nil, fmt.Errorf("get github user: %w", err)
	}

	// Check org membership if configured.
	if svc.allowedOrg != "" {
		ok, _, err := ghClient.Organizations.IsMember(ctx, svc.allowedOrg, ghUser.GetLogin())
		if err != nil || !ok {
			return "", nil, fmt.Errorf("not a member of org %q", svc.allowedOrg)
		}
	}

	u, err := svc.userSvc.UpsertByGitHubID(
		ghUser.GetID(),
		ghUser.GetLogin(),
		ghUser.GetName(),
		ghUser.GetAvatarURL(),
	)
	if err != nil {
		return "", nil, fmt.Errorf("upsert user: %w", err)
	}

	if !u.Allowed {
		return "", nil, fmt.Errorf("user %q is not whitelisted", u.GitHubLogin)
	}

	jwt, err := svc.issueJWT(u)
	if err != nil {
		return "", nil, err
	}
	return jwt, u, nil
}

// issueJWT creates a signed JWT for the given user.
func (svc *Service) issueJWT(u *users.User) (string, error) {
	claims := map[string]any{
		"sub":   u.ID,
		"role":  string(u.Role),
		"login": u.GitHubLogin,
		"exp":   time.Now().Add(tokenTTL).Unix(),
		"iat":   time.Now().Unix(),
	}
	_, tokenStr, err := svc.tokenAuth.Encode(claims)
	return tokenStr, err
}

// validateState checks the state token exists and is not expired.
func (svc *Service) validateState(state string) error {
	var expiry int64
	if err := svc.store.Get(store.BucketSessions, "state:"+state, &expiry); err != nil {
		return fmt.Errorf("invalid state: %w", err)
	}
	_ = svc.store.Delete(store.BucketSessions, "state:"+state)
	if time.Now().Unix() > expiry {
		return fmt.Errorf("state expired")
	}
	return nil
}

// SetTokenCookie writes the JWT as an HttpOnly cookie on w.
func SetTokenCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(tokenTTL),
	})
}

// ClearTokenCookie removes the session cookie.
func ClearTokenCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:    sessionCookieName,
		Value:   "",
		Path:    "/",
		Expires: time.Unix(0, 0),
		MaxAge:  -1,
	})
}

// TokenFromCookie extracts the JWT from the session cookie.
func TokenFromCookie(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// ClaimsFromContext extracts the JWT claims map from a chi jwtauth context.
func ClaimsFromContext(r *http.Request) map[string]any {
	_, claims, _ := jwtauth.FromContext(r.Context())
	return claims
}

// UserIDFromClaims returns the subject (user ID) from claims.
func UserIDFromClaims(claims map[string]any) string {
	if sub, ok := claims["sub"].(string); ok {
		return sub
	}
	return ""
}

// RoleFromClaims returns the role from claims.
func RoleFromClaims(claims map[string]any) users.Role {
	if r, ok := claims["role"].(string); ok {
		return users.Role(r)
	}
	return users.RoleUser
}

// MarshalClaimsJSON returns the claims as a JSON-encoded byte slice.
func MarshalClaimsJSON(claims map[string]any) []byte {
	b, _ := json.Marshal(claims)
	return b
}

func generateState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
