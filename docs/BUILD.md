# Building LocalMedia on Windows x64

[简体中文 ↓](#build-zh)

Use a short, writable local path, preferably with PowerShell 7. Install a standard x64 Go SDK and .NET Framework 4.8 with `csc.exe` and `cvtres.exe`. Local builds used Go 1.27.5. The app requires WebView2 Runtime. Node.js, Office and Python are unnecessary.

From the repository root, choose an output directory that does not exist.

```powershell
.\build.ps1 -Test
```

To specify a Go installation or make a second build, use a fresh destination.

```powershell
.\build.ps1 -GoExe 'C:\Go\bin\go.exe' -OutDir '.\dist\second' -Test
```

The test switch runs `go vet` and the Go tests on temporary samples. Two report-directory tests may skip when Windows denies symbolic link creation. Keep tests away from real media libraries, shares, accounts and personal caches.

## How it works

- The build uses [local dependencies](../THIRD_PARTY.md) in `source/third_party` and `JavDB`, disables automatic Go downloads and verifies three WebView2 file hashes. Investigate a mismatch before changing checksums. GitHub Actions uses network access to prepare the runner.
- `.build` contains temporary source copies, caches, generated Windows resources and test output. The icon and version scripts generate resources locally. Keep intermediate files out of commits.
- `build-shell.ps1` embeds the interface and English labels. `scripts/build-helpers.ps1` builds the two browser helpers. Launch `dist/LocalMedia.exe`. Build timestamps can affect checksums.
- If a build fails, check SDK paths, permissions and security software logs. Retry in a new directory. Keep existing user data intact.

## Source map

| Area | Start here |
| --- | --- |
| Desktop window, folder selection and interface | `ui/Desktop.cs`, `ui/index.html` |
| Tasks, progress and confirmation | `source/gui.go`, `source/gui_types.go` |
| Identification, multipart files and index | `source/dedup/`, `source/gui_scan.go`, `source/gui_history.go` |
| Artwork and title-only edits | `source/compare.go`, `source/title_xml.go` |
| Languages and NFO conversion | `source/languages.go`, `source/locales/`, `source/nfo_convert.go` |
| Subtitle timing and container duration | `source/subtitle_duration.go`, `source/gui_duration.go` |
| Pre-write checks and moves | `source/gui_recheck.go`, `source/plan.go`, `source/folder/` |

## Package a release

Run `.\scripts\package.ps1` in a clean checkout. It checks PNG metadata and version consistency, tests and compiles the app, then packages the listed files and writes `SHA256SUMS.txt` in a new `release` folder. Test a separate extracted copy. Never redistribute a folder that has already run.

---

<a name="build-zh" id="build-zh"></a>

# Windows x64 构建与代码导览

## 准备环境

使用本机可写短路径，建议 PowerShell 7，安装标准目录布局的 64 位 Go SDK 和 .NET Framework 4.8（含 `csc.exe`、`cvtres.exe`）。本地验证使用 Go 1.27.5。运行程序需要 WebView2 Runtime x64。无需 Node、Office 或额外安装 Python。

在仓库根目录执行以下命令，目标目录必须尚不存在。

```powershell
.\build.ps1 -Test
```

若 Go 未加入 PATH 或需要再次编译，可指定新目录。

```powershell
.\build.ps1 -GoExe 'C:\Go\bin\go.exe' -OutDir '.\dist\second' -Test
```

`-Test` 会执行 `go vet` 和完整 Go 测试。测试使用临时样本。缺少创建符号链接权限时，两个报告目录保护用例可能跳过，请检查日志。不要让测试接触真实媒体、账号、共享目录或个人缓存。

## 构建过程

- 本地依赖在 `source/third_party` 和 `JavDB`，详见[第三方清单](../THIRD_PARTY.md)。构建脚本禁用 Go 自动下载依赖和工具链，并逐个核对三份 WebView2 组件的 SHA-256。校验失败时请先复核组件来源，避免直接改摘要。GitHub Actions 需要联网准备运行环境。
- `.build` 下有隔离的源码副本、缓存、测试输出和中间文件。`scripts/build-icon.ps1` 从 `ui/app.ico` 创建临时 Windows 图标资源，`scripts/core-version.ps1` 写入核心程序版本信息，避免提交含编译路径的中间文件。
- `build-shell.ps1` 把 HTML 和图标嵌入桌面程序。`scripts/build-helpers.ps1` 构建两个独立浏览器助手。启动时只打开 `dist/LocalMedia.exe`。编译时间戳等因素可能使不同构建的文件摘要不同。
- 若构建失败，请先检查 SDK、目录权限及安全软件日志。修复后选择新的输出目录，保留旧目录中的用户资料。

## 阅读源码

| 关注点 | 入口 |
| --- | --- |
| 桌面窗口、目录选择、消息通道 | `ui/Desktop.cs`、`ui/index.html` |
| 操作分派、进度、计划确认 | `source/gui.go`、`source/gui_types.go` |
| 识别、分段、扫描与索引 | `source/dedup/`、`source/gui_scan.go`、`source/gui_history.go` |
| 封面判档、标题局部更新 | `source/compare.go`、`source/title_xml.go` |
| 多语言和 NFO 转换 | `source/languages.go`、`source/locales/`、`source/nfo_convert.go` |
| 字幕时间轴、可选容器时长 | `source/subtitle_duration.go`、`source/gui_duration.go` |
| 写入前核验、文件整理 | `source/gui_recheck.go`、`source/plan.go`、`source/folder/` |

## 生成便携包

从干净的源码根目录运行 `.\scripts\package.ps1`。脚本会检查仓库品牌图和界面截图中是否有内容凭证、文本、时间或 EXIF 数据，检查主程序和核心程序的版本是否一致。该脚本重新测试、编译，仅打包明确列出的文件，输出到新的 `release` 目录，并生成 `SHA256SUMS.txt`。不能复用已运行的版本目录。请在解压副本上验证启动，勿将运行后的数据重新压缩分发。
