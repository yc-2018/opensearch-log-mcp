$ErrorActionPreference = 'SilentlyContinue'
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$cands = New-Object System.Collections.Generic.List[string]
$cands.Add((Join-Path $dir '.venv\Scripts\pythonw.exe'))
$cands.Add((Join-Path $dir '.venv\Scripts\python.exe'))
Get-ChildItem 'D:\myData\*\.venv\Scripts\pythonw.exe' | ForEach-Object { $cands.Add($_.FullName) }
Get-ChildItem 'D:\myData\*\.venv\Scripts\python.exe' | ForEach-Object { $cands.Add($_.FullName) }
foreach ($n in @('pythonw', 'python')) {
    $c = Get-Command $n -ErrorAction SilentlyContinue
    if ($c) { $cands.Add($c.Source) }
}
$chosen = $null
foreach ($c in $cands) {
    if ($c -and (Test-Path $c)) {
        & $c -c "import webview" 2>$null
        if ($LASTEXITCODE -eq 0) { $chosen = $c; break }
    }
}
if (-not $chosen) {
    Add-Type -AssemblyName System.Windows.Forms
    [void][System.Windows.Forms.MessageBox]::Show("No Python with pywebview found. Install it (pip install pywebview) or use the released oslogs-configurator.exe.", "OpenSearch Log MCP Configurator")
    exit 1
}
Start-Process -FilePath $chosen -ArgumentList @((Join-Path $dir 'configurator.py')) -WorkingDirectory $dir -WindowStyle Hidden
exit 0
