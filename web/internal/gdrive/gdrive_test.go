package gdrive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ishpagin/mediasorter/web/internal/db"
	"github.com/ishpagin/mediasorter/web/internal/scan"
)

// fakeDrive: a tiny Drive v3: folders by parent id, file contents by id, two pages for big folders.
func fakeDrive(t *testing.T, tree map[string][]Item, content map[string]string, downloads *int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := strings.CutPrefix(r.URL.Path, "/files/"); ok {
			if r.URL.Query().Get("alt") == "media" {
				*downloads++
				w.Write([]byte(content[id]))
				return
			}
			json.NewEncoder(w).Encode(Item{ID: id, Name: "name of " + id})
			return
		}
		q := r.URL.Query().Get("q") // 'ID' in parents and trashed = false
		parent := strings.Split(q, "'")[1]
		items := tree[parent]
		body := map[string]any{"files": items}
		if len(items) > 1 && r.URL.Query().Get("pageToken") == "" {
			body = map[string]any{"files": items[:1], "nextPageToken": "p2"}
		} else if len(items) > 1 {
			body = map[string]any{"files": items[1:]}
		}
		json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSourceListFetchCache(t *testing.T) {
	tree := map[string][]Item{
		"top": {
			{ID: "a", Name: "a.jpg", Size: "3", Modified: "2026-01-02T03:04:05Z", MD5: "m1"},
			{ID: "dir", Name: "Trip", Mime: folderMime},
			{ID: "doc", Name: "notes", Mime: "application/vnd.google-apps.document"},
		},
		"dir": {
			{ID: "b", Name: "x.jpg", Size: "4"},
			{ID: "c", Name: "X.jpg", Size: "5"}, // same name, other case: must get its own path
			{ID: "v", Name: "clip.mov", Size: "6"},
		},
	}
	content := map[string]string{"a": "aaa", "b": "bbbb", "c": "ccccc", "v": "vvvvvv"}
	downloads := 0
	srv := fakeDrive(t, tree, content, &downloads)
	inUse = 0 // evict right away
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	s := &Source{DB: d, Cache: &Cache{Dir: filepath.Join(dir, "cache"), Limit: 9}, HTTP: srv.Client(), Base: srv.URL}
	ctx := context.Background()

	files, err := s.List(ctx, "gdrive://top", func(n string) bool { return !strings.HasSuffix(n, ".mov") })
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, f := range files {
		got[f.Path] = f.Size
	}
	want := map[string]int64{"gdrive://top/a.jpg": 3, "gdrive://top/Trip/x (b).jpg": 4, "gdrive://top/Trip/X (c).jpg": 5}
	if len(got) != len(want) {
		t.Fatalf("listed %v, want %v", got, want)
	}
	for p, n := range want {
		if got[p] != n {
			t.Fatalf("listed %v, want %v", got, want)
		}
	}
	if files[0].Mtime != 1767323045 {
		t.Fatalf("mtime %d", files[0].Mtime)
	}

	// the scan: a download that is gone after release
	p, release, err := s.Fetch(ctx, "gdrive://top/Trip/x (b).jpg")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "bbbb" {
		t.Fatalf("fetched %q", b)
	}
	release()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("scan download not removed")
	}

	// viewing: cached, second open is not downloaded again, the oldest goes over the limit (9 bytes)
	n := downloads
	a1 := s.Local("gdrive://top/a.jpg")
	a2 := s.Local("gdrive://top/a.jpg")
	if a1 == "" || a1 != a2 || downloads != n+1 {
		t.Fatalf("cache: %q %q, %d downloads", a1, a2, downloads-n)
	}
	// mtimes written within one filesystem tick tie, so age a explicitly
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(a1, old, old)
	b := s.Local("gdrive://top/Trip/x (b).jpg") // 3+4 bytes: both fit
	c := s.Local("gdrive://top/Trip/X (c).jpg")
	if _, err := os.Stat(a1); !os.IsNotExist(err) {
		t.Fatal("oldest file not evicted")
	}
	for _, x := range []string{b, c} {
		if _, err := os.Stat(x); err != nil {
			t.Fatalf("recent file evicted: %v", err)
		}
	}
	if s.Local("gdrive://top/nope.jpg") != "" || s.Local("/local/file.jpg") != "/local/file.jpg" {
		t.Fatal("Local of unknown or local paths")
	}

	// signed out: the scan is told the source is unavailable, not that the file is broken
	off := &Source{DB: d, Cache: s.Cache, TokenPath: filepath.Join(dir, "none.json")}
	if _, _, err := off.Fetch(ctx, "gdrive://top/a.jpg"); !errors.Is(err, scan.ErrUnavailable) {
		t.Fatalf("signed out fetch: %v", err)
	}

	// a file gone from Drive is forgotten on the next listing
	tree["dir"] = tree["dir"][:1]
	if _, err := s.List(ctx, "gdrive://top", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	var left int
	d.QueryRow("SELECT COUNT(*) FROM drive_files").Scan(&left)
	if left != 2 {
		t.Fatalf("%d rows in drive_files, want 2", left)
	}

	srcPath, err := s.AddRoot(ctx, "dir")
	if err != nil || srcPath != "gdrive://dir" || s.Labels()[srcPath] != "Google Drive: name of dir" {
		t.Fatalf("AddRoot: %q %v %v", srcPath, err, s.Labels())
	}
}

func TestGranted(t *testing.T) {
	for scope, want := range map[string]bool{
		"openid https://www.googleapis.com/auth/drive.readonly": true,
		"https://www.googleapis.com/auth/drive":                 true,
		"https://www.googleapis.com/auth/drive.file":            false,
		"": false,
	} {
		if granted(scope) != want {
			t.Errorf("granted(%q) = %v, want %v", scope, !want, want)
		}
	}
}
