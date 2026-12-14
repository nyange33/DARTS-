package run

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nyange33/darts/internal/httpapi"
	"github.com/nyange33/darts/internal/store"
)

type App struct {
	Store   *store.Store
	ShopKey string
	DataDir string
	Addr    string
}

func Open() (*App, error) {
	dataDir := getenv("DATA_DIR", "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "uploads"), 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := store.Open(ctx, getenv("DATABASE_URL", "postgres://darts:darts@127.0.0.1:5432/darts?sslmode=disable"))
	if err != nil {
		return nil, err
	}
	key, err := loadShopKey(ctx, st, dataDir)
	if err != nil {
		st.Close()
		return nil, err
	}
	return &App{
		Store:   st,
		ShopKey: key,
		DataDir: dataDir,
		Addr:    listenAddr(),
	}, nil
}

func listenAddr() string {
	if addr := os.Getenv("ADDR"); addr != "" {
		return addr
	}
	if port := os.Getenv("PORT"); port != "" {
		return "0.0.0.0:" + port
	}
	return "127.0.0.1:8741"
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

func (a *App) Listen(site fs.FS) error {
	api := (&httpapi.Server{Store: a.Store, ShopKey: a.ShopKey, DataDir: a.DataDir}).Handler()
	log.Printf("Поток слушает http://%s", a.Addr)
	return http.ListenAndServe(a.Addr, withSite(api, site))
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

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
