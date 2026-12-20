# 代码签名

Windows 对未签名程序会显示“未知发布者”，并从下载文件上弹出“Windows 已保护你的电脑”。图标、清单、单文件打包都消除不了这个提示，只有代码签名可以。

先说明一个容易踩坑的前提：**2023 年 6 月起，公开信任的代码签名证书不允许把私钥导出成 PFX 文件**，私钥必须保存在硬件令牌或云 HSM 中。所以“买张证书、导出 PFX、塞进仓库 secret”这条老路，对现在新签发的证书基本走不通。下面按可行性排序。

## 方案对比

| 方案 | 费用 | 发布者显示 | 是否适合本项目 |
| --- | --- | --- | --- |
| SignPath Foundation | 免费 | SignPath Foundation | 最合适，开源项目专用，直接对接 GitHub Actions |
| Azure 受信任签名 | 约 10 美元/月 | 你的组织 | 2025 年 4 月起暂时只接受美国、加拿大组织 |
| 商业 OV / EV 证书 | OV 约 1000–2500 元/年，EV 更高 | 你的公司或个人 | 需要企业资质、硬件令牌，个人申请门槛高 |
| 不签名 | 0 | 未知发布者 | 已内置 `Unblock.bat` 与自解封兜底 |

## 方案 A：SignPath Foundation（推荐）

SignPath 为开源项目免费签名，私钥保存在他们的 HSM 里，签名通过 GitHub Actions 触发，本仓库的工作流已经接好。

### 前提条件

SignPath 的审核会检查以下几点，本仓库的情况如下：

| 要求 | 本项目 |
| --- | --- |
| 公开仓库、OSI 认可的开源许可 | MIT，满足 |
| 只在 GitHub 托管运行器上构建 | 满足 |
| 已有可下载的发行版 | 满足，见 [Releases](https://github.com/yc-2018/opensearch-log-mcp/releases) |
| 下载页说明软件功能 | 满足，README 有完整说明 |
| 公开的代码签名策略页 | 满足，见 [CODE_SIGNING.md](../CODE_SIGNING.md) |
| 只签自己的二进制，无商业双许可 | 满足 |
| GitHub 与 SignPath 账号开启双重验证 | 需要你自行确认 |

### 申请步骤

1. 用 GitHub 账号登录 <https://signpath.org>，在申请页填写项目信息。可直接使用下面的文字：

   > Project: OpenSearch 日志 MCP (opensearch-log-mcp)
   > Repository: https://github.com/yc-2018/opensearch-log-mcp
   > License: MIT
   > Description: A read-only MCP server plus a configuration center for querying OpenSearch and OpenSearch Dashboards logs from AI agents. Distributed as a single Windows x64 executable built by GitHub Actions. The configuration center runs locally and stores data source settings in a local JSON file. No telemetry.
   > Release page: https://github.com/yc-2018/opensearch-log-mcp/releases
   > Code signing policy: https://github.com/yc-2018/opensearch-log-mcp/blob/main/CODE_SIGNING.md

2. 审核通过后，SignPath 会给出组织、项目、签名策略和工件配置的标识。在 GitHub 仓库的 **Settings → Secrets and variables → Actions** 中添加：

   | 类型 | 名称 | 值 |
   | --- | --- | --- |
   | Variable | `SIGNPATH_ORGANIZATION_ID` | SignPath 组织 ID |
   | Variable | `SIGNPATH_PROJECT_SLUG` | 项目 slug |
   | Variable | `SIGNPATH_SIGNING_POLICY_SLUG` | 签名策略 slug |
   | Variable | `SIGNPATH_ARTIFACT_CONFIGURATION_SLUG` | 工件配置 slug，可留空使用默认配置 |
   | Secret | `SIGNPATH_API_TOKEN` | 具有提交权限的 API 令牌 |

3. 在 SignPath 后台新建工件配置。GitHub 上传的工件是 ZIP，根节点用 `<zip-file>`，路径按“工件名/文件名”书写：

   ```xml
   <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
     <zip-file>
       <pe-file path="unsigned-configurator/配置中心.exe">
         <authenticode-sign/>
       </pe-file>
     </zip-file>
   </artifact-configuration>
   ```

4. 推送 `vX.Y.Z` 标签。工作流会先上传未签名程序，再提交签名请求；**每次发行都需要你在 SignPath 里手动批准**，批准后自动下载签名结果、校验签名并打包。

### 需要知道的取舍

- 证书签发给 SignPath Foundation，Windows 属性里**发布者显示为 SignPath Foundation**，不会显示你的名字。这是免费服务的条件。
- 签名能消除“未知发布者”。但 OV 证书对全新发布者仍可能触发一次 SmartScreen 的“无法识别的应用”，随着下载量增长会消失。想立刻免提示只能上 EV 证书。
- 所有签名作业必须跑在 GitHub 托管运行器上，不能自建 runner。

## 方案 B：Azure 受信任签名

微软的云签名服务，证书由微软管理，发布者可显示为你验证过的组织，费用约 10 美元/月。需要注意：2025 年 4 月起该服务**暂时只接受美国、加拿大组织**，个人与组织资格都以官方页面为准。开通后可改用 `azure/trusted-signing-action`，把本仓库的签名步骤替换掉。

## 方案 C：商业 OV / EV 证书

向 DigiCert、Sectigo、GlobalSign 或国内的证书机构申请。要点：

- 需要营业执照或个人身份证明，并完成电话或视频核验。
- 私钥必须放在硬件令牌或云签名服务里，证书不再以 PFX 形式交付。签名时使用 CA 提供的签名工具（如 DigiCert KeyLocker、Sectigo Signing Manager）或云 HSM。
- EV 证书能立即获得 SmartScreen 信誉，OV 需要时间积累。

如果你拿到的是**可以导出的旧证书或 PFX**，本仓库的 `release.yml` 里保留了这条路径，配置 `WINDOWS_SIGNING_CERTIFICATE`（PFX 的 Base64）与 `WINDOWS_SIGNING_PASSWORD` 两个机密即可；它在没有配置 SignPath 时生效。

## 方案 D：先不签名

发行包内附 `Unblock.bat`，可一次性清除整个目录的下载标记；也可以右键“配置中心.exe”→“属性”→勾选“解除锁定”。配置中心启动后还会自行删除自身与已安装 MCP 服务的标记，因此第二次双击不再提示。这些做法消除提示，但不提供发布者身份。

## 本地测试签名流程

自签名证书可以让流水线和校验命令跑通，但它不会被其他电脑信任，**不能替代上面的方案**：

```powershell
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject "CN=OpenSearch Log MCP Test" `
  -CertStoreLocation Cert:\CurrentUser\My
$password = ConvertTo-SecureString -String 'test' -Force -AsPlainText
Export-PfxCertificate -Cert $cert -FilePath "$env:TEMP\test.pfx" -Password $password
```

## 校验签名

```powershell
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Get-AuthenticodeSignature .\配置中心.exe | Format-List Status,SignerCertificate
```

`Status` 为 `Valid` 表示签名完整有效。签名只证明发行包来自该证书持有者，仍要核对发行页上的 `SHA256SUMS.txt`。
