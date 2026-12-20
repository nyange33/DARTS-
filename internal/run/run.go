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
	"sync"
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
	DBError         string
	MissingDB       bool
	mu              sync.Mutex
	api             *httpapi.Server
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
	app := &App{
		DataDir:         cfg.DataDir,
		Addr:            cfg.Addr,
		ServerURL:       cfg.ServerURL,
		AllowAdminSetup: !cfg.Production(),
		Production:      cfg.Production(),
		TrustedProxies:  trusted,
	}
	if err := app.connect(cfg); err != nil {
		return nil, err
	}
	return app, nil
}

// Start поднимает приложение даже без базы: окно и /api/health должны открыться.
func Start() *App {
	cfg := config.Load()
	app := &App{
		DataDir:         cfg.DataDir,
		Addr:            cfg.Addr,
		ServerURL:       cfg.ServerURL,
		AllowAdminSetup: !cfg.Production(),
		Production:      cfg.Production(),
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "uploads"), 0o755); err != nil {
		app.DBError = "не удалось создать папку data"
		return app
	}
	trusted, err := httpapi.ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		app.DBError = err.Error()
		return app
	}
	app.TrustedProxies = trusted
	if err := cfg.Validate(); err != nil {
		app.DBError = err.Error()
		return app
	}
	if cfg.Production() && auth.IsPlaceholder(cfg.AdminPassword) {
		app.DBError = "DARTS_ADMIN_PASSWORD — известная заглушка, задайте другой пароль"
		return app
	}
	if err := app.connect(cfg); err != nil {
		problem := config.ClassifyDBError(err, cfg)
		app.DBError = problem.Reason
		app.MissingDB = problem.MissingDB
		if app.DBError == "" {
			app.DBError = config.ConnectionErrorText(err, cfg)
		}
	}
	return app
}

func (a *App) connect(cfg config.Config) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := store.OpenConfig(ctx, cfg)
	if err != nil {
		return err
	}
	key, err := loadShopKey(ctx, st, cfg.DataDir)
	if err != nil {
		st.Close()
		return err
	}
	if err := initAdmin(ctx, st, cfg); err != nil {
		st.Close()
		return err
	}
	if err := st.SeedCompany(ctx, cfg.CompanyName, cfg.CompanyAddress); err != nil {
		st.Close()
		return err
	}
	a.mu.Lock()
	old := a.Store
	a.Store = st
	a.ShopKey = key
	a.DataDir = cfg.DataDir
	a.Addr = cfg.Addr
	a.ServerURL = cfg.ServerURL
	a.AllowAdminSetup = !cfg.Production()
	a.Production = cfg.Production()
	a.DBError = ""
	a.MissingDB = false
	api := a.api
	a.mu.Unlock()
	if api != nil {
		api.AttachStore(st)
		api.ShopKey = key
		api.AllowAdminSetup = !cfg.Production()
		api.Production = cfg.Production()
	}
	if old != nil && old != st {
		old.Close()
	}
	return nil
}

// Reconnect читает config.env заново и открывает базу. Окно не перезапускается.
func (a *App) Reconnect() error {
	cfg := config.Load()
	a.mu.Lock()
	a.ServerURL = cfg.ServerURL
	a.Addr = cfg.Addr
	a.DataDir = cfg.DataDir
	a.mu.Unlock()
	if err := cfg.Validate(); err != nil {
		a.setDBError(err.Error())
		return err
	}
	if cfg.Production() && auth.IsPlaceholder(cfg.AdminPassword) {
		err := Notice{Text: "DARTS_ADMIN_PASSWORD — известная заглушка, задайте другой пароль"}
		a.setDBError(err.Text)
		return err
	}
	if err := a.connect(cfg); err != nil {
		problem := config.ClassifyDBError(err, cfg)
		a.setDBError(problem.Reason)
		a.mu.Lock()
		a.MissingDB = problem.MissingDB
		a.mu.Unlock()
		return err
	}
	a.mu.Lock()
	a.MissingDB = false
	a.mu.Unlock()
	return nil
}

// CreateMissingDatabase создаёт базу из config.env, если сервер ответил «база не найдена».
func (a *App) CreateMissingDatabase() error {
	cfg := config.Load()
	if err := store.CreateDatabase(cfg); err != nil {
		problem := config.ClassifyDBError(err, cfg)
		if problem.Reason != "" && problem.Reason != "база не найдена" {
			return errors.New(problem.Reason)
		}
		return errors.New("не удалось создать базу")
	}
	return a.Reconnect()
}

func (a *App) setDBError(text string) {
	a.mu.Lock()
	a.DBError = text
	a.mu.Unlock()
}

func (a *App) Close() {
	a.mu.Lock()
	st := a.Store
	a.Store = nil
	a.mu.Unlock()
	if st != nil {
		st.Close()
	}
}

func (a *App) Ready() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.Store != nil && a.DBError == ""
}

func (a *App) StatusText() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.DBError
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
	api := &httpapi.Server{
		Store:           a.Store,
		ShopKey:         a.ShopKey,
		DataDir:         a.DataDir,
		TrustedProxies:  a.TrustedProxies,
		AllowAdminSetup: a.AllowAdminSetup,
		Production:      a.Production,
	}
	a.mu.Lock()
	a.api = api
	a.mu.Unlock()
	log.Printf("DARTS слушает http://%s", a.Addr)
	return http.Serve(ln, withSite(api.Handler(), site))
}

func (a *App) Listen(site fs.FS) error {
	ln, err := a.Bind()
	if err != nil {
		return err
	}
	return a.Serve(ln, site)
}

func RunSite() {
	app := Start()
	defer app.Close()
	if app.Store == nil {
		log.Printf("база данных не подключена: %s", app.StatusText())
		go app.retryUntilReady()
	}
	root, err := fs.Sub(siteassets.FS, "dist")
	if err != nil {
		log.Fatal(err)
	}
	if err := app.Listen(root); err != nil {
		log.Fatal(err)
	}
}

func (a *App) retryUntilReady() {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for range tick.C {
		if a.Ready() {
			return
		}
		if err := a.Reconnect(); err != nil {
			log.Printf("база данных не подключена: %s", a.StatusText())
			continue
		}
		log.Printf("база данных подключена")
		return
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
