// The override file persists the runtime configuration of the management API.
// It stores only the override keys and their raw values, never secrets: the
// whitelist of the update engine refuses credential keys.
package admin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// fileVersion is the schema version of the override file.
const fileVersion = 1

// overrideFile is the persisted state of the management overrides.
type overrideFile struct {
	Version   int               `json:"version"`
	Revision  int64             `json:"revision"`
	UpdatedAt string            `json:"updated_at"`
	UpdatedBy string            `json:"updated_by"`
	Overrides map[string]string `json:"overrides"`
}

// fileStore reads and writes the override file atomically. A missing file is
// an empty state, not an error, so the first update starts from the
// environment.
type fileStore struct {
	path string
	mu   sync.Mutex
}

func newFileStore(path string) *fileStore { return &fileStore{path: path} }

func (f *fileStore) load() (overrideFile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read()
}

func (f *fileStore) read() (overrideFile, error) {
	raw, err := os.ReadFile(f.path)
	if err != nil {
		if os.IsNotExist(err) {
			return overrideFile{Version: fileVersion, Overrides: map[string]string{}}, nil
		}
		return overrideFile{}, fmt.Errorf("config file %s is not readable: %w", f.path, err)
	}
	var file overrideFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return overrideFile{}, fmt.Errorf("config file %s is not valid JSON: %w", f.path, err)
	}
	if file.Version != fileVersion {
		return overrideFile{}, fmt.Errorf("config file %s has version %d; this server reads version %d",
			f.path, file.Version, fileVersion)
	}
	if file.Overrides == nil {
		file.Overrides = map[string]string{}
	}
	return file, nil
}

func (f *fileStore) save(file overrideFile, by string, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Optimistic concurrency: the caller passed the file state it loaded. If
	// another writer changed the file since then, refuse instead of clobbering
	// the newer revision.
	current, err := f.read()
	if err != nil {
		return err
	}
	if current.Revision != file.Revision {
		return fmt.Errorf("config file changed concurrently (on disk %d, caller %d); reload and retry",
			current.Revision, file.Revision)
	}
	file.Version = fileVersion
	file.Revision++
	file.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	file.UpdatedBy = by
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(f.path)
	tmp, err := os.CreateTemp(dir, filepath.Base(f.path)+".tmp*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, f.path); err != nil {
		return err
	}
	// Sync the directory so the rename survives a crash. Some platforms
	// reject a directory sync; the rename itself is already durable enough
	// there.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
