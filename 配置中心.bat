@echo off
rem Keep this file ASCII-only; cmd parses it as GBK on Chinese Windows.
rem Launch the configurator via PowerShell so it can pick a Python that has pywebview.
powershell -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "%~dp0launch.ps1"
exit /b 0
