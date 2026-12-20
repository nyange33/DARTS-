package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nyange33/darts/internal/files"
	"github.com/nyange33/darts/internal/httpapi"
	"github.com/nyange33/darts/internal/run"
	"github.com/nyange33/darts/internal/store"
)

const staffCookie = "darts_admin"

type App struct {
	ctx     context.Context
	backend *run.App
	base    string
	http    *http.Client
	mu      sync.Mutex
	token   string
}

type AdminStatus struct {
	NeedsSetup bool   `json:"needsSetup"`
	LoggedIn   bool   `json:"loggedIn"`
	Role       string `json:"role"`
	Login      string `json:"login"`
	Name       string `json:"name"`
	ID         string `json:"id"`
}

func NewApp(backend *run.App) *App {
	base := "http://127.0.0.1:8741"
	if backend != nil && strings.TrimSpace(backend.ServerURL) != "" {
		base = strings.TrimRight(backend.ServerURL, "/")
	} else if cfgURL := strings.TrimSpace(configServerURL()); cfgURL != "" {
		base = strings.TrimRight(cfgURL, "/")
	}
	return &App{
		backend: backend,
		base:    base,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	go a.retryLoop()
}

func (a *App) retryLoop() {
	defer logPanic("retryLoop")
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
			st := a.ConnectionStatus()
			if !st.OK {
				_ = a.RetryConnection()
			}
		}
	}
}

func (a *App) AssetBase() string { return a.base }

func (a *App) ServerURL() string {
	defer logPanic("ServerURL")
	if a.backend == nil || strings.TrimSpace(a.backend.ServerURL) == "" {
		return "http://127.0.0.1:8741"
	}
	return a.backend.ServerURL
}

func (a *App) use(base string) {
	a.base = strings.TrimRight(strings.TrimSpace(base), "/")
}

func (a *App) AdminStatus() (AdminStatus, error) {
	defer logPanic("AdminStatus")
	var status AdminStatus
	err := a.call(http.MethodGet, "/api/admin/status", nil, &status)
	return status, err
}

func (a *App) AdminSetup(password string) error {
	defer logPanic("AdminSetup")
	if !httpapi.AllowKeyed("admin", "desktop") {
		return errors.New("слишком много попыток, подождите")
	}
	return a.call(http.MethodPost, "/api/admin/setup", map[string]string{"password": password}, nil)
}

func (a *App) AdminLogin(password string) error {
	defer logPanic("AdminLogin")
	_, err := a.Login("", password)
	return err
}

func (a *App) Login(login, password string) (AdminStatus, error) {
	defer logPanic("Login")
	if !httpapi.AllowKeyed("admin", "desktop") {
		return AdminStatus{}, errors.New("слишком много попыток, подождите")
	}
	a.mu.Lock()
	old := a.token
	a.token = ""
	a.mu.Unlock()
	err := a.call(http.MethodPost, "/api/admin/login", map[string]string{"login": login, "password": password}, nil)
	if err != nil {
		a.mu.Lock()
		if a.token == "" {
			a.token = old
		}
		a.mu.Unlock()
		return AdminStatus{}, err
	}
	a.mu.Lock()
	fresh := a.token
	a.mu.Unlock()
	if old != "" && old != fresh {
		if err := a.logoutToken(old); err != nil {
			_ = a.logoutToken(fresh)
			a.mu.Lock()
			if a.token == "" || a.token == fresh {
				a.token = old
			}
			a.mu.Unlock()
			return AdminStatus{}, err
		}
	}
	return a.AdminStatus()
}

func (a *App) AdminLogout() error {
	defer logPanic("AdminLogout")
	a.mu.Lock()
	token := a.token
	a.mu.Unlock()
	var err error
	if token != "" {
		err = a.logoutToken(token)
		if err != nil {
			log.Printf("не удалось закрыть сессию")
		}
	}
	a.mu.Lock()
	if a.token == token {
		a.token = ""
	}
	a.mu.Unlock()
	return err
}

func (a *App) logoutToken(token string) error {
	req, err := http.NewRequest(http.MethodPost, a.base+"/api/admin/logout", nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: staffCookie, Value: token})
	}
	return a.finish(req, nil)
}

func (a *App) ListOrders(query, status, assignee string, limit, offset int) (store.ListResult, error) {
	defer logPanic("ListOrders")
	return a.ListOrdersSorted(query, status, assignee, "", "", limit, offset)
}

func (a *App) ListOrdersSorted(query, status, assignee, sort, dir string, limit, offset int) (store.ListResult, error) {
	defer logPanic("ListOrdersSorted")
	q := url.Values{}
	q.Set("q", query)
	q.Set("status", status)
	q.Set("assignee", assignee)
	q.Set("sort", sort)
	q.Set("dir", dir)
	q.Set("limit", strconv.Itoa(limit))
	q.Set("offset", strconv.Itoa(offset))
	var res store.ListResult
	err := a.call(http.MethodGet, "/api/shop/orders?"+q.Encode(), nil, &res)
	if res.Orders == nil {
		res.Orders = []store.Order{}
	}
	return res, err
}

func (a *App) CreateOrder(in store.CreateInput, filename, contentBase64 string) (store.Order, error) {
	defer logPanic("CreateOrder")
	var raw []byte
	if strings.TrimSpace(contentBase64) != "" {
		var err error
		raw, err = decodeBase64(contentBase64)
		if err != nil {
			return store.Order{}, err
		}
		prepared, ext, err := files.Prepare(filename, raw)
		if err != nil {
			return store.Order{}, err
		}
		raw = prepared
		filename = "photo" + ext
	}
	var order store.Order
	if err := a.call(http.MethodPost, "/api/shop/orders", in, &order); err != nil {
		return store.Order{}, err
	}
	if raw == nil {
		return order, nil
	}
	updated, err := a.uploadOrderPhoto(order.ID, filename, raw)
	if err != nil {
		// Заказ уже создан: повтор формы не должен плодить второй такой же.
		return order, nil
	}
	return updated, nil
}

func (a *App) ListChats(query, assignee string, limit, offset int) (store.ListResult, error) {
	defer logPanic("ListChats")
	q := url.Values{}
	q.Set("q", query)
	q.Set("assignee", assignee)
	q.Set("limit", strconv.Itoa(limit))
	q.Set("offset", strconv.Itoa(offset))
	var res store.ListResult
	err := a.call(http.MethodGet, "/api/shop/chats?"+q.Encode(), nil, &res)
	if res.Orders == nil {
		res.Orders = []store.Order{}
	}
	return res, err
}

func (a *App) MarkChatRead(id string) error {
	defer logPanic("MarkChatRead")
	return a.call(http.MethodPost, "/api/shop/orders/"+url.PathEscape(id)+"/read", map[string]any{}, nil)
}

func (a *App) DeleteOrderPhoto(id, photoID string) (store.Order, error) {
	defer logPanic("DeleteOrderPhoto")
	var order store.Order
	err := a.call(http.MethodDelete, "/api/shop/orders/"+url.PathEscape(id)+"/photos/"+url.PathEscape(photoID), nil, &order)
	return order, err
}

func (a *App) GetOrder(id string) (store.Order, error) {
	defer logPanic("GetOrder")
	var order store.Order
	err := a.call(http.MethodGet, "/api/shop/orders/"+url.PathEscape(id), nil, &order)
	return order, err
}

func (a *App) SetStatus(id, status string) (store.Order, error) {
	defer logPanic("SetStatus")
	var order store.Order
	err := a.call(http.MethodPost, "/api/shop/orders/"+url.PathEscape(id)+"/status", map[string]string{"status": status}, &order)
	return order, err
}

func (a *App) UndoStatus(id string) (store.Order, error) {
	defer logPanic("UndoStatus")
	var order store.Order
	err := a.call(http.MethodPost, "/api/shop/orders/"+url.PathEscape(id)+"/undo-status", map[string]any{}, &order)
	return order, err
}

func (a *App) SetPrice(id string, diagnosis, repair int) (store.Order, error) {
	defer logPanic("SetPrice")
	var order store.Order
	err := a.call(http.MethodPost, "/api/shop/orders/"+url.PathEscape(id)+"/price", map[string]int{
		"diagnosisAmount": diagnosis,
		"repairAmount":    repair,
	}, &order)
	return order, err
}

func (a *App) ConfirmInPerson(id string) (store.Order, error) {
	defer logPanic("ConfirmInPerson")
	var order store.Order
	err := a.call(http.MethodPost, "/api/shop/orders/"+url.PathEscape(id)+"/confirm", map[string]any{}, &order)
	return order, err
}

func (a *App) AssignOrder(id, userID string) (store.Order, error) {
	defer logPanic("AssignOrder")
	var order store.Order
	err := a.call(http.MethodPost, "/api/shop/orders/"+url.PathEscape(id)+"/assign", map[string]string{"userId": userID}, &order)
	return order, err
}

func (a *App) Messages(id string) ([]store.Message, error) {
	defer logPanic("Messages")
	var list []store.Message
	err := a.call(http.MethodGet, "/api/shop/orders/"+url.PathEscape(id)+"/messages", nil, &list)
	if list == nil {
		list = []store.Message{}
	}
	return list, err
}

func (a *App) PostMessage(id, body string) (store.Message, error) {
	defer logPanic("PostMessage")
	var msg store.Message
	err := a.call(http.MethodPost, "/api/shop/orders/"+url.PathEscape(id)+"/messages", map[string]string{"body": body}, &msg)
	return msg, err
}

func (a *App) SupportChats() ([]store.SupportChat, error) {
	defer logPanic("SupportChats")
	var list []store.SupportChat
	err := a.call(http.MethodGet, "/api/shop/support", nil, &list)
	if list == nil {
		list = []store.SupportChat{}
	}
	return list, err
}

func (a *App) SupportMessages(id string) ([]store.SupportMessage, error) {
	defer logPanic("SupportMessages")
	var list []store.SupportMessage
	err := a.call(http.MethodGet, "/api/shop/support/"+url.PathEscape(id)+"/messages", nil, &list)
	if list == nil {
		list = []store.SupportMessage{}
	}
	return list, err
}

func (a *App) PostSupportMessage(id, body string) (store.SupportMessage, error) {
	defer logPanic("PostSupportMessage")
	var msg store.SupportMessage
	err := a.call(http.MethodPost, "/api/shop/support/"+url.PathEscape(id)+"/messages", map[string]string{"body": body}, &msg)
	return msg, err
}

func (a *App) Settings() (store.Settings, error) {
	defer logPanic("Settings")
	var st store.Settings
	err := a.call(http.MethodGet, "/api/public/settings", nil, &st)
	return st, err
}

func (a *App) SaveSettings(name, rawColor, address string) (store.Settings, error) {
	defer logPanic("SaveSettings")
	var st store.Settings
	err := a.call(http.MethodPut, "/api/shop/settings", map[string]string{
		"name": name, "color": rawColor, "address": address,
	}, &st)
	return st, err
}

func (a *App) Reviews() ([]store.Review, error) {
	defer logPanic("Reviews")
	var list []store.Review
	err := a.call(http.MethodGet, "/api/shop/reviews", nil, &list)
	if list == nil {
		list = []store.Review{}
	}
	return list, err
}

func (a *App) AddReview(name, body string, stars int, orderID string) (store.Review, error) {
	defer logPanic("AddReview")
	var rev store.Review
	err := a.call(http.MethodPost, "/api/shop/reviews", map[string]any{
		"name": name, "body": body, "stars": stars, "orderId": orderID,
	}, &rev)
	return rev, err
}

func (a *App) LinkReview(id, orderID string) (store.Review, error) {
	defer logPanic("LinkReview")
	var rev store.Review
	err := a.call(http.MethodPost, "/api/shop/reviews/"+url.PathEscape(id)+"/order", map[string]string{
		"orderId": orderID,
	}, &rev)
	return rev, err
}

func (a *App) MasterStats(from, to string) (map[string]any, error) {
	defer logPanic("MasterStats")
	q := url.Values{}
	if from != "" {
		q.Set("from", from)
	}
	if to != "" {
		q.Set("to", to)
	}
	path := "/api/admin/stats"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out map[string]any
	err := a.call(http.MethodGet, path, nil, &out)
	if out == nil {
		out = map[string]any{"masters": []any{}}
	}
	return out, err
}

func (a *App) PublishReview(id string, published bool) error {
	defer logPanic("PublishReview")
	return a.call(http.MethodPost, "/api/shop/reviews/"+url.PathEscape(id)+"/publish", map[string]bool{"published": published}, nil)
}

func (a *App) Images() ([]store.SiteImage, error) {
	defer logPanic("Images")
	var list []store.SiteImage
	err := a.call(http.MethodGet, "/api/shop/images", nil, &list)
	if list == nil {
		list = []store.SiteImage{}
	}
	return list, err
}

func (a *App) Workers() ([]store.User, error) {
	defer logPanic("Workers")
	var list []store.User
	err := a.call(http.MethodGet, "/api/admin/workers", nil, &list)
	if list == nil {
		list = []store.User{}
	}
	return list, err
}

func (a *App) CreateWorker(login, name, password string) (store.User, error) {
	defer logPanic("CreateWorker")
	var user store.User
	err := a.call(http.MethodPost, "/api/admin/workers", map[string]string{
		"login": login, "name": name, "password": password,
	}, &user)
	return user, err
}

func (a *App) UpdateWorker(id, login, name string, blocked bool) (store.User, error) {
	defer logPanic("UpdateWorker")
	var user store.User
	err := a.call(http.MethodPost, "/api/admin/workers/"+url.PathEscape(id), map[string]any{
		"login": login, "name": name, "blocked": blocked,
	}, &user)
	return user, err
}

func (a *App) ResetWorkerPassword(id, password string) error {
	defer logPanic("ResetWorkerPassword")
	return a.call(http.MethodPost, "/api/admin/workers/"+url.PathEscape(id)+"/password", map[string]string{"password": password}, nil)
}

func (a *App) DeleteWorker(id string) error {
	defer logPanic("DeleteWorker")
	return a.call(http.MethodDelete, "/api/admin/workers/"+url.PathEscape(id), nil, nil)
}

func (a *App) UploadOrderPhoto(id, filename, contentBase64 string) (store.Order, error) {
	defer logPanic("UploadOrderPhoto")
	raw, err := decodeBase64(contentBase64)
	if err != nil {
		return store.Order{}, err
	}
	prepared, ext, err := files.Prepare(filename, raw)
	if err != nil {
		return store.Order{}, err
	}
	return a.uploadOrderPhoto(id, "photo"+ext, prepared)
}

func (a *App) UploadLogo(filename, contentBase64 string) (store.Settings, error) {
	defer logPanic("UploadLogo")
	raw, err := decodeBase64(contentBase64)
	if err != nil {
		return store.Settings{}, err
	}
	prepared, ext, err := files.Prepare(filename, raw)
	if err != nil {
		return store.Settings{}, err
	}
	var st store.Settings
	err = a.upload("/api/shop/logo", "logo"+ext, prepared, &st)
	return st, err
}

func (a *App) ResetLogo() (store.Settings, error) {
	defer logPanic("ResetLogo")
	var st store.Settings
	err := a.call(http.MethodPost, "/api/shop/logo/reset", map[string]any{}, &st)
	return st, err
}

func (a *App) UploadSiteImage(kind, label, filename, contentBase64 string) ([]store.SiteImage, error) {
	defer logPanic("UploadSiteImage")
	raw, err := decodeBase64(contentBase64)
	if err != nil {
		return nil, err
	}
	prepared, ext, err := files.Prepare(filename, raw)
	if err != nil {
		return nil, err
	}
	path := "/api/shop/images?kind=" + url.QueryEscape(kind) + "&label=" + url.QueryEscape(label)
	var list []store.SiteImage
	err = a.upload(path, "image"+ext, prepared, &list)
	if list == nil {
		list = []store.SiteImage{}
	}
	return list, err
}

func (a *App) DeleteImage(id string) error {
	defer logPanic("DeleteImage")
	return a.call(http.MethodDelete, "/api/shop/images/"+url.PathEscape(id), nil, nil)
}

func (a *App) uploadOrderPhoto(id, filename string, raw []byte) (store.Order, error) {
	var order store.Order
	err := a.upload("/api/shop/orders/"+url.PathEscape(id)+"/photo", filename, raw, &order)
	return order, err
}

func (a *App) call(method, path string, in any, out any) error {
	var body io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, a.base+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	a.mu.Lock()
	token := a.token
	a.mu.Unlock()
	if token != "" {
		req.AddCookie(&http.Cookie{Name: staffCookie, Value: token})
	}
	return a.finish(req, out)
}

func (a *App) upload(path, filename string, content []byte, out any) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return err
	}
	if _, err := part.Write(content); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, a.base+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	a.mu.Lock()
	token := a.token
	a.mu.Unlock()
	if token != "" {
		req.AddCookie(&http.Cookie{Name: staffCookie, Value: token})
	}
	return a.finish(req, out)
}

func (a *App) finish(req *http.Request, out any) error {
	resp, err := a.http.Do(req)
	if err != nil {
		return errors.New("не удалось связаться с сервером")
	}
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name != staffCookie {
			continue
		}
		sent := ""
		if reqCookie, err := req.Cookie(staffCookie); err == nil {
			sent = reqCookie.Value
		}
		a.mu.Lock()
		if c.MaxAge < 0 || c.Value == "" {
			if a.token == sent {
				a.token = ""
			}
		} else {
			a.token = c.Value
		}
		a.mu.Unlock()
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return errors.New("не удалось связаться с сервером")
	}
	if resp.StatusCode >= 400 {
		var payload struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &payload)
		if payload.Error == "" {
			payload.Error = "ошибка сервера"
		}
		return errors.New(payload.Error)
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("некорректный ответ сервера")
	}
	return nil
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ","); i >= 0 && strings.Contains(s[:i], "base64") {
		s = s[i+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, errors.New("нужна картинка png, jpg или webp до 20 МБ")
	}
	if len(raw) > files.MaxInputBytes {
		return nil, errors.New("картинка больше 20 МБ, выберите файл поменьше")
	}
	return raw, nil
}
