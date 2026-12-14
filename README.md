# vdl (video-downloader)

General-purpose CLI that downloads a video URL from **any supported platform**
as **mp3** or **mp4** at a numbered quality tier. It is a thin wrapper: `yt-dlp`
fetches the streams and `ffmpeg` performs muxing and transcoding. The platform
is auto-detected from the URL, or can be explicitly dispatched via platform subcommands.

## Supported Platforms

| Platform    | Subcommand   | URL Examples                               | Auth           |
| ----------- | ------------ | ------------------------------------------ | -------------- |
| YouTube     | `youtube`    | `youtube.com`, `youtu.be`                  | —              |
| Instagram   | `instagram`  | `instagram.com/reel/...`, `.../p/...`      | cookies (advisory) |
| TikTok      | `tiktok`     | `tiktok.com/@user/video/...`               | —              |
| Twitter / X | `twitter`    | `twitter.com`, `x.com`                     | —              |
| Facebook    | `facebook`   | `facebook.com/watch/...`, `fb.watch/...`   | cookies (advisory) |
| Reddit      | (generic)    | `reddit.com`, `v.redd.it`                  | —              |
| Vimeo       | (generic)    | `vimeo.com/...`                            | —              |
| Bilibili    | `bilibili`   | `bilibili.com/video/...`, `b23.tv/...`     | —              |
| Generic     | (fallback)   | any other yt-dlp-supported site            | —              |

## Usage

```bash
# 直接下載（自動辨識來源平台）
vdl [flags] <url>...

# 或透過平台子命令
vdl <platform> [flags] <url>...

# download 的 alias 是 fetch (根命令與各平台子命令)
vdl fetch [flags] <url>...
vdl <platform> fetch [flags] <url>...

# 工具命令
vdl config
vdl monitor    # alias: vdl m
```

### Commands

| Command                      | Meaning                                                                |
| ---------------------------- | ---------------------------------------------------------------------- |
| `config`                     | show config folder path                                                |
| `monitor` (`m`)              | interactive TUI to browse downloaded files                             |
| `music-recognition` (`mr`)   | identify song names from audio/video files (ID3 -> AcoustID -> `--api`) |
| `youtube` (`yt`)             | download from YouTube, `youtube upload` to upload, or `youtube modify` to edit metadata |
| `instagram` (`ig`)    | download from Instagram                      |
| `tiktok`              | download from TikTok                         |
| `twitter` (`x`)       | download from Twitter/X                      |
| `facebook` (`fb`)     | download from Facebook                       |
| `bilibili` (`bili`)   | download from Bilibili                       |
| `download` (`fetch`)  | same as a bare URL; also `vdl <platform> fetch` |

### Flags

| Flag (POSIX / Long / Short)   | Default | Meaning                                              |
| ----------------------------- | ------- | ---------------------------------------------------- |
| `-type` / `--type` / `-t`     | `mp3`   | output format: `mp3` or `mp4`                        |
| `-qtype` / `--qtype` / `-q`   | `3`     | quality tier `1` (lowest) to `5` (highest)           |
| `-cookies-from` / `--cookies-from` | —  | browser to read cookies from (chrome, firefox, etc.) |
| `-cookies` / `--cookies` | — | Netscape cookie file (alternative to `-cookies-from`; the two cannot be combined) |
| `-sleep-requests` / `--sleep-requests` | `0` (Instagram `1` when unset) | seconds between yt-dlp extractor requests |
| `-output` / `--output` / `-o` | `~/Downloads` | download directory                             |

The output directory is created if absent. `vdl monitor` lists the mp3/mp4 files
in the same default directory, and also accepts `-o`.

Multiple URLs may be passed; each is downloaded with the same settings.
Playlist URLs download only the single referenced video.

## Quality Tiers

| `-qtype` | `-type mp4` (max resolution) | `-type mp3` (audio bitrate) |
| -------- | ---------------------------- | --------------------------- |
| 1        | 360p                         | 64 kbps                     |
| 2        | 480p                         | 128 kbps                    |
| 3        | 720p                         | 192 kbps                    |
| 4        | 1080p                        | 256 kbps                    |
| 5        | best available (uncapped)    | 320 kbps                    |

Instagram leaves `-qtype` unset at tier `5` (best). Other platforms stay at `3`. Pass `-q` to override.

## Examples

```bash
# YouTube
vdl https://youtu.be/VIDEO_ID                              # 192 kbps mp3
vdl -type mp4 -qtype 5 https://youtu.be/VIDEO_ID           # best quality mp4
vdl youtube -t mp4 -q 5 https://youtu.be/VIDEO_ID          # via platform subcommand

# Instagram Reel
vdl -type mp4 https://instagram.com/reel/ABC123/           # auto-detected
vdl instagram -t mp4 -q 5 https://instagram.com/reel/ABC/  # via instagram subcommand

# TikTok & Twitter
vdl -type mp4 https://tiktok.com/@user/video/123
vdl -type mp4 https://x.com/user/status/123

# Custom output directory
vdl -o ~/Music https://youtu.be/VIDEO_ID

# Explicit cookie browser override, or a cookie file
vdl -cookies-from firefox https://instagram.com/reel/ABC123/
vdl -cookies ~/cookies.txt --sleep-requests 2 https://instagram.com/reel/ABC123/

# YouTube Upload / Modify
vdl youtube upload --short --title "My Short" --publish-at "2026-12-20 18:00" clip.mp4
vdl yt upload --title "Demo" --tags "go,cli" --thumbnail cover.png --privacy unlisted video.mp4
vdl youtube modify --title "Updated Title" --privacy public dQw4w9WgXcQ

# Config, Monitor, and Music Recognition
vdl config                                                  # prints ~/.config/vdl
vdl m                                                       # interactive TUI
vdl music-recognition song1.mp3 song2.mp3                   # ID3 + AcoustID ($0)
vdl music-recognition --api ~/Downloads                     # also fallback to AudD / ACRCloud
```

## YouTube Upload (`youtube upload`)

Uploads a local video file or Short via YouTube Data API v3 (`videos.insert` + optional `thumbnails.set`), printing only the resulting YouTube URL to stdout.

- OAuth 2.0 credentials default to `~/.config/vdl/secrets/youtube_client_secret.json` (or `VDL_YOUTUBE_CLIENT_SECRET` / `--client-secret`).
- Cached OAuth token defaults to `~/.config/vdl/secrets/youtube_token.json` (or `VDL_YOUTUBE_TOKEN_FILE` / `--token-file`).

| Flag | Default | Meaning |
| --- | --- | --- |
| `--short` | `false` | upload as YouTube Short (appends `#Shorts` and checks vertical/square `<= 180s` via `ffprobe`) |
| `--title` | filename | video title (max 100 chars) |
| `-d` / `--description` | — | video description (or use `--description-file`) |
| `--tags` | — | comma-separated or repeated keyword tags |
| `--category` | `22` | YouTube category ID (`22` = People & Blogs) |
| `--language` / `--audio-language` | — | BCP-47 default snippet / audio language |
| `-p` / `--privacy` | `private` | `private`, `unlisted`, or `public` |
| `--publish-at` | — | scheduled publish time (RFC 3339 or `YYYY-MM-DD HH:MM` local; requires `private`) |
| `--made-for-kids` / `--synthetic-media` | `false` | COPPA & altered/synthetic media declarations |
| `--embeddable` / `--public-stats` / `--notify-subscribers` | `true` | embed, public stats, and subscriber notification toggles |
| `--license` | `youtube` | `youtube` or `creativeCommon` |
| `--thumbnail` | — | custom thumbnail image (`.jpg`, `.png`, `.gif`, `.bmp`) |
| `--auth-only` / `--dry-run` | `false` | complete OAuth login or print payload JSON without uploading |

## YouTube Modify (`youtube modify`)

Updates metadata, privacy, schedule, or thumbnail for an existing video or Short via YouTube Data API v3 (`videos.list` + `videos.update` + optional `thumbnails.set`), printing only the canonical YouTube URL to stdout.

- Accepts a bare video ID (`dQw4w9WgXcQ`) or any YouTube URL (`watch`, `youtu.be`, `shorts`, `embed`, `live`).
- Only passed flags are modified; omitted fields stay unchanged on YouTube. Pass `""` to clear `--description`, `--tags`, `--language`, `--audio-language`, or `--publish-at`.
- Supports `--title`, `-d`/`--description`, `--description-file`, `--tags`, `--category`, `--language`, `--audio-language`, `-p`/`--privacy`, `--publish-at`, `--made-for-kids`, `--synthetic-media`, `--embeddable`, `--public-stats`, `--license`, `--thumbnail`, `--client-secret`, `--token-file`, `--auth-only`, and `--dry-run`.

## Music Recognition (`music-recognition`)

Identifies song names across multiple files or directories in cost order:

1. **ID3 / Container Tag** (`ffprobe`): `$0`, local metadata read.
2. **AcoustID + MusicBrainz** (`fpcalc` via `brew install chromaprint`): `$0`, open-source audio fingerprint lookup under a global QPS limit (`--qps`, default `2`).
3. **Commercial Fingerprint API** (`AudD` / `ACRCloud`): only called when `--api` is passed.

Output lists `original -> new (by method)` to stdout.

| Flag | Default | Meaning |
| --- | --- | --- |
| `--api` | `false` | enable commercial API fallback (AudD / ACRCloud) |
| `--api-provider` | `auto` | `auto`, `audd`, or `acrcloud` |
| `--acoustid-key` | — | AcoustID API key (or `ACOUSTID_API_KEY`) |
| `--qps` | `2` | global max requests/sec across external APIs |

API keys can be set via environment variables or `~/.config/vdl/.env`:
`ACOUSTID_API_KEY`, `AUDD_API_TOKEN`, `ACRCLOUD_HOST`, `ACRCLOUD_ACCESS_KEY`, `ACRCLOUD_ACCESS_SECRET`.

## Output Contract

On success **stdout carries only the resulting file path**, one line per URL,
so it composes with other tools:

```bash
open "$(vdl -type mp4 https://instagram.com/reel/ABC123/)"
```

Download progress, the per-URL banner, and all errors go to stderr.

## Requirements

`yt-dlp` and `ffmpeg` (`ffprobe`) must be on `PATH`; `fpcalc` (`chromaprint`) is
required when `music-recognition` falls back to AcoustID fingerprinting.

```bash
brew install yt-dlp ffmpeg chromaprint
go install github.com/bizshuk/vdl@latest
```
