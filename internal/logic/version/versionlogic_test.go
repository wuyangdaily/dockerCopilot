package version

import (
	"context"
	"testing"

	"github.com/onlyLTY/dockerCopilot/internal/config"
	"github.com/onlyLTY/dockerCopilot/internal/domain/updatecheck"
	"github.com/onlyLTY/dockerCopilot/internal/types"
)

func TestProgramVersionResponseSeparatesProgramState(t *testing.T) {
	state := buildProgramUpdateState("2.1.24", "2026-07-06", "2.1.24", updatecheck.StatusUpToDate, "")
	data := programVersionResponse(state)
	if data["hasProgramUpdate"] != false {
		t.Fatalf("hasProgramUpdate = %#v, want false", data["hasProgramUpdate"])
	}
	if data["programUpdateStatus"] != string(updatecheck.StatusUpToDate) {
		t.Fatalf("programUpdateStatus = %#v", data["programUpdateStatus"])
	}

	state = buildProgramUpdateState("2.1.24", "2026-07-06", "2.1.25", updatecheck.StatusUpdateAvailable, "")
	data = programVersionResponse(state)
	if data["hasProgramUpdate"] != true {
		t.Fatalf("hasProgramUpdate = %#v, want true", data["hasProgramUpdate"])
	}
	if data["remoteVersion"] != "2.1.25" {
		t.Fatalf("remoteVersion = %#v", data["remoteVersion"])
	}
}

func TestVersionRemoteDoesNotCheckUpstream(t *testing.T) {
	// 远端版本检测已移除：type=remote 直接按本地版本返回无更新，不发网络请求
	resp, err := NewVersionLogic(context.Background(), nil).Version(&types.VersionReq{Type: "remote"})
	if err != nil {
		t.Fatalf("Version(remote) error = %v", err)
	}
	if resp.Code != 200 || resp.Msg != "程序无更新" {
		t.Fatalf("Version(remote) = code %d msg %q", resp.Code, resp.Msg)
	}
	data, ok := resp.Data.(map[string]interface{})
	if !ok || data["remoteVersion"] != config.Version || data["hasProgramUpdate"] != false {
		t.Fatalf("Version(remote) data = %#v", resp.Data)
	}
}
