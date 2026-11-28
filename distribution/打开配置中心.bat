@echo off
rem Keep this file ASCII-only; cmd parses it as GBK on Chinese Windows.
rem Shortcut at package root: open the configurator.
if exist "%~dp0oslogs-configurator.exe" ( start "" "%~dp0oslogs-configurator.exe" & exit /b )
if exist "%~dp0configurator\oslogs-configurator.exe" ( start "" "%~dp0configurator\oslogs-configurator.exe" & exit /b )
echo Configurator not found. See README / 使用说明.txt.
pause
