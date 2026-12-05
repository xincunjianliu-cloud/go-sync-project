@echo off
rem Build the PLiCy zip and the Freem zip into the dist folder.
chcp 65001 >nul
cd /d "%~dp0"
where go >nul 2>nul
if errorlevel 1 (
  echo Go is not installed. Install it from https://go.dev/dl/ and try again.
  pause
  exit /b 1
)
go run ./tools/release
if errorlevel 1 (
  pause
  exit /b 1
)
explorer dist
pause
