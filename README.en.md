<a name="english" id="english"></a>

<div align="center">
  <img src="ui/brand.png" width="80" alt="LocalMedia">
  <h1>LocalMedia</h1>
  <p><strong>English</strong>　·　<a href="README.md#chinese">简体中文</a></p>
  <p><strong>A lightweight, local-first movie library manager for Windows</strong></p>
  <p>Find missing artwork, compare subtitles and spot duplicates across drives.</p>
  <p><kbd>Windows x64</kbd>　<kbd>v0.1.6</kbd>　<kbd>Portable</kbd>　<kbd>MIT</kbd></p>
  <p><strong><a href="https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/LocalMedia-0.1.6-Windows-x64.zip">Download for Windows</a></strong>　·　<a href="#download">Setup</a>　·　<a href="#demo">Screenshots</a>　·　<a href="#scope">Supported media</a>　·　<a href="#faq">FAQ</a></p>
</div>

![LocalMedia in English showing five movies, three missing NFO files and four missing English subtitle tracks](docs/images/workbench-en.png)

LocalMedia puts titles, NFO metadata, cover quality and external subtitles in one searchable table. Use it with a local folder, removable disk, mapped drive or NAS share. No server setup or LocalMedia account is required.

<a name="scope" id="scope"></a>

**What 0.1.6 supports** · Matching currently uses Japanese movie catalog numbers in filenames and folders. Testing has focused on Japanese adult video (JAV) collections. General movie and TV matching is planned. Optional sources may contain adult material. Observe age restrictions and service terms.

<a name="download" id="download"></a>

## Get started

1. Download the [portable Windows ZIP](https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/LocalMedia-0.1.6-Windows-x64.zip) and [SHA256SUMS.txt](https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/SHA256SUMS.txt) from the [0.1.6 release](https://github.com/chenazh-maker/LocalMedia/releases/tag/v0.1.6). The app is unsigned. Compare the hash before running it.
2. Extract the entire ZIP into a **new, writable local folder** outside your media and sync folders. Keep the files together and open **`LocalMedia.exe`**. Windows x64, .NET Framework 4.8 and [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) are required.
3. Choose **Offline only** at the bottom left. Browse to a copy of a small library and select **Scan folder**. Open **Review** to resolve ambiguous IDs before making changes.

<details>
<summary>Verify the download or upgrade from 0.1.5</summary>

Run this in PowerShell from the download folder and compare the result with the checksum file.

```powershell
Get-FileHash -Algorithm SHA256 -LiteralPath '.\LocalMedia-0.1.6-Windows-x64.zip'
```

Keep your previous folder and its backups. The new copy stores preferences, history and backups beside the app in `本机资料`. It does not automatically import your old settings.

</details>

## Who is it for?

- **Collectors** who want to keep handpicked covers, display titles and original filenames.
- **People with several drives** who need to find duplicates or see what changed since a backup drive was last connected.
- **Home media library owners** preparing local NFO files, artwork and subtitles for a media server. Try a small sample first, since import rules differ.

<a name="demo" id="demo"></a>

## What can I do with it?

**Fix one gap without refreshing a whole library.** If one movie out of 366 has no poster, select **No cover → Fill missing**, choose just the cover and check the proposed destination. LocalMedia checks the selected files and related folders before writing. Existing NFO files stay intact.

| Your task | Where to go |
| --- | --- |
| Add missing files | **Fill missing** adds absent NFO files, covers or subtitles. A new NFO requires a reliable original title. |
| Complete an existing NFO | **Metadata & covers → Fill gaps → Fill missing fields only** preserves populated fields. |
| Translate selected fields | **Convert metadata** lets you choose up to seven fields. Compare changes before saving. Originals are backed up. |
| Upgrade existing files | **Bulk upgrade** follows the metadata language by default. Choose **Keep display title** to preserve a custom title. |
| Edit titles in a table | **Custom titles** accepts pasted Excel rows. Title-only changes preserve other NFO fields and video filenames. |
| Find duplicates and organize files | **Files** checks one folder tree or several drives. Review possible matches by ID. Folder moves require separate confirmation. |
| Resume a large job | **Tasks** shows progress and pending approvals. **Folder history** opens the last read-only inventory, even for a disconnected drive. |

### New in 0.1.6 · English and Chinese

Use **Settings → Language & region** to choose the interface, metadata and subtitle languages separately. Changing preferences leaves existing files untouched. To switch from Chinese, open **设置中心 → 语言与地区**, set **软件界面语言** to **English** and click **保存语言**.

| Choose the fields to convert | Check each change before saving |
| :---: | :---: |
| ![Select an NFO and target fields](docs/images/language-en.png) | ![Compare the current and proposed English title, studio and genre](docs/images/preview-en.png) |
| **Keep or replace the current poster** | **Compare two subtitles at matching timestamps** |
| ![Poster choices with dimensions and the original selected](docs/images/covers-en.png) | ![Read two English subtitle candidates side by side](docs/images/subtitles-en.png) |

These 0.1.6 screenshots use fictional media, offline sample data and sample paths. Some provider details, technical messages and reports retain their original language.

<a name="themes" id="themes"></a>

<details>
<summary>Five themes · Mint Air is shown above</summary>

| Aurora Glass | Film Room |
| :---: | :---: |
| ![Aurora Glass](docs/images/aurora-en.png) | ![Film Room](docs/images/film-en.png) |
| **Pop Stickers** | **Cream Pudding** |
| ![Pop Stickers](docs/images/pop-en.png) | ![Cream Pudding](docs/images/cute-en.png) |

</details>

<a name="faq" id="faq"></a>

## Frequently asked questions

**What goes online?** Scanning works offline. The app asks before online lookups by default. Sources may receive catalog IDs. Optional translation can send titles and descriptions. Accessing a NAS still uses the network. [Privacy and online services](PRIVACY.md)

**Can I check subtitle sync?** You can compare text at matching timestamps. Optional duration checks read supported container headers and compare the duration with the last subtitle. They cannot confirm audio sync. Duration checks are off by default.

**Can it delete or rename movies?** LocalMedia does neither automatically. Duplicate checks compare catalog IDs without reading video contents. Review any moves and keep independent backups. Stopping a job does not undo completed steps.

**What's next?** General movies and TV shows, more languages and batch renaming with review are planned. Docker and browser access are under consideration. [Changelog](CHANGELOG.md)

## About the project

[Carl-C](https://github.com/chenazh-maker) designed LocalMedia to answer three questions across several drives. Which movies have a backup? Which poster did I choose? Where did I leave off? The Windows app grew from a command-line tool developed with Codex. It uses Go, C# and WebView2.

[User guide](Readme.txt) · [Build from source](docs/BUILD.md) · [Feedback](CONTRIBUTING.md) · [Security](SECURITY.md) · [Credits](THIRD_PARTY.md) · [NFO glossary](source/locales/nfo-terms.json)

## License and disclaimer

LocalMedia is for media you have the right to manage. Learning, research and discussion are welcome. The project provides no movies or movie downloads. Respect the rights of third-party content owners and follow local laws and service terms. The project's own code is available under the [MIT License](LICENSE), without warranty. Third-party services can change or become unavailable.
