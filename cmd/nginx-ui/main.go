// nginx-ui-macos is a macOS menu bar application that embeds a web UI for
// configuring Nginx as a reverse proxy manager.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/getlantern/systray"
	"github.com/skratchdot/open-golang/open"

	"github.com/neikow/nginx-ui-macos/internal/acl"
	"github.com/neikow/nginx-ui-macos/internal/auth"
	"github.com/neikow/nginx-ui-macos/internal/config"
	"github.com/neikow/nginx-ui-macos/internal/nginx"
	"github.com/neikow/nginx-ui-macos/internal/server"
	"github.com/neikow/nginx-ui-macos/internal/ssl"
	"github.com/neikow/nginx-ui-macos/internal/ssl/certbot"
	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/neikow/nginx-ui-macos/internal/users"
)

func main() {
	systray.Run(onReady, onExit)
}

func onReady() {
	systray.SetTitle("Nginx UI")
	systray.SetTooltip("Nginx UI – reverse proxy manager")

	mOpen := systray.AddMenuItem("Open Web UI", "Open the Nginx UI in your browser")
	systray.AddSeparator()
	mReload := systray.AddMenuItem("Reload Nginx", "Send reload signal to nginx")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit", "Quit Nginx UI")

	// Boot application.
	app, err := bootstrap()
	if err != nil {
		log.Fatalf("bootstrap failed: %v", err)
	}

	port := app.cfg.Get().Port
	baseURL := fmt.Sprintf("http://localhost:%d", port)

	go func() {
		addr := ":" + strconv.Itoa(port)
		log.Printf("Nginx UI listening on %s", addr)
		if err := http.ListenAndServe(addr, app.srv.Handler()); err != nil {
			log.Fatalf("http server: %v", err)
		}
	}()

	for {
		select {
		case <-mOpen.ClickedCh:
			_ = open.Run(baseURL)
		case <-mReload.ClickedCh:
			if err := app.nginxMgr.Reload(); err != nil {
				log.Printf("nginx reload error: %v", err)
			}
		case <-mQuit.ClickedCh:
			systray.Quit()
		}
	}
}

func onExit() {
	log.Println("Nginx UI exiting")
}

// app bundles all application-level singletons.
type app struct {
	cfg      *config.Config
	store    *store.Store
	userSvc  *users.Service
	aclSvc   *acl.Service
	sslSvc   *ssl.Service
	nginxMgr *nginx.Manager
	srv      *server.Server
}

func bootstrap() (*app, error) {
	dataDir := defaultDataDir()
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("mkdir data dir: %w", err)
	}

	cfgPath := filepath.Join(dataDir, "config.yaml")
	cfg, err := config.Load(cfgPath, dataDir)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	// Auto-generate JWT secret on first run.
	if cfg.Get().JWTSecret == "" {
		cfg.Update(func(c *config.Values) {
			c.JWTSecret = randomHex(32)
		})
		if err := cfg.Save(cfgPath); err != nil {
			log.Printf("warn: could not save config: %v", err)
		}
	}

	db, err := store.Open(filepath.Join(dataDir, "nginx-ui.db"))
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	userSvc := users.NewService(db)
	aclSvc := acl.NewService(db)

	// SSL providers
	c := cfg.Get()
	sslProviders := map[ssl.ChallengeType]ssl.Provider{
		ssl.ChallengeHTTP: certbot.New("", c.NginxBin, false),
		ssl.ChallengeDNS:  certbot.New("", c.NginxBin, false),
	}
	sslSvc := ssl.NewService(db, dataDir, sslProviders)

	nginxMgr := nginx.NewManager(db, aclSvc, c.NginxConfigDir, c.NginxBin)
	if err := nginxMgr.Init(); err != nil {
		log.Printf("warn: nginx init: %v", err)
	}

	baseURL := fmt.Sprintf("http://localhost:%d", c.Port)
	callbackURL := baseURL + "/auth/github/callback"

	authSvc := auth.NewService(
		c.GitHubClientID,
		c.GitHubClientSecret,
		c.JWTSecret,
		callbackURL,
		c.AllowedOrg,
		userSvc,
		db,
	)

	uiDir := uiDistDir()
	srv := server.New(authSvc, userSvc, nginxMgr, aclSvc, sslSvc, cfg, cfgPath, uiDir, baseURL)

	return &app{
		cfg:      cfg,
		store:    db,
		userSvc:  userSvc,
		aclSvc:   aclSvc,
		sslSvc:   sslSvc,
		nginxMgr: nginxMgr,
		srv:      srv,
	}, nil
}

func defaultDataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "NginxUI")
}

func uiDistDir() string {
	// When running as a bundled .app the frontend is next to the binary.
	exe, _ := os.Executable()
	candidate := filepath.Join(filepath.Dir(exe), "ui")
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	// Development fallback.
	return "frontend/dist"
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
