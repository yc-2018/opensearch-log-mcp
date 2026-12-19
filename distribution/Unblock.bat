@echo off
rem Removes the "downloaded from the internet" mark from every file in this
rem folder. Windows shows a security prompt for unsigned programs that still
rem carry that mark. The configurator removes the mark from itself after the
rem first start, this script does it for the whole folder at once.
setlocal
powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "Get-ChildItem -LiteralPath '%~dp0' -File -Recurse | Unblock-File"
echo.
echo Done. The download mark was removed from every file in this folder.
echo The configurator can now start without the Windows security prompt.
pause
