package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Store struct {
	path string
	mu   sync.Mutex
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Load() (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *Store) Save(mutator func(*Config) error) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, err := s.loadLocked()
	if err != nil {
		return Config{}, err
	}
	if err := mutator(&cfg); err != nil {
		return Config{}, err
	}
	now := time.Now().UTC()
	cfg.ApplyDefaults(now)
	cfg.UpdatedAt = now

	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return Config{}, err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return Config{}, err
	}
	if err := writeFileAtomic(s.path, append(data, '\n')); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// writeFileAtomic writes data to a temp file, fsyncs it, renames it over the
// target, and fsyncs the directory. Without the syncs, a power loss or reboot
// shortly after the rename can leave a zero-length file on SD-card ext4.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func (s *Store) loadLocked() (Config, error) {
	now := time.Now().UTC()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(now), nil
	}
	if err != nil {
		return Config{}, err
	}
	// An empty file means a write was interrupted (e.g. power loss before the
	// data blocks were flushed). Recover with defaults instead of wedging the
	// device behind a permanent load error.
	if len(bytes.TrimSpace(data)) == 0 {
		return DefaultConfig(now), nil
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		// Preserve the corrupt file for diagnosis, then self-heal with
		// defaults; the next Save writes a fresh valid config.
		_ = os.Rename(s.path, s.path+".corrupt")
		return DefaultConfig(now), nil
	}
	// Upgrade older schema versions BEFORE defaults are applied, so migration
	// steps see the raw legacy values (see migrations.go). The upgraded config
	// is persisted on the next Save; Load itself never writes.
	cfg.Migrate()
	cfg.ApplyDefaults(now)
	return cfg, nil
}
