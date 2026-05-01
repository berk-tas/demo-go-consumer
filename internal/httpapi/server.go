package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/berk-tas/demo-go-consumer/internal/config"
)

func NewServer(addr string, store *config.Store) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/runtime-config/status", statusHandler(store))
	mux.HandleFunc("/runtime-config/assets", assetsHandler(store))
	mux.HandleFunc("/runtime-config/workspace-settings", workspaceSettingsHandler(store))

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

type statusResponse struct {
	ContractVersion string    `json:"contractVersion"`
	PublishedAt     time.Time `json:"publishedAt"`
	GitCommit       string    `json:"gitCommit"`
	LoadedAt        time.Time `json:"loadedAt"`
	SourceIndex     uint64    `json:"sourceIndex"`
	Keys            []string  `json:"keys"`
}

func statusHandler(store *config.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		snap := store.Load()
		if snap == nil {
			http.Error(w, "config not loaded", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, statusResponse{
			ContractVersion: snap.Manifest.ContractVersion,
			PublishedAt:     snap.Manifest.PublishedAt,
			GitCommit:       snap.Manifest.GitCommit,
			LoadedAt:        snap.LoadedAt,
			SourceIndex:     snap.SourceIndex,
			Keys:            snap.Manifest.Keys,
		})
	}
}

func assetsHandler(store *config.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		snap := store.Load()
		if snap == nil {
			http.Error(w, "config not loaded", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, snap.Assets)
	}
}

func workspaceSettingsHandler(store *config.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		snap := store.Load()
		if snap == nil {
			http.Error(w, "config not loaded", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, snap.WorkspaceSettings)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
