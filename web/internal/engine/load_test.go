package engine

import (
	"path/filepath"
	"testing"

	"github.com/ishpagin/mediasorter/web/internal/db"
	"github.com/ishpagin/mediasorter/web/internal/ml"
	"github.com/ishpagin/mediasorter/web/internal/scan"
)

func TestLoad(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	opt := scan.DefaultOptions()
	e := &Engine{cfg: Config{DB: d, Scan: opt, Load: "eco"}}
	if e.Load() != "eco" || e.scanOptions().Workers != 1 {
		t.Fatalf("default eco: %s, %d workers", e.Load(), e.scanOptions().Workers)
	}
	if err := e.SetLoad("max"); err != nil {
		t.Fatal(err)
	}
	if e.Load() != "max" || e.scanOptions().Workers != opt.Workers {
		t.Fatalf("max: %s, %d workers", e.Load(), e.scanOptions().Workers)
	}
	if e.SetLoad("turbo") == nil {
		t.Fatal("unknown mode accepted")
	}
	if (&Engine{cfg: Config{DB: d}}).Load() != "max" { // the saved choice wins over the default
		t.Fatal("saved mode lost")
	}
}

func TestRescanRestartsRunningScan(t *testing.T) {
	name, cancelled := "scan", false
	e := &Engine{job: ml.Job{Name: &name, Running: true}, cancel: func() { cancelled = true }}
	if err := e.Rescan(); err != nil || !e.restart || !cancelled {
		t.Fatalf("running scan not restarted: err %v, restart %v, cancelled %v", err, e.restart, cancelled)
	}
}
