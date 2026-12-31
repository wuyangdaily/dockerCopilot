package updater

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPendingDeletePersistAndRestore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pending-deletes.json")
	expire := time.Now().Add(time.Hour).Truncate(time.Second)
	u := &Updater{pendingDeletePath: path}
	u.schedulePendingDelete("123456789", expire, 4521)
	u.schedulePendingDelete("123456789", expire, 4521) // 重复记录只存一条

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var records []pendingDelete
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].ChatID != 123456789 || records[0].MessageID != 4521 || !records[0].ExpireAt.Equal(expire) {
		t.Fatalf("unexpected records: %+v", records)
	}

	restored := &Updater{pendingDeletePath: path}
	restored.restorePendingDeletes()
	if len(restored.pendingDeletes) != 1 {
		t.Fatalf("expected 1 restored record, got %d", len(restored.pendingDeletes))
	}
}
