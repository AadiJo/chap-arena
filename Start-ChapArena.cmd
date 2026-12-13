@echo off
rem Builds Chap Arena from this checkout and runs it, so a field PC with Go installed can update with "git pull".
rem Point a desktop or Start menu shortcut here; arguments on the shortcut (e.g. -port 8081) are passed to the app.
rem event.db, cheesy-arena.log and recordings live in this folder, next to chap-arena.exe, and git ignores them.
rem The version shows as dev-<commit> on the Settings page, which keeps in-app updates off so they can't fight git.
setlocal
cd /d "%~dp0"

rem A second copy can't open event.db while the first has it, and go build would swap the exe out from under it.
tasklist /fi "imagename eq chap-arena.exe" /nh | find /i "chap-arena.exe" >nul
if not errorlevel 1 (
  echo Chap Arena is already running. Close its window first, then start it again.
  pause
  exit /b 1
)

set "version=dev"
for /f %%c in ('git rev-parse --short HEAD 2^>nul') do set "version=dev-%%c"

echo Building Chap Arena %version%...
go build -ldflags "-X main.version=%version%" -o chap-arena.exe .
if errorlevel 1 (
  echo.
  echo The build failed, so Chap Arena didn't start.
  pause
  exit /b 1
)

rem cmd.exe reads a batch file as it goes, so a git pull while the app runs could change what runs after it exits.
rem It reads a parenthesized block whole before running it, and exit /b stops it from reading on.
(
  chap-arena.exe %*
  echo.
  echo Chap Arena stopped.
  pause
  exit /b
)
