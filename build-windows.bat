@echo off
setlocal
cd /d "%~dp0"

if not exist dist mkdir dist
set CGO_ENABLED=1
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist\netser.exe .
if errorlevel 1 exit /b 1
echo built dist\netser.exe
