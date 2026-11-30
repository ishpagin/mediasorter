# Mediasorter: how it works

**English** · [Русский](DETAILS.ru.md)

Local sorting of a home photo and video archive: finds every face and groups faces by person without reference photos,
sorts shots by scene, searches by text, builds stacks of similar shots and copies, helps clean up the archive
(deleting can be undone). Everything is computed on your computer, even photos from Google Drive. The app only **reads** the archive; files change
only through user actions (deleting to quarantine, collections).

One Go program does everything: the web UI (Vue, embedded in the binary), the JSON API and the analysis (AI models
through ONNX Runtime, video through ffmpeg). There are two ways to run it:

- **`mediasorter-desktop`**: the app for Windows / macOS / Linux, a window ([Wails](https://wails.io/)) with the same
  UI; analysis on this computer or a connection to a server.
- **`mediasorter-web`**: the server (Docker on a NAS or home computer), UI in the browser.

## What's inside (`web/`)

| Package | What it does |
|---|---|
| `cmd/mediasorter-web` | server: environment variables, scan schedule, commands (see below) |
| `cmd/mediasorter-desktop` | app: window, local server on 127.0.0.1, the "Подключение" (Connection) page, model download |
| `internal/vision` | ONNX Runtime: SCRFD (faces) + ArcFace (face vectors), SigLIP2 (images and text) + Gemma BPE tokenizer; image operations as in OpenCV (INTER_AREA / CUBIC, warpAffine); `ljpeg`, a JPEG encoder that gives the same bytes as libjpeg |
| `internal/media` | reading files: JPEG (color as in libjpeg), HEIC, embedded RAW previews, PNG/WebP/GIF/BMP/TIFF; EXIF; video frames through ffmpeg |
| `internal/scan` | scanning, people (clustering), scenes, stacks and copies, quality, places from GPS |
| `internal/speech` | speech in video: audio through ffmpeg, chunks up to 30 s split at pauses, GigaAM v3 (`vision.Speech`) or a shared service at `MS_ASR_URL`; timed phrases in the `speech` table |
| `internal/engine` | one long task at a time (scan, people recount, stacks...), progress for the UI, lazy loading of the text model |
| `internal/api`, `internal/core` | JSON API for the UI; deleting and Ctrl+Z, collections, editing people |
| `internal/db` | SQLite (no cgo), schema and migrations of old databases |
| `internal/setup` | downloads models and ffmpeg on the app's first launch (resumes after a broken download) |
| `frontend/` | Vue 3 + shadcn-vue + Tailwind 4 |

Models (`models/`, ~1.7 GB, not in git):

| File | Source | Purpose |
|---|---|---|
| `det_10g.onnx`, `w600k_r50.onnx` | `buffalo_l.zip` from the InsightFace v0.7 release | SCRFD face detector + ArcFace recognition (weights for non-commercial use only) |
| `siglip2/**` | huggingface.co/immich-app/ViT-B-16-SigLIP2__webli | scenes and text search (understands Russian) |

## Pipeline

1. **Scan** (only new and changed files; files that failed are retried; files gone from the folder
   are forgotten; a missing folder, such as a NAS that isn't mounted, is skipped, not "cleaned out"):
   decode → SCRFD detector at two scales (960 and 480 px: the second one catches faces that fill the frame, like selfies) →
   alignment by 5 points (LMEDS, like `cv2.estimateAffinePartial2D`) → ArcFace 512 vector → face thumbnail.
   Plus EXIF (date with time zone, GPS, camera), video metadata, dHash, 320 px previews (1 per photo, up to 6 per
   video; JPEG 75) and right away a SigLIP2 vector for each preview. Video: a keyframe every 2 s (long videos seek
   to the right spot so the whole file isn't read from the NAS), faces under 40 px are skipped, the same face is not
   repeated within one video. Shot location: the nearest city from the GeoNames table (offline).
2. **People**: only good faces (≥40 px, confidence ≥0.65) → kNN graph (cosine, 30 neighbors) →
   Chinese Whispers → clusters with close centroids are merged → the remaining faces attach to the nearest
   person → "people" from a single file are dropped. Numbers and names survive recounts (by the majority
   of previous assignments and by the centroids of named people); faces marked by hand are left alone.
3. **Scenes**: softmax over category descriptions (`scan/scenes.go`); for files without faces the "people"
   categories are excluded, "Прочее" (Other) is the fallback.
4. **Stacks and copies** (`scan/stacks.go`): similarity comes from SigLIP2, time is a hint: the longer the gap, the
   higher the similarity needed (up to 2 s: 0.85 ... up to 2 h: 0.95). A shot joins a stack only if it also looks
   like the stack's first shot (a long series splits into moments). A copy is SigLIP2 ≥ 0.985 and dHash ≤ 4, or
   dHash ≤ 2 with the same aspect ratio; **not** a copy if both have an EXIF date and the dates differ by ≥ 1 s,
   or the resolution and format match but the file size differs. Screenshots, documents and receipts count only
   as exact copies.
5. **Quality in stacks**, on the original: sharpness of the sharpest areas (a blurred background is not penalized),
   face sharpness, over- and underexposure, "beauty" by SigLIP2. Within a stack the features are compared with each
   other: the best one gets 100.

The server runs steps 1-5 every night (`MS_SCAN_HOUR`, 3:00 by default) and right after start if it hasn't in a
while or the folder changed; the app runs them at launch (if more than 12 hours have passed) and on the
"Обновить архив" (Refresh archive) button.

GPU: Windows uses DirectML (any GPU), Mac uses CoreML, Linux/Docker uses CUDA (the `docker-compose.gpu.yml` image).
On first launch the Linux app with an NVIDIA driver downloads a CUDA build of ONNX Runtime and the CUDA 12.8 /
cuDNN 9.8 libraries into its data folder (official NVIDIA packages from PyPI, ~1.5 GB, checked by sha256); no need
to install CUDA system-wide. To check that "the GPU gives the same results as the CPU, and how many times faster":
`MS_MODELS=... MS_ORT=... MS_TEST_IMAGE=photo-with-faces.jpg go test -run TestGPU -v ./internal/vision`
(RTX 4070 Ti, CUDA: faces 10 times, scenes 24 times faster than the CPU).
If the driver can't handle a model, that model falls back to the CPU on its own. For DirectML the face models get
copies with a fixed input size (DirectML crashes on free dimensions).

## Database (SQLite)

- `files`: file, type, dimensions, duration, `n_faces` (0 = no people), `taken_at` + `date_source`, GPS, `place`, camera, `phash`
- `faces`: a face: file, `person_id` (NULL = not grouped), box, time in the video, vector (float16), thumbnail,
  `manual` (1 = set by hand)
- `persons`: a person: name, hidden or not, counters, centroid; `not_same`: pairs marked "these are different people"
- `previews`: JPEG previews; `clip`: SigLIP2 vectors (float16); `tags`: top 3 scenes
- `stacks`, `copies`, `quality`: stacks, copy groups, scores
- `collections`, `collection_files`: collections; `deleted`: deletion log with a snapshot of all the file's rows (JSON);
  `undo_log`: Ctrl+Z steps; `settings`: folders to scan, collections location, time of the last scan
- Views: `file_people` (who is in each file), `person_files`, `files_without_people`, `files_strangers_only`

Example: all photos of Petya (`Петя`) with exactly one other person:

```sql
SELECT path, people FROM file_people WHERE people LIKE '%Петя%' AND n_people = 2;
```

## Deleting, collections

- Deleting asks no confirmation: the file goes to the `_photosorter_deleted` quarantine (app: inside the photo folder
  you picked, server: `data/_photosorter_deleted`), its data goes to the `deleted` log. **Ctrl+Z** brings it back
  (several steps in a row). To free the space for good, delete the quarantine by hand. `protected.txt` lists folders
  nothing may be deleted from.
- Collections: "Перемещать" (Move: the file leaves the archive for the collection folder, its data goes with it) or
  "Копировать" (Copy: a hard link or a copy). One file can be in several collections. ZIP without compression;
  "Отправлено — удалить" (Sent, delete) moves the collection and its files to quarantine (Ctrl+Z brings them back).

## Server: settings and commands

```
PS_DB=/data/faces.db          database
PS_SCAN_SRC="/photos /nas"    folders to scan (space-separated; the app keeps them in the database)
MS_MODELS=/app/models         models          MS_ORT=/opt/ort/lib/libonnxruntime.so   ONNX Runtime
MS_FFMPEG=/opt/ffmpeg         folder with ffmpeg and ffprobe (otherwise next to the app or from PATH)
MS_WEB_ADDR=:8501             UI address
MS_SCAN_HOUR=3                nightly scan; MS_SCAN=0 turns off scheduled scans
MS_SCAN_WORKERS=4             files at once;  MS_GPU=0 means CPU only
PS_PATH_MAP="//nas/home/=/mnt/nas-homes/user/"   paths in an old Windows database → paths here
MS_PROTECTED=protected.txt
MS_IMPORT_DIR=/photos/Почта   where POST /api/import puts photos from emails (<year>/<date> <sender>/)
MS_IMPORT_TOKEN=...           its token (Authorization: Bearer ...); without both, import is off
```

```
mediasorter-web              server (default)
mediasorter-web nightly      scan and everything after it, now
mediasorter-web cluster | tag | stacks | score   single steps
mediasorter-web models       download models to MS_MODELS
```

## Build

- Server: `web/build.sh` (Node for the UI, Go with cgo for ONNX Runtime) or `docker compose build`.
- App: `desktop/build-windows.sh` (builds on Linux with mingw-w64), `build-linux.sh` (WebKitGTK 4.1),
  `build-macos.sh` (on a Mac). Releases for three systems: GitHub Actions `.github/workflows/desktop.yml` on a `v*` tag.
  ONNX Runtime 1.24.4 ships with the app (the DirectML build on Windows); AI models and ffmpeg download
  on first launch into the app's data folder.

## Tests

- `go test ./...` in `web/`: deleting/Ctrl+Z, collections, people (on temporary databases).
- Match with the reference pipeline (`vision/parity_test.go`, `scan/parity_test.go`): reference results
  on ~100 real files (JPEG, HEIC, PNG, WebP, GIF, DNG, video),
  `MS_PARITY=folder MS_MODELS=... MS_ORT=... go test -run Parity`. Verified: tokens 143/143, face vectors
  cos ≥ 0.989 with no missed faces, previews byte for byte as in OpenCV, scenes 99.98%, stacks and copies 100%,
  people 99.5% unchanged.
- Clustering was checked on LFW (13k labeled celebrity photos): recall 98.9% (a person's faces in their
  main cluster), precision 99.76%.
- Never delete anything in the live archive during tests, only on copies.
