# 代码签名

Windows 的 SmartScreen 会对“未签名 + 带下载标记”的可执行文件弹出“Windows 已保护你的电脑”。这个提示无法通过图标、清单或打包方式消除，只有代码签名才能让程序直接运行。

发行工作流已内置签名步骤。配置好下列机密后，推送 `vX.Y.Z` 标签即可产出带签名的发行包；没有配置时工作流会跳过签名，发行包保持未签名。

| 机密 | 内容 |
| --- | --- |
| `WINDOWS_SIGNING_CERTIFICATE` | `.pfx` 文件的 Base64 编码内容 |
| `WINDOWS_SIGNING_PASSWORD` | `.pfx` 的打开密码 |

签名步骤会调用运行器自带的 `signtool.exe`，使用 SHA-256 摘要与 DigiCert 时间戳服务器，并在打包前校验签名。

## 证书来源

- **OV 证书**：以组织或个人身份签发的代码签名证书。SmartScreen 仍然会对首次出现的发布者提示一次，但信誉积累后基本不再拦截。价格以颁发机构当前报价为准。
- **EV 证书**：带硬件令牌的扩展验证证书，信誉建立更快，费用也更高。
- **Azure Trusted Signing**：微软的云端签名服务，证书保存在 Azure 中，密钥不出云。需要 Azure 订阅并创建 Trusted Signing 资源，费用以 Azure 当前定价为准。
- **SignPath Foundation**：面向开源项目的免费签名通道，需要在 SignPath 申请并绑定本仓库。

## 本地导出 PFX

在安装了代码签名证书的 Windows 机器上导出证书，包含私钥并设置密码：

```powershell
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Export-PfxCertificate -CertStoreLocation Cert:\CurrentUser\My\<证书指纹> `
  -FilePath "$env:USERPROFILE\oslogs-signing.pfx" -Password (Read-Host -AsSecureString)
[Convert]::ToBase64String([IO.File]::ReadAllBytes("$env:USERPROFILE\oslogs-signing.pfx"))
```

把输出的字符串写入仓库机密 `WINDOWS_SIGNING_CERTIFICATE`，把密码写入 `WINDOWS_SIGNING_PASSWORD`。机密只对受信任的分支和标签生效，不会出现在日志里。

## 校验签名

下载发行包后可以在本机确认签名状态：

```powershell
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Get-AuthenticodeSignature .\配置中心.exe | Format-List Status,SignerCertificate
```

`Status` 为 `Valid` 表示签名有效。签名只说明发行包来自该证书持有者，仍然要核对发行页上的 `SHA256SUMS.txt`。

## 不签名的替代方案

发行包内的 `Unblock.bat` 可以一次性清除下载标记，右键文件 →“属性”→“解除锁定”效果相同。配置中心在启动后也会自行删除自身以及已安装 MCP 服务的标记，因此第二次双击不会再出现提示。这些做法能消除提示，但无法提供签名带来的发布者信誉。
