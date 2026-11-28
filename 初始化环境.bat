@echo off
rem Keep this file ASCII-only; cmd parses it as GBK on Chinese Windows.
rem One-time setup on a new machine: create .venv and install pywebview.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0setup.ps1"
echo.
pause
