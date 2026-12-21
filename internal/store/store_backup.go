package store

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var backupNameRe = regexp.MustCompile(`^gofreellmapi-[0-9]{8}-[0-9]{6}\.db$`)

// BackupsDir returns the snapshot directory (sibling of the DB file).
func (s *Store) BackupsDir() string {
	return filepath.Join(filepath.Dir(s.path), "backups")
}

type BackupInfo struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

// BackupNow takes a consistent snapshot of the live DB via VACUUM INTO.
func (s *Store) BackupNow() (BackupInfo, error) {
	dir := s.BackupsDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return BackupInfo{}, err
	}
	name := "gofreellmapi-" + time.Now().UTC().Format("20060102-150405") + ".db"
	dest := filepath.Join(dir, name)
	if _, err := os.Stat(dest); err == nil {
		dest = strings.TrimSuffix(dest, ".db") + "-" + fmt.Sprint(time.Now().UnixNano()%1000) + ".db"
		name = filepath.Base(dest)
	}
	if _, err := s.DB.Exec("VACUUM INTO ?", dest); err != nil {
		return BackupInfo{}, fmt.Errorf("vacuum into: %w", err)
	}
	info, _ := os.Stat(dest)
	var size int64
	if info != nil {
		size = info.Size()
	}
	return BackupInfo{Name: name, Size: size, CreatedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

// ListBackups returns snapshots newest-first.
func (s *Store) ListBackups() ([]BackupInfo, error) {
	entries, err := os.ReadDir(s.BackupsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := []BackupInfo{}
	for _, e := range entries {
		if e.IsDir() || !backupNameRe.MatchString(e.Name()) {
			continue
		}
		fi, _ := e.Info()
		var size int64
		var mod time.Time
		if fi != nil {
			size = fi.Size()
			mod = fi.ModTime().UTC()
		}
		out = append(out, BackupInfo{Name: e.Name(), Size: size, CreatedAt: mod.Format(time.RFC3339)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// DeleteBackup removes a snapshot by name (validated).
func (s *Store) DeleteBackup(name string) error {
	if !backupNameRe.MatchString(name) {
		return fmt.Errorf("invalid backup name")
	}
	return os.Remove(filepath.Join(s.BackupsDir(), name))
}
