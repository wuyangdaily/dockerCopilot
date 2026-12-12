package overview

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/onlyLTY/dockerCopilot/internal/svc"
)

func TestSanitizeQuickLinkPrefs(t *testing.T) {
	got := sanitizeQuickLinkPrefs(map[string]interface{}{
		"order":   []interface{}{"container:a", "container:b", "container:a", 42, ""},
		"hidden":  map[string]interface{}{"container:c": true, "container:d": false, "container:e": "yes"},
		"deleted": map[string]interface{}{"container:f": true},
		"manual": []interface{}{
			map[string]interface{}{"id": "container:g", "name": "g", "url": "http://x", "evil": "drop", "iconUrl": "http://i"},
			map[string]interface{}{"id": "container:h"},
			"junk",
		},
		"unknown": "drop",
	})
	want := map[string]interface{}{
		"order":   []string{"container:a", "container:b"},
		"hidden":  map[string]bool{"container:c": true},
		"deleted": map[string]bool{"container:f": true},
		"manual": []map[string]string{
			{"id": "container:g", "name": "g", "url": "http://x", "iconUrl": "http://i"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sanitizeQuickLinkPrefs = %#v, want %#v", got, want)
	}
}

func TestQuickLinksHandlerRoundTrip(t *testing.T) {
	t.Setenv("DOCKERCOPILOT_BOT_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	svcCtx := &svc.ServiceContext{}

	get := func() map[string]interface{} {
		rec := httptest.NewRecorder()
		GetQuickLinksHandler(svcCtx)(rec, httptest.NewRequest(http.MethodGet, "/api/overview/quick-links", nil))
		var resp struct {
			Code int `json:"code"`
			Data struct {
				Prefs map[string]interface{} `json:"prefs"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode get response: %v (%s)", err, rec.Body.String())
		}
		if resp.Code != 200 {
			t.Fatalf("get code = %d", resp.Code)
		}
		return resp.Data.Prefs
	}

	if prefs := get(); prefs != nil {
		t.Fatalf("initial prefs = %#v, want nil", prefs)
	}

	body := `{"prefs":{"order":["container:b","container:a"],"hidden":{"container:c":true},"deleted":{},"manual":[{"id":"container:a","name":"a","url":"http://x"}]}}`
	rec := httptest.NewRecorder()
	SaveQuickLinksHandler(svcCtx)(rec, httptest.NewRequest(http.MethodPost, "/api/overview/quick-links", strings.NewReader(body)))
	if !strings.Contains(rec.Body.String(), `"code":200`) {
		t.Fatalf("save response = %s", rec.Body.String())
	}

	prefs := get()
	order, _ := prefs["order"].([]interface{})
	if len(order) != 2 || order[0] != "container:b" || order[1] != "container:a" {
		t.Fatalf("saved order = %#v", prefs["order"])
	}
	manual, _ := prefs["manual"].([]interface{})
	if len(manual) != 1 {
		t.Fatalf("saved manual = %#v", prefs["manual"])
	}
}

func TestSanitizeQuickLinkPrefsEmpty(t *testing.T) {
	got := sanitizeQuickLinkPrefs(map[string]interface{}{})
	want := map[string]interface{}{
		"order":   []string{},
		"hidden":  map[string]bool{},
		"deleted": map[string]bool{},
		"manual":  []map[string]string{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sanitizeQuickLinkPrefs(empty) = %#v, want %#v", got, want)
	}
}
