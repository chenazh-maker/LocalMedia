<div align="center">
  <img src="ui/brand.png" width="88" alt="LocalMedia app icon">
  <h1>LocalMedia</h1>
  <p><a href="README.md" lang="zh-CN">简体中文</a> · <strong>English</strong></p>
  <p><strong>A lightweight, local-first movie library manager for Windows</strong></p>
  <p>Find missing artwork, compare subtitles and spot duplicates across drives.</p>
  <p><kbd>Windows x64</kbd> <kbd>v0.1.6</kbd> <kbd>Portable</kbd> <kbd>Free</kbd> <kbd>MIT</kbd></p>
  <p><strong><a href="#download">Download</a></strong> · <a href="#demo">Demo</a> · <a href="#themes">Themes</a> · <a href="#scope">Supported media</a> · <a href="#roadmap">Roadmap</a></p>
</div>

![The LocalMedia workbench in Mint Air, showing metadata, artwork and subtitle status for five sample titles](docs/images/workbench.png)

**New in 0.1.6** — Choose English or Simplified Chinese in **Settings → Language & region**. Metadata and subtitles can each follow the interface or use a separate language. Changing preferences leaves existing files untouched. [Download for Windows](#download) · [Check supported media](#scope)

*Screenshots and the demo show an earlier Chinese interface. Some controls have moved.*

## What does LocalMedia do?

Select a folder to see which movies lack metadata, which covers could use a higher resolution and which subtitles need review. Filter the list, edit titles and preview file changes in one place.

You can switch between local disks, removable drives, mapped drives and NAS shares. Unzip the app and start scanning. No server or separate database setup is required.

## Who is it for?

- **Collectors** who want to keep their filenames, handpicked covers and carefully edited titles.
- **People with multiple drives** who want to see what changed since a disk was last connected or check for a possible backup on another drive.
- **Home media library owners** who prepare NFO metadata files, posters and external subtitles for Jellyfin, Emby or Plex. Test a few copies first, since naming and import rules vary.
- **Privacy-conscious users** who prefer to take inventory offline and decide when to use online sources.

<a name="demo" id="demo"></a>

## Why use LocalMedia?

### One missing cover in a collection of 366 movies

Select **No cover** to narrow the list to one movie. Click **Fill missing**, check the selection and choose **Prepare tasks**. In this example, the preview shows one NFO file and one cover for that movie. **The movie folder stays untouched until you confirm the write.**

![Filtering for a missing cover and reviewing the proposed changes for one movie](docs/images/one-click.gif)

*The demo uses fictional filenames, sample artwork, cached data and example paths. Orange outlines highlight the next action.*

| When you want to… | How LocalMedia helps |
| --- | --- |
| Fix a few gaps after a full scan | It checks the selected files and relevant folders first, including related files for mixed folders and multipart titles. You can rescan after wider changes. |
| Keep a cover you chose | Filling gaps preserves existing artwork by default. Open the upgrade preview to compare replacements. |
| Correct one title out of twenty | Return to the same filter and scroll position to continue with the other nineteen. |
| Check a disconnected backup drive | Open its last read-only inventory from folder history. Reconnect and rescan before making changes. |
| See exactly what will change | Review the files and operations in the preview. LocalMedia checks them again before writing and flags conflicts or ambiguous matches for review. |

## Features

| In the app | What you can do |
| --- | --- |
| 影片工作台 · Workbench | Scan folders and filter for new items, missing metadata, covers or subtitles, and titles that need review. |
| 一键补齐 · Fill missing items | Add missing files only. Preview and confirm each group. A new minimal NFO requires a reliable original title. |
| Metadata & covers | Fill gaps or run an upgrade separately. Compare the current image with alternatives and choose which to keep. |
| Convert metadata | Under Metadata & covers, choose a target language and the fields to change in existing NFO files. Review differences before saving. Backups are required. [See the glossary](source/locales/nfo-terms.json). |
| 片名自定义 · Custom titles | Edit cells or paste rows from Excel. Changing only the display title preserves other fields in the existing NFO. |
| Chinese or English subtitles | Check external files, match subtitles from other folders, search for candidates and compare text side by side. Back up existing subtitles before replacing them. |
| 文件管理 · File management | Search one folder tree or multiple drives for likely duplicates. To organize files into folders, select eligible items, review their destinations and confirm the moves. |
| 目录历史 · Folder history | Use the local index to reuse unchanged scan results, see new items and revisit previous inventories. |
| 任务中心 · Task center | Queue tasks, minimize the progress panel and reopen pending previews. Check reports and backups in the history. Export the workbench list to Excel. |

### Compare covers and read subtitles side by side

| Keep the original or choose a replacement | Read two translations at the same timestamp |
| :---: | :---: |
| [![The current cover beside three alternatives](docs/images/covers.png)](docs/images/covers.png) | [![Jumping between the start and middle of two subtitle tracks](docs/images/subtitles.gif)](docs/images/subtitles.gif) |

Click either image to enlarge it. Compare the wording yourself. An optional check compares the duration reported by the video container with the last subtitle timestamp. It is off by default. It does not extract audio or decode video frames, and cannot establish whether dialogue is in sync.

<details>
<summary><strong>Preview a title change</strong></summary>

Compare the old and new display titles before saving. LocalMedia updates the title field in the existing NFO and leaves the video filename alone.

![Reviewing a single display title change](docs/images/title-preview.png)

</details>

<a name="themes" id="themes"></a>

## Five built-in themes

**Mint Air** is the default. Open **皮肤中心** (themes) in the upper right to preview colors and pick standard or compact rows. All five themes work offline.

| Mint Air · Default | Aurora Glass |
| :---: | :---: |
| [![Mint Air](docs/images/workbench.png)](docs/images/workbench.png) | [![Aurora Glass](docs/images/aurora.png)](docs/images/aurora.png) |
| **Pop Stickers** | **Cream Pudding** |
| [![Pop Stickers](docs/images/pop.png)](docs/images/pop.png) | [![Cream Pudding](docs/images/cute.png)](docs/images/cute.png) |
| **Film Room** | **Theme settings** |
| [![Film Room](docs/images/film.png)](docs/images/film.png) | [![Themes and row spacing controls](docs/images/themes.png)](docs/images/themes.png) |

<a name="download" id="download"></a>

## Download and get started

**Windows x64** requires .NET Framework 4.8 and the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). The portable build runs without Go, Node.js or Office.

1. Download [LocalMedia-0.1.6-Windows-x64.zip](https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/LocalMedia-0.1.6-Windows-x64.zip) and [SHA256SUMS.txt](https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/SHA256SUMS.txt) from the [v0.1.6 release](https://github.com/chenazh-maker/LocalMedia/releases/tag/v0.1.6). The app is unsigned. Check the archive before running it.
2. Extract the entire ZIP into a new writable folder outside your library and any synced folders. Launch **`LocalMedia.exe`**. Keep the other executables, DLLs and subfolders together.
3. For a first run, choose **Offline only** at the bottom left. Click **Browse**, select a copy of a test folder and click **Scan folder**. [See the start screen](docs/images/home.png)
4. Open **Review** to confirm catalog numbers and which files belong together. Filter for missing items, review the proposed changes and confirm only what you want to write.

<details>
<summary>How do I verify the download?</summary>

Open PowerShell in the download folder and run the following command.

```powershell
Get-FileHash -Algorithm SHA256 -LiteralPath '.\LocalMedia-0.1.6-Windows-x64.zip'
```

Compare the full hash with the matching entry in `SHA256SUMS.txt` from the same release. If they differ, do not run the app.

</details>

[Quick start in English and Chinese](Readme.txt) · [Changelog](CHANGELOG.md) · [Feedback](CONTRIBUTING.md)

<a name="scope" id="scope"></a>

## What version 0.1.6 supports

This release organizes Japanese movies by catalog numbers found in filenames and folder names. **Testing has focused on Japanese adult video (JAV) collections.** Review ambiguous numbers, possible multipart titles and folders containing several movies before writing any files.

The interface supports English and Simplified Chinese. Some reports and provider data stay in their original language. The repository and portable build include no movies, third-party cover collections or subtitle libraries. Some optional online sources may contain adult material. Observe applicable age restrictions and service terms.

<a name="roadmap" id="roadmap"></a>

## Roadmap

| Status | Scope |
| --- | --- |
| Available | Windows desktop app, metadata, artwork, subtitles, cross-drive duplicate checks, local indexing, background jobs and five themes |
| Planned | Recognition and metadata matching for general movies and TV shows |
| Planned | More interface and documentation languages |
| Planned | Batch renaming with a preview and explicit confirmation |
| Exploring | Docker deployment and browser-based management |

Future features have no scheduled release dates.

## Privacy and file safety

- **You control online lookups.** The default is to ask first. You can allow access for this session, always allow it or stay offline. Lookups may send catalog numbers or resource identifiers. Online translation can send Japanese titles and available descriptions to translation providers. Accessing a NAS share still uses the network. [Domains and data sent, in Chinese](PRIVACY.md)
- **The index stays local.** The `本机资料` folder beside the app may contain plain-text paths, reports, caches, sign-in state and backups. The privacy mask affects the display only. Check screenshots and spreadsheets before sharing.
- **Review file operations.** Duplicate checks list possible matches based on identification results. They do not compare video content or delete videos. Folder organization works on the selected folder’s immediate contents and preserves filenames. Moves require confirmation.
- **Back up important files.** Stopping a task does not undo completed changes. Try bulk operations on copies first and check the operation history.

## Disclaimer

Use LocalMedia for media you have the right to manage. Research, learning and discussion are welcome. The project’s own code is available under the [MIT License](LICENSE), which permits use, modification, distribution and commercial use subject to its terms.

LocalMedia does not host movies or offer movie downloads. Rights to third-party metadata, artwork and subtitles remain with their respective owners. Make sure you have permission to access, store and use these materials. Follow applicable laws and service terms and respect the rights of others.

The software is provided as is, without express or implied warranties. Third-party services may change or stop working. The license governs limitations of liability.

## About the project

> When my collection spread across several drives, simple questions became surprisingly hard to answer. Had I backed up this movie? Which cover had I picked myself? Where did I leave off?
>
> I wanted to find those answers in one list. Titles I had edited should stay put. If I had picked a cover, I wanted the final say on changing it.
>
> LocalMedia began as a command-line tool. Repeated use, testing and small changes turned it into a Windows app. I hope it saves you a few trips through your folders and leaves more time for watching movies.

**[Carl-C](https://github.com/chenazh-maker)** led product design, requirements and hands-on testing, working with Codex on development. Go handles identification and file operations. C# and WebView2 power the desktop interface.

[Build from source](docs/BUILD.md) · [Contribute](CONTRIBUTING.md) · [Report a security issue](SECURITY.md) · [Components and design credits](THIRD_PARTY.md)
