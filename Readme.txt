LocalMedia 0.1.6  |  Windows x64 portable
English first. 简体中文说明见下方。

English quick start · 0.1.6
Extract the entire folder to a writable, fixed local drive outside sync folders. Launch LocalMedia.exe on Windows x64 with .NET Framework 4.8 and Edge WebView2 Runtime. The app is unsigned.
Go to Settings → Language & region and choose Apply languages. To switch from Chinese, open 设置中心, change 软件界面语言 to English and select 保存语言. Metadata and subtitle languages can each follow the interface or use a separate preference. Keep originals disables machine translation.
Try a copy of a media folder first. This version matches Japanese movies by catalog ID. Scanning leaves your media unchanged. Review candidates and destinations before committing. A confirmed operation can write files or move selected videos.
To translate only a Japanese display title, set Metadata to English and use Custom titles → Translate. The original Japanese title is retained. Google Translate, MyMemory and fallback use the selected metadata language. A failed translation leaves an existing title untouched.
For existing NFO files, open Metadata & covers → Convert metadata. Choose Chinese or English for this task, select movies and fields, then preview changes. The language filter estimates language from titles and descriptions. Check the results. For titles alone, select only Display title. Saving requires a backup and preserves original titles, dates, IDs and covers.
Fill missing adds missing files only. To complete an existing NFO without replacing filled fields, use Metadata & covers → Fill gaps → Fill missing fields only. Bulk upgrade still follows your metadata language.
Open Advanced language settings to view the 49-entry glossary. Personal names and studios require a matching source, never machine translation. Unmatched tags stay unchanged.

New subtitles use .en.srt or .zh-CN.srt. Check uncertain matches manually. Timing estimates do not verify audio sync. Existing plots and covers are kept when filling gaps.
Online tasks ask first by default. Translation services may receive titles and available synopses. Video duration reading is off by default. Keep local history, reports and backups private.

Daily use

• Choose Media Library to scan a local folder, a removable drive, a mapped drive or a NAS share. A network share still requires network access in Offline only mode. Scanning is read-only for your media.
• In Files → Find duplicates, browse to a parent folder for a recursive check, add other roots for a cross-drive comparison or paste a path. A possible match by catalog number is not a byte comparison. Review results separately. No videos are deleted.
• Organize folders works on the immediate contents of the selected folder. Review the proposed destinations and select eligible items. Moves require explicit confirmation, preserve filenames and skip conflicts or unsupported attachments.
• Open Review for ambiguous file names. Check the candidates and file ownership or type an ID. Batch confirmation applies only to eligible single candidates. Ignoring an item affects the current review. Local confirmations live in 本机资料/确认番号.json. Moving a file or changing its attributes can invalidate the confirmation. Revoking a confirmation does not undo past writes.
• For several movies in one folder, consider organizing them first. After you verify separate titles, per-video .nfo and -poster.jpg files can coexist with shared movie.nfo and poster.jpg files. Review file counts and player compatibility. Manual ID approval never overrides collision, multipart or ownership checks.
• Fill missing uses checked rows or, when none are checked, all eligible rows in the current filter. The Select all checkbox selects matches across all filtered pages. Verify the item count, then review and confirm each group separately. The app checks selected files and related folders, including multipart siblings. Rescan after wider changes.
• For metadata and covers, choose NFO, artwork or both. Filling missing files preserves current covers. A new NFO needs a reliable original title. Bulk upgrade can update existing files. Compare artwork before replacing it. Lower-resolution choices and disabling optional backups require explicit action.
• Bulk upgrade follows your metadata language by default. Select Keep display title to protect a custom title. Title synchronization requires a backup and keeps the current title if a reliable translation is unavailable. Choosing Original disables machine translation for that preference.
• Custom titles accepts edits and pasted Excel rows. Saving locally updates the local title list. Applying a display title to an existing NFO backs it up and edits only the title. Save or export drafts before changing metadata language, rescanning or exiting.
• External subtitles can be checked offline, matched from separate SRT, ASS, SSA and ZIP files, or searched online by catalog ID. Compare candidate lines at the same timestamps. Review single-file replacements after an offline check. Failed searches can be retried.
• Optional duration checks read container headers for MP4, M4V, MOV, MKV, WebM and AVI. They neither extract audio nor decode video. A missing header or read limit may leave the duration unknown. Reading a remote file can generate network traffic.
• Minimize the progress panel to continue working. Tasks lets you reopen progress and pending previews, stop current work or remove queued items. A pending write pauses the queue. Exiting clears queued work. Return to the same list after a task. Rescan after moves or failed verification.
• Folder history stores read-only snapshots by volume and directory. The first scan establishes a baseline. New paths count as new items, including some renamed or moved files. Repeat scans list files and reuse unchanged records. Hold Shift while scanning to force a recheck. Disabling index access keeps old records.
• Themes offers Mint Air, Aurora Glass, Pop Stickers, Cream Pudding and Film Room. Choose normal or compact spacing. Cancel restores the previous appearance.
• Settings controls network permission, translation services, sign-in, indexing, duration checks and filename tests. Session permission expires on exit. Always allow persists. Offline only disables online lookups and prompts. If translation fallback is enabled, two services may receive the same text.
• Activity and exports may contain real paths and titles. Keep local records private. A privacy mask changes only what is displayed. Do not share media, credentials or full logs when reporting a problem.

Important

This build focuses on Japanese movie catalog IDs, including JAV. Some optional sources may contain adult material. Use only media you have permission to manage. Check provider terms. Keep independent backups. A stopped or failed batch can leave completed changes in place. There is no automatic rollback for the whole batch. Use a fresh writable directory for upgrades and retain earlier backups.
See PRIVACY.md, THIRD_PARTY.md and LICENSE in this folder.

─────────────────────────────────────

本地影音 LocalMedia 0.1.6　｜　Windows x64 便携版
轻量化、本地优先的专业影片管理工具

0.1.6 当前版本适用范围
本版面向日本影片，基于番号识别和整理本地媒体资料。已在日本 AV 影片场景中测试通过。识别结果仍需核对，尤其是多番号、分段或多片混放的目录。
常规电影和电视剧匹配仍在规划中。

语言设置
打开「设置中心 → 语言与地区」，选择后点「保存语言」。界面默认跟随 Windows，中文环境显示简体中文，其他环境显示英文。资料与字幕分别默认跟随界面，也可单独指定中文或英文。资料另有「保留原文」，不调用机器翻译。
语言切换不会改写已有文件。正在处理任务或等待确认时，请先结束或取消。切换资料语言前请保存或撤销片名草稿。本机片名表和翻译缓存按目标语言区分。
字幕检查、筛选和补齐均使用当前目标语言。新字幕使用 .zh-CN.srt 或 .en.srt。中英字幕可以共存。语言判断可能有误，尤其是短句、双语或非标准标注，写入前请试读核对。不会整份机翻字幕。
资料源提供可靠译名、简介时优先使用。缺少目标语言时可在任务中选用联网翻译。来源未提供简介时可能留空。补缺时保留已有简介。语言切换本身不请求联网。

批量升级片名
选择「资料和封面」或「仅 NFO」时，默认片名跟随资料语言。已有目标语言的标题保留。需要保留其他自定义标题时请选择「保留显示标题」。没有可靠译名时，勾选「缺少译名时联网翻译日文原名和可用简介」可从日文原名直接翻译。预览对照后再确认，片名同步时强制备份。

NFO 双语资料
1. 在「设置中心 → 语言与地区」选择资料语言，展开「NFO 资料语言高级设置」检查选项，再点「保存语言」。可查看内置多语言对照表。49 组词条按完整词匹配，未匹配项保留原文。
2. 只想把日文片名译成英文时，将资料语言设为英文，进入「片名自定义 → 翻译 / 重译」。选择 Google 网页版、MyMemory 或 Google 失败后再尝试 MyMemory。原名字段不变。默认保护自定义标题。翻译失败保留旧标题。
3. 新建 NFO 可采用来源提供的译名、简介、演职员、厂商、分类和标签。没有可靠原名不创建。人名和厂商只采用来源对应的名称，不机翻。英文姓名缺失时保留原文。
4. 进入「资料与封面 → 资料语言转换」，选择中文或英文。目标语言只用于转换任务，不改全局设置。可按标题和简介筛选疑似语言不匹配项，短标题、纯汉字日文和混合语言可能误判。勾选已有 NFO 的影片和需要转换的字段，点击「预览转换」。只改片名时只选「显示标题」。确认后先备份，再写入预览中的变更。保留原名、日期、编号和封面。原名冲突或结构不明时跳过。
5. 「一键补齐」只补缺少的 NFO、封面和目标语言字幕文件。已有 NFO 如需补空缺字段，使用「资料与封面 → 补充缺失 → 只补缺失字段」，核对差异后备份并写入。联网翻译默认关闭。离线时使用本机资料和译文缓存。
6. 解压到新目录后，程序不会自动迁移旧版本的缓存和设置。请保留旧目录中的备份。

启动
完整解压到本机固定磁盘的独立可写目录，避开同步盘、目录链接和媒体目录。
双击 LocalMedia.exe。请保留同目录的核心程序、DLL、规则文件和 JavDB 子目录。
运行需要 .NET Framework 4.8 与 Microsoft Edge WebView2 Runtime x64。无需安装 Go、Node 或 Office。
程序未进行代码签名。同一 Windows 会话一次只开一个窗口。

0.1.6 使用提示
• 在「文件管理 → 影片查重」点「浏览添加」，选好后可「继续添加」。也可以直接添加工作台目录，或在路径栏输入路径按回车。可移除列表中的目录，这不会移除磁盘文件。
• 在「一键补齐」中勾选缺项，顶部显示本次涉及的目标数。每项任务只处理对应缺项。混放目录需查看同层文件名，分段、依赖目录识别的条目需要核验关联目录。全库变动请主动扫描。
• 进度窗口收起后，点任务中心顶部「展开进度」即可恢复当前任务。任务已结束时可查看结果，等待确认时可核对计划。
• 在右上角或设置中心打开「皮肤中心」，预览并保存薄荷空气、极光玻璃、撞色贴纸、奶油布丁或胶片放映室。初次启动和恢复默认使用薄荷空气。皮肤离线可用，缺少设计字体时会使用本机字体。可选标准或紧凑列表。取消会恢复原设置，保存仅写入本机资料下的外观.txt。
• 点击左上角标志返回工作台，保留当前清单。路径旁的 ▾ 打开目录历史，× 关闭当前目录并清除临时字幕来源，不删除磁盘文件。存在草稿时先提示，队列忙时需先处理任务。
• 在工作台点击「待核对」。点单行「核对」查看文件、候选、归属和原因，可选择或手动填写番号。表头可跨页勾选，批量确认限唯一且符合条件的番号。多候选请逐项处理。忽略本次只影响本轮筛选。
• 人工确认只保存到「本机资料/确认番号.json」，独立于扫描索引。当前目录的有效记录可通过「确认历史」查看，点详情可撤销。移动文件或更改属性可能使记录失效。撤销确认不回滚已写入的文件。
• 同目录多片建议先分文件夹。确认各片互相独立后，才可按各自视频文件名生成 .nfo 和 -poster.jpg，共享 movie.nfo、poster.jpg 保留。字幕仍按原文件名匹配。写入前须核对文件数及兼容性提醒。确认番号不会绕过同名冲突、分段、NFO 归属和写前检查。
• 「确认并一键补齐」仅对该批已通过核验的目标准备任务，仍需预览并确认。
• 影片工作台集中提供一键补齐、补资料与封面、批量升级、片名自定义、中英文字幕。侧栏「资料与封面」可进入资料体检、补充缺失、批量升级、资料语言转换、封面管理和高级选项。
• 未勾选时，一键补齐的范围为本次筛选内可处理的全部目标。可分别勾选项目，按组预览、确认。缺少原名或翻译来源时跳过对应项目。仅离线时，填写本地字幕目录可加入字幕匹配。
• 任务默认先显示进度窗口。点「转入后台」或窗口右上角的减号收起，右上角任务中心可查看进度、取消排队、停止运行或打开待确认预览。可在运行时切换栏目、最小化到任务栏。运行中的任务按顺序执行，等待写入确认时暂停后续任务。退出后排队任务不会重放。
• 返回可继续处理同一张表。通常只刷新涉及的资料行。移动视频、目录变化或核验失败时请重扫。离开预览可从任务中心找回，点击取消会丢弃该预览。
• 本机资料下的「影片索引」按卷和目录身份保存各目录的最近快照，包含明文路径和资料，请勿外传。启动时可手动恢复。历史快照只读，未核验连接状态，需主动扫描后操作。
• 第一次扫描建立基准。新增按相对路径判断，新路径、移动或改名可能计作新增。复扫仍枚举文件，依照文件名、大小、修改时间和规则等复用未变资料。按住 Shift 点击扫描可强制复查。可在设置中心停用索引读写，保留旧记录。
• 左下角与设置中心共用联网权限。纯净版默认每次联网前询问，可选本次运行允许、始终允许或仅离线。本次允许在退出后恢复询问，始终允许跨启动保存。仅离线不会弹出联网请求。
• 设置中心的读取视频容器时长默认关闭。开启后字幕任务会尝试只读解析 MP4、M4V、MOV、MKV、WebM、AVI 标头中的时长，按字幕结束时间显示差值。不读取音轨或解码画面。远程目录会产生网络读取。未知格式、无时长头或超出读取限制时显示未知。

操作
• 影片工作台　选择目录或粘贴完整路径。点击扫描，核对识别、分段、资料、图片和外挂字幕。点击统计项筛选。扫描不会改动影片文件。
• 文件管理 → 影片查重　一个总目录包含本层和所有下级。添加多个互不重叠的目录后，可选全范围、目录内部或跨目录查重，按编号、版本和时间比较。仅报告疑似重复，不读取视频内容做比对，没有删除操作。
• 文件管理 → 分文件夹　仅列当前层。可全选可整理项、反选、取消全选。核对源和目标后再次确认。只移动所选合格文件，保留原文件名。存在附件、冲突等情况会跳过。
• 补资料与封面　选择资料和封面、仅 NFO 或仅封面。仅新增缺项。缺可靠原名时不新建 NFO。已有封面默认保留。
• 批量升级　单独预览已有资料或已有封面的变更。默认备份并限制降级。可点击行内「选图」并排查看原图与候选，点击图片放大。关闭备份会失去恢复原件的机会。
• 片名自定义　直接编辑或从 Excel 粘贴多行。保存本机只更新本机片名表。预览仅改显示标题会先备份已有 NFO，定位并更新 title，保留其他字段。没有 NFO 可先保存本机。
• 中英文字幕　支持离线检查、从其他目录匹配 SRT、ASS、SSA 和 ZIP、批量补缺、单号查询、单片备份替换和失败重试。单片操作先做离线检查。可并排试读译文，按时间对照。未核实音画同步。
• 处理记录　预览、报告与备份放在程序旁「本机资料」内。用工作台导出 Excel。查重还生成 CSV 和 HTML。记录和导出含明文路径、片名，隐私遮罩只影响界面。
• 设置中心　可管理联网权限和本地索引，选择翻译来源、核对登录和缓存、试验文件名识别。只有选择相应联网功能才向来源提交编号、片名或可用简介。翻译回退可能把相同待译内容发送到第二家服务。

注意
表头全选覆盖当前筛选的所有页，筛选外的行不参与本轮工作台操作。草稿只保留在当前会话，重新扫描或退出前请先保存或导出。扫描结果默认在本机保存，手填草稿不会写入索引。
确认后会实际新增、修改文件或移动视频。任务中止不会撤销已完成的项，多文件任务可能部分成功，请先核对处理记录再重扫。没有整批自动还原功能。
可选择本机、移动盘、映射盘和共享路径。首次使用请先用副本验证。网络共享、断盘和在线服务未在本次测试中实测。
「本机资料」可能包含片名、缓存、独立浏览器资料和备份，请勿分享。更换版本请使用新目录，保留旧目录备查。
