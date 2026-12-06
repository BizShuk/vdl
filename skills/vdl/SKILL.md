---
name: vdl
description: Use when downloading video or audio from a URL with the `vdl` CLI (video-downloader) — YouTube, Instagram, TikTok, Twitter/X, Facebook, Reddit, Vimeo, Bilibili or any yt-dlp-supported site — choosing mp3 vs mp4, picking a quality tier, passing browser cookies for login-gated posts, piping the saved file path to another tool, browsing past downloads, or identifying song names from audio/video files (`vdl music-recognition`). Triggers on "下載這個影片", "抓音檔", "轉 mp3", "download this video", "save this reel", "辨識歌名", "找歌名", "music-recognition", "vdl".
---

# vdl (video-downloader)

`vdl` 把一個或多個影片 URL 下載成 `mp3` 或 `mp4`, 也提供 `music-recognition` 子命令以分層方式辨識本機音訊/影片檔的歌名. 平台由 URL 自動判斷, `yt-dlp` 負責抓串流, `ffmpeg` 負責合併與轉檔.

## 前置需求

```bash
brew install yt-dlp ffmpeg              # 下載與 ID3 讀取必備
brew install chromaprint                # music-recognition AcoustID 指紋 (fpcalc) 必備
which vdl || (cd <vdl repo> && pnpm run install)   # 安裝 vdl 本身 (go install)
```

## 基本用法

```bash
vdl [flags] <url>...                    # 自動判斷平台下載
vdl <platform> [flags] <url>...         # 明確指定平台下載
vdl music-recognition [flags] <path>... # 辨識歌名 (支援多檔案與資料夾)
```

| Flag | 預設 | 意義 |
| --- | --- | --- |
| `-type` / `--type` / `-t` | `mp3` | 輸出格式 `mp3` 或 `mp4` |
| `-qtype` / `--qtype` / `-q` | `3` | 品質等級 `1` (最低) ~ `5` (最高) |
| `-cookies-from` / `--cookies-from` | — | 從瀏覽器讀 cookies (`chrome`, `firefox`, `safari` ...) |

注意: 預設是 `mp3`. 使用者要「影片」時務必加 `-t mp4`.

## 品質等級

| `-q` | mp4 最高解析度 | mp3 位元率 |
| --- | --- | --- |
| 1 | 360p | 64 kbps |
| 2 | 480p | 128 kbps |
| 3 | 720p | 192 kbps |
| 4 | 1080p | 256 kbps |
| 5 | 不設上限 (best) | 320 kbps |

## 平台子命令

| 子命令 (alias) | 平台 | 認證 |
| --- | --- | --- |
| `youtube` (`yt`) | YouTube | — |
| `instagram` (`ig`) | Instagram | 建議 cookies |
| `tiktok` | TikTok | — |
| `twitter` (`x`) | Twitter / X | — |
| `facebook` (`fb`) | Facebook | 建議 cookies |
| `bilibili` (`bili`) | Bilibili | — |

Reddit, Vimeo 與其他 yt-dlp 支援的網站走自動判斷 (generic), 沒有專屬子命令.

## 其他命令

| 命令 | 用途 |
| --- | --- |
| `vdl config` | 印出設定目錄 (`~/.config/vdl`) |
| `vdl monitor` (`vdl m`) | 互動式 TUI, 瀏覽已下載檔案 |
| `vdl music-recognition` (`vdl mr`) | 辨識音訊/影片歌名 (ID3 -> AcoustID/MusicBrainz -> 選用商業 API) |

## 歌名辨識 (`music-recognition`)

依成本由低到高分層辨識, 支援多檔案與資料夾輸入, 最後於 stdout 列出 `original -> new (by method)`:

1. **ID3 / 容器標籤 (`ffprobe`)**: `$0`, 本機直接讀取內嵌曲名與歌手.
2. **AcoustID + MusicBrainz (`fpcalc`)**: `$0`, 開源音訊指紋比對, 需設定 `ACOUSTID_API_KEY`, 全程受全局 QPS 限制 (`--qps`, 預設 `2`).
3. **商業指紋 API (`AudD` / `ACRCloud`)**: 預設關閉, **只有加上 `--api` 才會呼叫**, 適合前兩層認不出的冷門或華語老歌.

| Flag | 預設 | 意義 |
| --- | --- | --- |
| `--api` | `false` | 啟用第三層商業指紋 API fallback (AudD / ACRCloud) |
| `--api-provider` | `auto` | 指定商業 API (`auto`, `audd`, `acrcloud`) |
| `--acoustid-key` | — | AcoustID API key (未傳時讀 `ACOUSTID_API_KEY`) |
| `--qps` | `2` | 外部辨識 API 的全局每秒請求上限 (global QPS) |

API key 可透過環境變數或寫入 `~/.config/vdl/.env`:

- `ACOUSTID_API_KEY` (第二層 AcoustID 必備)
- `AUDD_API_TOKEN` (使用 `--api` 且選 AudD 時)
- `ACRCLOUD_HOST`, `ACRCLOUD_ACCESS_KEY`, `ACRCLOUD_ACCESS_SECRET` (使用 `--api` 且選 ACRCloud 時)

```bash
vdl music-recognition song1.mp3 song2.mp3            # 預設: ID3 -> AcoustID/MusicBrainz
vdl mr ~/.config/vdl/data                            # 批次掃描整個資料夾
vdl mr --qps 1 --api unknown1.mp3 unknown2.mp3       # 限制全局 1 QPS, 認不出時打商業 API
```

## 輸出契約

- 下載檔案固定存到 `~/.config/vdl/data`, 沒有輸出目錄旗標; 需要別處就在下載後 `mv`.
- 下載成功時 stdout `只有檔案路徑`, 每個 URL 一行; 進度, banner 與錯誤都在 stderr.
- `music-recognition` 成功時 stdout 列出 `original -> new (by method)`, 進度與警告走 stderr.
- 多個 URL 套用同一組設定. Playlist URL 只下載 URL 指向的那一支影片.

```bash
open "$(vdl -t mp4 https://instagram.com/reel/ABC123/)"
path=$(vdl -q 5 https://youtu.be/VIDEO_ID) && mv "$path" ~/Music/
```

## 範例

```bash
vdl https://youtu.be/VIDEO_ID                          # 192 kbps mp3
vdl -t mp4 -q 5 https://youtu.be/VIDEO_ID              # 最佳畫質 mp4
vdl ig -t mp4 https://instagram.com/reel/ABC/          # Instagram Reel
vdl -t mp4 https://x.com/user/status/123               # X 影片
vdl -t mp4 -cookies-from chrome https://facebook.com/watch/?v=123
vdl -t mp4 URL1 URL2 URL3                              # 批次
vdl mr --api ~/Music/untagged/                         # 批次辨識歌名
```

## 疑難排解

| 現象 | 處置 |
| --- | --- |
| 找不到 `yt-dlp` / `ffmpeg` / `ffprobe` | `brew install yt-dlp ffmpeg` |
| 找不到 `fpcalc` | `brew install chromaprint` |
| `ACOUSTID_API_KEY not set` | 申請免費 AcoustID API key 並設定 env 或寫入 `~/.config/vdl/.env` |
| Instagram / Facebook 要求登入或回空結果 | 加 `-cookies-from <browser>`, 用已登入的瀏覽器 |
| 某平台突然全部失敗 | 多半是 `yt-dlp` 過舊: `brew upgrade yt-dlp` |
| 拿到 mp3 但要影片 | 補 `-t mp4` |
