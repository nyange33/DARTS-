package run

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nyange33/darts/internal/auth"
	"github.com/nyange33/darts/internal/config"
	"github.com/nyange33/darts/internal/httpapi"
	"github.com/nyange33/darts/internal/siteassets"
	"github.com/nyange33/darts/internal/store"
)

type App struct {
	Store           *store.Store
	ShopKey         string
	DataDir         string
	Addr            string
	ServerURL       string
	AllowAdminSetup bool
	Production      bool
	TrustedProxies  []*net.IPNet
}

// Notice — текст старта, который можно показать целиком: пароля в нём нет.
type Notice struct{ Text string }

func (n Notice) Error() string { return n.Text }

func FormatOpenError(err error) string {
	var note Notice
	if errors.As(err, &note) {
		return note.Text
	}
	return config.ConnectionErrorText(err, config.Load())
}

func Open() (*App, error) {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Production() && auth.IsPlaceholder(cfg.AdminPassword) {
		return nil, Notice{Text: "DARTS_ADMIN_PASSWORD — известная заглушка, задайте другой пароль"}
	}
	trusted, err := httpapi.ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "uploads"), 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	key, err := loadShopKey(ctx, st, cfg.DataDir)
	if err != nil {
		st.Close()
		return nil, err
	}
	if err := initAdmin(ctx, st, cfg); err != nil {
		st.Close()
		return nil, err
	}
	return &App{
		Store:           st,
		ShopKey:         key,
		DataDir:         cfg.DataDir,
		Addr:            cfg.Addr,
		ServerURL:       cfg.ServerURL,
		AllowAdminSetup: !cfg.Production(),
		Production:      cfg.Production(),
		TrustedProxies:  trusted,
	}, nil
}

func initAdmin(ctx context.Context, st *store.Store, cfg config.Config) error {
	pw := strings.TrimSpace(cfg.AdminPassword)
	if pw == "" {
		if cfg.Production() {
			exists, err := st.AdminExists(ctx)
			if err != nil {
				return err
			}
			if !exists {
				log.Printf("пароль администратора не задан: укажите DARTS_ADMIN_PASSWORD или выполните darts admin reset-password")
			}
		}
		return nil
	}
	created, err := st.EnsureAdmin(ctx, pw)
	if err != nil {
		if errors.Is(err, auth.ErrPasswordShort) || errors.Is(err, auth.ErrPasswordLong) {
			return Notice{Text: err.Error()}
		}
		return err
	}
	if created {
		log.Printf("пароль администратора записан")
		return nil
	}
	log.Printf("DARTS_ADMIN_PASSWORD не применён: пароль администратора уже задан")
	return nil
}

func loadShopKey(ctx context.Context, st *store.Store, dataDir string) (string, error) {
	if key := strings.TrimSpace(os.Getenv("SHOP_KEY")); key != "" {
		return key, nil
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "shop.key")); err == nil {
		if key := strings.TrimSpace(string(b)); key != "" {
			return key, nil
		}
	}
	key, err := st.ShopKey(ctx)
	if err != nil {
		return "", err
	}
	if key != "" {
		return key, nil
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	key = hex.EncodeToString(buf)
	if err := st.SaveShopKey(ctx, key); err != nil {
		return "", err
	}
	_ = os.WriteFile(filepath.Join(dataDir, "shop.key"), []byte(key+"\n"), 0o600)
	return key, nil
}

// Bind занимает адрес сайта до открытия окна мастера.
// Ошибка здесь значит, что окно без сайта запускать не нужно.
func (a *App) Bind() (net.Listener, error) {
	ln, err := net.Listen("tcp", a.Addr)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть сайт на %s: %w", a.Addr, err)
	}
	return ln, nil
}

func (a *App) Serve(ln net.Listener, site fs.FS) error {
	api := (&httpapi.Server{
		Store:           a.Store,
		ShopKey:         a.ShopKey,
		DataDir:         a.DataDir,
		TrustedProxies:  a.TrustedProxies,
		AllowAdminSetup: a.AllowAdminSetup,
		Production:      a.Production,
	}).Handler()
	log.Printf("DARTS слушает http://%s", a.Addr)
	return http.Serve(ln, withSite(api, site))
}

func (a *App) Listen(site fs.FS) error {
	ln, err := a.Bind()
	if err != nil {
		return err
	}
	return a.Serve(ln, site)
}

func RunSite() {
	app, err := Open()
	if err != nil {
		log.Fatal(FormatOpenError(err))
	}
	defer app.Store.Close()
	root, err := fs.Sub(siteassets.FS, "dist")
	if err != nil {
		log.Fatal(err)
	}
	if err := app.Listen(root); err != nil {
		log.Fatal(err)
	}
}

// ListenErrorText — текст окна, если сайт не открылся. Пароль базы сюда не входит.
func ListenErrorText(addr string, err error) string {
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	return fmt.Sprintf("Сайт не открылся на %s.\n\n%s\n\nОкно мастера без сайта не запускается: клиенты не увидят заказ, а фото не откроются.", addr, detail)
}

func withSite(api http.Handler, site fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(site))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/uploads/") {
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			api.ServeHTTP(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := fs.Stat(site, path); err != nil {
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
