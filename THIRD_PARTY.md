# Components and design credits

[简体中文 ↓](#credits-zh)

The root MIT license covers LocalMedia's own code. Keep upstream licenses, notices and patent statements with redistributions.

| Component | Use | Included notices |
| --- | --- | --- |
| Go runtime and standard library | Compiled into the core | [License](licenses/Go-LICENSE.txt) |
| golang.org/x/image | Selected packages for local WebP decoding, version in source/go.mod | [License](licenses/x-image-LICENSE.txt) · [Patents](licenses/x-image-PATENTS.txt) |
| Microsoft WebView2 SDK | Desktop window and two browser helpers | [License](JavDB/LICENSE.txt) · [Notices](JavDB/NOTICE.txt) |

The V3.23 bundle supplied two managed assemblies and an x64 loader, all version 1.0.4443.33. The build copies them to the desktop and helper folders. Before 0.1.5, Windows reported valid, timestamped Microsoft Corporation signatures for the files below. LocalMedia executables are unsigned. Recheck origin, license and signatures after any dependency update.

| File in JavDB | SHA-256 |
| --- | --- |
| Microsoft.Web.WebView2.Core.dll | `93698a7f03ad4eb61e011223bb705e3c1a2a8b8d0585208b0db3fb09c6367816` |
| Microsoft.Web.WebView2.WinForms.dll | `ef557532dbb4c668cb3a0d56b8aae45266ec7a2e175da6c20180abf9a97787e0` |
| WebView2Loader.dll | `dd047a017443d2464760e48a135908e95a87d4b2a08e12e2b60ce54d94596044` |

Windows provides system fonts and needs .NET Framework and [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). Fonts and runtime installers are excluded. See [WebView2 distribution](https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution).

The author developed LocalMedia with help from Codex, building on the project's V3.23 command-line core and recognition rules. The author designed the five themes with Doubao Work and generated the play icon using GPT.

Third-party sites, movies, artwork, subtitles, accounts and trademarks retain their own terms and rights. Confirm that you have permission before accessing, storing or using any material.

---

<a name="credits-zh" id="credits-zh"></a>

# 第三方组件与来源

根目录 MIT 许可证适用于 LocalMedia 的自有代码。下列上游组件保留原许可、版权和专利声明。分发时请一并保留相关文件。

| 内容 | 用途 | 随附文件 |
| --- | --- | --- |
| Go 运行时及标准库 | 编译进入核心程序 | [Go 许可](licenses/Go-LICENSE.txt) |
| golang.org/x/image | 本地 WebP 解码所需的部分包，版本声明见源码中的 go.mod | [许可](licenses/x-image-LICENSE.txt) · [专利声明](licenses/x-image-PATENTS.txt) |
| Microsoft WebView2 SDK 组件 | Windows 窗口与两个浏览器助手 | [许可](JavDB/LICENSE.txt) · [第三方声明](JavDB/NOTICE.txt) |

### 离线依赖

以下三个文件沿用 V3.23 交接包，文件版本均为 1.0.4443.33。两份托管程序集和 x64 加载器在构建时复制到主程序及助手目录。0.1.5 发布前在 Windows 上使用 `Get-AuthenticodeSignature` 验证这三个文件，状态均为 `Valid`，签名者为 `Microsoft Corporation`，均有时间戳签名。此结论对应下表摘要所标识的三个文件，不代表 LocalMedia 的可执行文件已签名。升级依赖时应重新核对签名、来源和许可。

| JavDB 目录中的文件 | SHA-256 |
| --- | --- |
| Microsoft.Web.WebView2.Core.dll | `93698a7f03ad4eb61e011223bb705e3c1a2a8b8d0585208b0db3fb09c6367816` |
| Microsoft.Web.WebView2.WinForms.dll | `ef557532dbb4c668cb3a0d56b8aae45266ec7a2e175da6c20180abf9a97787e0` |
| WebView2Loader.dll | `dd047a017443d2464760e48a135908e95a87d4b2a08e12e2b60ce54d94596044` |

.NET Framework、[WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) 和系统字体由运行设备提供。仓库未附带浏览器运行时安装包或任何字体文件。WebView2 [分发文档](https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution) 说明了应用与运行时的关系。

### 项目来源

LocalMedia 由作者使用 Codex 协助开发，沿用同一项目的 V3.23 命令行核心和本地识别规则。五套皮肤依据作者用豆包工作制作的设计稿实现，播放图标由作者使用 GPT 生成。

项目不授予任何第三方网站、影片、封面、字幕、商标或账户的使用权。联网来源独立运营，使用前请确认你有权访问、保存和使用有关内容。
