param([switch]$Check)
$ErrorActionPreference = 'Stop'
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$venv = Join-Path $dir '.venv'
$vpy = Join-Path $venv 'Scripts\python.exe'
$portable = Join-Path $dir 'python-portable\python.exe'

function Resolve-Python {
    if ($env:OSB_PYTHON -and (Test-Path $env:OSB_PYTHON)) { return [pscustomobject]@{ exe = $env:OSB_PYTHON; src = 'OSB_PYTHON 环境变量' } }
    if (Test-Path $portable) { return [pscustomobject]@{ exe = $portable; src = '便携 Python(python-portable)' } }
    foreach ($n in @('py', 'python')) {
        $c = Get-Command $n -ErrorAction SilentlyContinue
        if ($c) { return [pscustomobject]@{ exe = $c.Source; src = 'PATH' } }
    }
    return $null
}

$sys = Resolve-Python

if ($Check) {
    if ($sys) { Write-Host ("Python: " + $sys.exe + " (" + $sys.src + ")") } else { Write-Host "未找到 Python" }
    Write-Host ("项目 .venv 存在: " + (Test-Path $vpy))
    if (Test-Path $vpy) { & $vpy -c "import webview; print('pywebview 可用')" 2>$null }
    exit 0
}

if (-not $sys) {
    Write-Host "未检测到 Python。" -ForegroundColor Yellow
    Write-Host "  方案一：安装 Python（官方安装包，安装时务必勾选 Add python.exe to PATH）"
    Write-Host "          下载 https://www.python.org/downloads/windows/   或   winget install -e --id Python.Python.3.12"
    Write-Host "  方案二：使用便携 Python —— 解压到本目录 python-portable\ (需含 python-portable\python.exe)，或设置环境变量 OSB_PYTHON 指向其 python.exe（便携版需是完整版，支持 venv/pip）"
    Write-Host "  方案三：不装 Python，直接用发行版里的 oslogs-configurator.exe / oslogs-mcp.exe" -ForegroundColor Green
    Write-Host ""

    $winget = Get-Command winget -ErrorAction SilentlyContinue
    if ($winget) {
        $ans = Read-Host "是否现在用 winget 自动安装 Python 3.12？(Y/N)"
        if ($ans -match '^(y|Y)') {
            Write-Host "执行 winget install -e --id Python.Python.3.12 ..."
            & winget install -e --id Python.Python.3.12 --silent --accept-package-agreements --accept-source-agreements
            $sys = Resolve-Python
            if (-not $sys) {
                Write-Host "已执行安装。请关闭本窗口，重新双击 初始化环境.bat（让 PATH 生效）。" -ForegroundColor Yellow
                exit 1
            }
        }
    }
    if (-not $sys) {
        $ans2 = Read-Host "是否打开 python.org 下载页面？(Y/N)"
        if ($ans2 -match '^(y|Y)') { Start-Process "https://www.python.org/downloads/windows/" }
        Write-Host "未安装 Python，初始化结束。"
        exit 1
    }
}

Write-Host ("使用 Python: " + $sys.exe + " (" + $sys.src + ")")

if (-not (Test-Path $vpy)) {
    Write-Host "创建项目虚拟环境 .venv ..."
    & $sys.exe -m venv $venv
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path $vpy)) { Write-Host "创建 venv 失败（便携版需支持 venv/pip）" -ForegroundColor Red; exit 1 }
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
