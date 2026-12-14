package main

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nyange33/darts/internal/auth"
	"github.com/nyange33/darts/internal/color"
	"github.com/nyange33/darts/internal/files"
	"github.com/nyange33/darts/internal/httpapi"
	"github.com/nyange33/darts/internal/run"
	"github.com/nyange33/darts/internal/store"
)

type App struct {
	ctx        context.Context
	backend    *run.App
	mu         sync.Mutex
	adminToken string
}

type AdminStatus struct {
	NeedsSetup bool `json:"needsSetup"`
	LoggedIn   bool `json:"loggedIn"`
}

func NewApp(backend *run.App) *App {
	return &App{backend: backend}
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) AssetBase() string {
	return "http://" + a.backend.Addr
}

func (a *App) ServerURL() string {
	if a.backend == nil || strings.TrimSpace(a.backend.ServerURL) == "" {
		return "http://127.0.0.1:8741"
	}
	return a.backend.ServerURL
}

func (a *App) AdminStatus() (AdminStatus, error) {
	exists, err := a.backend.Store.AdminExists(context.Background())
	if err != nil {
		return AdminStatus{}, err
	}
	return AdminStatus{NeedsSetup: !exists, LoggedIn: a.adminOK()}, nil
}

func (a *App) AdminSetup(password string) error {
	if !httpapi.AllowKeyed("admin", "desktop") {
		return errors.New("слишком много попыток, подождите")
	}
	created, err := a.backend.Store.EnsureAdmin(context.Background(), password)
	if err != nil {
		return err
	}
	if !created {
		return errors.New("пароль администратора уже задан")
	}
	return a.rememberAdmin(password)
}

func (a *App) AdminLogin(password string) error {
	if !httpapi.AllowKeyed("admin", "desktop") {
		return errors.New("слишком много попыток, подождите")
	}
	return a.rememberAdmin(password)
}

func (a *App) AdminLogout() error {
	a.mu.Lock()
	token := a.adminToken
	a.mu.Unlock()
	var err error
	if token != "" {
		err = a.backend.Store.DeleteSession(context.Background(), token)
		if err != nil {
			log.Printf("не удалось закрыть сессию администратора")
		}
	}
	a.mu.Lock()
	if a.adminToken == token {
		a.adminToken = ""
	}
	a.mu.Unlock()
	return err
}

func (a *App) rememberAdmin(password string) error {
	if a.backend.Production && auth.IsPlaceholder(password) {
		return errors.New("этот пароль — известная заглушка")
	}
	id, err := a.backend.Store.CheckAdminPassword(context.Background(), password)
	if errors.Is(err, store.ErrBadPassword) {
		return errors.New("неверный пароль")
	}
	if err != nil {
		return err
	}
	token, err := a.backend.Store.CreateSession(context.Background(), id, auth.SessionTTL)
	if err != nil {
		return err
	}
	a.mu.Lock()
	old := a.adminToken
	a.mu.Unlock()
	if old != "" && old != token {
		if err := a.backend.Store.DeleteSession(context.Background(), old); err != nil {
			_ = a.backend.Store.DeleteSession(context.Background(), token)
			return err
		}
	}
	a.mu.Lock()
	a.adminToken = token
	a.mu.Unlock()
	return nil
}

func (a *App) adminOK() bool {
	a.mu.Lock()
	token := a.adminToken
	a.mu.Unlock()
	if token == "" {
		return false
	}
	account, err := a.backend.Store.AccountByToken(context.Background(), token)
	if err != nil || account.Role != auth.RoleAdmin {
		a.mu.Lock()
		if a.adminToken == token {
			a.adminToken = ""
		}
		a.mu.Unlock()
		return false
	}
	return true
}

func (a *App) requireAdmin() error {
	if !a.adminOK() {
		return errors.New("войдите как администратор")
	}
	return nil
}

func (a *App) ListOrders(query, status string, limit, offset int) (store.ListResult, error) {
	return a.backend.Store.List(context.Background(), query, status, limit, offset)
}

func (a *App) CreateOrder(in store.CreateInput, filename, contentBase64 string) (store.Order, error) {
	var saved string
	if strings.TrimSpace(contentBase64) != "" {
		raw, err := decodeBase64(contentBase64)
		if err != nil {
			return store.Order{}, err
		}
		saved, err = files.Save(filepath.Join(a.backend.DataDir, "uploads"), filename, raw)
		if err != nil {
			return store.Order{}, err
		}
	}
	o, err := a.backend.Store.CreateOrder(context.Background(), in)
	if err != nil {
		return store.Order{}, err
	}
	if saved != "" {
		if err := a.backend.Store.SetPhoto(context.Background(), o.ID, saved); err != nil {
			return store.Order{}, err
		}
		return a.backend.Store.OrderByID(context.Background(), o.ID, true)
	}
	return o, nil
}

func (a *App) GetOrder(id string) (store.Order, error) {
	return a.backend.Store.OrderByID(context.Background(), id, true)
}

func (a *App) SetStatus(id, status string) (store.Order, error) {
	return a.backend.Store.SetStatus(context.Background(), id, status)
}

func (a *App) SetPrice(id string, diagnosis, repair int) (store.Order, error) {
	return a.backend.Store.SetPrice(context.Background(), id, diagnosis, repair)
}

func (a *App) ConfirmInPerson(id string) (store.Order, error) {
	return a.backend.Store.ConfirmPrice(context.Background(), id)
}

func (a *App) Messages(id string) ([]store.Message, error) {
	return a.backend.Store.Messages(context.Background(), id)
}

func (a *App) PostMessage(id, body string) (store.Message, error) {
	return a.backend.Store.AddMessage(context.Background(), id, "worker", body)
}

func (a *App) Settings() (store.Settings, error) {
	return a.backend.Store.Settings(context.Background())
}

func (a *App) SaveSettings(name, rawColor, address string) (store.Settings, error) {
	if err := a.requireAdmin(); err != nil {
		return store.Settings{}, err
	}
	parsed, err := color.Parse(rawColor)
	if err != nil {
		return store.Settings{}, err
	}
	return a.backend.Store.SaveSettings(context.Background(), name, parsed, address)
}

func (a *App) Reviews() ([]store.Review, error) {
	if err := a.requireAdmin(); err != nil {
		return nil, err
	}
	return a.backend.Store.Reviews(context.Background(), false)
}

func (a *App) AddReview(name, body string, stars int) (store.Review, error) {
	if err := a.requireAdmin(); err != nil {
		return store.Review{}, err
	}
	return a.backend.Store.AddReview(context.Background(), name, body, stars)
}

func (a *App) PublishReview(id string, published bool) error {
	if err := a.requireAdmin(); err != nil {
		return err
	}
	return a.backend.Store.PublishReview(context.Background(), id, published)
}

func (a *App) Images() ([]store.SiteImage, error) {
	if err := a.requireAdmin(); err != nil {
		return nil, err
	}
	return a.backend.Store.Images(context.Background())
}

func (a *App) UploadOrderPhoto(id, filename, contentBase64 string) (store.Order, error) {
	name, err := a.save(filename, contentBase64)
	if err != nil {
		return store.Order{}, err
	}
	if err := a.backend.Store.SetPhoto(context.Background(), id, name); err != nil {
		return store.Order{}, err
	}
	return a.backend.Store.OrderByID(context.Background(), id, true)
}

func (a *App) UploadLogo(filename, contentBase64 string) (store.Settings, error) {
	if err := a.requireAdmin(); err != nil {
		return store.Settings{}, err
	}
	name, err := a.save(filename, contentBase64)
	if err != nil {
		return store.Settings{}, err
	}
	if err := a.backend.Store.SetLogo(context.Background(), name); err != nil {
		return store.Settings{}, err
	}
	return a.backend.Store.Settings(context.Background())
}

func (a *App) ResetLogo() (store.Settings, error) {
	if err := a.requireAdmin(); err != nil {
		return store.Settings{}, err
	}
	if err := a.backend.Store.SetLogo(context.Background(), ""); err != nil {
		return store.Settings{}, err
	}
	return a.backend.Store.Settings(context.Background())
}

func (a *App) UploadSiteImage(kind, label, filename, contentBase64 string) ([]store.SiteImage, error) {
	if err := a.requireAdmin(); err != nil {
		return nil, err
	}
	if kind != "cover" && kind != "gallery" {
		kind = "gallery"
	}
	name, err := a.save(filename, contentBase64)
	if err != nil {
		return nil, err
	}
	if err := a.backend.Store.AddImage(context.Background(), kind, label, name); err != nil {
		return nil, err
	}
	return a.backend.Store.Images(context.Background())
}

func (a *App) DeleteImage(id string) error {
	if err := a.requireAdmin(); err != nil {
		return err
	}
	return a.backend.Store.DeleteImage(context.Background(), id)
}

func (a *App) save(filename, contentBase64 string) (string, error) {
	raw, err := decodeBase64(contentBase64)
	if err != nil {
		return "", err
	}
	return files.Save(filepath.Join(a.backend.DataDir, "uploads"), filename, raw)
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ","); i >= 0 && strings.Contains(s[:i], "base64") {
		s = s[i+1:]
	}
	return base64.StdEncoding.DecodeString(s)
}
