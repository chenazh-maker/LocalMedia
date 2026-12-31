# Changelog

[简体中文 ↓](#changes-zh)

## 0.1.6 · Windows x64

- Added English and Simplified Chinese interface options. Metadata and subtitles can follow the interface or use separate languages. Keep originals turns off automatic translation.
- Choose **Metadata & covers → Convert metadata** to preview changes to selected NFO fields. Saving requires a backup. A language filter uses the title and plot as clues and may be inaccurate.
- **Fill missing** adds absent files only. **Fill gaps** can complete blank fields in existing NFOs. **Bulk upgrade** follows the metadata language by default, with the option to keep a custom title. Title synchronization requires a backup.
- Translate Japanese titles into English or Chinese when a suitable source is available. Names use verified pairs. The [49-entry glossary](source/locales/nfo-terms.json) maps genres and tags. Unmatched terms stay unchanged.
- Scan both subtitle languages in one pass. Changing the subtitle preference refreshes filters and the target filename. Local title lists, translation caches and subtitle retries are separate by language.
- Preserve XML attributes during updates, skip ambiguous structures and display paths verbatim during confirmation.

## 0.1.5 · First public Windows x64 release

- Introduced the portable Chinese desktop edition for Japanese titles identified by catalog number.
- Published the MIT license, privacy and build notes, contribution guide and dependency checks. Updated app and helper branding, reports and Windows version resources.
- Kept existing file checks and confirmation before changes.

## Earlier desktop builds

The first desktop build, 0.1.0, used the V3.23 command-line core. Later versions added a local index, task queue, manual review, duplicate checks, folder organization and five themes. Version 0.1.3 refined gap selection and progress controls.

---

<a name="changes-zh" id="changes-zh"></a>

# 版本记录

## 0.1.6 · Windows x64

- 新增「资料与封面 → 资料语言转换」，按任务选择目标语言和字段，保留全局资料语言。新增按标题、简介估计语言的筛选项。写入前对照差异并备份。
- 「一键补齐」仅补缺少的文件。已有 NFO 的空字段可在「补充缺失」中处理。
- 「批量升级」保留资料语言联动。资料和封面、仅 NFO 均默认按资料语言同步片名，保留同语言标题。保留可选的锁定标题，未取得可靠译名时标注原因。同步时强制备份。

- 增加 NFO 双语字段转换、只补缺失字段、逐项对照与强制备份。日文片名可按所选资料语言翻译为英文或中文，保留原名。演员、导演、厂商用来源对照，分类和标签用内置 49 组词条，不机翻专名。
- 多语言对照表位于 `source/locales/nfo-terms.json`。按已有词条格式增补，重新构建后生效。软件中的对照表只读。

- 增加中英文界面。资料与字幕默认跟随界面，可分别指定。资料可选择保留原文。
- 一次扫描记录中英文外挂字幕状态。切换语言直接更新筛选与一键补齐。补齐使用对应语言的候选与文件名，保护另一语言及双语原件。
- 按目标语言区分本机片名表、翻译缓存及字幕重试列表。优先使用可核实的来源译名，支持可用简介，保留现有简介。仅改显示标题时不更新其他字段。
- 批量更新片名等字段时保留原 XML 属性，遇到嵌套标记等不明确的内容时跳过。确认窗口中的路径和文件名保留原文。

## 0.1.5 · Windows x64 首次公开发行版

- 本版面向日本影片，基于番号识别和整理本地媒体资料。已在日本 AV 影片场景中测试通过。
- 统一桌面窗口、文件属性、程序内版本和发行包版本。公开材料说明现有适用范围及常规影视、多语言规划。
- 提供 MIT 许可、隐私说明、构建与反馈指南。助手和图标资源从源码生成，打包前核对版本和离线组件。
- 更新登录、翻译窗口和报告中的品牌标识，为核心程序补齐 Windows 版本属性。隐私说明按用途列出联网域名与请求内容。
- 保留桌面体验版的媒体处理与写前核验逻辑。

## 早期桌面体验版

- 提供薄荷空气、极光玻璃、撞色贴纸、奶油布丁、胶片放映室五款皮肤，默认薄荷空气。
- 桌面标志、主程序与核心程序使用同一枚多尺寸图标。

## 0.1.3

按缺项准备补齐任务，优化任务进度恢复、目录添加及皮肤设置。

## 更早版本

图形版从 0.1.0 起步，沿用同一项目 V3.23 命令行核心。此后加入本机索引、任务队列、待核对操作、影片查重与文件整理等工作流。
