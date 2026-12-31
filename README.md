<a name="english" id="english"></a>

<div align="center">
  <img src="ui/brand.png" width="80" alt="LocalMedia">
  <h1>LocalMedia</h1>
  <p><strong>English</strong>　·　<a href="#chinese">简体中文 ↓</a></p>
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

---

<a name="chinese" id="chinese"></a>

<div align="center">
  <h1>本地影音 · LocalMedia</h1>
  <p><a href="#english">English ↑</a>　·　<strong>简体中文</strong></p>
  <p><strong>轻量化、本地优先的专业影片管理工具</strong></p>
  <p>查漏补缺、对照字幕，找出分散在多块硬盘里的重复影片。</p>
  <p><kbd>Windows x64</kbd>　<kbd>v0.1.6</kbd>　<kbd>绿色便携</kbd>　<kbd>MIT 开源</kbd></p>
  <p><strong><a href="https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/LocalMedia-0.1.6-Windows-x64.zip">下载 Windows 版</a></strong>　·　<a href="#install-zh">快速上手</a>　·　<a href="#demo-zh">功能截图</a>　·　<a href="#scope-zh">适用范围</a>　·　<a href="#faq-zh">常见问题</a></p>
</div>

![中文影片工作台，五部示例影片的资料、封面和字幕状态](docs/images/workbench-zh.png)

LocalMedia 把片名、NFO 资料、封面清晰度和外挂字幕放在同一张表里，方便搜索、筛选和核对。支持本机、移动硬盘、映射盘和 NAS 共享目录。无需部署服务器，也无需注册软件账号。

<a name="scope-zh" id="scope-zh"></a>

**0.1.6 适用范围**　当前版本面向日本影片，依据文件名和目录中的番号识别并整理本地媒体资料。已在日本 AV 影片场景中测试。常规电影与电视剧的资料匹配仍在规划中。部分可选联网来源可能包含成人内容，请遵守年龄限制和服务条款。

<a name="install-zh" id="install-zh"></a>

## 快速上手

1. 从 [0.1.6 发行页](https://github.com/chenazh-maker/LocalMedia/releases/tag/v0.1.6) 下载 [Windows 便携包](https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/LocalMedia-0.1.6-Windows-x64.zip) 和 [SHA256SUMS.txt](https://github.com/chenazh-maker/LocalMedia/releases/download/v0.1.6/SHA256SUMS.txt)。程序未签名，请先核对摘要。
2. 完整解压到**本机独立、可写的新目录**，避开媒体库和同步目录。保留全部文件，双击 **`LocalMedia.exe`**。运行需要 Windows x64、.NET Framework 4.8 和 [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。
3. 首次建议在左下角选择「仅离线」，浏览到一份小目录的副本，点击「扫描目录」。先查看「待核对」，确认番号和文件归属。

<details>
<summary>如何校验下载包、从 0.1.5 升级？</summary>

在下载目录打开 PowerShell，运行以下命令，将结果与校验文件逐位比较。

```powershell
Get-FileHash -Algorithm SHA256 -LiteralPath '.\LocalMedia-0.1.6-Windows-x64.zip'
```

请保留旧目录和备份。新版将偏好、历史和备份保存在程序旁的「本机资料」中，不会自动迁移旧设置。

</details>

## 适合谁用？

- **个人收藏者**　希望保留手选封面、自定义片名和视频原文件名。
- **多盘用户**　想找出跨盘重复影片，或者看看冷备份盘上次接入后新增了哪些内容。
- **家庭影音库用户**　需要为媒体服务器准备 NFO、海报和外挂字幕。各播放器的导入规则不同，建议先用少量副本验证。

<a name="demo-zh" id="demo-zh"></a>

## 能帮你做什么？

**366 部影片里只有一部缺封面。** 点「缺封面 → 一键补齐」，只勾选封面，再核对目标位置。程序只检查选中的文件及关联目录，已有 NFO 保持原样。

| 你要做的事 | 对应操作 |
| --- | --- |
| 补缺失文件 | 「一键补齐」只补缺少的 NFO、封面和目标语言字幕。没有可靠原名时不新建 NFO。 |
| 补已有 NFO 的空字段 | 进入「资料与封面 → 补充缺失 → 只补缺失字段」，保留已填写的内容。 |
| 单独转换资料语言 | 在「资料语言转换」中选择目标语言和七类字段，核对前后差异，确认后先备份再写入。 |
| 升级已有资料和封面 | 「批量升级」默认跟随资料语言。想保留手填片名时选择「保留显示标题」。 |
| 批量编辑片名 | 「片名自定义」支持表格编辑和 Excel 粘贴。仅改显示标题时，保留其他 NFO 字段和视频文件名。 |
| 查重和分文件夹 | 「文件管理」支持单个总目录递归查重，也能跨盘比较。分文件夹需单独核对并确认移动。 |
| 接着上次的进度处理 | 「任务中心」显示队列、进度和待确认预览。即使硬盘未连接，也能从「目录历史」查看上次的只读清单。 |

### 0.1.6 新增中英文支持

打开「设置中心 → 语言与地区」，分别选择界面、资料和字幕语言。修改设置不会自动改写已有文件。英文界面可在 **Settings → Language & region** 中切回简体中文。

| 自选转换字段 | 写入前核对新旧资料 |
| :---: | :---: |
| ![选择目标语言和要转换的 NFO 字段](docs/images/language-zh.png) | ![对照原有标题、厂牌和分类与即将写入的内容](docs/images/preview-zh.png) |
| **并排选图，默认保留已有封面** | **按时间戳对照两份字幕** |
| ![封面候选尺寸和原图对比](docs/images/covers-zh.png) | ![中文字幕试读](docs/images/subtitles-zh.png) |

截图来自 0.1.6，使用虚构影片、离线样本和示例路径。部分来源信息、技术提示与报告保留原文。

<details>
<summary>查看五套皮肤，默认「薄荷空气」见上方工作台</summary>

| 极光玻璃 | 胶片放映室 |
| :---: | :---: |
| ![极光玻璃](docs/images/aurora-zh.png) | ![胶片放映室](docs/images/film-zh.png) |
| **撞色贴纸** | **奶油布丁** |
| ![撞色贴纸](docs/images/pop-zh.png) | ![奶油布丁](docs/images/cute-zh.png) |

</details>

<a name="faq-zh" id="faq-zh"></a>

## 常见问题

**哪些信息会联网发送？** 扫描可离线完成。在线查询默认先询问，资料来源可能收到番号。启用联网翻译时，翻译服务可能收到原名和简介。访问 NAS 本身仍会使用网络。[联网与隐私说明](PRIVACY.md#privacy-zh)

**能检测字幕同步吗？** 可以按时间戳试读对比。可选的时长检查只读支持格式的容器头，对比影片时长和字幕结束时间，无法核实音画同步。此项默认关闭。

**会删视频或自动改名吗？** 不会。查重按番号列出可能重复的影片，不比较视频内容。分文件夹需确认后才移动。请独立备份重要文件，停止任务不会撤销已完成的改动。

**后续有什么计划？** 常规电影与电视剧识别、更多语言、带预览确认的批量重命名已列入规划。Docker 部署与浏览器管理还在探索中。[版本记录](CHANGELOG.md#changes-zh)

## 关于这个项目

> 收藏分散在几块硬盘上时，几个简单的问题也会变得费事。这部影片有没有备份？哪张封面是自己挑的？上次又整理到了哪里？
>
> 我希望打开一张清单就能找到答案。自己改过的片名应该保留下来，已经挑好的封面也应该由我决定换不换。这些细节，后来成了 LocalMedia 里一个个具体的操作。
>
> 项目从命令行工具起步，经过一轮轮使用、测试和修改，才有了今天的 Windows 桌面版。希望它也能帮你少翻几个目录，多留一点时间看电影。

**[Carl-C](https://github.com/chenazh-maker)** 主导产品设计、需求规划与使用测试，借助 Codex 协作开发。Go 负责识别与文件操作，C# 和 WebView2 承载桌面界面。

[使用说明](Readme.txt)　·　[从源码构建](docs/BUILD.md#build-zh)　·　[参与贡献](CONTRIBUTING.md#contribute-zh)　·　[安全反馈](SECURITY.md#security-zh)　·　[第三方组件与设计来源](THIRD_PARTY.md#credits-zh)

## 免责声明

LocalMedia 用于管理有权使用的本地媒体，也欢迎用于技术研究、学习与交流。项目自有代码按 [MIT 许可证](LICENSE) 发布，允许在遵守许可条件的前提下使用、修改、分发和商用。

本项目不提供影片下载或托管服务。第三方资料、封面和字幕的权利归各自权利人所有。请确认自己有权访问、保存和使用相关内容，遵守适用法律及第三方服务条款，不得利用本工具侵犯他人权益。

软件按现状提供，不提供明示或默示担保。第三方服务可能变更或停止运行。责任限制以适用法律及许可证条款为准。

[↑ Back to English](#english)　·　[返回中文介绍](#chinese)
