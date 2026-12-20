# Code signing policy / 代码签名策略

Free code signing is provided by [SignPath.io](https://about.signpath.io), and the certificate is issued by [SignPath Foundation](https://signpath.org).

## Roles

| Role | Person |
| --- | --- |
| Committer, reviewer, release manager | The repository owner, GitHub [@yc-2018](https://github.com/yc-2018) |

The repository owner is the only person who merges changes and pushes `vX.Y.Z` tags. Release binaries are built only by the public GitHub Actions workflow in this repository, on GitHub-hosted runners. Every release is signed only after the owner approves the signing request in SignPath.

## Privacy

The program contacts the network only on request by the user:

- It connects to the OpenSearch or OpenSearch Dashboards address that the user enters, to query logs and list indices.
- It requests `https://github.com/yc-2018/opensearch-log-mcp/releases/` when the user clicks the update check.
- It transfers nothing else and contains no telemetry.

Passwords are stored only in a local file next to the installed service and are never returned to the configuration page.

## License

MIT. This project is not sold and has no commercial edition.

---

## 中文说明

本项目由 [SignPath.io](https://about.signpath.io) 提供免费代码签名，证书由 [SignPath Foundation](https://signpath.org) 颁发。

- **提交者、审核者、发布者**：仓库所有者（GitHub [@yc-2018](https://github.com/yc-2018)）。只有他可以合并改动并推送 `vX.Y.Z` 标签。
- **构建来源**：发行包只由本仓库公开的 GitHub Actions 工作流在 GitHub 托管运行器上构建。
- **签名审批**：每次发行都需要所有者在 SignPath 中手动批准。
- **隐私**：程序只在你主动使用时连接你填写的 OpenSearch 地址；点击“检查更新”时访问本项目的 GitHub Releases。没有遥测，不向其他系统发送信息。
- **许可**：MIT，本项目不出售，没有商业版本。
