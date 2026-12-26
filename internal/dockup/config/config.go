package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	TelegramBotToken string
	TelegramChatID   string
	// TelegramChatIDs is the full authorized/notification chat list.
	// TelegramChatID is kept as the primary (first) entry for compatibility.
	TelegramChatIDs []string
	// AgentImage is the image used in the add-server install command
	// generated for remote agents.
	AgentImage       string
	CheckInterval    time.Duration
	TimeZone         string
	RunOnce          bool
	CheckLocal       bool
	Cleanup          bool
	Timeout          time.Duration
	SetupTestMessage bool
	// Version is the dockerCopilot version shown in the main menu.
	Version string
	// SendMainMenuOnStart sends the (merged startup/main-menu) message once
	// when the updater starts; the panel runtime clears it on config-save
	// restarts so saving config does not spam the chat.
	SendMainMenuOnStart bool
	AgentToken          string
	AgentListen         string
	Agents              []AgentConfig
	LocalName           string
	DataPath            string
	PublicURL           string
}

type AgentConfig struct {
	ID    string
	Name  string
	URL   string
	Token string
	Mode  string
}

func Load() (Config, error) {
	cfg := Config{
		TelegramBotToken: strings.TrimSpace(os.Getenv("TG_BOT_TOKEN")),
		TelegramChatID:   strings.TrimSpace(os.Getenv("TG_CHAT_ID")),
		CheckInterval:    12 * time.Hour,
		TimeZone:         getenv("TZ", "Asia/Shanghai"),
		Timeout:          10 * time.Minute,
		AgentListen:      getenv("AGENT_LISTEN", ":8748"),
		LocalName:        getenv("DOCKUP_NAME", "本机"),
		DataPath:         getenv("DOCKUP_DATA", "/data/dockup.json"),
		PublicURL:        strings.TrimRight(strings.TrimSpace(os.Getenv("DOCKUP_PUBLIC_URL")), "/"),
		AgentImage:       getenv("DOCKUP_AGENT_IMAGE", "wuyangdaily/dockercopilot:latest"),
	}
	cfg.TelegramChatIDs = ParseChatIDs(cfg.TelegramChatID)
	if len(cfg.TelegramChatIDs) > 0 {
		cfg.TelegramChatID = cfg.TelegramChatIDs[0]
	}

	if v := strings.TrimSpace(os.Getenv("CHECK_INTERVAL")); v != "" {
		d, err := ParseInterval(v)
		if err != nil {
			return cfg, fmt.Errorf("invalid CHECK_INTERVAL: %w", err)
		}
		cfg.CheckInterval = d
	}

	cfg.RunOnce = parseBool(os.Getenv("RUN_ONCE"))
	cfg.CheckLocal = parseBoolDefault(os.Getenv("CHECK_LOCAL"), true)
	cfg.Cleanup = parseBoolDefault(os.Getenv("CLEANUP"), true)
	cfg.SetupTestMessage = parseBoolDefault(os.Getenv("SETUP_TEST_MESSAGE"), true)
	cfg.AgentToken = strings.TrimSpace(os.Getenv("DOCKUP_AGENT_TOKEN"))
	cfg.Agents = ParseAgents(os.Getenv("DOCKUP_AGENTS"))

	if v := strings.TrimSpace(os.Getenv("UPDATE_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return cfg, fmt.Errorf("invalid UPDATE_TIMEOUT %q: %w", v, err)
		}
		if d <= 0 {
			return cfg, fmt.Errorf("UPDATE_TIMEOUT must be greater than 0")
		}
		cfg.Timeout = d
	}

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseBool(v string) bool {
	return parseBoolDefault(v, false)
}

func parseBoolDefault(v string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	case "":
		return fallback
	default:
		return fallback
	}
}

// ParseChatIDs splits a comma/semicolon/whitespace separated chat ID list,
// trimming, de-duplicating and dropping empties. A leading "telegram:"
// prefix on an entry is stripped.
func ParseChatIDs(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	})
	out := []string{}
	seen := map[string]bool{}
	for _, f := range fields {
		id := strings.TrimPrefix(strings.TrimSpace(f), "telegram:")
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// ParseInterval parses a check interval given either as a Go duration
// ("12h", "30m") or as a plain number of seconds.
func ParseInterval(v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	d, err := time.ParseDuration(v)
	if err != nil {
		seconds, convErr := strconv.Atoi(v)
		if convErr != nil {
			return 0, fmt.Errorf("invalid interval %q: %w", v, err)
		}
		d = time.Duration(seconds) * time.Second
	}
	if d < 0 {
		return 0, fmt.Errorf("interval must be greater than or equal to 0")
	}
	return d, nil
}

// ParseIntervalHours parses a panel check interval: a plain number means
// hours ("12" = 12h, "0.5" = 30m, "0" disables). Legacy duration strings
// ("12h", "30m") are still accepted.
func ParseIntervalHours(v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	if hours, err := strconv.ParseFloat(v, 64); err == nil {
		if hours < 0 {
			return 0, fmt.Errorf("interval must be greater than or equal to 0")
		}
		return time.Duration(hours * float64(time.Hour)), nil
	}
	return ParseInterval(v)
}

// ParseAgents parses the static agent list format
// "id|url|display name|token,..." (url may be empty for reverse agents).
func ParseAgents(raw string) []AgentConfig {
	items := strings.Split(raw, ",")
	agents := []AgentConfig{}
	seen := map[string]bool{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, "|")
		if len(parts) < 2 {
			continue
		}
		a := AgentConfig{ID: sanitizeID(parts[0]), Name: strings.TrimSpace(parts[0]), URL: strings.TrimRight(strings.TrimSpace(parts[1]), "/")}
		if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
			a.ID = sanitizeID(parts[0])
			a.Name = strings.TrimSpace(parts[2])
		}
		if len(parts) >= 4 {
			a.Token = strings.TrimSpace(parts[3])
		}
		if a.URL == "" && a.Token != "" {
			a.Mode = "reverse"
		}
		if a.ID == "" || a.Token == "" || (a.URL == "" && a.Mode != "reverse") || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		agents = append(agents, a)
	}
	return agents
}

func sanitizeID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '.':
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-_")
}

func ModeFromEnv() string {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("DOCKUP_MODE")))
	if mode == "agent" || mode == "pair" {
		return mode
	}
	return "server"
}

// CompletePublicURL turns the panel's 中心端公网地址 value into the full
// center URL used in the generated agent install command. A bare IP/domain
// gets the http scheme and the agent listen port; a full URL is kept as
// entered (an http URL without a port also gets the listen port, an https
// one is left alone for reverse-proxy setups).
func CompletePublicURL(raw, agentListen string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return ""
	}
	port := "12712"
	if _, p, err := net.SplitHostPort(strings.TrimSpace(agentListen)); err == nil && p != "" {
		port = p
	} else if n, err := strconv.Atoi(strings.TrimSpace(agentListen)); err == nil && n > 0 {
		port = strconv.Itoa(n)
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	if u.Port() == "" && u.Scheme == "http" {
		host := u.Hostname()
		if ip := net.ParseIP(host); ip != nil && strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		u.Host = net.JoinHostPort(host, port)
	}
	return strings.TrimRight(u.String(), "/")
}
