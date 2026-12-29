@echo off
call "%~dp0Install.cmd" -Upgrade
exit /b %errorlevel%
