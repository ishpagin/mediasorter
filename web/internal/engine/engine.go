// Package engine runs the analysis inside the web server: the scan (on a schedule or on request), people,
// scenes, stacks, text queries and picture conversion. One long job at a time.
package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ishpagin/mediasorter/web/internal/media"
	"github.com/ishpagin/mediasorter/web/internal/ml"
	"github.com/ishpagin/mediasorter/web/internal/scan"
	"github.com/ishpagin/mediasorter/web/internal/setup"
	"github.com/ishpagin/mediasorter/web/internal/speech"
	"github.com/ishpagin/mediasorter/web/internal/vision"
)

// Config of the engine.
type Config struct {
	DB      *sql.DB
	Models  string              // folder with det_10g.onnx, w600k_r50.onnx, siglip2/
	ORT     func() string       // ONNX Runtime library ("" = default name), asked on first use
	Sources func() []string     // folders to scan (read each time: the user may change them)
	Label   func(string) string // a source as the user named it ("" or nil = the folder name)
	MapPath func(string) string // a stored path -> a path openable here
	Scan    scan.Options
	Load    string // default load mode: "eco" or "max" ("" = max); the user's choice is kept in settings

	ASR       string // MS_ASR_URL: a shared speech service; "" = the model in SpeechDir, once downloaded
	SpeechDir string // where the speech model is downloaded to (writable)
}

// Engine: see the package comment.
type Engine struct {
	cfg Config

	mu       sync.Mutex
	job      ml.Job
	cancel   context.CancelFunc
	restart  bool         // SetLoad during a scan: run it again instead of ending the job
	paused   bool         // Pause: the user stopped the job; a scan is kept as "paused" and not resumed by itself
	pausedAt [2]int       // done, total of the analysis when paused
	queued   bool         // Rescan while another job ran: scan once it ends
	text     *vision.Clip // the text tower (1 GB): loaded on demand, dropped after a while unused
	textUse  time.Time
	textMu   sync.Mutex
}

func New(cfg Config) *Engine {
	e := &Engine{cfg: cfg}
	go e.idle()
	return e
}

// ErrNoModels: the models are not downloaded yet.
var ErrNoModels = errors.New("нейросети ещё не скачаны")

func (e *Engine) init() error {
	if _, err := os.Stat(e.cfg.Models); err != nil {
		return ErrNoModels
	}
	return vision.Init(e.cfg.ORT())
}

func (e *Engine) textModel() (*vision.Clip, error) {
	e.textMu.Lock()
	defer e.textMu.Unlock()
	e.textUse = time.Now()
	if e.text != nil {
		return e.text, nil
	}
	if err := e.init(); err != nil {
		return nil, err
	}
	c, err := vision.NewClip(e.cfg.Models, false, true)
	if err != nil {
		return nil, err
	}
	e.text = c
	return c, nil
}

func (e *Engine) idle() {
	for range time.Tick(time.Minute) {
		e.textMu.Lock()
		if e.text != nil && time.Since(e.textUse) > 15*time.Minute {
			e.text.Close()
			e.text = nil
		}
		e.textMu.Unlock()
	}
}

// EmbedText: the scene-space vector of a text query.
func (e *Engine) EmbedText(text string) ([]float32, error) {
	c, err := e.textModel()
	if err != nil {
		return nil, err
	}
	return c.Text(strings.TrimSpace(text))
}

// Convert: a JPEG (at most 3000 px) of a picture the browser cannot show (HEIC, RAW, TIFF).
func (e *Engine) Convert(path string) ([]byte, error) {
	var ok bool
	if err := e.cfg.DB.QueryRow("SELECT 1 FROM files WHERE path = ?", path).Scan(&ok); err != nil {
		return nil, fmt.Errorf("unknown file")
	}
	img, _, err := media.ReadImage(e.cfg.MapPath(path))
	if err != nil {
		return nil, err
	}
	return media.Shrink(img, 3000).JPEG(90), nil
}

// Jobs the UI can start.
var jobNames = map[string]string{
	"scan":         "Сканирование",
	"cluster":      "Пересчёт людей",
	"stacks_build": "Стопки",
	"stacks_score": "Оценка качества",
	"tag":          "Сюжеты",
	"speech":       "Распознавание речи",
	"speech_all":   "Пересчёт речи во всех видео",
	"speech_setup": "Скачивание распознавания речи",
}

// SpeechMode: "remote" (the shared service), "local" (the downloaded model) or "" (off, can be downloaded).
func (e *Engine) SpeechMode() string {
	switch {
	case e.cfg.ASR != "":
		return "remote"
	case e.cfg.SpeechDir != "" && setup.SpeechReady(e.cfg.SpeechDir):
		return "local"
	}
	return ""
}

// speech: listen to the videos not done yet.
func (e *Engine) speech(ctx context.Context, p scan.Progress) (string, error) {
	var rec speech.Recognizer
	switch e.SpeechMode() {
	case "remote":
		rec = speech.Remote(e.cfg.ASR)
	case "local":
		m, err := vision.LoadSpeech(e.cfg.SpeechDir)
		if err != nil {
			return "", err
		}
		defer m.Close()
		rec = speech.Local(m)
	default:
		return "", fmt.Errorf("распознавание речи не скачано")
	}
	n, err := speech.Run(ctx, e.cfg.DB, rec, e.cfg.MapPath, p)
	if err == nil { // after a stop or an error the next run groups the voices
		err = scan.ClusterVoices(e.cfg.DB, scan.DefaultVoiceOptions())
	}
	return fmt.Sprintf("Речь распознана, видео со словами: %d", n), err
}

// StartJob starts a job ("" = just the status).
func (e *Engine) StartJob(name string) (ml.Job, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if name == "" {
		return e.status(), nil
	}
	if _, ok := jobNames[name]; !ok {
		return e.job, fmt.Errorf("unknown job")
	}
	if e.job.Running {
		return e.job, fmt.Errorf("уже идёт: %s", *e.job.Name)
	}
	n := name
	e.job, e.paused, e.pausedAt = ml.Job{Name: &n, Running: true}, false, [2]int{}
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	go func() {
		msg, err := e.run(ctx, name)
		cancel()
		e.mu.Lock()
		for e.restart { // the load mode changed mid-scan: the same job goes on with the new one
			e.restart = false
			ctx, cancel = context.WithCancel(context.Background())
			e.cancel = cancel
			e.mu.Unlock()
			msg, err = e.run(ctx, name)
			cancel()
			e.mu.Lock()
		}
		next := e.queued && name != "scan"
		e.queued = false
		defer func() { // after the unlock below
			if next {
				if _, err := e.StartJob("scan"); err != nil {
					log.Printf("queued scan: %v", err)
				}
			}
		}()
		defer e.mu.Unlock()
		e.job.Running, e.job.Progress, e.job.Message = false, 1, msg
		if e.paused && errors.Is(err, context.Canceled) {
			err, e.job.Message = nil, "На паузе"
		}
		if err != nil {
			e.job.Error = err.Error()
			log.Printf("job %s: %v", name, err)
		} else {
			log.Printf("job %s: %s", name, msg)
		}
	}()
	return e.job, nil
}

// Stop cancels the running job (it stops between files; nothing half-written).
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.restart = false
	if e.cancel != nil {
		e.cancel()
	}
}

// Pause stops the running job at the next file (nothing half-written); finished files are not redone later.
func (e *Engine) Pause() {
	e.mu.Lock()
	if !e.job.Running || e.cancel == nil {
		e.mu.Unlock()
		return
	}
	restarting := e.restart && e.job.Name != nil && *e.job.Name == "scan"
	if e.job.Stage == "analyze" {
		e.pausedAt = [2]int{e.job.Done, e.job.Total}
	}
	e.restart, e.paused, e.queued = false, true, false
	e.job.Stage = "pausing" // the current file (or the model loading) finishes first: say it is coming
	e.cancel()
	e.mu.Unlock()
	if restarting { // the cut run skipped its result (it was to start over): keep the pause anyway
		e.saveResult(context.Background(), &ScanResult{}, context.Canceled)
	}
}

// Rescan starts a scan, or makes the running one start over (the folders changed; finished files are not redone).
func (e *Engine) Rescan() error {
	e.mu.Lock()
	if e.job.Running && e.job.Name != nil && *e.job.Name == "scan" && e.cancel != nil {
		e.restart = true
		e.job.Stage, e.job.Message = "restart", "folders changed, starting over"
		e.cancel()
		e.mu.Unlock()
		return nil
	}
	if e.job.Running { // another job (speech, stacks): the scan follows it
		e.queued = true
		e.mu.Unlock()
		return nil
	}
	e.mu.Unlock()
	_, err := e.StartJob("scan")
	return err
}

// Load: "eco" (one file at a time on a quarter of the cores: the computer stays usable) or "max".
func (e *Engine) Load() string {
	var v string
	if e.cfg.DB.QueryRow("SELECT value FROM settings WHERE key = 'load'").Scan(&v) == nil && (v == "eco" || v == "max") {
		return v
	}
	if e.cfg.Load == "eco" {
		return "eco"
	}
	return "max"
}

// SetLoad keeps the mode; a running scan starts over with it (finished files are not redone).
func (e *Engine) SetLoad(mode string) error {
	if mode != "eco" && mode != "max" {
		return fmt.Errorf("unknown load mode %q", mode)
	}
	if _, err := e.cfg.DB.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES ('load', ?)", mode); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.job.Running && e.job.Name != nil && *e.job.Name == "scan" && e.cancel != nil {
		e.restart = true
		e.job.Stage, e.job.Message = "load", "switching the load mode"
		e.cancel()
	}
	return nil
}

// scanOptions: the scan options for the current load mode; also sets the threads of the models and ffmpeg.
func (e *Engine) scanOptions() scan.Options {
	opt, n := e.cfg.Scan, 0
	if e.Load() == "eco" {
		opt.Workers, n = 1, max(1, runtime.NumCPU()/4)
	}
	vision.SetThreads(n)
	media.SetThreads(n)
	return opt
}

// Running: a job is going on.
func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.job.Running
}

func (e *Engine) progress(lo, hi float64) scan.Progress { return e.stage(lo, hi, "") }

// stage: progress that also names the stage for the UI; "scan" is listing (no total yet) or analyze.
func (e *Engine) stage(lo, hi float64, stage string) scan.Progress {
	return func(done, total int, msg string) {
		e.mu.Lock()
		defer e.mu.Unlock()
		f := 0.0
		if total > 0 {
			f = float64(done) / float64(total)
		}
		e.job.Progress = lo + (hi-lo)*min(1, f)
		e.job.Message, e.job.Done, e.job.Total = msg, done, total
		switch {
		case e.paused: // keep "pausing" up until the job ends
		case stage == "scan" && total == 0:
			e.job.Stage = "listing"
		case stage == "scan":
			e.job.Stage = "analyze"
		case stage != "":
			e.job.Stage = stage
		}
	}
}

// status: the job plus what the UI needs around it (call with e.mu held).
func (e *Engine) status() ml.Job {
	j := e.job
	if j.Running {
		e.cfg.DB.QueryRow("SELECT COUNT(*) FROM files WHERE n_faces > 0").Scan(&j.Faces)
		e.cfg.DB.QueryRow("SELECT COUNT(*) FROM files WHERE error IS NOT NULL").Scan(&j.Unreadable)
		return j
	}
	var v string
	if e.cfg.DB.QueryRow("SELECT value FROM settings WHERE key = 'last_scan_result'").Scan(&v) == nil {
		j.Last = json.RawMessage(v)
	}
	return j
}

// ScanResult: how the last full scan ended, kept so the UI can say it after a restart of the app.
type ScanResult struct {
	At     string      `json:"at"`
	Status string      `json:"status"` // ok, partial (some sources failed), failed, stopped (app closed), paused (by the user)
	Files  int         `json:"files"`  // new or changed files analysed
	Total  int         `json:"total"`  // files in the archive
	People int         `json:"people"`
	Done   int         `json:"done,omitempty"` // stopped or failed while analysing: done of Of
	Of     int         `json:"of,omitempty"`
	Code   string      `json:"code,omitempty"` // see errCode; no_sources when none is chosen
	Error  string      `json:"error,omitempty"`
	Failed []SourceErr `json:"failed,omitempty"`
}

// SourceErr: a source the scan could not go through.
type SourceErr struct {
	Source string `json:"source"`
	Label  string `json:"label"`
	Code   string `json:"code"`
	Error  string `json:"error"`
}

// errCode: why a source failed, for the UI to word and offer the right button.
func errCode(err error) string {
	switch {
	case errors.Is(err, scan.ErrSignIn):
		return "drive_relogin"
	case errors.Is(err, scan.ErrUnavailable):
		return "drive_offline"
	case errors.Is(err, scan.ErrMissing):
		return "folder_missing"
	}
	return "other"
}

func (e *Engine) label(src string) string {
	if e.cfg.Label != nil {
		if l := e.cfg.Label(src); l != "" {
			return l
		}
	}
	return filepath.Base(src)
}

// saveResult keeps how the scan ended; a scan that starts over (new folders, load mode) keeps nothing.
func (e *Engine) saveResult(ctx context.Context, res *ScanResult, err error) {
	e.mu.Lock()
	restarting, paused, pausedAt, job := e.restart, e.paused, e.pausedAt, e.job
	e.mu.Unlock()
	if restarting {
		return
	}
	res.At = time.Now().Format(time.RFC3339)
	switch {
	case errors.Is(err, context.Canceled) && paused: // by err, not ctx: a pause in the speech step is a finished scan
		res.Status = "paused"
		res.Done, res.Of = pausedAt[0], pausedAt[1]
	case errors.Is(err, context.Canceled): // the app was closed: the next start goes on
		res.Status = "stopped"
	case err != nil:
		res.Status, res.Error = "failed", err.Error()
		if res.Code == "" {
			res.Code = errCode(err)
		}
	case len(res.Failed) > 0:
		res.Status = "partial"
	default:
		res.Status = "ok"
	}
	if res.Status != "ok" && res.Of == 0 && job.Stage == "analyze" {
		res.Done, res.Of = job.Done, job.Total
	}
	e.cfg.DB.QueryRow("SELECT COUNT(*) FROM files").Scan(&res.Total)
	e.cfg.DB.QueryRow("SELECT COUNT(*) FROM persons WHERE hidden = 0 AND n_files >= 2").Scan(&res.People)
	b, _ := json.Marshal(res)
	e.cfg.DB.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES ('last_scan_result', ?)", string(b))
}

// earlyPeople: during the first scan people are sorted out every 500 files (at most every 20 minutes),
// so the first ones show up in under an hour instead of at the very end. Progress is called from the
// goroutine that writes the scan results, so this never writes at the same time as the scan.
func (e *Engine) earlyPeople(p scan.Progress) scan.Progress {
	last, at := 0, time.Now()
	return func(done, total int, msg string) {
		p(done, total, msg)
		if total == 0 || done == total || done-last < 500 || time.Since(at) < 20*time.Minute {
			return
		}
		last, at = done, time.Now()
		if _, err := scan.Cluster(e.cfg.DB, scan.DefaultClusterOptions(), nil); err != nil {
			log.Printf("early people: %v", err)
		}
	}
}

func (e *Engine) run(ctx context.Context, name string) (string, error) {
	if err := e.init(); err != nil {
		return "", err
	}
	switch name {
	case "scan":
		return e.Nightly(ctx)
	case "cluster":
		n, err := scan.Cluster(e.cfg.DB, scan.DefaultClusterOptions(), e.progress(0, 1))
		return fmt.Sprintf("Людей: %d", n), err
	case "stacks_build":
		k, n, err := scan.BuildStacks(e.cfg.DB, e.progress(0, 1))
		return fmt.Sprintf("Стопок: %d, фото в них: %d", k, n), err
	case "tag":
		t, err := e.textModel()
		if err == nil {
			err = scan.Tag(e.cfg.DB, t)
		}
		return "Сюжеты разложены", err
	case "stacks_score":
		t, err := e.textModel()
		if err != nil {
			return "", err
		}
		_, err = scan.Score(ctx, e.cfg.DB, t, e.cfg.MapPath, e.scanOptions().Workers*2, e.progress(0, 1))
		return "Качество оценено", err
	case "speech":
		return e.speech(ctx, e.progress(0, 1))
	case "speech_all":
		if _, err := e.cfg.DB.Exec("DELETE FROM speech_done"); err != nil {
			return "", err
		}
		return e.speech(ctx, e.progress(0, 1))
	case "speech_setup":
		if e.cfg.ASR == "" {
			if e.cfg.SpeechDir == "" {
				return "", fmt.Errorf("распознавание речи здесь не настроено")
			}
			p := e.progress(0, 0.2)
			if err := setup.Speech(ctx, e.cfg.SpeechDir, func(msg string, f float64) { p(int(f*1000), 1000, msg) }); err != nil {
				return "", err
			}
		}
		return e.speech(ctx, e.progress(0.2, 1))
	}
	return "", fmt.Errorf("unknown job")
}

// Nightly: scan every source, then people, scene vectors and tags, stacks and their quality.
// A missing source (an unmounted NAS) is skipped, never emptied; nothing scanned = stop.
func (e *Engine) Nightly(ctx context.Context) (msg string, err error) {
	var res ScanResult
	defer func() { e.saveResult(ctx, &res, err) }()
	srcs := e.cfg.Sources()
	if len(srcs) == 0 {
		res.Code = "no_sources"
		return "", fmt.Errorf("не выбрана папка с фото")
	}
	e.mu.Lock()
	if e.job.Stage != "restart" && e.job.Stage != "load" { // those stay up until the listing starts
		e.job.Stage = "prepare"
	}
	e.mu.Unlock()
	var people int
	e.cfg.DB.QueryRow("SELECT COUNT(*) FROM persons").Scan(&people)
	opt := e.scanOptions()
	// loading the models takes a while (CoreML compiles them): a pause must not wait for it
	type loaded struct {
		m   *scan.Models
		err error
	}
	ch := make(chan loaded, 1)
	go func() {
		m, err := scan.LoadModels(e.cfg.Models, opt)
		ch <- loaded{m, err}
	}()
	var m *scan.Models
	select {
	case l := <-ch:
		if l.err != nil {
			return "", l.err
		}
		m = l.m
	case <-ctx.Done():
		go func() { // shortcut: a scan resumed right away loads its own copy meanwhile, memory for a few seconds
			if l := <-ch; l.m != nil {
				l.m.Close()
			}
		}()
		return "", ctx.Err()
	}
	log.Printf("scan: models on %s, %d files at once, load %s", vision.Provider, opt.Workers, e.Load())
	total, scanned := 0, 0
	for i, src := range srcs {
		lo := 0.7 * float64(i) / float64(len(srcs))
		e.mu.Lock()
		e.job.Source = e.label(src)
		e.mu.Unlock()
		p := e.stage(lo, lo+0.7/float64(len(srcs)), "scan")
		if people == 0 {
			p = e.earlyPeople(p)
		}
		n, err := scan.Scan(ctx, e.cfg.DB, m, src, opt, p)
		total += n
		if ctx.Err() != nil {
			m.Close()
			return "", ctx.Err()
		}
		if err != nil {
			log.Printf("scan %s: %v", src, err)
			e.mu.Lock()
			if e.job.Stage == "analyze" && res.Of == 0 {
				res.Done, res.Of = e.job.Done, e.job.Total
			}
			e.mu.Unlock()
			res.Failed = append(res.Failed, SourceErr{Source: src, Label: e.label(src), Code: errCode(err), Error: err.Error()})
			continue
		}
		scanned++
	}
	e.mu.Lock()
	e.job.Source = ""
	e.mu.Unlock()
	res.Files = total
	if scanned == 0 {
		m.Close()
		res.Code = res.Failed[0].Code
		return "", fmt.Errorf("ни одну папку не удалось разобрать: %s", res.Failed[0].Error)
	}
	if _, err := scan.Embed(e.cfg.DB, m.Clip, e.stage(0.7, 0.75, "embed")); err != nil {
		m.Close()
		return "", err
	}
	m.Close()
	steps := []struct {
		at    float64
		msg   string
		stage string
		f     func() error
	}{
		{0.75, "люди", "people", func() error { _, err := scan.Cluster(e.cfg.DB, scan.DefaultClusterOptions(), nil); return err }},
		{0.8, "сюжеты", "scenes", func() error {
			t, err := e.textModel()
			if err == nil {
				err = scan.Tag(e.cfg.DB, t)
			}
			return err
		}},
		{0.85, "стопки", "stacks", func() error { _, _, err := scan.BuildStacks(e.cfg.DB, nil); return err }},
		{0.9, "качество в стопках", "quality", func() error {
			t, err := e.textModel()
			if err == nil {
				_, err = scan.Score(ctx, e.cfg.DB, t, e.cfg.MapPath, opt.Workers*2, nil)
			}
			return err
		}},
	}
	for _, s := range steps {
		e.stage(s.at, s.at, s.stage)(0, 1, s.msg)
		if err := s.f(); err != nil {
			return "", fmt.Errorf("%s: %w", s.msg, err)
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	e.cfg.DB.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES ('last_scan', ?)", time.Now().Format(time.RFC3339))
	b, _ := json.Marshal(srcs)
	e.cfg.DB.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES ('last_scan_sources', ?)", string(b))
	msg = fmt.Sprintf("Готово: новых или изменённых файлов %d", total)
	if e.SpeechMode() != "" { // after last_scan: a speech service that is down must not make every start rescan
		if _, err := e.speech(ctx, e.stage(0.95, 1, "speech")); err != nil {
			log.Printf("speech: %v", err)
			if ctx.Err() == nil { // paused or closed during speech: the scan itself is done
				msg += "; речь не распознана: " + err.Error()
			}
		}
	}
	return msg, nil
}

// LastScan: when the last full scan finished (zero = never).
func (e *Engine) LastScan() time.Time {
	var v string
	e.cfg.DB.QueryRow("SELECT value FROM settings WHERE key = 'last_scan'").Scan(&v)
	t, _ := time.Parse(time.RFC3339, v)
	return t
}

// Sources: the folders to scan from the "scan_sources" setting (a JSON list; set from the app),
// else fallback (the server's PS_SCAN_SRC).
func Sources(d *sql.DB, fallback []string) []string {
	var v string
	if d.QueryRow("SELECT value FROM settings WHERE key = 'scan_sources'").Scan(&v) == nil {
		var l []string
		if json.Unmarshal([]byte(v), &l) == nil && len(l) > 0 {
			return l
		}
	}
	return fallback
}

// SetSources stores the folders to scan.
func SetSources(d *sql.DB, l []string) error {
	b, err := json.Marshal(l)
	if err == nil {
		_, err = d.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES ('scan_sources', ?)", string(b))
	}
	return err
}

// Stale: a scan is due: never done, other folders since, or more than 12 hours ago; never while the user
// keeps it paused.
func (e *Engine) Stale() bool {
	srcs := e.cfg.Sources()
	if len(srcs) == 0 {
		return false
	}
	if e.pausedByUser() {
		return false
	}
	var last string
	e.cfg.DB.QueryRow("SELECT value FROM settings WHERE key = 'last_scan_sources'").Scan(&last)
	b, _ := json.Marshal(srcs)
	return last != string(b) || time.Since(e.LastScan()) > 12*time.Hour
}

// pausedByUser: the last scan was paused and not resumed yet.
func (e *Engine) pausedByUser() bool {
	var r ScanResult
	var v string
	return e.cfg.DB.QueryRow("SELECT value FROM settings WHERE key = 'last_scan_result'").Scan(&v) == nil &&
		json.Unmarshal([]byte(v), &r) == nil && r.Status == "paused"
}

// Schedule: a scan right away if one is due (see Stale), then every day at hour:00.
func (e *Engine) Schedule(hour int) {
	if e.Stale() {
		e.StartJob("scan")
	}
	go func() {
		for {
			now := time.Now()
			next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.Local)
			if !next.After(now) {
				next = next.Add(24 * time.Hour)
			}
			time.Sleep(time.Until(next))
			if e.pausedByUser() {
				continue
			}
			if _, err := e.StartJob("scan"); err != nil {
				log.Printf("nightly scan: %v", err)
			}
		}
	}()
}
