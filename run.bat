@echo off
setlocal enabledelayedexpansion

cd /d "%~dp0"

echo [1/4] build server...
go build -o server.exe main.go
if %errorlevel% neq 0 (
  echo build failed
  exit /b %errorlevel%
)

echo [2/4] init database (load)...
server.exe -load true
if %errorlevel% neq 0 (
  echo init failed
  exit /b %errorlevel%
)

echo [3/4] start cache nodes...
start "" /B server.exe -port 8001
start "" /B server.exe -port 8002
start "" /B server.exe -port 8003 -api true

echo waiting 2 seconds...
timeout /t 2 /nobreak >nul

echo [4/4] start test (curl)...
rem 并发请求
start "" /B curl.exe "http://localhost:9999/api?key=Jack"
start "" /B curl.exe "http://localhost:9999/api?key=Lucy"
start "" /B curl.exe "http://localhost:9999/api?key=David"
start "" /B curl.exe "http://localhost:9999/api?key=Jack"

rem 等待 curl 完成
timeout /t 3 /nobreak >nul

echo cleanup...
taskkill /IM server.exe /F >nul 2>&1
if exist server.exe del /f /q server.exe >nul 2>&1

echo done.
exit /b 0