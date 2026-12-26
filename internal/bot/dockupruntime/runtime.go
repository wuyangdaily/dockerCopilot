// Package dockupruntime runs the embedded DockUP Telegram manager
// (internal/dockup, MIT-licensed code from github.com/shui1iao/DockUP)
// inside dockerCopilot, configured from the panel's telegram config section
// instead of environment variables. Saving the panel config hot-reloads it
// through botreload, restarting only when a DockUP-relevant field changes.
package dockupruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/onlyLTY/dockerCopilot/internal/config"
	dockupconfig "github.com/onlyLTY/dockerCopilot/internal/dockup/config"
	"github.com/onlyLTY/dockerCopilot/internal/dockup/dockerx"
	"github.com/onlyLTY/dockerCopilot/internal/dockup/reverse"
	"github.com/onlyLTY/dockerCopilot/internal/dockup/telegram"
	"github.com/onlyLTY/dockerCopilot/internal/dockup/updater"
	"github.com/onlyLTY/dockerCopilot/internal/domain/botreload"
	"github.com/onlyLTY/dockerCopilot/internal/svc"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
)

type manager struct {
	mu          sync.Mutex
	baseCtx     context.Context
	initialized bool
	cancel      context.CancelFunc
	done        chan struct{}
	fingerprint string
	running     bool
}

var dockupManager = &manager{}

// currentHub is the running reverse hub, served on the panel's own HTTP
// port (12712) so multi-VPS needs no extra listen port. It is swapped on
// every DockUP (re)start and cleared when DockUP stops.
var currentHub atomic.Pointer[reverse.Hub]

// RegisterRoutes mounts the reverse-agent endpoint on the panel server.
func RegisterRoutes(server *rest.Server) {
	server.AddRoutes([]rest.Route{
		{
			Method: http.MethodPost,
			Path:   "/v1/reverse/connect",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				hub := currentHub.Load()
				if hub == nil {
					http.Error(w, "dockup not running", http.StatusServiceUnavailable)
					return
				}
				hub.Handle(w, r)
			},
		},
	})
}

// Start registers the hot-reload hook and starts DockUP from the current
// panel config. A missing token/chat ID is not an error: DockUP simply
// stays off until the panel config provides them.
func Start(ctx context.Context, svcCtx *svc.ServiceContext) error {
	botreload.RegisterDockUPReloader(func(context.Context) error {
		return dockupManager.Reload()
	})
	dockupManager.mu.Lock()
	dockupManager.baseCtx = ctx
	dockupManager.initialized = true
	dockupManager.mu.Unlock()
	return dockupManager.reload()
}

// Reload re-reads the panel config and restarts DockUP if anything relevant
// changed. It is a no-op before Start.
func (m *manager) Reload() error {
	m.mu.Lock()
	initialized := m.initialized
	m.mu.Unlock()
	if !initialized {
		return nil
	}
	return m.reload()
}

func (m *manager) reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	panelCfg, err := svc.LoadRuntimeConfigForRead()
	if err != nil {
		return fmt.Errorf("读取面板配置失败: %w", err)
	}
	cfg, err := buildDockUPConfig(panelCfg.Telegram, os.Getenv)
	if err != nil {
		return err
	}
	fp := fingerprint(cfg, panelCfg.Telegram)
	if fp == m.fingerprint && (m.running || cfg.TelegramBotToken == "" || len(cfg.TelegramChatIDs) == 0) {
		return nil
	}

	wasRunning := m.running
	m.stopLocked()
	m.fingerprint = fp

	if cfg.TelegramBotToken == "" || len(cfg.TelegramChatIDs) == 0 {
		logx.Infof("DockUP (Telegram) 未启动: 面板 Bot Token 或 Chat ID 未配置")
		return nil
	}

	baseCtx := m.baseCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(baseCtx)
	done := make(chan struct{})
	// Send the setup/entry message on boot and when DockUP transitions from
	// off to on via the panel, but not on every config-save restart.
	sendSetup := cfg.SetupTestMessage && !wasRunning
	if err := startServer(ctx, cfg, panelCfg, sendSetup, done); err != nil {
		cancel()
		m.fingerprint = ""
		return err
	}
	m.cancel = cancel
	m.done = done
	m.running = true
	logx.Infof("DockUP (Telegram) 已启动: chats=%d interval=%s", len(cfg.TelegramChatIDs), cfg.CheckInterval)
	return nil
}

func (m *manager) stopLocked() {
	if m.cancel != nil {
		m.cancel()
		if m.done != nil {
			select {
			case <-m.done:
			case <-time.After(10 * time.Second):
				logx.Errorf("DockUP (Telegram) 停止超时，继续重载")
			}
		}
	}
	m.cancel = nil
	m.done = nil
	m.running = false
}

// fingerprint covers every input that requires a DockUP restart. The token
// is hashed, never logged.
func fingerprint(cfg dockupconfig.Config, tg map[string]interface{}) string {
	proxyJSON, _ := json.Marshal(svc.ProxyMap(tg["proxy"]))
	parts := []string{
		cfg.TelegramBotToken,
		strings.Join(cfg.TelegramChatIDs, ","),
		cfg.CheckInterval.String(),
		fmt.Sprint(cfg.Cleanup),
		fmt.Sprint(cfg.SetupTestMessage),
		cfg.AgentListen,
		cfg.LocalName,
		cfg.DataPath,
		cfg.PublicURL,
		cfg.AgentImage,
		fmt.Sprint(cfg.Agents),
		string(proxyJSON),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

// startServer mirrors DockUP's server-mode main: bot commands, optional
// setup message, reverse hub listener for multi-VPS agents, updater loop.
// Setup failures that can be detected synchronously (store, hub listen)
// are returned; the long-running loops run in goroutines tied to ctx and
// close done when they exit.
func startServer(ctx context.Context, cfg dockupconfig.Config, panelCfg svc.BackupRuntimeConfig, sendSetup bool, done chan struct{}) error {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	docker, err := dockerx.New(log)
	if err != nil {
		return fmt.Errorf("DockUP 连接 Docker 失败: %w", err)
	}

	httpClient, err := svc.TelegramHTTPClient(panelCfg)
	if err != nil {
		return fmt.Errorf("DockUP Telegram 代理配置无效: %w", err)
	}
	bot := telegram.NewWithChatIDs(cfg.TelegramBotToken, cfg.TelegramChatIDs, httpClient)

	store, err := dockupconfig.NewStore(cfg.DataPath)
	if err != nil {
		return fmt.Errorf("DockUP 初始化数据存储 %s 失败: %w", cfg.DataPath, err)
	}
	hub := reverse.NewHub(store, log)
	if old := currentHub.Swap(hub); old != nil {
		old.Close()
	}

	go func() {
		defer close(done)
		defer docker.Close()
		defer currentHub.CompareAndSwap(hub, nil)
		defer hub.Close()
		log.Info("DockUP reverse hub on panel port", "path", "/v1/reverse/connect")
		go func() {
			if err := bot.SetCommands(ctx); err != nil && ctx.Err() == nil {
				log.Warn("set telegram commands failed", "error", err)
			}
		}()
		// Startup notice and main menu are one shared message, sent by the
		// updater on start (gated by sendSetup, see above).
		cfg.Version = config.Version
		cfg.SendMainMenuOnStart = sendSetup
		app := updater.New(cfg, docker, bot, log, store, hub)
		if err := app.Run(ctx); err != nil && ctx.Err() == nil {
			log.Error("DockUP stopped with error", "error", err)
		}
	}()
	return nil
}
