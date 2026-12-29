@echo off
setlocal
if /i not "%~1"=="-Upgrade" if not exist "%~dp0config.json" (
  if not exist "%~dp0config.example.json" (
    echo Extract the entire ZIP first. Missing config.example.json.
    pause
    exit /b 1
  )
  copy /Y "%~dp0config.example.json" "%~dp0config.json" >nul
  if errorlevel 1 (
    echo Cannot create config.json. Extract the ZIP to a writable local folder.
    pause
    exit /b 1
  )
  echo Edit config.json in Notepad and save. Then double-click this installer again.
  start "" "%SystemRoot%\System32\notepad.exe" "%~dp0config.json"
  exit /b 0
)
if not exist "%~dp0Install.ps1" (
  echo Extract the entire ZIP first, then double-click Install.cmd in the extracted folder.
  pause
  exit /b 1
)
set "ps=%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe"
if exist "%SystemRoot%\Sysnative\WindowsPowerShell\v1.0\powershell.exe" set "ps=%SystemRoot%\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
set "mode="
if /i "%~1"=="-Upgrade" set "mode=-Upgrade"
if /i "%~1"=="-ConfigureAI" set "mode=-ConfigureAI"
"%ps%" -NoProfile -ExecutionPolicy Bypass -File "%~dp0Install.ps1" %mode%
set "rc=%errorlevel%"
if not "%rc%"=="0" echo Installation failed. Check the error above and accept the Windows administrator prompt.
pause
exit /b %rc%
