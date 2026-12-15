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
	// AttemptID identifies the apply attempt that committed this revision. It
	// is independent of the revision and empty for files written before the
	// attempt contract or by an external writer.
	AttemptID string `json:"attempt_id,omitempty"`
	// existed records whether the path was present when it was loaded. It is
	// not serialized; restore uses it to return a previously missing file to
	// the missing state instead of leaving an empty shell behind.
	existed bool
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
	if file.Revision < 0 {
		return overrideFile{}, fmt.Errorf("config file %s has negative revision %d", f.path, file.Revision)
	}
	if file.Overrides == nil {
		file.Overrides = map[string]string{}
	}
	file.existed = true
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
	return f.writeAtomic(file)
}

// restore rolls the override file back to the exact state it had before an
// uncommitted attempt. It refuses when the file no longer carries the attempt's
// revision and attempt id, so a concurrent external writer is never clobbered.
func (f *fileStore) restore(previous overrideFile, writtenAttempt string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	current, err := f.read()
	if err != nil {
		return err
	}
	if current.Revision != previous.Revision+1 || current.AttemptID != writtenAttempt {
		return fmt.Errorf("config file changed since attempt %q wrote revision %d (on disk revision %d, attempt %q); rollback refused",
			writtenAttempt, previous.Revision+1, current.Revision, current.AttemptID)
	}
	if !previous.existed && previous.Revision == 0 && len(previous.Overrides) == 0 {
		if err := os.Remove(f.path); err != nil && !os.IsNotExist(err) {
			return err
		}
		f.syncDir()
		return nil
	}
	previous.Version = fileVersion
	if previous.Overrides == nil {
		previous.Overrides = map[string]string{}
	}
	return f.writeAtomic(previous)
}

// writeAtomic writes one override state through a synced temporary file and a
// rename in the target directory.
func (f *fileStore) writeAtomic(file overrideFile) error {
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
	f.syncDir()
	return nil
}

// syncDir makes the removal or rename of the override file durable where the
// platform supports syncing a directory.
func (f *fileStore) syncDir() {
	if d, err := os.Open(filepath.Dir(f.path)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
