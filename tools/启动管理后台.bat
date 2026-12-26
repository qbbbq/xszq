@echo off
setlocal
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0launch-local.ps1" Admin
if errorlevel 1 (
  pause
  exit /b 1
)
