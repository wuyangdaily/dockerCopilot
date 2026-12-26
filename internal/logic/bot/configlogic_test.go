package bot

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/onlyLTY/dockerCopilot/internal/config"
	"github.com/onlyLTY/dockerCopilot/internal/domain/runtimeconfig"
	"github.com/onlyLTY/dockerCopilot/internal/svc"
	"github.com/onlyLTY/dockerCopilot/internal/types"
)

func decodeConfigResp(data interface{}, out interface{}) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func TestStringSliceFromInterfaceDeduplicatesDockerHubAliases(t *testing.T) {
	got := stringSliceFromInterface([]string{
		" nginx ",
		"nginx:latest",
		"docker.io/library/nginx",
		"registry-1.docker.io/library/nginx:latest",
		"https://docker.io/library/nginx:latest",
		"",
		"  ",
	})
	want := []string{"nginx:latest"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stringSliceFromInterface() = %#v, want %#v", got, want)
	}
}

func TestStringSliceFromInterfaceKeepsContainerLikeNamesStable(t *testing.T) {
	got := stringSliceFromInterface([]string{
		"media-server",
		"media-server",
		"library/media-server",
	})
	want := []string{"media-server:latest"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stringSliceFromInterface() = %#v, want %#v", got, want)
	}
}

func TestStringSliceFromInterface(t *testing.T) {
	tests := []struct {
		name string
		in   interface{}
		want []string
	}{
		{
			name: "string slice",
			in:   []string{"nginx", "docker.io/library/nginx:latest"},
			want: []string{"nginx:latest"},
		},
		{
			name: "interface slice",
			in:   []interface{}{"redis", 123, ""},
			want: []string{"redis:latest", "123:latest"},
		},
		{
			name: "comma and newline string",
			in:   "nginx, redis\nalpine",
			want: []string{"nginx:latest", "redis:latest", "alpine:latest"},
		},
		{
			name: "unsupported",
			in:   map[string]string{"nginx": "latest"},
			want: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stringSliceFromInterface(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("stringSliceFromInterface() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestSaveConfigPersistsDockUPFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", path)
	appConfig := config.Config{}
	appConfig.Auth.AccessSecret = "secret"
	logic := NewConfigLogic(context.Background(), svc.NewServiceContext(appConfig))

	resp, err := logic.SaveConfig(&types.BotConfigReq{
		DockupCheckInterval: "30m",
		DockupPublicURL:     "http://192.0.2.1:8748/",
		DockupCleanup:       false,
		PresentFields: map[string]bool{
			"dockupCheckInterval": true,
			"dockupPublicUrl":     true,
			"dockupCleanup":       true,
		},
	})
	if err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	if resp == nil || resp.Code != 200 {
		t.Fatalf("SaveConfig() resp = %#v, want 200", resp)
	}

	cfg, err := runtimeconfig.NewStore(path, "secret").Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if cfg.Telegram["dockup_check_interval"] != "0.5" {
		t.Fatalf("dockup_check_interval = %#v, want 0.5", cfg.Telegram["dockup_check_interval"])
	}
	if cfg.Telegram["dockup_public_url"] != "http://192.0.2.1:8748" {
		t.Fatalf("dockup_public_url = %#v, want trimmed URL", cfg.Telegram["dockup_public_url"])
	}
	if cfg.Telegram["dockup_cleanup"] != false {
		t.Fatalf("dockup_cleanup = %#v, want false", cfg.Telegram["dockup_cleanup"])
	}
}

func TestSaveConfigPreservesDockUPFieldsWhenMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", path)
	cfg := runtimeconfig.Default("secret")
	cfg.Telegram["dockup_check_interval"] = "30m"
	cfg.Telegram["dockup_public_url"] = "http://192.0.2.1:8748"
	if err := runtimeconfig.NewStore(path, "secret").Write(cfg); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	appConfig := config.Config{}
	appConfig.Auth.AccessSecret = "secret"
	logic := NewConfigLogic(context.Background(), svc.NewServiceContext(appConfig))

	resp, err := logic.SaveConfig(&types.BotConfigReq{
		UpdateCheckCron: "5 1 * * *",
		PresentFields: map[string]bool{
			"updateCheckCron": true,
		},
	})
	if err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	if resp == nil || resp.Code != 200 {
		t.Fatalf("SaveConfig() resp = %#v, want 200", resp)
	}

	got, err := runtimeconfig.NewStore(path, "secret").Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got.Telegram["dockup_check_interval"] != "0.5" {
		t.Fatalf("dockup_check_interval = %#v, want preserved 30m", got.Telegram["dockup_check_interval"])
	}
	if got.Telegram["dockup_public_url"] != "http://192.0.2.1:8748" {
		t.Fatalf("dockup_public_url = %#v, want preserved URL", got.Telegram["dockup_public_url"])
	}
	if got.Telegram["update_check_cron"] != "5 1 * * *" {
		t.Fatalf("update_check_cron = %#v, want updated cron", got.Telegram["update_check_cron"])
	}
}

func TestSaveConfigCanDisableTelegramNotificationsWithoutDisablingChecks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", path)
	cfg := runtimeconfig.Default("secret")
	cfg.Telegram["update_check_cron"] = "5 1 * * *"
	if err := runtimeconfig.NewStore(path, "secret").Write(cfg); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	appConfig := config.Config{}
	appConfig.Auth.AccessSecret = "secret"
	logic := NewConfigLogic(context.Background(), svc.NewServiceContext(appConfig))

	resp, err := logic.SaveConfig(&types.BotConfigReq{
		NotifyOnUpdate: false,
		PresentFields: map[string]bool{
			"notifyOnUpdate": true,
		},
	})
	if err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	if resp == nil || resp.Code != 200 {
		t.Fatalf("SaveConfig() resp = %#v, want 200", resp)
	}

	got, err := runtimeconfig.NewStore(path, "secret").Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got.Telegram["notify_on_update"] != false {
		t.Fatalf("notify_on_update = %#v, want false", got.Telegram["notify_on_update"])
	}
	if got.Telegram["update_check_cron"] != "5 1 * * *" {
		t.Fatalf("update_check_cron = %#v, want preserved cron", got.Telegram["update_check_cron"])
	}
}

func TestSaveConfigCanDisableUpdateCheckCronWithoutDisablingNotifications(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", path)
	cfg := runtimeconfig.Default("secret")
	cfg.Telegram["notify_on_update"] = true
	if err := runtimeconfig.NewStore(path, "secret").Write(cfg); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	appConfig := config.Config{}
	appConfig.Auth.AccessSecret = "secret"
	logic := NewConfigLogic(context.Background(), svc.NewServiceContext(appConfig))

	resp, err := logic.SaveConfig(&types.BotConfigReq{
		UpdateCheckCron: "off",
		PresentFields: map[string]bool{
			"updateCheckCron": true,
		},
	})
	if err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	if resp == nil || resp.Code != 200 {
		t.Fatalf("SaveConfig() resp = %#v, want 200", resp)
	}

	got, err := runtimeconfig.NewStore(path, "secret").Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got.Telegram["update_check_cron"] != "off" {
		t.Fatalf("update_check_cron = %#v, want off", got.Telegram["update_check_cron"])
	}
	if got.Telegram["notify_on_update"] != true {
		t.Fatalf("notify_on_update = %#v, want preserved true", got.Telegram["notify_on_update"])
	}
}

func TestQQBotConfigRoundTripAndMasksSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", path)
	appConfig := config.Config{}
	appConfig.Auth.AccessSecret = "secret"
	logic := NewConfigLogic(context.Background(), svc.NewServiceContext(appConfig))

	resp, err := logic.SaveConfig(&types.BotConfigReq{
		QQBotEnabled:             true,
		QQBotAppID:               "appid",
		QQBotAppSecret:           "app-secret",
		QQBotSandbox:             true,
		QQBotEventMode:           "gateway",
		QQBotAllowedUserOpenIDs:  "user-1,user-2",
		QQBotAllowedGroupOpenIDs: "group-1",
		QQBotNotifyTargets:       "user:user-1\ngroup:group-1",
		QQBotMarkdownEnabled:     true,
		QQBotButtonsEnabled:      true,
		PresentFields: map[string]bool{
			"qqbotEnabled":             true,
			"qqbotAppId":               true,
			"qqbotAppSecret":           true,
			"qqbotSandbox":             true,
			"qqbotEventMode":           true,
			"qqbotAllowedUserOpenids":  true,
			"qqbotAllowedGroupOpenids": true,
			"qqbotNotifyTargets":       true,
			"qqbotMarkdownEnabled":     true,
			"qqbotButtonsEnabled":      true,
		},
	})
	if err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	if resp == nil || resp.Code != 200 {
		t.Fatalf("SaveConfig() resp = %#v, want 200", resp)
	}

	stored, err := runtimeconfig.NewStore(path, "secret").Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if stored.QQBot["app_secret"] != "app-secret" || stored.QQBot["event_mode"] != "gateway" || stored.QQBot["sandbox"] != false {
		t.Fatalf("stored qqbot = %#v, want raw secret, gateway, and sandbox=false", stored.QQBot)
	}

	resp, err = logic.GetConfig()
	if err != nil {
		t.Fatalf("GetConfig() error = %v", err)
	}
	var view runtimeconfig.Config
	if err := decodeConfigResp(resp.Data, &view); err != nil {
		t.Fatalf("decode config resp error = %v", err)
	}
	if view.QQBot["app_secret"] != maskedSecretPlaceholder {
		t.Fatalf("GetConfig app_secret = %#v, want masked", view.QQBot["app_secret"])
	}
}

func TestQQBotMaskedSecretPreservesExistingSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", path)
	cfg := runtimeconfig.Default("secret")
	cfg.QQBot["app_secret"] = "old-secret"
	if err := runtimeconfig.NewStore(path, "secret").Write(cfg); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	appConfig := config.Config{}
	appConfig.Auth.AccessSecret = "secret"
	logic := NewConfigLogic(context.Background(), svc.NewServiceContext(appConfig))
	resp, err := logic.SaveConfig(&types.BotConfigReq{
		QQBotAppSecret: maskedSecretPlaceholder,
		PresentFields: map[string]bool{
			"qqbotAppSecret": true,
		},
	})
	if err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	if resp == nil || resp.Code != 200 {
		t.Fatalf("SaveConfig() resp = %#v, want 200", resp)
	}
	got, err := runtimeconfig.NewStore(path, "secret").Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got.QQBot["app_secret"] != "old-secret" {
		t.Fatalf("app_secret = %#v, want preserved old secret", got.QQBot["app_secret"])
	}
}

func TestSaveConfigRejectsInvalidDockUPFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", path)
	appConfig := config.Config{}
	appConfig.Auth.AccessSecret = "secret"
	logic := NewConfigLogic(context.Background(), svc.NewServiceContext(appConfig))

	cases := []struct {
		name string
		req  *types.BotConfigReq
	}{
		{"bad interval", &types.BotConfigReq{DockupCheckInterval: "soon", PresentFields: map[string]bool{"dockupCheckInterval": true}}},
		{"bad public url", &types.BotConfigReq{DockupPublicURL: "not a url", PresentFields: map[string]bool{"dockupPublicUrl": true}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := logic.SaveConfig(tc.req)
			if err != nil {
				t.Fatalf("SaveConfig() error = %v", err)
			}
			if resp == nil || resp.Code != 400 {
				t.Fatalf("SaveConfig() resp = %#v, want 400", resp)
			}
		})
	}
}

func TestNormalizeDockupPublicURL(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"", ""},
		{"192.0.2.1", "http://192.0.2.1:8748"},
		{"192.0.2.1:9999", "http://192.0.2.1:9999"},
		{"example.com", "http://example.com:8748"},
		{"http://192.0.2.1", "http://192.0.2.1:8748"},
		{"http://192.0.2.1:8748/", "http://192.0.2.1:8748"},
		{"https://example.com", "https://example.com"},
	}
	for _, tc := range cases {
		got, err := normalizeDockupPublicURL(tc.raw, "8748")
		if err != nil {
			t.Fatalf("normalizeDockupPublicURL(%q) error = %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("normalizeDockupPublicURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	if _, err := normalizeDockupPublicURL("not a url", "8748"); err == nil {
		t.Fatalf("normalizeDockupPublicURL(bad) error = nil, want error")
	}
}
