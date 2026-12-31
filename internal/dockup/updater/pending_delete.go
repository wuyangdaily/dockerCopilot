package updater

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/onlyLTY/dockerCopilot/internal/dockup/telegram"
)

// pendingDelete 是一条待删除消息的记录，存入数据卷，
// 容器重启或更新后恢复计时；不存消息内容。
type pendingDelete struct {
	ChatID    int64     `json:"chat_id"`
	MessageID int64     `json:"message_id"`
	ExpireAt  time.Time `json:"expire_at"`
}

// pendingDeleteFilePath 返回待删清单文件路径，放在 DockUP 数据文件同目录。
func pendingDeleteFilePath(dataPath string) string {
	if dataPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(dataPath), "pending-deletes.json")
}

// restorePendingDeletes 启动时读回待删清单并恢复计时，
// 已经过期的立即补删。不打日志。
func (u *Updater) restorePendingDeletes() {
	if u.pendingDeletePath == "" {
		return
	}
	data, err := os.ReadFile(u.pendingDeletePath)
	if err != nil {
		return
	}
	var records []pendingDelete
	if json.Unmarshal(data, &records) != nil {
		return
	}
	now := time.Now()
	for _, r := range records {
		if r.ChatID == 0 || r.MessageID == 0 {
			continue
		}
		u.pendingDeletes = append(u.pendingDeletes, r)
		u.armPendingDelete(r, r.ExpireAt.Sub(now))
	}
}

// schedulePendingDelete 记录一条待删消息并开始计时。
func (u *Updater) schedulePendingDelete(chatID string, expireAt time.Time, messageID int64) {
	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil || id == 0 || messageID == 0 {
		// 聊天 ID 不是数字时无法落盘，退回纯内存计时。
		go func() {
			time.Sleep(time.Until(expireAt))
			ctx := telegram.ContextWithChatID(context.Background(), chatID)
			_ = u.bot.DeleteMessage(ctx, messageID)
		}()
		return
	}
	r := pendingDelete{ChatID: id, MessageID: messageID, ExpireAt: expireAt}
	u.pendingDeleteMu.Lock()
	for _, existing := range u.pendingDeletes {
		if existing.ChatID == r.ChatID && existing.MessageID == r.MessageID {
			u.pendingDeleteMu.Unlock()
			return
		}
	}
	u.pendingDeletes = append(u.pendingDeletes, r)
	u.savePendingDeletesLocked()
	u.pendingDeleteMu.Unlock()
	u.armPendingDelete(r, time.Until(expireAt))
}

func (u *Updater) armPendingDelete(r pendingDelete, delay time.Duration) {
	go func() {
		if delay > 0 {
			time.Sleep(delay)
		}
		ctx := telegram.ContextWithChatID(context.Background(), strconv.FormatInt(r.ChatID, 10))
		_ = u.bot.DeleteMessage(ctx, r.MessageID)
		u.pendingDeleteMu.Lock()
		kept := u.pendingDeletes[:0]
		for _, existing := range u.pendingDeletes {
			if existing.ChatID != r.ChatID || existing.MessageID != r.MessageID {
				kept = append(kept, existing)
			}
		}
		u.pendingDeletes = kept
		u.savePendingDeletesLocked()
		u.pendingDeleteMu.Unlock()
	}()
}

// savePendingDeletesLocked 把待删清单写入数据卷，调用方须持有 pendingDeleteMu。
func (u *Updater) savePendingDeletesLocked() {
	if u.pendingDeletePath == "" {
		return
	}
	records := u.pendingDeletes
	if records == nil {
		records = []pendingDelete{}
	}
	data, err := json.Marshal(records)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(u.pendingDeletePath), 0o755) != nil {
		return
	}
	tmp := u.pendingDeletePath + ".tmp"
	if os.WriteFile(tmp, data, 0o644) != nil {
		return
	}
	_ = os.Rename(tmp, u.pendingDeletePath)
}
