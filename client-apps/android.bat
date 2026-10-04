@echo off
setlocal
if not defined JAVA_HOME set "JAVA_HOME=C:\Program Files\Android\Android Studio\jbr"
cd /d "%~dp0android-client"
rem Home-screen name and icon follow Settings / Branding on each build.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0android-client\sync-brand.ps1"
call gradlew.bat :app:installDebug
endlocal
