---
name: vdl
description: Use when downloading video or audio from a URL with the `vdl` CLI (video-downloader) — YouTube, Instagram, TikTok, Twitter/X, Facebook, Reddit, Vimeo, Bilibili or any yt-dlp-supported site — browsing past downloads, identifying song names (`vdl music-recognition`), or generating project metadata and uploading videos or Shorts to YouTube (`vdl youtube upload` / `vdl yt upload`). Triggers on "下載這個影片", "抓音檔", "轉 mp3", "download this video", "save this reel", "辨識歌名", "找歌名", "music-recognition", "上傳 YouTube", "上傳 Shorts", "發佈影片", "排程上架", "youtube upload", "vdl yt upload", "vdl".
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
vdl fetch [flags] <url>...              # download 的 alias, 行為相同
vdl <platform> [flags] <url>...         # 明確指定平台下載
vdl <platform> fetch [flags] <url>...   # 平台 download 的 alias
vdl youtube upload [flags] <video-file> # 上傳影片或 Shorts 至 YouTube
vdl music-recognition [flags] <path>... # 辨識歌名 (支援多檔案與資料夾)
```

| Flag | 預設 | 意義 |
| --- | --- | --- |
| `-type` / `--type` / `-t` | `mp3` | 輸出格式 `mp3` 或 `mp4` |
| `-qtype` / `--qtype` / `-q` | `3` | 品質等級 `1` (最低) ~ `5` (最高) |
| `-cookies-from` / `--cookies-from` | — | 從瀏覽器讀 cookies (`chrome`, `firefox`, `safari` ...) |
| `-cookies` / `--cookies` | — | Netscape cookie 檔, 與 `-cookies-from` 互斥 |
| `-sleep-requests` / `--sleep-requests` | `0` (Instagram 未指定時 `1`) | yt-dlp 兩次 extractor 請求之間的秒數 |
| `-output` / `--output` / `-o` | `~/Downloads` | 下載目錄, 不存在會自動建立 |

注意: 預設是 `mp3`. 使用者要「影片」時務必加 `-t mp4`.

## 品質等級

| `-q` | mp4 最高解析度 | mp3 位元率 |
| --- | --- | --- |
| 1 | 360p | 64 kbps |
| 2 | 480p | 128 kbps |
| 3 | 720p | 192 kbps |
| 4 | 1080p | 256 kbps |
| 5 | 不設上限 (best) | 320 kbps |

Instagram 未帶 `-q` 時用等級 `5`. 其他平台維持 `3`.

## 平台子命令

| 子命令 (alias) | 平台 | 認證 |
| --- | --- | --- |
| `youtube` (`yt`) | YouTube | 下載免認證; `youtube upload` 需 OAuth 2.0 |
| `instagram` (`ig`) | Instagram | 建議 cookies |
| `tiktok` | TikTok | — |
| `twitter` (`x`) | Twitter / X | — |
| `facebook` (`fb`) | Facebook | 建議 cookies |
| `bilibili` (`bili`) | Bilibili | — |

Reddit, Vimeo 與其他 yt-dlp 支援的網站走自動判斷 (generic), 沒有專屬子命令.

## 其他命令

| 命令 | 用途 |
| --- | --- |
| `vdl download` (`vdl fetch`) | 與直接給 URL 相同; `vdl <platform> fetch` 亦同 |
| `vdl config` | 印出設定目錄 (`~/.config/vdl`) |
| `vdl monitor` (`vdl m`) | 互動式 TUI, 瀏覽 `~/Downloads` (或 `-o <dir>`) 內的 mp3/mp4 |
| `vdl music-recognition` (`vdl mr`) | 辨識音訊/影片歌名 (ID3 -> AcoustID/MusicBrainz -> 選用商業 API) |

## YouTube 上傳 (`youtube upload`)

透過 YouTube Data API v3 (`videos.insert` + 選用 `thumbnails.set`) 上傳一般影片或 YouTube Shorts, 成功時 stdout 只印出結果網址 (`https://youtu.be/...` 或 `https://youtube.com/shorts/...`).

### 認證與基本用法

- OAuth 2.0 憑證預設讀取 `~/.config/vdl/secrets/youtube_client_secret.json` (或 `VDL_YOUTUBE_CLIENT_SECRET` / `--client-secret`).
- Token 快取於 `~/.config/vdl/secrets/youtube_token.json` (或 `VDL_YOUTUBE_TOKEN_FILE` / `--token-file`), 過期自動續期.
- 第一次使用先執行 `vdl yt upload --auth-only` 完成瀏覽器授權; 上傳前可用 `--dry-run` 驗證參數與輸出 JSON 預覽.

| Flag | 預設 | 意義 |
| --- | --- | --- |
| `--short` | `false` | 上傳為 Short (自動補 `#Shorts` 並以 `ffprobe` 驗證 `width <= height` 且 `<= 180s`) |
| `--title` | 檔名 | 影片標題 (上限 100 字元) |
| `-d` / `--description` | — | 單行或簡短說明 (上限 5000 字元) |
| `--description-file` | — | 從文字檔讀取多行說明 (不可與 `-d` 併用) |
| `--tags` | — | 逗號分隔或重複傳入的關鍵字標籤 |
| `--category` | `22` | YouTube 分類 ID (`22` = People & Blogs, `27` = Education, `28` = Science & Tech) |
| `--language` / `--audio-language` | — | BCP-47 語系代碼 (如 `zh-TW`, `en`) |
| `-p` / `--privacy` | `private` | `private`, `unlisted`, 或 `public` |
| `--publish-at` | — | 排程公開時間 (`RFC 3339` 或 `YYYY-MM-DD HH:MM` 本地時間; 須搭配 `private` 且為未來時間) |
| `--made-for-kids` | `false` | COPPA 兒童內容宣告 (`selfDeclaredMadeForKids`) |
| `--synthetic-media` | `false` | AI 生成或改製媒體宣告 (`containsSyntheticMedia`) |
| `--embeddable` / `--public-stats` / `--notify-subscribers` | `true` | 允許嵌入, 公開統計與通知訂閱者開關 |
| `--license` | `youtube` | `youtube` 或 `creativeCommon` |
| `--thumbnail` | — | 自訂封面圖路徑 (`.jpg`, `.png`, `.gif`, `.bmp`) |
| `--auth-only` / `--dry-run` | `false` | 僅執行 OAuth 授權, 或僅驗證並印出 JSON 預覽 |

```bash
vdl yt upload --auth-only
vdl yt upload --short --title "My Short" --publish-at "2026-12-20 18:00" clip.mp4
vdl yt upload --title "Demo" --tags "go,cli" --description-file ./desc.txt --thumbnail cover.png --privacy unlisted video.mp4
```

### Video Metadata Format

為專案準備上傳資訊時, 一律整理為下列標準 metadata 結構 (每個欄位直接對應 `vdl yt upload` 旗標, 可存為專案內的 `youtube.metadata.yaml` 或在對話中呈現供確認):

```yaml
file: videos/final_1080p_zh.mp4   # 必填; 本地影片檔路徑
mode: short                       # short (--short) | video (一般影片)
title: ""                         # <= 100 字元; 省略則取檔名
description: |                    # <= 5000 字元; 多行內文建議輸出為暫存或專案文字檔配 --description-file
  核心重點摘要...

  #Hashtag1 #Hashtag2
tags:
  - keyword1
  - keyword2
category: "22"                    # YouTube category ID
language: "zh-TW"                 # snippet.defaultLanguage (BCP-47)
audio_language: "zh-TW"           # snippet.defaultAudioLanguage (BCP-47)
privacy: private                  # private | unlisted | public (未指定一律從 private 起手)
publish_at: ""                    # 選填; 'YYYY-MM-DD HH:MM' 或 RFC 3339 (有排程時 privacy 必須為 private)
made_for_kids: false              # COPPA 兒童內容宣告
synthetic_media: false            # 若畫面或配音含 AI 生成內容應設為 true
embeddable: true                  # 是否允許外部嵌入
public_stats: true                # 是否公開影片統計數據
license: youtube                  # youtube | creativeCommon
notify_subscribers: true          # 是否通知訂閱者
thumbnail: ""                     # 選填; 封面圖路徑 (.jpg/.png/.gif/.bmp)
```

### 從專案生成 Metadata 與確認流程

當使用者要求「整理專案 metadata 並上傳到 YouTube」或「幫這個專案上傳影片」時, 依序執行:

1. **盤點專案與影片規格**:
   - 讀取專案腳本, 企劃與剪輯檔 (如 `prompt.md`, `README.md`, `*.project.json`), 掌握主題, 旁白文案, 語言版本與是否使用了 AI 生成素材/語音.
   - 以 `ffprobe` 檢查候選影片的解析度, 畫面比例與秒數 (`width <= height` 且 `<= 180s` 才能選 `mode: short`). 若專案有多支成品 (例如中/英雙語版本), 全部列出.
2. **依 Metadata Format 生成對應資訊**:
   - 根據專案內容產生符合上述格式與字數上限的 `title`, `description`, `tags`, `category`, `language` / `audio_language`, `mode`, 以及是否建議開啟 `synthetic_media`.
   - 預設將 `privacy` 設為 `private` 以免誤公開.
3. **提問向使用者確認 (上傳前必經步驟)**:
   - **禁止未經確認直接執行正式上傳**. 先向使用者展示生成的 metadata 草稿 (表格或 YAML), 並明確提問確認:
     - **目標影片**: 要上傳哪一個檔案 (若有多語系或多版本)?
     - **模式與 AI 宣告**: 確認為 `short` 或 `video`, 以及 `synthetic_media` (`true` / `false`) 與 `made_for_kids`?
     - **文案與分類**: `title`, `description`, `tags`, `category` 是否需要修改?
     - **隱私與排程**: 要設為 `private` / `unlisted` / `public`, 還是指定 `--publish-at` 排程時間?
     - **縮圖與通知**: 是否附加 `--thumbnail`, 以及是否通知訂閱者 (`--notify-subscribers`)?
4. **Dry-run 驗證與正式上傳**:
   - 取得使用者確認後, 若 `description` 含多行換行, 寫入說明檔並搭配 `--description-file`, 先執行 `vdl yt upload --dry-run ...` 確認 JSON payload 與 Shorts 檢查通過.
   - 驗證無誤後執行正式 `vdl yt upload ...`, 將 stdout 回傳的 YouTube 網址回報給使用者.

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
vdl mr ~/Downloads                                   # 批次掃描整個資料夾
vdl mr --qps 1 --api unknown1.mp3 unknown2.mp3       # 限制全局 1 QPS, 認不出時打商業 API
```

## 輸出契約

- 下載檔案預設存到 `~/Downloads`; 需要別處用 `-o <dir>` 指定.
- 下載成功時 stdout `只有檔案路徑`, 每個 URL 一行; 進度, banner 與錯誤都在 stderr.
- `music-recognition` 成功時 stdout 列出 `original -> new (by method)`, 進度與警告走 stderr.
- `youtube upload` 成功時 stdout 只輸出上傳後的 YouTube 網址 (`https://youtu.be/<id>` 或 `https://youtube.com/shorts/<id>`), 進度與 OAuth 提示走 stderr.
- 多個 URL 套用同一組設定. Playlist URL 只下載 URL 指向的那一支影片.

```bash
open "$(vdl -t mp4 https://instagram.com/reel/ABC123/)"
vdl -q 5 -o ~/Music https://youtu.be/VIDEO_ID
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
| Instagram / Facebook 要求登入或回空結果 | 加 `-cookies-from <browser>` 或 `-cookies <file>` |
| 某平台突然全部失敗 | 多半是 `yt-dlp` 過舊: `brew upgrade yt-dlp` |
| 拿到 mp3 但要影片 | 補 `-t mp4` |
| `OAuth client secret not found` | 從 Google Cloud Console 下載 Desktop OAuth 憑證放至 `~/.config/vdl/secrets/youtube_client_secret.json` 或設 `--client-secret` |
| `--publish-at requires --privacy private` | YouTube 排程發佈規定上傳狀態必須為 `private`, 移除 `--privacy public`/`unlisted` |
| `--short requires vertical or square video` | Shorts 須為直式或方形 (`width <= height`) 且長度 `<= 180s`; 橫式或超長影片請改不加 `--short` 上傳 |
