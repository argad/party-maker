@echo off
setlocal
cd /d "%~dp0"
partymaker.exe -tts-dir . %*
if errorlevel 1 pause
