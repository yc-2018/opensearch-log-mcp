# Privacy policy / 隐私政策

OpenSearch 日志 MCP is a local tool. It does not collect, transmit, or sell personal data to the project maintainer.

- There is no telemetry, analytics, or crash reporting.
- The configuration center listens only on the local loopback address and stores data source settings, including the password you enter, in a local JSON file on your computer. Nothing is uploaded to the maintainer.
- The program contacts the network only when you use it:
  - the OpenSearch or OpenSearch Dashboards address you enter, to query logs and list indices;
  - `https://github.com/yc-2018/opensearch-log-mcp/releases/` when you click "check for updates".
- Passwords are stored in plain text in the local configuration file. Use a read-only account, HTTPS, and restrict file permissions.

---

## 中文说明

本项目是本地工具，不会向项目维护者收集、传输或出售任何个人数据。

- 没有遥测、统计或崩溃上报。
- 配置中心只监听本机回环地址，并将你填写的数据源设置（包括密码）保存在本机 JSON 文件中，不会上传给维护者。
- 程序只在你主动使用时联网：连接你填写的 OpenSearch 或 OpenSearch Dashboards 地址来查询日志和读取索引；点击“检查更新”时访问本项目的 GitHub Releases。
- 密码以明文保存在本机配置文件中。请使用只读账号与 HTTPS，并限制文件访问权限。
