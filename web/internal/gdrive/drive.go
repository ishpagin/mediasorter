package gdrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	apiBase    = "https://www.googleapis.com/drive/v3"
	folderMime = "application/vnd.google-apps.folder"
)

// errOffline: Google could not be reached at all (no network, DNS, TLS).
var errOffline = errors.New("нет связи с Google Drive")

// Drive: the few Drive v3 calls the app needs.
type Drive struct {
	HTTP *http.Client
	Base string // apiBase; a test server in tests
}

// Item: a file or folder in Drive.
type Item struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Mime     string `json:"mimeType"`
	Size     string `json:"size"` // a decimal string; absent for folders and Google Docs
	Modified string `json:"modifiedTime"`
	MD5      string `json:"md5Checksum"`
}

// File: a file found by Walk; Rel is its path under the walked folder, with "/" between folders.
type File struct {
	Item
	Rel    string
	Parent string
	Bytes  int64
	Mtime  int64
}

func (d *Drive) get(ctx context.Context, path string, q url.Values) (*http.Response, error) {
	u := d.Base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := d.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, ErrRelogin) || ctx.Err() != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", errOffline, err)
	}
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
		res.Body.Close()
		err := fmt.Errorf("Google Drive: %s: %s", res.Status, strings.TrimSpace(string(b)))
		switch { // the scan stops on these instead of marking every file left as unreadable
		case res.StatusCode == http.StatusUnauthorized: // access revoked while the old access token still lived
			return nil, fmt.Errorf("%w: %v", ErrRelogin, err)
		case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 ||
			res.StatusCode == http.StatusForbidden && strings.Contains(string(b), "ateLimitExceeded"):
			return nil, fmt.Errorf("%w: %v", errOffline, err)
		}
		return nil, err
	}
	return res, nil
}

// children: everything directly in a folder ("root" = My Drive), not trashed.
func (d *Drive) children(ctx context.Context, folder string) ([]Item, error) {
	var all []Item
	page := ""
	for {
		q := url.Values{
			"q":        {fmt.Sprintf("'%s' in parents and trashed = false", strings.ReplaceAll(folder, "'", ""))},
			"fields":   {"nextPageToken, files(id, name, mimeType, size, modifiedTime, md5Checksum)"},
			"pageSize": {"1000"},
		}
		if page != "" {
			q.Set("pageToken", page)
		}
		res, err := d.get(ctx, "/files", q)
		if err != nil {
			return nil, err
		}
		var body struct {
			Next  string `json:"nextPageToken"`
			Files []Item `json:"files"`
		}
		err = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		all = append(all, body.Files...)
		if page = body.Next; page == "" {
			return all, nil
		}
	}
}

// Folders: the subfolders of a folder, for picking one.
func (d *Drive) Folders(ctx context.Context, parent string) ([]Item, error) {
	items, err := d.children(ctx, parent)
	if err != nil {
		return nil, err
	}
	out := []Item{}
	for _, it := range items {
		if it.Mime == folderMime {
			out = append(out, Item{ID: it.ID, Name: it.Name})
		}
	}
	return out, nil
}

// Walk: every file under a folder, subfolders included. keep says which names are worth listing.
func (d *Drive) Walk(ctx context.Context, root string, keep func(name string) bool) ([]File, error) {
	var out []File
	type dir struct{ id, rel string }
	queue, seen := []dir{{root, ""}}, map[string]bool{root: true}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		items, err := d.children(ctx, cur.id)
		if err != nil {
			return nil, err
		}
		// Drive allows "/" in names and two files with one name in a folder: every name that collides gets the
		// file's id, so a path never moves to another file whatever order the listing comes in
		clean := func(it Item) string { return strings.ReplaceAll(it.Name, "/", "_") }
		count := map[string]int{}
		for _, it := range items {
			count[strings.ToLower(clean(it))]++
		}
		for _, it := range items {
			name := clean(it)
			if count[strings.ToLower(name)] > 1 {
				ext := name[strings.LastIndexByte(name, '.')+1:]
				if !strings.Contains(name, ".") {
					ext = ""
				}
				name = strings.TrimSuffix(name, "."+ext) + " (" + it.ID + ")"
				if ext != "" {
					name += "." + ext
				}
			}
			rel := name
			if cur.rel != "" {
				rel = cur.rel + "/" + name
			}
			if it.Mime == folderMime {
				if !seen[it.ID] && !strings.HasPrefix(name, ".") {
					seen[it.ID] = true
					queue = append(queue, dir{it.ID, rel})
				}
				continue
			}
			if !keep(name) || it.Size == "" {
				continue
			}
			size, _ := strconv.ParseInt(it.Size, 10, 64)
			mt, _ := time.Parse(time.RFC3339, it.Modified)
			out = append(out, File{Item: it, Rel: rel, Parent: cur.id, Bytes: size, Mtime: mt.Unix()})
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Name: the name of a file or folder.
func (d *Drive) Name(ctx context.Context, id string) (string, error) {
	res, err := d.get(ctx, "/files/"+url.PathEscape(id), url.Values{"fields": {"name"}})
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var it Item
	err = json.NewDecoder(res.Body).Decode(&it)
	return it.Name, err
}

// Download writes a file's content to w.
func (d *Drive) Download(ctx context.Context, id string, w io.Writer) error {
	res, err := d.get(ctx, "/files/"+url.PathEscape(id), url.Values{"alt": {"media"}})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, err = io.Copy(w, res.Body)
	return err
}
