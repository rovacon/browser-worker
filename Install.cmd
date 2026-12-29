@echo off
setlocal
if not exist "%~dp0Install.ps1" (
  echo Extract the entire ZIP first, then double-click Install.cmd in the extracted folder.
  pause
  exit /b 1
)
set "ps=%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe"
if exist "%SystemRoot%\Sysnative\WindowsPowerShell\v1.0\powershell.exe" set "ps=%SystemRoot%\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
set "mode="
if /i "%~1"=="-ConfigureAI" set "mode=-ConfigureAI"
"%ps%" -NoProfile -ExecutionPolicy Bypass -File "%~dp0Install.ps1" %mode%
set "rc=%errorlevel%"
if not "%rc%"=="0" echo Installation failed. Check the error above and accept the Windows administrator prompt.
pause
exit /b %rc%
