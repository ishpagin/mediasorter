package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ishpagin/mediasorter/web/internal/db"
	"github.com/ishpagin/mediasorter/web/internal/ml"
	"github.com/ishpagin/mediasorter/web/internal/scan"
)

func TestErrCode(t *testing.T) {
	for err, want := range map[error]string{
		fmt.Errorf("gdrive://x: %w", fmt.Errorf("%w: token", scan.ErrSignIn)):    "drive_relogin",
		fmt.Errorf("gdrive://x: %w", fmt.Errorf("%w: dns", scan.ErrUnavailable)): "drive_offline",
		fmt.Errorf("/nas: %w", scan.ErrMissing):                                  "folder_missing",
		errors.New("disk full"):                                                  "other",
	} {
		if got := errCode(err); got != want {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
}

// The last scan is kept with how it ended; a Drive that failed next to a good folder is "partial", not "ok".
func TestScanResult(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	e := &Engine{cfg: Config{DB: d}}
	last := func() ScanResult {
		var r ScanResult
		if err := json.Unmarshal(e.status().Last, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	ctx := context.Background()

	e.saveResult(ctx, &ScanResult{Files: 3, Failed: []SourceErr{{Code: "drive_offline"}}}, nil)
	if r := last(); r.Status != "partial" || r.Files != 3 || r.At == "" {
		t.Fatalf("partial: %+v", r)
	}
	e.saveResult(ctx, &ScanResult{}, fmt.Errorf("x: %w", scan.ErrSignIn))
	if r := last(); r.Status != "failed" || r.Code != "drive_relogin" {
		t.Fatalf("failed: %+v", r)
	}
	name := "scan"
	e.job.Name, e.job.Stage, e.job.Done, e.job.Total = &name, "analyze", 20, 4434
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	e.saveResult(stopped, &ScanResult{}, stopped.Err())
	if r := last(); r.Status != "stopped" || r.Done != 20 || r.Of != 4434 {
		t.Fatalf("stopped: %+v", r)
	}
	e.restart = true // starting over with other folders: the result of the cut run is not kept
	e.saveResult(ctx, &ScanResult{}, nil)
	if r := last(); r.Status != "stopped" {
		t.Fatalf("restart overwrote the result: %+v", r)
	}
	e.restart = false
	e.saveResult(ctx, &ScanResult{}, nil)
	if r := last(); r.Status != "ok" {
		t.Fatalf("ok: %+v", r)
	}
	e.job.Running = true // while a scan runs the UI gets the live counters, not the old result
	if j := e.status(); j.Last != nil {
		t.Fatal("last result sent while running")
	}
}

// A pause by the user holds: the app does not resume the scan by itself; closing the app is not a pause.
func TestPauseHolds(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	e := &Engine{cfg: Config{DB: d, Sources: func() []string { return []string{"/photos"} }}}
	name, cancelled := "scan", false
	e.job = ml.Job{Name: &name, Running: true}
	e.cancel = func() { cancelled = true }
	e.Pause()
	if !cancelled || !e.paused {
		t.Fatal("pause did not stop the job")
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	e.saveResult(stopped, &ScanResult{}, stopped.Err())
	if e.Stale() {
		t.Fatal("a paused scan is resumed by itself")
	}
	e.paused = false // the app was closed mid-scan
	e.saveResult(stopped, &ScanResult{}, stopped.Err())
	if !e.Stale() {
		t.Fatal("a scan cut by closing the app is not resumed")
	}
}

// A pause that lands while the scan was about to start over still holds; a folder change during another
// job queues the scan instead of failing.
func TestPauseDuringRestartAndQueue(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	e := &Engine{cfg: Config{DB: d, Sources: func() []string { return []string{"/photos"} }}}
	name := "scan"
	e.job = ml.Job{Name: &name, Running: true, Stage: "analyze", Done: 20, Total: 300}
	e.cancel, e.restart = func() {}, true
	e.Pause()
	e.job.Running = false // the job ends after the current file
	var r ScanResult
	if err := json.Unmarshal(e.status().Last, &r); err != nil || r.Status != "paused" || r.Done != 20 || r.Of != 300 {
		t.Fatalf("pause during restart: %+v %v", r, err)
	}
	speech := "speech"
	e.job = ml.Job{Name: &speech, Running: true}
	if err := e.Rescan(); err != nil || !e.queued {
		t.Fatalf("rescan during another job: err %v, queued %v", err, e.queued)
	}
}
