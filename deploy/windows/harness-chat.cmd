@echo off
setlocal
chcp 65001 >nul
title harness chat

if exist "%USERPROFILE%\.harness\harness.db" goto run
echo [harness] 首次使用，请先登录 oai-chat-apiserver，再重新双击本启动器。
echo.
echo   harness chat login --server ^<url^> --user ^<name^> --password ^<pwd^>
echo.
pause
exit /b 1

:run
"%~dp0harness.exe" chat
if not errorlevel 1 goto :eof
echo.
echo [harness] 启动失败，可能原因：
echo   1) 尚未登录 —— 请先运行：
echo        harness chat login --server ^<url^> --user ^<name^> --password ^<pwd^>
echo   2) 服务端不可达 —— 请确认 oai-chat-apiserver 已启动、地址正确。
echo.
pause
