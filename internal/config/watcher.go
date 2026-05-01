package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	contracts "github.com/demo/config-contracts-go/config"

	"github.com/berk-tas/demo-go-consumer/internal/consul"
)

type Watcher struct {
	client      *consul.Client
	store       *Store
	manifestKey string
	version     string
	ready       chan struct{}
	readyOnce   bool
}

func NewWatcher(client *consul.Client, store *Store) *Watcher {
	version := contracts.ContractVersion
	return &Watcher{
		client:      client,
		store:       store,
		manifestKey: fmt.Sprintf("configs/%s/manifest.json", version),
		version:     version,
		ready:       make(chan struct{}),
	}
}

// Ready closes once the first valid snapshot has been loaded.
func (w *Watcher) Ready() <-chan struct{} { return w.ready }

func (w *Watcher) Run(ctx context.Context) {
	var waitIndex uint64
	backoff := time.Second

	for {
		if ctx.Err() != nil {
			return
		}

		raw, newIndex, err := w.client.Get(ctx, w.manifestKey, waitIndex, consul.DefaultWait)
		if errors.Is(err, context.Canceled) {
			return
		}
		if errors.Is(err, consul.ErrKeyMissing) {
			log.Printf("watcher: manifest %q missing, retrying in %s", w.manifestKey, backoff)
			if !sleep(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff)
			continue
		}
		if err != nil {
			log.Printf("watcher: manifest fetch error: %v (retry in %s)", err, backoff)
			if !sleep(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff)
			continue
		}
		backoff = time.Second

		if newIndex < waitIndex {
			newIndex = 0
		}
		if newIndex == waitIndex {
			continue
		}

		if err := w.process(ctx, raw, newIndex); err != nil {
			log.Printf("watcher: cycle aborted, keeping last-known-good: %v", err)
		}
		waitIndex = newIndex
	}
}

func (w *Watcher) process(ctx context.Context, rawManifest []byte, idx uint64) error {
	var manifest Manifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return fmt.Errorf("manifest unmarshal: %w", err)
	}
	if manifest.ContractVersion != w.version {
		return fmt.Errorf("manifest contractVersion %q != consumer %q", manifest.ContractVersion, w.version)
	}

	rawByKey := make(map[string][]byte, len(manifest.Keys))
	for _, key := range manifest.Keys {
		path := fmt.Sprintf("configs/%s/%s.json", w.version, key)
		body, _, err := w.client.Get(ctx, path, 0, 0)
		if err != nil {
			return fmt.Errorf("fetch %q: %w", path, err)
		}
		rawByKey[key] = body
	}

	rawAssets, ok := rawByKey["assets"]
	if !ok {
		return errors.New("manifest missing 'assets' key")
	}
	rawWS, ok := rawByKey["workspaceSettings"]
	if !ok {
		return errors.New("manifest missing 'workspaceSettings' key")
	}

	assets, err := contracts.ParseAssets(rawAssets)
	if err != nil {
		return fmt.Errorf("ParseAssets: %w", err)
	}
	ws, err := contracts.ParseWorkspaceSettings(rawWS)
	if err != nil {
		return fmt.Errorf("ParseWorkspaceSettings: %w", err)
	}

	snap := &Snapshot{
		Version:           w.version,
		Manifest:          manifest,
		Assets:            assets,
		WorkspaceSettings: ws,
		LoadedAt:          time.Now().UTC(),
		SourceIndex:       idx,
	}
	w.store.Replace(snap)
	log.Printf("watcher: loaded snapshot index=%d publishedAt=%s gitCommit=%s", idx, manifest.PublishedAt.Format(time.RFC3339), manifest.GitCommit)

	if !w.readyOnce {
		w.readyOnce = true
		close(w.ready)
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func nextBackoff(cur time.Duration) time.Duration {
	const max = 30 * time.Second
	next := cur * 2
	if next > max {
		return max
	}
	return next
}
