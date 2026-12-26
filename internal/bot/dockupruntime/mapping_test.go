package dockupruntime

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/onlyLTY/dockerCopilot/internal/svc"
)

func noEnv(string) string { return "" }

func TestBuildDockUPConfigFromPanel(t *testing.T) {
	tg := map[string]interface{}{
		"bot_token":                 "123:abc",
		"chat_ids":                  []interface{}{"111", float64(222), "111"},
		"notify_on_update":          true,
		"dockup_check_interval":     "30m",
		"dockup_public_url":         "http://192.0.2.1:8748/",
		"dockup_agent_listen":       ":9000",
		"dockup_cleanup":            false,
		"dockup_setup_test_message": false,
		"dockup_data_path":          "/data/custom.json",
		"dockup_local_name":         "home",
		"dockup_agents":             "vps1||VPS-1|tok1",
		"dockup_agent_image":        "example.com/agent:latest",
	}
	cfg, err := buildDockUPConfig(tg, noEnv)
	if err != nil {
		t.Fatalf("buildDockUPConfig error = %v", err)
	}
	if cfg.TelegramBotToken != "123:abc" {
		t.Fatalf("token = %q", cfg.TelegramBotToken)
	}
	if len(cfg.TelegramChatIDs) != 2 || cfg.TelegramChatIDs[0] != "111" || cfg.TelegramChatIDs[1] != "222" || cfg.TelegramChatID != "111" {
		t.Fatalf("chat IDs = %#v primary %q", cfg.TelegramChatIDs, cfg.TelegramChatID)
	}
	if cfg.CheckInterval != 30*time.Minute {
		t.Fatalf("interval = %v", cfg.CheckInterval)
	}
	if cfg.PublicURL != "http://192.0.2.1:8748" || cfg.AgentListen != ":12712" {
		t.Fatalf("public/listen = %q %q", cfg.PublicURL, cfg.AgentListen)
	}
	if cfg.Cleanup || cfg.SetupTestMessage {
		t.Fatalf("cleanup/setup = %v/%v, want false/false", cfg.Cleanup, cfg.SetupTestMessage)
	}
	if cfg.DataPath != "/data/custom.json" || cfg.LocalName != "home" || cfg.AgentImage != "example.com/agent:latest" {
		t.Fatalf("data/name/image = %q %q %q", cfg.DataPath, cfg.LocalName, cfg.AgentImage)
	}
	if len(cfg.Agents) != 1 || cfg.Agents[0].ID != "vps1" || cfg.Agents[0].Mode != "reverse" {
		t.Fatalf("agents = %#v", cfg.Agents)
	}
}

func TestBuildDockUPConfigEnvFallbackAndNotifyOff(t *testing.T) {
	env := map[string]string{
		"TG_BOT_TOKEN":      "env-token",
		"TG_CHAT_ID":        "333,444",
		"CHECK_INTERVAL":    "1h",
		"DOCKUP_PUBLIC_URL": "http://192.0.2.2:8748",
		"AGENT_LISTEN":      ":8749",
		"DOCKUP_DATA":       "/tmp/dockup.json",
	}
	cfg, err := buildDockUPConfig(map[string]interface{}{"notify_on_update": false}, func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("buildDockUPConfig error = %v", err)
	}
	if cfg.TelegramBotToken != "env-token" || len(cfg.TelegramChatIDs) != 2 {
		t.Fatalf("token/chats = %q %#v", cfg.TelegramBotToken, cfg.TelegramChatIDs)
	}
	if cfg.CheckInterval != 0 {
		t.Fatalf("interval = %v, want 0 when notify_on_update=false", cfg.CheckInterval)
	}
	if cfg.PublicURL != "http://192.0.2.2:8748" || cfg.AgentListen != ":12712" || cfg.DataPath != "/tmp/dockup.json" {
		t.Fatalf("env fallback = %q %q %q", cfg.PublicURL, cfg.AgentListen, cfg.DataPath)
	}
	if !cfg.Cleanup || !cfg.SetupTestMessage {
		t.Fatalf("defaults cleanup/setup = %v/%v, want true/true", cfg.Cleanup, cfg.SetupTestMessage)
	}
}

func TestBuildDockUPConfigBadInterval(t *testing.T) {
	if _, err := buildDockUPConfig(map[string]interface{}{"dockup_check_interval": "soon"}, noEnv); err == nil {
		t.Fatal("expected error for invalid interval")
	}
	// Plain panel number means hours.
	cfg, err := buildDockUPConfig(map[string]interface{}{"dockup_check_interval": "12"}, noEnv)
	if err != nil {
		t.Fatalf("plain hours interval: %v", err)
	}
	if cfg.CheckInterval != 12*time.Hour {
		t.Fatalf("interval = %v, want 12h", cfg.CheckInterval)
	}
}

func TestTelegramHTTPClientProxyFromPanel(t *testing.T) {
	mk := func(proxy map[string]interface{}) *http.Transport {
		client, err := svc.TelegramHTTPClient(svc.BackupRuntimeConfig{
			Telegram: map[string]interface{}{"proxy": proxy},
		})
		if err != nil {
			t.Fatalf("TelegramHTTPClient error = %v", err)
		}
		if client.Timeout < 65*time.Second {
			t.Fatalf("client timeout = %v, must cover 60s long poll", client.Timeout)
		}
		tr, ok := client.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("transport type = %T", client.Transport)
		}
		return tr
	}

	// HTTP proxy with auth.
	tr := mk(map[string]interface{}{"type": "http", "host": "127.0.0.1", "port": float64(7890), "username": "u", "password": "p"})
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "api.telegram.org"}}
	proxyURL, err := tr.Proxy(req)
	if err != nil || proxyURL == nil || proxyURL.Host != "127.0.0.1:7890" || proxyURL.User.Username() != "u" {
		t.Fatalf("http proxy = %v err=%v", proxyURL, err)
	}

	// SOCKS5 proxy: dialer is replaced, Proxy func cleared.
	tr = mk(map[string]interface{}{"type": "socks5", "host": "127.0.0.1", "port": float64(1080)})
	if tr.Proxy != nil {
		t.Fatal("socks5 transport should not set Proxy func")
	}
	if tr.DialContext == nil {
		t.Fatal("socks5 transport should set DialContext")
	}

	// No proxy: direct (environment proxy only).
	tr = mk(map[string]interface{}{"type": "none"})
	if tr.Proxy == nil {
		t.Fatal("direct transport should keep ProxyFromEnvironment")
	}
}
