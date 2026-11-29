package gdrive

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ishpagin/mediasorter/web/internal/scan"
)

// Prefix of Drive paths: gdrive://<id of the chosen folder>/<path in it>; a source is gdrive://<folder id>.
const Prefix = "gdrive://"

// IsPath: the path is a file or folder in Google Drive.
func IsPath(p string) bool { return strings.HasPrefix(p, Prefix) }

// Source: chosen Drive folders as scan sources (scan.Remote) and their files on demand.
type Source struct {
	DB        *sql.DB
	TokenPath string
	Cache     *Cache

	HTTP *http.Client // tests: a client for Base instead of the signed-in one
	Base string

	mu     sync.Mutex
	cl     *http.Client
	clFrom time.Time // the token file this client was made from (a new sign-in replaces it)
}

// drive: one signed-in client shared by all workers, so they refresh the token once, not each on its own.
func (s *Source) drive() (*Drive, error) {
	if s.HTTP != nil {
		return &Drive{HTTP: s.HTTP, Base: s.Base}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := os.Stat(s.TokenPath)
	if err != nil {
		s.cl = nil
		return nil, errors.New("Google Drive не подключён")
	}
	if s.cl == nil || !st.ModTime().Equal(s.clFrom) { // rebuilt after a refresh too: harmless, it reads the newest token
		c, err := client(s.TokenPath)
		if err != nil {
			return nil, err
		}
		s.cl, s.clFrom = c, st.ModTime()
	}
	return &Drive{HTTP: s.cl, Base: apiBase}, nil
}

// Owns: the source is a Drive folder.
func (s *Source) Owns(src string) bool { return IsPath(src) }

// List walks the folder and remembers which Drive file is behind each path.
func (s *Source) List(ctx context.Context, src string, keep func(name string) bool) ([]scan.RemoteFile, error) {
	d, err := s.drive()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", scan.ErrSignIn, err)
	}
	root := strings.TrimSuffix(strings.TrimPrefix(src, Prefix), "/")
	files, err := d.Walk(ctx, root, keep)
	if err != nil {
		return nil, unavailable(err)
	}
	prefix := Prefix + root + "/"
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM drive_files WHERE substr(path, 1, ?) = ?", len(prefix), prefix); err != nil {
		return nil, err
	}
	out := make([]scan.RemoteFile, 0, len(files))
	for _, f := range files {
		p := prefix + f.Rel
		if _, err := tx.Exec("INSERT OR REPLACE INTO drive_files (path, id, parent, md5) VALUES (?, ?, ?, ?)",
			p, f.ID, f.Parent, f.MD5); err != nil {
			return nil, err
		}
		out = append(out, scan.RemoteFile{Path: p, Size: f.Bytes, Mtime: f.Mtime})
	}
	return out, tx.Commit()
}

func (s *Source) id(path string) (string, error) {
	var id string
	if err := s.DB.QueryRow("SELECT id FROM drive_files WHERE path = ?", path).Scan(&id); err != nil {
		return "", errors.New("файла нет в Google Drive (пересканируй папку)")
	}
	return id, nil
}

// Fetch: the file on disk for the scan; done removes it unless it is in the viewing cache.
func (s *Source) Fetch(ctx context.Context, path string) (string, func(), error) {
	id, err := s.id(path)
	if err != nil {
		return "", nil, err
	}
	d, err := s.drive()
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", scan.ErrSignIn, err)
	}
	p, done, err := s.Cache.temp(ctx, d, id, strings.ToLower(filepath.Ext(path)))
	return p, done, unavailable(err)
}

// unavailable marks a Drive error the scan must stop on (signed out, offline); others stay as they are.
func unavailable(err error) error {
	switch {
	case errors.Is(err, ErrRelogin):
		return fmt.Errorf("%w: %w", scan.ErrSignIn, err)
	case errors.Is(err, errOffline):
		return fmt.Errorf("%w: %w", scan.ErrUnavailable, err)
	}
	return err
}

// Local: a Drive path -> the file in the cache (downloaded now if needed), any other path as is; "" when
// it cannot be had (offline, signed out): callers treat it as an unmounted share.
func (s *Source) Local(path string) string {
	if !IsPath(path) {
		return path
	}
	id, err := s.id(path)
	if err == nil {
		var d *Drive
		if d, err = s.drive(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			var p string
			if p, err = s.Cache.get(ctx, d, id, strings.ToLower(filepath.Ext(path))); err == nil {
				return p
			}
		}
	}
	log.Printf("gdrive %s: %v", path, err)
	return ""
}

// Folders: subfolders of a Drive folder ("root" = My Drive), for picking a source.
func (s *Source) Folders(ctx context.Context, parent string) ([]Item, error) {
	d, err := s.drive()
	if err != nil {
		return nil, err
	}
	return d.Folders(ctx, parent)
}

// AddRoot remembers a chosen folder's name; returns the source for it.
func (s *Source) AddRoot(ctx context.Context, id string) (string, error) {
	name := "Мой диск"
	if id != "root" {
		d, err := s.drive()
		if err != nil {
			return "", err
		}
		if name, err = d.Name(ctx, id); err != nil {
			return "", err
		}
	}
	if _, err := s.DB.Exec("INSERT OR REPLACE INTO drive_roots (id, name) VALUES (?, ?)", id, name); err != nil {
		return "", err
	}
	return Prefix + id, nil
}

// Labels: source -> "Google Drive: <folder name>", for showing the chosen folders.
func (s *Source) Labels() map[string]string {
	out := map[string]string{}
	rows, err := s.DB.Query("SELECT id, name FROM drive_roots")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if rows.Scan(&id, &name) == nil {
			out[Prefix+id] = "Google Drive: " + name
		}
	}
	return out
}

// ClearScanFiles removes downloads left by a scan that was killed midway.
func (s *Source) ClearScanFiles() { _ = os.RemoveAll(filepath.Join(s.Cache.Dir, "scan")) }
