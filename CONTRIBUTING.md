# Contributing to LocalMedia

[简体中文 ↓](#contribute-zh)

[Report a bug or suggest a change](https://github.com/chenazh-maker/LocalMedia/issues/new/choose). Include your LocalMedia and Windows versions, storage type, expected and actual results, and the smallest steps that reproduce the issue. Use fictional names such as `DEMO-101.mp4`. Leave out media, account details, cookies, real paths and full logs. Read [Security](SECURITY.md) before reporting anything sensitive.

For pull requests, describe the user problem, the scope of your changes and how you tested them. Include offline regression tests for changes to processing rules. Use fictional data for screenshots. Run `.\build.ps1 -Test` and explain skipped tests. See the [build guide](docs/BUILD.md).

Keep offline scanning, explicit online permission, pre-write verification, conflict checks and confirmation before moves. Never automatically rename or delete videos. Submit only content you have permission to distribute under the project license.

---

<a name="contribute-zh" id="contribute-zh"></a>

# 参与 LocalMedia

问题反馈请注明版本、Windows 版本、目录类型、预期和实际结果。用 `DEMO-101.mp4` 等虚构文件名描述最小复现步骤。不要附真实媒体、Cookie、账号、共享路径和完整日志。涉及安全风险时请看[安全反馈](SECURITY.md)。

提交改动时，请说明用户遇到的问题、改动范围和验证结果。业务逻辑变更请附离线回归用例。界面变更请附使用虚构样本的截图。提交前运行 `.\build.ps1 -Test`，说明测试跳过的原因。

保留默认离线可扫描、联网需授权、写前核验、冲突跳过和移动前确认。不要自动重命名或删除视频。请确认你有权提交所贡献的内容并按本项目许可分发。
