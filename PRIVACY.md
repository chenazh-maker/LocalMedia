# Local data and online services

[简体中文 ↓](#privacy-zh)

**For a first scan, choose Offline only and use a copy of a small folder.** This setting controls application lookups. Mapped drives and NAS shares still use the network. Windows and WebView2 have their own network behavior.

## What stays on the computer

The `本机资料` folder beside the app can contain plain-text paths, library snapshots, confirmed IDs, settings, local title lists, translations, cached requests, reports, backups and a separate browser profile with sign-in data. Keep that folder private. Do not publish or sync the application directory.

- The privacy mask changes the display only. Check paths, dialogs and task names before sharing screenshots. Spreadsheets and HTML reports may contain names and locations.
- Closing a folder leaves history intact. Keep copies of backups before switching versions.
- Duplicate checks compare identification results. Optional duration checks read supported container headers and compare the last subtitle timestamp. They cannot verify audio sync.

## Network choices

Fresh installations ask before online tasks. Session permission ends at exit. Persistent permission lasts until changed in Settings or the lower-left network menu. You can return to asking or switch to offline mode at any time.

### Language preferences in 0.1.6

`本机资料/languages.json` stores interface, metadata and subtitle preferences. Changing them uses local resources and does not rewrite media. The persistent index can store subtitle states for both languages and movie descriptions. Title lists, translations and retry lists are separated by language.

Metadata conversion requires an explicit action. A lookup can use a matching record from R18.dev after checking the ID and original title. LocalMedia does not download entire databases. If you opt into machine translation, providers can receive Japanese titles and available descriptions, including a Japanese plot from an existing NFO. People, studios and custom tags are not submitted as separate translation fields. Glossary matching is local. Conversions and field completion keep NFO backups in the operation record.

### Online destinations

Only a subset of these services is used for each task. The selection depends on the catalog ID, cache, sign-in, translation options and availability. IDs and titles can reveal viewing preferences.

| Function | Domains | Data sent |
| --- | --- | --- |
| Publisher lookup | `madonna-av.com`, `attackers.net`, `dasdas.jp`, `s1s1s1.com`, `www.mousouzoku-av.com`, `dahlia-av.jp`, `moodyz.com`, `ideapocket.com`, `premium-beauty.com`, `chijo-heaven.com` | Catalog number in the path, routed by prefix |
| Search and details | `javdb.com`, `www.javdb.com`, `www.javbus.com`, `www.javlibrary.com`, `r18.dev` | IDs, search parameters and detail paths |
| Additional metadata | `www.njav.com`, `javland.com`, `www.mgstage.com`, `www.javdatabase.com`, `javtrailers.com` | Catalog IDs, search terms, item paths or product IDs |
| Publisher images | `awsimgsrc.dmm.co.jp`, `pics.dmm.co.jp`, `awsimgsrc.dmm.com`, `pics.dmm.com`, `img.r18.com`, `pics.r18.com` | Product IDs, image paths and query parameters |
| Covers and thumbnails | `jdbstatic.com`, `jdbimgs.com`, `static.javcdn.vip`, plus permitted image hosts | Image paths and resource IDs, also on permitted provider hosts |
| Xunlei subtitle search and download | `api-shoulei-ssl.xunlei.com`, `subtitle.v.geilijiasu.com` | Catalog numbers and candidate URLs. No video content hash is calculated or sent. |
| Subtitle Cat | `www.subtitlecat.com`, `subtitlecat.com` | Catalog numbers, candidate pages and subtitle links |
| Google Translate | `translate.google.com` | Original title or available description and language pair, through the browser helper |
| MyMemory | `api.mymemory.translated.net` | Text, language pair and options. Fallback can send the same text to a second service. |
| JavDB sign-in | `javdb.com`, `www.javdb.com` | The sign-in page receives your input. A separate browser profile can retain session cookies for subsequent requests. |

Some providers redirect between the base domain and `www`. Images may come from subdomains of the listed sites, including javdb.com, javbus.com, jdbstatic.com, jdbimgs.com, javlibrary.com and r18.dev. See `source/fallback.go`, `source/catalog_art.go`, `source/redirects.go` and `source/subtitle_sources.go`.

This list covers requests constructed or checked by the app. Embedded pages may load other scripts, images and verification services. Proxies, DNS, system traffic and WebView2 requests are outside the list. Providers can generally see your IP address, time and client information. Direct requests use `LocalMedia/0.1.6`. Browser helpers use their browser identity.

Some sources may contain adult material. Follow local age restrictions and service terms. External services can change or stop working.

## Before writing

Test copies first. Review targets and backups before confirming file creation, replacements or moves. Stopping does not undo completed actions. If something goes wrong, keep local reports and backups private.

---

<a name="privacy-zh" id="privacy-zh"></a>

# 本地资料与联网说明

**第一次试用，建议在左下角选择「仅离线」，再用一个独立的样本目录扫描。** 该选项控制应用内的在线查询。访问映射盘、共享目录或 NAS 仍会产生网络文件读写，系统和 WebView2 的网络行为也由各自设置控制。

## 哪些内容会留在电脑上

程序旁的「本机资料」可能包含路径、扫描索引、确认记录、设置、片名、译文、请求缓存、报告、备份以及独立浏览器的登录状态。部分数据是明文。请限制所在文件夹的访问，不要把运行目录整体上传或同步到公开位置。

- 界面遮罩只改变显示。截图前还需查看路径栏、弹窗和任务名称。
- 关闭目录不会删除历史记录。更换版本前先退出程序，核对并单独保管需要的备份。
- Excel、CSV 和 HTML 报告可能包含目录结构和片名。反馈问题请改用虚构数据。
- 影片查重按识别结果比较。字幕时长对照默认关闭，启用后会读取支持格式的容器标头，仅用于估计时间差，不能验证音画同步。

## 选择联网时会发生什么

纯净版默认联网前询问。本次运行允许在退出后失效，始终允许会保存到下次启动。可随时在设置中心改回询问或离线。

### 0.1.6 语言设置

界面、资料和字幕偏好保存在程序旁的 `本机资料/languages.json`。切换语言只使用本机资源，不会发送翻译请求或自动更改媒体文件。启用持久索引后，会保存两种字幕的识别状态，可能包含影片简介。译名表、翻译缓存与字幕重试列表按语言分开。请勿分享本机资料目录。

资料语言转换只在主动执行时发生。使用来源资料时可能按番号向既有来源查询对应条目，包括按相同番号和原名核对的 R18.dev 补充资料。不下载全量数据库。转换前可选择是否联网翻译日文片名及简介，包括已有 NFO 中的日文简介。演员、导演、厂商和自定义标签不会作为独立字段送去翻译。对照表在本机匹配。转换和补字段的记录目录中包含原 NFO 备份。

Changing languages is local. Online lookups may send catalog IDs. When machine translation is enabled, the selected service can receive original titles and available descriptions, including Japanese plots from existing NFOs during conversion. Fallback can send the same text to a second provider. Local records may contain paths, titles and summaries.

### 0.1.6 联网目标

下表按源码列出联网功能的主要请求目标与允许的候选来源。一次操作只会使用其中一部分，具体取决于编号、缓存命中、服务可用性、翻译选择和登录状态。编号与片名本身也可能透露观看偏好。

| 功能 | 域名 | 发往服务的内容 |
| --- | --- | --- |
| 发行方资料核对 | `madonna-av.com`、`attackers.net`、`dasdas.jp`、`s1s1s1.com`、`www.mousouzoku-av.com`、`dahlia-av.jp`、`moodyz.com`、`ideapocket.com`、`premium-beauty.com`、`chijo-heaven.com` | 根据番号前缀选择发行方，在页面路径中使用作品编号 |
| 番号检索、详情查询 | `javdb.com`、`www.javdb.com`、`www.javbus.com`、`www.javlibrary.com`、`r18.dev` | 番号、查询参数、站内条目标识或作品页路径 |
| 补充资料检索 | `www.njav.com`、`javland.com`、`www.mgstage.com`、`www.javdatabase.com`、`javtrailers.com` | 番号、搜索条件、详情页路径或商品编号 |
| 发行图片与候选封面 | `awsimgsrc.dmm.co.jp`、`pics.dmm.co.jp`、`awsimgsrc.dmm.com`、`pics.dmm.com`、`img.r18.com`、`pics.r18.com` | 商品标识、图片路径和资源地址附带的查询参数 |
| 站点封面与缩略图 | `jdbstatic.com`、`jdbimgs.com`、`static.javcdn.vip` 及前述资料站点允许的图片域名 | 封面或缩略图资源路径，可能含编号、图片标识和查询参数 |
| 迅雷字幕搜索与候选下载 | `api-shoulei-ssl.xunlei.com`、`subtitle.v.geilijiasu.com` | 使用番号搜索，按候选链接获取字幕。此处不计算或发送视频内容哈希 |
| Subtitle Cat 字幕检索与下载 | `www.subtitlecat.com`、`subtitlecat.com` | 搜索用番号、候选详情页和字幕资源路径 |
| Google 网页翻译 | `translate.google.com` | 待译片名或可用简介、源语言和目标语言，由独立浏览器助手打开 |
| MyMemory 翻译 | `api.mymemory.translated.net` | 待译片名或可用简介、语言对和翻译选项。启用回退时，同一待译内容可能交给两家服务 |
| JavDB 登录与已登录查询 | `javdb.com`、`www.javdb.com` | 登录页接收用户输入。独立浏览器配置可能保留会话 Cookie，并在查询时按站点规则携带 |

部分资料站点允许 `www` 与主域名之间跳转。图片候选还可能使用 `javdb.com`、`javbus.com`、`jdbstatic.com`、`jdbimgs.com`、`javlibrary.com`、`r18.dev` 及补充资料站点的子域名。具体校验规则见源码 `source/fallback.go`、`source/catalog_art.go`、`source/redirects.go` 和 `source/subtitle_sources.go`。

上述域名按程序主动构造或校验的请求整理。浏览器加载第三方网页时，网页还可能请求其他脚本、图片、验证服务等资源。系统网络设置、代理、DNS 和 WebView2 自身流量不在此表内。服务端通常能看到来源 IP、请求时间和客户端信息。核心程序的直接 HTTPS 请求使用 `LocalMedia/0.1.6`，浏览器助手使用浏览器自身的标识。

部分来源可能包含成人内容。请遵守访问地的规定、年龄限制和各服务条款。外部服务可能变更或停止工作。

## 写入前

先用副本试用，再逐项核对目标与备份。确认后可以创建资料、替换附件或移动选定视频。停止任务不会自动回滚已经完成的操作。若出现异常，请保留本地备份和处理记录，不要直接把它们贴到公开讨论区。
