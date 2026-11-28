param([switch]$Check)
$ErrorActionPreference = 'Stop'
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$venv = Join-Path $dir '.venv'
$vpy = Join-Path $venv 'Scripts\python.exe'

function Get-SysPython {
    foreach ($n in @('py', 'python')) {
        $c = Get-Command $n -ErrorAction SilentlyContinue
        if ($c) { return [pscustomobject]@{ exe = $c.Source; name = $n } }
    }
    return $null
}

$sys = Get-SysPython

if ($Check) {
    if ($sys) { Write-Host ("找到 Python: " + $sys.exe) } else { Write-Host "未找到 Python（py/python 不在 PATH）" }
    Write-Host ("项目 .venv 存在: " + (Test-Path $vpy))
    if (Test-Path $vpy) {
        & $vpy -c "import webview; print('pywebview 可用')" 2>$null
    }
    exit 0
}

if (-not $sys) {
    Write-Host "未找到 Python。请先安装 Python 3.10+（安装时勾选 Add python.exe to PATH）。" -ForegroundColor Red
    Write-Host "或直接使用发行版里的 oslogs-configurator.exe / oslogs-mcp.exe（无需 Python）。" -ForegroundColor Yellow
    exit 1
}
Write-Host ("使用 Python: " + $sys.exe)

if (-not (Test-Path $vpy)) {
    Write-Host "创建项目虚拟环境 .venv ..."
    & $sys.exe -m venv $venv
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path $vpy)) { Write-Host "创建 venv 失败" -ForegroundColor Red; exit 1 }
} else {
    Write-Host "项目 .venv 已存在，跳过创建。"
}

Write-Host "升级 pip ..."
& $vpy -m pip install --upgrade pip | Out-Null
Write-Host "安装 pywebview（首次可能几分钟，需联网）..."
& $vpy -m pip install pywebview
if ($LASTEXITCODE -ne 0) { Write-Host "pywebview 安装失败（检查网络/权限）" -ForegroundColor Red; exit 1 }

Write-Host "校验 pywebview ..."
& $vpy -c "import webview; print('pywebview OK')"
if ($LASTEXITCODE -ne 0) { Write-Host "pywebview 导入失败" -ForegroundColor Red; exit 1 }

Write-Host ""
Write-Host "初始化完成！双击 配置中心.bat 打开配置中心；服务器可用 .venv\Scripts\python.exe server.py 运行。" -ForegroundColor Green
exit 0
