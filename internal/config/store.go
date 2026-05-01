package config

import (
	"sync/atomic"
	"time"

	contracts "github.com/demo/config-contracts-go/config"
)

type Manifest struct {
	ContractVersion string    `json:"contractVersion"`
	PublishedAt     time.Time `json:"publishedAt"`
	GitCommit       string    `json:"gitCommit"`
	Keys            []string  `json:"keys"`
}

type Snapshot struct {
	Version           string
	Manifest          Manifest
	Assets            contracts.Assets
	WorkspaceSettings contracts.WorkspaceSettingsConfig
	LoadedAt          time.Time
	SourceIndex       uint64
}

type Store struct {
	ptr atomic.Pointer[Snapshot]
}

func NewStore() *Store {
	return &Store{}
}

func (s *Store) Load() *Snapshot {
	return s.ptr.Load()
}

func (s *Store) Replace(snap *Snapshot) {
	s.ptr.Store(snap)
}
