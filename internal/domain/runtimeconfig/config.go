package runtimeconfig

import (
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Version       string                 `json:"version"`
	Dockercopilot map[string]interface{} `json:"dockercopilot"`
	Telegram      map[string]interface{} `json:"telegram"`
	QQBot         map[string]interface{} `json:"qqbot"`
}

func (c *Config) FillDefaults(defaults Config) {
	if c.Version == "" {
		c.Version = defaults.Version
	}
	if c.Dockercopilot == nil {
		c.Dockercopilot = defaults.Dockercopilot
	} else {
		fillMissingMapValues(c.Dockercopilot, defaults.Dockercopilot)
	}
	if c.Telegram == nil {
		c.Telegram = defaults.Telegram
	} else {
		fillMissingMapValues(c.Telegram, defaults.Telegram)
		// 旧默认 Agent 镜像（上游 DockUP / 本镜像 dev 标签）迁移到 latest 标签
		if img := c.Telegram["dockup_agent_image"]; img == "ghcr.io/shui1iao/dockup:latest" || img == "wuyangdaily/dockercopilot:dev" {
			c.Telegram["dockup_agent_image"] = defaults.Telegram["dockup_agent_image"]
		}
		// 检查间隔旧格式（"12h"/"30m"）迁移为纯小时数（"12"/"0.5"）
		if raw, ok := c.Telegram["dockup_check_interval"].(string); ok {
			if _, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err != nil {
				if d, err := time.ParseDuration(strings.TrimSpace(raw)); err == nil && d >= 0 {
					c.Telegram["dockup_check_interval"] = strconv.FormatFloat(d.Hours(), 'f', -1, 64)
				}
			}
		}
	}
	if c.QQBot == nil {
		c.QQBot = defaults.QQBot
	} else {
		fillMissingMapValues(c.QQBot, defaults.QQBot)
	}
}

func fillMissingMapValues(target map[string]interface{}, defaults map[string]interface{}) {
	for key, value := range defaults {
		if current, ok := target[key]; ok {
			currentMap, currentOK := current.(map[string]interface{})
			defaultMap, defaultOK := value.(map[string]interface{})
			if currentOK && defaultOK && currentMap != nil {
				fillMissingMapValues(currentMap, defaultMap)
			}
			continue
		}
		target[key] = value
	}
}
