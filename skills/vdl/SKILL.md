---
name: vdl
description: Use when downloading video or audio from a URL with the `vdl` CLI (video-downloader) — YouTube, Instagram, TikTok, Twitter/X, Facebook, Reddit, Vimeo, Bilibili or any yt-dlp-supported site — choosing mp3 vs mp4, picking a quality tier, passing browser cookies for login-gated posts, piping the saved file path to another tool, or browsing past downloads. Triggers on "下載這個影片", "抓音檔", "轉 mp3", "download this video", "save this reel", "vdl".
---

# vdl (video-downloader)

`vdl` 把一個或多個影片 URL 下載成 `mp3` 或 `mp4`. 平台由 URL 自動判斷, `yt-dlp` 負責抓串流, `ffmpeg` 負責合併與轉檔.

## 前置需求

```bash
brew install yt-dlp ffmpeg     # 兩者必須在 PATH, 下載前會先檢查
which vdl || (cd <vdl repo> && pnpm run install)   # 安裝 vdl 本身 (go install)
```

## 基本用法

```bash
vdl [flags] <url>...              # 自動判斷平台
vdl <platform> [flags] <url>...   # 明確指定平台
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

## 輸出契約

- 檔案固定存到 `~/.config/vdl/data`, 沒有輸出目錄旗標; 需要別處就在下載後 `mv`.
- 成功時 stdout `只有檔案路徑`, 每個 URL 一行; 進度, banner 與錯誤都在 stderr.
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
```

## 疑難排解

| 現象 | 處置 |
| --- | --- |
| 找不到 `yt-dlp` / `ffmpeg` | `brew install yt-dlp ffmpeg` |
| Instagram / Facebook 要求登入或回空結果 | 加 `-cookies-from <browser>`, 用已登入的瀏覽器 |
| 某平台突然全部失敗 | 多半是 `yt-dlp` 過舊: `brew upgrade yt-dlp` |
| 拿到 mp3 但要影片 | 補 `-t mp4` |
