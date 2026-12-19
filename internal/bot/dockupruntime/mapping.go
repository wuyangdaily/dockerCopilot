package dockupruntime

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	dockupconfig "github.com/onlyLTY/dockerCopilot/internal/dockup/config"
)

// buildDockUPConfig maps the panel `telegram` config section onto a DockUP
// config. Panel values win; environment variables are only a fallback for
// fields the panel leaves empty (TG_BOT_TOKEN, TG_CHAT_ID, CHECK_INTERVAL,
// DOCKUP_PUBLIC_URL, AGENT_LISTEN, DOCKUP_DATA, DOCKUP_AGENTS,
// DOCKUP_AGENT_IMAGE). getenv is injectable for tests.
func buildDockUPConfig(tg map[string]interface{}, getenv func(string) string) (dockupconfig.Config, error) {
	if tg == nil {
		tg = map[string]interface{}{}
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	str := func(key string) string {
		if v, ok := tg[key].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	boolean := func(key string, fallback bool) bool {
		switch v := tg[key].(type) {
		case bool:
			return v
		case string:
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "true", "1", "yes", "on":
				return true
			case "false", "0", "no", "off":
				return false
			}
		}
		return fallback
	}
	firstNonEmpty := func(values ...string) string {
		for _, v := range values {
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}

	cfg := dockupconfig.Config{
		TelegramBotToken: firstNonEmpty(str("bot_token"), getenv("TG_BOT_TOKEN")),
		CheckLocal:       true,
		Cleanup:          boolean("dockup_cleanup", true),
		SetupTestMessage: boolean("dockup_setup_test_message", true),
		Timeout:          10 * time.Minute,
		AgentToken:       strings.TrimSpace(getenv("DOCKUP_AGENT_TOKEN")),
		AgentListen:      firstNonEmpty(str("dockup_agent_listen"), getenv("AGENT_LISTEN"), ":8748"),
		LocalName:        firstNonEmpty(str("dockup_local_name"), getenv("DOCKUP_NAME"), "本机"),
		DataPath:         firstNonEmpty(str("dockup_data_path"), getenv("DOCKUP_DATA"), "/data/dockup.json"),
		PublicURL:        strings.TrimRight(firstNonEmpty(str("dockup_public_url"), getenv("DOCKUP_PUBLIC_URL")), "/"),
		AgentImage:       firstNonEmpty(str("dockup_agent_image"), getenv("DOCKUP_AGENT_IMAGE"), "wuyangdaily/dockercopilot:latest"),
		TimeZone:         firstNonEmpty(getenv("TZ"), "Asia/Shanghai"),
	}

	cfg.TelegramChatIDs = chatIDsFromPanel(tg["chat_ids"])
	if len(cfg.TelegramChatIDs) == 0 {
		cfg.TelegramChatIDs = dockupconfig.ParseChatIDs(getenv("TG_CHAT_ID"))
	}
	if len(cfg.TelegramChatIDs) > 0 {
		cfg.TelegramChatID = cfg.TelegramChatIDs[0]
	}

	// Panel value is a plain number of hours ("12"); the CHECK_INTERVAL env
	// fallback keeps upstream duration/seconds semantics.
	var interval time.Duration
	var err error
	if panelInterval := str("dockup_check_interval"); panelInterval != "" {
		interval, err = dockupconfig.ParseIntervalHours(panelInterval)
	} else if envInterval := getenv("CHECK_INTERVAL"); envInterval != "" {
		interval, err = dockupconfig.ParseInterval(envInterval)
	} else {
		interval = 12 * time.Hour
	}
	if err != nil {
		return cfg, fmt.Errorf("dockup_check_interval: %w", err)
	}
	cfg.CheckInterval = interval
	// The panel's master notification switch also gates DockUP's periodic
	// update checks, so turning notifications off never leaves a second,
	// hidden reminder path running.
	if !boolean("notify_on_update", true) {
		cfg.CheckInterval = 0
	}

	agentsRaw := firstNonEmpty(str("dockup_agents"), getenv("DOCKUP_AGENTS"))
	cfg.Agents = dockupconfig.ParseAgents(agentsRaw)

	if v := strings.TrimSpace(getenv("UPDATE_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.Timeout = d
		}
	}
	return cfg, nil
}

// chatIDsFromPanel normalizes the panel chat_ids value, which may be a JSON
// array of strings/numbers or (in hand-edited configs) a single string.
func chatIDsFromPanel(v interface{}) []string {
	switch t := v.(type) {
	case []string:
		return dockupconfig.ParseChatIDs(strings.Join(t, ","))
	case []interface{}:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			switch n := item.(type) {
			case string:
				parts = append(parts, n)
			case float64:
				parts = append(parts, strconv.FormatInt(int64(n), 10))
			case int:
				parts = append(parts, strconv.Itoa(n))
			case int64:
				parts = append(parts, strconv.FormatInt(n, 10))
			}
		}
		return dockupconfig.ParseChatIDs(strings.Join(parts, ","))
	case string:
		return dockupconfig.ParseChatIDs(t)
	default:
		return nil
	}
}
