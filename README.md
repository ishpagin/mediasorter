<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-readme-dark.svg">
  <img src="docs/logo-readme-light.svg" alt="Mediasorter" width="420">
</picture>

**English** · [Русский](README.ru.md)

**Stop sorting photos. Go live.**

Mediasorter sorts your home photo and video archive by people and scenes, stacks the duplicates
and finds any shot from a description. From folders, a NAS or Google Drive. The AI runs on your computer: your photos
don't go to us or anyone else.

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-0078D6?logo=windows&logoColor=white)
![macOS](https://img.shields.io/badge/macOS-supported-000000?logo=apple&logoColor=white)
![Linux](https://img.shields.io/badge/Linux-supported-FCC624?logo=linux&logoColor=black)
![Docker](https://img.shields.io/badge/Docker-one--click-2496ED?logo=docker&logoColor=white)
![NVIDIA](https://img.shields.io/badge/GPU-optional-76B900?logo=nvidia&logoColor=white)
![Google Drive](https://img.shields.io/badge/Google%20Drive-read--only-4285F4?logo=googledrive&logoColor=white)
![Local AI](https://img.shields.io/badge/AI-on%20your%20computer-success)
![License](https://img.shields.io/badge/license-PolyForm%20Noncommercial-lightgrey)

[Website](https://mediasorter.shpagin.dev) · [Features](#-features) · [Get started](#get-started) · [Desktop app](#desktop-app) · [How to use](#how-to-use) · [FAQ](#faq) · [Optional: NAS server](#optional-run-it-on-a-nas)

</div>

## ✨ Features

| | |
|---|---|
| 👥 **Finds people for you** | Finds faces and groups them by person on its own, no sample photos needed. Name someone once, and all their photos and videos from every year are on one page. On the public LFW dataset, grouping finds 98.9% of a person's shots and gets 0.2% wrong. |
| 🏷️ **32 scenes** | Sea, mountains, sunset, food, cats, kids, documents, receipts, screenshots, memes. No tagging needed. |
| 🔎 **Search in plain words** | "Cake with candles", "passport", "cat on the sofa". In English or Russian. You can turn on speech recognition: then the spoken text shows under each video, and search finds where something was said. |
| 🧹 **Stacks and copies** | Series and duplicates sit in a stack, and the app rates sharpness, faces and exposure. One button keeps the best shot. Finds copies even when they were forwarded, downscaled, HEIC next to JPEG or RAW next to JPEG in different folders. |
| 📥 **Collections** | Photos for Grandma: pick them, pack a ZIP, send, and one button removes them from the archive. Or sort by person: each file goes into the collections of everyone in it. |
| ↩️ **Nothing gets lost** | Deletes without asking twice, but **Ctrl+Z** undoes several steps in a row, and deleted files wait in quarantine until you empty it yourself. The app never changes your originals unless you tell it to. |
| 🎬 **Photos and video** | JPEG, HEIC, PNG, WebP, RAW (CR3, CR2, NEF, ARW, DNG), MP4, MOV, MKV, AVI and more. Finds faces in videos frame by frame. Takes dates from EXIF and works out where a shot was taken from GPS, offline. |
| 🔒 **Your photos don't go to us or anyone else** | Faces, scenes and search are computed on your computer. We have no server, no accounts and no stats. The internet is needed once to download the AI models, and then to read Google Drive. |
| ☁️ **Google Drive** | Add folders from your Drive next to your regular ones. The app downloads the photos to your computer, scans them and deletes them, and keeps the originals you open in a cache. Drive access is read-only: the app can't move or delete files there. |
| 🖱️ **Desktop app for Windows, macOS, Linux** | Download it, pick your folders (your own or on a NAS), done: no Python, Docker or setup. Finds your GPU on its own: on Windows any GPU, on a Mac the built-in one, on Linux NVIDIA. Or put the server on a NAS and connect to it with the app from any computer at home. |

## Get started

1. **Download** the file for your system from [Releases](https://github.com/ishpagin/mediasorter/releases/latest) or from the [website](https://mediasorter.shpagin.dev).
2. **Add folders** with photos, or Google Drive.
3. **Click "Начать" (Start).**

This is all most people need. Everything below is optional.

## Desktop app

The easiest way: photos are sorted right on this computer.

**1. Download** the file for your system from [Releases](https://github.com/ishpagin/mediasorter/releases/latest)
or from the [website](https://mediasorter.shpagin.dev):

| System | File | How to run |
|---|---|---|
| Windows 10 and 11 | `Mediasorter-windows-x64.zip` | Unzip and run `Mediasorter.exe`. If Windows says "Windows protected your PC", click "More info", then "Run anyway". It warns you because the app has no paid signature. |
| macOS (Apple Silicon) | `Mediasorter-macos-arm64.zip` | Unzip and drag `Mediasorter` to Applications. The first time, macOS won't let you open it: go to System Settings, Privacy & Security and click "Open Anyway". |
| Linux | `Mediasorter-linux-x64.tar.gz` | Unpack and run `./mediasorter`. To add it to the menu, run `./install.sh`. Needs WebKitGTK 4.1: `sudo apt install libwebkit2gtk-4.1-0`. |

The app's interface is in Russian for now, so below the Russian labels come with their meaning in parentheses.

**2. Pick "На этом компьютере" (On this computer)** and add folders with photos and videos, subfolders come along. A
folder on a NAS works too: on Windows pick it under Network or a mapped drive, on a Mac connect the NAS in Finder
first. The "Google Drive" button adds folders from Drive: sign in to Google, and if it says the app isn't verified,
click "Advanced" and continue.

**3. Click "Начать" (Start).** The first time, the app downloads its AI models, about 2 GB. Then the scan starts:
people, scenes and stacks show up as it goes. With a GPU, 20,000 files take about an hour. On Linux with NVIDIA
the app also downloads CUDA once, about 1.5 GB; without it the CPU would take several times longer.
The app looks for new photos on its own at launch, if more than 12 hours have passed since last time, and when you
click "Обновить архив" (Refresh archive).

On disk you need about 5 GB for the AI models and the database with previews, about 8 GB on Linux with NVIDIA.
Where things live is [below](#where-things-live).

### System requirements

<details>
<summary>Show the table and scan times</summary>

| | Windows | macOS | Linux |
|---|---|---|---|
| System | 10 (1903 or newer) or 11, 64-bit | 11 Big Sur or newer | x64, glibc 2.34 and WebKitGTK 4.1: Ubuntu 22.04, Debian 12, Fedora 36 or newer |
| CPU | 64-bit, 4 cores, 8 is better | Apple M1 or newer, won't run on Intel | 64-bit, 4 cores, 8 is better |
| Memory | Runs with 8 GB, but slowly. 16 GB is fine | Runs with 8 GB, but slowly. 16 GB is fine | 8 GB is enough if you close the browser during the scan. 16 GB is fine |
| GPU | Not needed. Any GPU with DirectX 12 speeds it up | Built-in, used automatically | Not needed. NVIDIA with driver 525 or newer speeds it up, CUDA (1.5 GB) downloads on its own |
| Disk | 5 GB | 5 GB | 5 GB, 8 GB with NVIDIA |

During the first scan the AI models take 5-6 GB of **free** memory. The system and the browser eat 3-4 GB on
their own, so on an 8 GB machine the scan goes through swap and runs several times slower. After that the app
scans only new files, and search and browsing are fast on any computer.

Measured on 1,000 files from a real archive (861 JPEG, 77 HEIC, 12 PNG, 50 videos, 3.4 GB total), MacBook Pro M3 Max:

| How | Time | Peak memory |
|---|---|---|
| CPU, 7 scan threads | 6.3 min | 5.9 GB |
| CPU, 2 scan threads | 6.4 min | 5.0 GB |
| GPU (CoreML), 7 threads | 7.5 min | 7.3 GB |

So a Mac like this sorts 20,000 files in 2-2.5 hours. 1,000 files take 45-65 minutes of CPU time, which gives
an estimate for a regular 4-core laptop: 20-30 minutes per 1,000 files, so one night for 20,000.
Video takes longer than photos, so an archive with lots of video takes more.

</details>

## How to use

- **Люди (People):** everyone the app found. Name the people you know right on their card. If one person got split in two, merge them.
- **Поиск (Search):** by description in English or Russian: "sunset at sea", "passport", "cat on the sofa".
- **Стопки похожих (Similar stacks)** and **Копии (Copies):** one button keeps the best shot of a series or one copy of the duplicates.
- **Подборки (Collections):** gather photos for someone. The switch on the left: "Перемещать" (Move: the file leaves the archive) or
  "Копировать" (Copy: the original stays). A finished collection can be packed into a ZIP.
- **Deleting:** the **Delete** key or 🗑, no questions asked. **Ctrl+Z** brings it back, press it several times to
  undo several steps.
- **Обновить архив** (on the left): find new and changed files right now. In the app, "Папки и подключение" (Folders and connection) is there too.

## FAQ

- **App: change folders or connect to a server.** "Папки и подключение" on the left, or the "Mediasorter" menu,
  "Подключение" (Connection) (Ctrl+K).
- **Server: stop it.** `docker compose down` in the Mediasorter folder, or Stop in Docker Desktop. To start it again:
  `start.bat`, `start.command` or `./start.sh`.
- **Server: update it.** Download the new ZIP, move `.env`, `data/` and `collections/` into it and run it again.
- **Server: what is it doing right now.** `docker compose logs -f`.
- **Port 8501 is taken** (server): change `PORT=` in `.env`.
- **Wrong folder** (server): `change-folder.bat`, `change-folder.command` or `./start.sh --change`. To start
  from scratch, delete the `data/` folder first.

## Optional: run it on a NAS

Only if your photos live on a NAS and you want them sorted around the clock without a laptop on. The desktop app
already reads NAS folders.

### Server on a NAS or home computer (Docker)

<details>
<summary>Show the setup steps</summary>

Good if your archive sits on a NAS and you want it sorted around the clock without keeping a laptop on. The server
runs in Docker, and you open it in a browser or from the app, via "Сервер в сети" (Server on the network).

**1. Install Docker.** Windows and macOS: [Docker Desktop](https://www.docker.com/products/docker-desktop/), wait
for "Engine running". Linux and NAS: [Docker Engine](https://docs.docker.com/engine/install/), for an NVIDIA GPU
also [nvidia-container-toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html).

**2. Download Mediasorter:** the green **Code** button, then **Download ZIP** at the top of this page. Unzip it anywhere.

**3. Run it:**

| System | How to run | Change the photo folder |
|---|---|---|
| Windows | double-click **`start.bat`** | `change-folder.bat` |
| macOS | double-click **`start.command`**. If the Mac won't open it: System Settings, Privacy & Security, "Open Anyway" | `change-folder.command` |
| Linux | in a terminal in this folder: `./start.sh` | `./start.sh --change` |

The first time, a window opens to pick the photo folder. You can pick a NAS network folder right there, and
Mediasorter will ask for the login and password. The first launch takes 10-30 minutes: it downloads about 3 GB, the
app and the AI models. Then a browser opens on its own at **http://localhost:8501**. The server picks up an NVIDIA
GPU on its own and picks up new photos every night.

**Connect to the server from another computer:** in `docker-compose.yml` replace `127.0.0.1:` with the server's
address on your home network and restart. Then in the app pick "Сервер в сети" and enter `http://server-address:8501`,
or just open that address in a browser. There is no password, so **never open this port to the internet** with port
forwarding on your router. From outside, connect only through a VPN.

</details>

### Photos on a NAS (network storage)

<details>
<summary>Show how to connect the NAS to the server</summary>

For the Docker server:

- **Windows:** in the folder picker, pick a folder on the NAS: under Network or a mapped drive, for example `Z:`.
  Mediasorter will ask for the NAS login and password and connect to it over SMB.
- **macOS:** connect the NAS in Finder (Go, Connect to Server, `smb://NAS-address`) and pick the folder
  in the picker, it will be under `/Volumes/...`. After the Mac restarts, connect the NAS again.
- **Linux:** mount the NAS in the system, for example with a line in `/etc/fstab`, and pick the folder from `/mnt/...`.
- **By hand, on any system:** fill in three lines in `.env`, and Mediasorter mounts the network folder over SMB itself:
  ```
  NAS_SHARE=//192.168.1.10/photo
  NAS_USER=ivan
  NAS_PASSWORD=secret
  ```
  `NAS_SHARE` is the NAS address and the share name, a subfolder is fine too: `//192.168.1.10/home/Photos`.
  The password is stored only in `.env` on your computer, and it must not contain commas.
  After editing `.env`, run `start.bat`, `start.command` or `./start.sh` again.

</details>

## Where things live

<details>
<summary>Show the database, deleted files and collections folders</summary>

| | Desktop app | Server (Docker) |
|---|---|---|
| Database: people, names, collections | Windows: `%LOCALAPPDATA%\Mediasorter`, macOS: `~/Library/Caches/Mediasorter`, Linux: `~/.cache/mediasorter` | `data/` |
| Deleted files | `_photosorter_deleted` inside the photo folder you picked | `data/_photosorter_deleted` |
| Collections | `Pictures/Photosorter` in your home folder, you can change it on the "Подборки" page | `collections/` |

**Don't delete** the database if you want to keep names and collections. To really free up space after a cleanup,
delete the `_photosorter_deleted` folders yourself.

</details>

## For developers

<details>
<summary>Show the code, build and model notes</summary>

How it all works (scanning, grouping, database, commands, build): [docs/DETAILS.md](docs/DETAILS.md).
The code is in [web/](web/) (Go and Vue), the desktop build in [desktop/](desktop/), releases for three systems in
[.github/workflows/desktop.yml](.github/workflows/desktop.yml) on a `v*` tag.

Models: InsightFace buffalo_l for faces (weights for non-commercial use only) and SigLIP2 for scenes
and search. Shot locations come from the [GeoNames](https://www.geonames.org/) city table (CC BY 4.0).

</details>

## 🧠 Under the hood

<details>
<summary>Show the models and the stack</summary>

Faces: [InsightFace](https://github.com/deepinsight/insightface) (SCRFD and ArcFace), grouped with Chinese Whispers.
Scenes and search: [SigLIP 2](https://huggingface.co/immich-app/ViT-B-16-SigLIP2__webli). Speech in video, if you turn it on:
[GigaAM v3](https://github.com/salute-developers/GigaAM) (ONNX from [onnx-asr](https://github.com/istupakov/onnx-asr)). All of it is one Go program:
[ONNX Runtime](https://onnxruntime.ai/) (DirectML, CoreML, CUDA or CPU), ffmpeg for video, SQLite.
The UI is Vue 3 and [shadcn-vue](https://www.shadcn-vue.com/), the app window is [Wails](https://wails.io/).
Details in [docs/DETAILS.md](docs/DETAILS.md).

</details>

## License

Free for personal use: install it at home, change it as you like, share it with friends. Selling the app or building
a paid product or service on it is not allowed. License: [PolyForm Noncommercial 1.0.0](LICENSE). For commercial
use, contact the author.
