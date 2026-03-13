// Package server exposes the REST API and static frontend files.
package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/jwtauth/v5"

	"github.com/neikow/nginx-ui-macos/internal/acl"
	"github.com/neikow/nginx-ui-macos/internal/auth"
	"github.com/neikow/nginx-ui-macos/internal/config"
	"github.com/neikow/nginx-ui-macos/internal/nginx"
	"github.com/neikow/nginx-ui-macos/internal/ssl"
	"github.com/neikow/nginx-ui-macos/internal/users"
)

// Server holds all application services needed to handle HTTP requests.
type Server struct {
	router  *chi.Mux
	auth    *auth.Service
	users   *users.Service
	nginx   *nginx.Manager
	acl     *acl.Service
	ssl     *ssl.Service
	cfg     *config.Config
	cfgPath string
	uiDir   string
	baseURL string
}

// New creates and configures the HTTP router.
func New(
	authSvc *auth.Service,
	userSvc *users.Service,
	nginxMgr *nginx.Manager,
	aclSvc *acl.Service,
	sslSvc *ssl.Service,
	cfg *config.Config,
	cfgPath string,
	uiDir string,
	baseURL string,
) *Server {
	s := &Server{
		auth:    authSvc,
		users:   userSvc,
		nginx:   nginxMgr,
		acl:     aclSvc,
		ssl:     sslSvc,
		cfg:     cfg,
		cfgPath: cfgPath,
		uiDir:   uiDir,
		baseURL: baseURL,
	}
	s.router = s.buildRouter()
	return s
}

// Handler returns the http.Handler for use with http.ListenAndServe.
func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) buildRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// OAuth routes (unauthenticated)
	r.Get("/auth/github", s.handleGitHubLogin)
	r.Get("/auth/github/callback", s.handleGitHubCallback)
	r.Post("/auth/logout", s.handleLogout)

	// Authenticated API routes
	r.Group(func(r chi.Router) {
		r.Use(jwtauth.Verifier(s.auth.TokenAuth()))
		r.Use(tokenFromCookieMiddleware)
		r.Use(jwtauth.Authenticator(s.auth.TokenAuth()))

		// Current user
		r.Get("/api/me", s.handleMe)

		// Proxy hosts
		r.Route("/api/hosts", func(r chi.Router) {
			r.Get("/", s.listHosts)
			r.Post("/", s.createHost)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", s.getHost)
				r.Put("/", s.updateHost)
				r.Delete("/", s.deleteHost)
			})
		})

		// ACL rules
		r.Route("/api/acl", func(r chi.Router) {
			r.Get("/", s.listACL)
			r.Post("/", s.createACLRule)
			r.Delete("/{id}", s.deleteACLRule)
		})

		// SSL certificates
		r.Route("/api/certs", func(r chi.Router) {
			r.Get("/", s.listCerts)
			r.Post("/", s.createCert)
			r.Get("/{id}", s.getCert)
			r.Delete("/{id}", s.deleteCert)
		})

		// Nginx control (admin only)
		r.Group(func(r chi.Router) {
			r.Use(requireAdmin)
			r.Post("/api/nginx/reload", s.nginxReload)
			r.Post("/api/nginx/test", s.nginxTest)
		})

		// Settings (admin only)
		r.Group(func(r chi.Router) {
			r.Use(requireAdmin)
			r.Get("/api/settings", s.getSettings)
			r.Put("/api/settings", s.updateSettings)
		})

		// User management (admin only)
		r.Group(func(r chi.Router) {
			r.Use(requireAdmin)
			r.Get("/api/users", s.listUsers)
			r.Patch("/api/users/{id}", s.updateUser)
			r.Delete("/api/users/{id}", s.deleteUser)
		})
	})

	// Serve Vue SPA
	if s.uiDir != "" {
		r.Handle("/*", http.FileServer(http.Dir(s.uiDir)))
	}

	return r
}

// --- Auth handlers ---

func (s *Server) handleGitHubLogin(w http.ResponseWriter, r *http.Request) {
	url, err := s.auth.AuthorizeURL()
	if err != nil {
		jsonError(w, "could not build auth URL", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, url, http.StatusTemporaryRedirect)
}

func (s *Server) handleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")

	token, _, err := s.auth.HandleCallback(r.Context(), state, code)
	if err != nil {
		jsonError(w, err.Error(), http.StatusUnauthorized)
		return
	}

	auth.SetTokenCookie(w, token, r.TLS != nil)
	http.Redirect(w, r, s.baseURL+"/", http.StatusTemporaryRedirect)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	auth.ClearTokenCookie(w)
	jsonOK(w, map[string]string{"status": "logged out"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	claims := auth.ClaimsFromContext(r)
	id := auth.UserIDFromClaims(claims)
	u, err := s.users.ByID(id)
	if err != nil {
		jsonError(w, "user not found", http.StatusNotFound)
		return
	}
	jsonOK(w, u)
}

// --- Host handlers ---

func (s *Server) listHosts(w http.ResponseWriter, r *http.Request) {
	hosts, err := s.nginx.ListHosts()
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, hosts)
}

func (s *Server) createHost(w http.ResponseWriter, r *http.Request) {
	var h nginx.ProxyHost
	if err := json.NewDecoder(r.Body).Decode(&h); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	if err := s.nginx.AddHost(&h); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, h)
}

func (s *Server) getHost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	h, err := s.nginx.GetHost(id)
	if err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	jsonOK(w, h)
}

func (s *Server) updateHost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var h nginx.ProxyHost
	if err := json.NewDecoder(r.Body).Decode(&h); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	h.ID = id
	if err := s.nginx.UpdateHost(&h); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, h)
}

func (s *Server) deleteHost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.nginx.DeleteHost(id); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- ACL handlers ---

func (s *Server) listACL(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")
	var (
		rules []*acl.Rule
		err   error
	)
	if hostID != "" {
		rules, err = s.acl.ListForHost(hostID)
	} else {
		rules, err = s.acl.List()
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, rules)
}

func (s *Server) createACLRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		HostID  string       `json:"host_id"`
		CIDR    string       `json:"cidr"`
		Type    acl.RuleType `json:"type"`
		Comment string       `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	rule, err := s.acl.Add(body.HostID, body.CIDR, body.Type, body.Comment)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	jsonOK(w, rule)
}

func (s *Server) deleteACLRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.acl.Delete(id); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Cert handlers ---

func (s *Server) listCerts(w http.ResponseWriter, r *http.Request) {
	certs, err := s.ssl.List()
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, certs)
}

func (s *Server) createCert(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Domain      string            `json:"domain"`
		SANs        []string          `json:"sans"`
		Challenge   ssl.ChallengeType `json:"challenge_type"`
		DNSProvider string            `json:"dns_provider"`
		DNSConfig   ssl.DNSConfig     `json:"dns_config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	cert, err := s.ssl.RequestCertificate(body.Domain, body.SANs, body.Challenge, body.DNSProvider, body.DNSConfig)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, cert)
}

func (s *Server) getCert(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	cert, err := s.ssl.Get(id)
	if err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	jsonOK(w, cert)
}

func (s *Server) deleteCert(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ssl.Delete(id); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Nginx control handlers ---

func (s *Server) nginxReload(w http.ResponseWriter, r *http.Request) {
	if err := s.nginx.Reload(); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "reloaded"})
}

func (s *Server) nginxTest(w http.ResponseWriter, r *http.Request) {
	if err := s.nginx.Test(); err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

// --- User management handlers ---

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.users.List()
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, list)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Role    *users.Role `json:"role"`
		Allowed *bool       `json:"allowed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	if body.Role != nil {
		if err := s.users.SetRole(id, *body.Role); err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if body.Allowed != nil {
		if err := s.users.SetAllowed(id, *body.Allowed); err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	u, err := s.users.ByID(id)
	if err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	jsonOK(w, u)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.users.Delete(id); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Middleware ---

// tokenFromCookieMiddleware injects the JWT from the session cookie into the
// Authorization header so the standard jwtauth middleware can find it.
func tokenFromCookieMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			if token := auth.TokenFromCookie(r); token != "" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requireAdmin rejects non-admin users with 403.
func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := auth.ClaimsFromContext(r)
		if auth.RoleFromClaims(claims) != users.RoleAdmin {
			jsonError(w, "admin required", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Settings handlers ---

// settingsResponse is the public representation of editable settings.
// Sensitive values like JWTSecret are excluded.
type settingsResponse struct {
	Port               int    `json:"port"`
	NginxBin           string `json:"nginx_bin"`
	NginxConfigDir     string `json:"nginx_config_dir"`
	GitHubClientID     string `json:"github_client_id"`
	GitHubClientSecret string `json:"github_client_secret"`
	AllowedOrg         string `json:"allowed_org"`
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	v := s.cfg.Get()
	jsonOK(w, settingsResponse{
		Port:               v.Port,
		NginxBin:           v.NginxBin,
		NginxConfigDir:     v.NginxConfigDir,
		GitHubClientID:     v.GitHubClientID,
		GitHubClientSecret: v.GitHubClientSecret,
		AllowedOrg:         v.AllowedOrg,
	})
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var body settingsResponse
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	s.cfg.Update(func(c *config.Values) {
		if body.Port > 0 {
			c.Port = body.Port
		}
		if body.NginxBin != "" {
			c.NginxBin = body.NginxBin
		}
		if body.NginxConfigDir != "" {
			c.NginxConfigDir = body.NginxConfigDir
		}
		if body.GitHubClientID != "" {
			c.GitHubClientID = body.GitHubClientID
		}
		if body.GitHubClientSecret != "" {
			c.GitHubClientSecret = body.GitHubClientSecret
		}
		c.AllowedOrg = body.AllowedOrg // allow clearing
	})
	if s.cfgPath != "" {
		if err := s.cfg.Save(s.cfgPath); err != nil {
			jsonError(w, "saved in memory but could not persist: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	s.getSettings(w, r)
}

// --- Helpers ---

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, msg string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
