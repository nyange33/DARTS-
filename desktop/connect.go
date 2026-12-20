package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/nyange33/darts/internal/config"
)

func configServerURL() string {
	return strings.TrimSpace(config.Load().ServerURL)
}

// ConnStatus — состояние полосы «База данных не подключена».
type ConnStatus struct {
	OK        bool   `json:"ok"`
	Reason    string `json:"reason"`
	MissingDB bool   `json:"missingDb"`
}

func (a *App) ConnectionStatus() ConnStatus {
	defer logPanic("ConnectionStatus")
	if a.backend == nil {
		return ConnStatus{Reason: "сервер не запущен"}
	}
	cfg := config.Load()
	if !config.LocalServerURL(cfg.ServerURL) {
		return a.remoteStatus(cfg.ServerURL)
	}
	if a.backend.Ready() {
		return ConnStatus{OK: true}
	}
	reason := strings.TrimSpace(a.backend.StatusText())
	if reason == "" {
		reason = "нет связи с базой"
	}
	return ConnStatus{Reason: reason, MissingDB: a.backend.MissingDB}
}

func (a *App) RetryConnection() ConnStatus {
	defer logPanic("RetryConnection")
	if a.backend == nil {
		return ConnStatus{Reason: "сервер не запущен"}
	}
	cfg := config.Load()
	a.use(cfg.ServerURL)
	if !config.LocalServerURL(cfg.ServerURL) {
		return a.remoteStatus(cfg.ServerURL)
	}
	_ = a.backend.Reconnect()
	return a.ConnectionStatus()
}

func (a *App) ConnectionSettings() config.ConnSettings {
	defer logPanic("ConnectionSettings")
	return config.CurrentConnection()
}

func (a *App) CreateDatabase() (ConnStatus, error) {
	defer logPanic("CreateDatabase")
	if a.backend == nil {
		return ConnStatus{Reason: "сервер не запущен"}, errors.New("сервер не запущен")
	}
	if err := a.backend.CreateMissingDatabase(); err != nil {
		return a.ConnectionStatus(), err
	}
	return a.RetryConnection(), nil
}

func (a *App) SaveConnectionSettings(host, port, user, password, name, serverURL string) (ConnStatus, error) {
	defer logPanic("SaveConnectionSettings")
	if strings.TrimSpace(password) == "" {
		password = config.CurrentConnection().Password
	}
	err := config.SaveConnection(config.ConnSettings{
		Host: host, Port: port, User: user, Password: password, Name: name, ServerURL: serverURL,
	})
	if err != nil {
		return ConnStatus{Reason: "не удалось сохранить config.env"}, err
	}
	return a.RetryConnection(), nil
}

func (a *App) remoteStatus(serverURL string) ConnStatus {
	base := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(base + "/api/health")
	if err != nil {
		return ConnStatus{Reason: "сервер не отвечает"}
	}
	defer resp.Body.Close()
	var body struct {
		Status string `json:"status"`
		DB     string `json:"db"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if resp.StatusCode >= 400 || body.DB == "down" || body.Status == "down" {
		return ConnStatus{Reason: "сервер на связи, но база данных не подключена"}
	}
	return ConnStatus{OK: true}
}

func (a *App) connected() error {
	st := a.ConnectionStatus()
	if st.OK {
		return nil
	}
	if st.Reason == "" {
		return errors.New("база данных не подключена")
	}
	return errors.New(st.Reason)
}
