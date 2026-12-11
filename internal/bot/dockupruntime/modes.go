package dockupruntime

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/onlyLTY/dockerCopilot/internal/dockup/agent"
	dockupconfig "github.com/onlyLTY/dockerCopilot/internal/dockup/config"
	"github.com/onlyLTY/dockerCopilot/internal/dockup/dockerx"
	"github.com/onlyLTY/dockerCopilot/internal/dockup/reverse"
)

// RunStandaloneMode handles the DockUP modes that must work from the merged
// binary without the web panel, configured purely by environment (exactly
// like DockUP's own main):
//
//   - DOCKUP_APPLY_CONTAINER_ID set: self-update helper container. It applies
//     the pending update to the target container and exits. The helper runs
//     the target's own (new) image, so the merged image must keep this mode.
//   - DOCKUP_MODE=pair: one-shot pairing request to the center.
//   - DOCKUP_MODE=agent: remote VPS agent, either reverse-connecting to
//     DOCKUP_PUBLIC_URL or serving the legacy HTTP agent API on AGENT_LISTEN.
//
// It reports whether a standalone mode was handled; when true the caller
// must exit with the returned code instead of starting the panel.
func RunStandaloneMode() (handled bool, exitCode int) {
	mode := dockupconfig.ModeFromEnv()
	helperTarget := strings.TrimSpace(os.Getenv("DOCKUP_APPLY_CONTAINER_ID"))
	if mode == "server" && helperTarget == "" {
		return false, 0
	}

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cfg, err := dockupconfig.Load()
	if err != nil {
		log.Error("load DockUP config failed", "error", err)
		return true, 1
	}
	docker, err := dockerx.New(log)
	if err != nil {
		log.Error("connect docker failed", "error", err)
		return true, 1
	}
	defer docker.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch {
	case helperTarget != "":
		imageRef := os.Getenv("DOCKUP_APPLY_IMAGE_REF")
		log.Info("DockUP self-update helper applying update", "container", helperTarget, "image", imageRef)
		if _, _, err := docker.UpdateContainer(ctx, helperTarget, imageRef, cfg.Cleanup); err != nil {
			log.Error("DockUP self-update helper failed", "error", err)
			return true, 1
		}
		log.Info("DockUP self-update helper finished")
		return true, 0
	case mode == "pair":
		if err := agent.Pair(ctx, cfg.PublicURL, os.Getenv("DOCKUP_PAIR_ID"), cfg.AgentToken); err != nil {
			log.Error("DockUP pair failed", "error", err)
			return true, 1
		}
		log.Info("DockUP pair request sent")
		return true, 0
	case mode == "agent" && cfg.PublicURL != "":
		log.Info("DockUP booting in reverse agent mode", "center", cfg.PublicURL)
		if err := reverse.NewAgent(docker, cfg.PublicURL, cfg.AgentToken, cfg.LocalName, log, cfg.Timeout).Run(ctx); err != nil && err != context.Canceled {
			log.Error("DockUP reverse agent stopped with error", "error", err)
			return true, 1
		}
		return true, 0
	case mode == "agent":
		log.Info("DockUP booting in agent mode", "listen", cfg.AgentListen)
		if err := agent.NewServer(docker, cfg.AgentToken, cfg.LocalName, log).Start(ctx, cfg.AgentListen); err != nil && err != context.Canceled {
			log.Error("DockUP agent stopped with error", "error", err)
			return true, 1
		}
		return true, 0
	}
	return false, 0
}
