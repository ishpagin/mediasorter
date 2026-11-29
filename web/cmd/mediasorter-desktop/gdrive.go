package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"

	wrt "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/ishpagin/mediasorter/web/internal/gdrive"
)

// driveSource: Google Drive folders as photo sources; downloads live in <data>/gdrive_cache.
func (a *App) driveSource() *gdrive.Source {
	s := &gdrive.Source{
		DB:        a.d,
		TokenPath: filepath.Join(a.dir, "gdrive_token.json"),
		Cache:     &gdrive.Cache{Dir: filepath.Join(a.dir, "gdrive_cache"), Limit: a.cacheBytes()},
	}
	s.ClearScanFiles()
	return s
}

func (a *App) cacheBytes() int64 {
	gb := a.settings.CacheGB
	if gb <= 0 {
		gb = 2
	}
	return int64(gb) << 30
}

func (a *App) driveState() map[string]any {
	return map[string]any{"enabled": gdrive.Enabled(), "connected": gdrive.Connected(a.drive.TokenPath),
		"cacheGB": a.cacheBytes() >> 30}
}

// driveRoutes: /api/desktop/gdrive/*: sign in, browse folders, add one as a source, cache size.
func (a *App) driveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/desktop/gdrive/connect", func(w http.ResponseWriter, r *http.Request) {
		if err := gdrive.Connect(r.Context(), a.drive.TokenPath, func(u string) { wrt.BrowserOpenURL(a.ctx, u) }); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, a.driveState())
	})
	mux.HandleFunc("GET /api/desktop/gdrive/folders", func(w http.ResponseWriter, r *http.Request) {
		parent := r.URL.Query().Get("parent")
		if parent == "" {
			parent = "root"
		}
		l, err := a.drive.Folders(r.Context(), parent)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, l)
	})
	mux.HandleFunc("POST /api/desktop/gdrive/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ID string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
			http.Error(w, "какую папку?", http.StatusBadRequest)
			return
		}
		src, err := a.drive.AddRoot(r.Context(), req.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]string{"source": src, "label": a.drive.Labels()[src]})
	})
	mux.HandleFunc("POST /api/desktop/gdrive/cache", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ GB int }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.GB < 1 || req.GB > 1000 {
			http.Error(w, "размер кэша: от 1 до 1000 ГБ", http.StatusBadRequest)
			return
		}
		a.mu.Lock()
		a.settings.CacheGB = req.GB
		err := a.save()
		a.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		a.drive.Cache.SetLimit(a.cacheBytes())
		writeJSON(w, a.driveState())
	})
}
