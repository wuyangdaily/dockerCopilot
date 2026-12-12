package overview

import (
	"encoding/json"
	"net/http"
	"sync"

	"github.com/onlyLTY/dockerCopilot/internal/domain/runtimeconfig"
	"github.com/onlyLTY/dockerCopilot/internal/svc"
	"github.com/onlyLTY/dockerCopilot/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// Quick-link (快捷导航) preferences live in the panel config file
// (dockercopilot.quick_links in /data/config/config.json) so the order,
// hidden/deleted marks and manually added links survive browser cache
// clears and follow the user across devices. They used to be kept only in
// browser localStorage.

var quickLinksMu sync.Mutex

func quickLinksStore(svcCtx *svc.ServiceContext) *runtimeconfig.Store {
	secretKey := ""
	if svcCtx != nil {
		secretKey = svcCtx.Config.Auth.AccessSecret
	}
	return runtimeconfig.NewStore("", secretKey)
}

func GetQuickLinksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := quickLinksStore(svcCtx).Read()
		if err != nil {
			httpx.OkJsonCtx(r.Context(), w, &types.Resp{Code: 500, Msg: err.Error(), Data: map[string]interface{}{}})
			return
		}
		var prefs interface{}
		if cfg.Dockercopilot != nil {
			prefs = cfg.Dockercopilot["quick_links"]
		}
		httpx.OkJsonCtx(r.Context(), w, &types.Resp{
			Code: 200,
			Msg:  "ok",
			Data: map[string]interface{}{"prefs": prefs},
		})
	}
}

func SaveQuickLinksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Prefs map[string]interface{} `json:"prefs"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := decoder.Decode(&body); err != nil || body.Prefs == nil {
			httpx.OkJsonCtx(r.Context(), w, &types.Resp{Code: 400, Msg: "invalid quick link prefs", Data: map[string]interface{}{}})
			return
		}
		prefs := sanitizeQuickLinkPrefs(body.Prefs)

		quickLinksMu.Lock()
		defer quickLinksMu.Unlock()
		store := quickLinksStore(svcCtx)
		cfg, err := store.Read()
		if err != nil {
			httpx.OkJsonCtx(r.Context(), w, &types.Resp{Code: 500, Msg: err.Error(), Data: map[string]interface{}{}})
			return
		}
		if cfg.Dockercopilot == nil {
			cfg.Dockercopilot = map[string]interface{}{}
		}
		cfg.Dockercopilot["quick_links"] = prefs
		if err := store.Write(cfg); err != nil {
			httpx.OkJsonCtx(r.Context(), w, &types.Resp{Code: 500, Msg: err.Error(), Data: map[string]interface{}{}})
			return
		}
		httpx.OkJsonCtx(r.Context(), w, &types.Resp{
			Code: 200,
			Msg:  "ok",
			Data: map[string]interface{}{"prefs": prefs},
		})
	}
}

// sanitizeQuickLinkPrefs keeps only the known fields with the expected
// shapes: order (string list), hidden/deleted (bool maps) and manual
// (list of link objects with string fields).
func sanitizeQuickLinkPrefs(in map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{
		"order":   []string{},
		"hidden":  map[string]bool{},
		"deleted": map[string]bool{},
		"manual":  []map[string]string{},
	}
	if raw, ok := in["order"].([]interface{}); ok {
		order := []string{}
		seen := map[string]bool{}
		for _, item := range raw {
			id, ok := item.(string)
			if !ok || id == "" || seen[id] {
				continue
			}
			seen[id] = true
			order = append(order, id)
		}
		out["order"] = order
	}
	for _, key := range []string{"hidden", "deleted"} {
		if raw, ok := in[key].(map[string]interface{}); ok {
			record := map[string]bool{}
			for id, value := range raw {
				if flag, ok := value.(bool); ok && flag && id != "" {
					record[id] = true
				}
			}
			out[key] = record
		}
	}
	if raw, ok := in["manual"].([]interface{}); ok {
		manual := []map[string]string{}
		for _, item := range raw {
			link, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			clean := map[string]string{}
			for _, field := range []string{"id", "name", "url", "status", "image", "iconUrl", "container"} {
				if value, ok := link[field].(string); ok && value != "" {
					clean[field] = value
				}
			}
			if clean["id"] == "" || clean["url"] == "" {
				continue
			}
			manual = append(manual, clean)
		}
		out["manual"] = manual
	}
	return out
}
