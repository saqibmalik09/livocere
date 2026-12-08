@echo off
setlocal
rem Release APK for one version:  release.bat 9.1.2
rem
rem The version is the build's identity: the drawer prints it, X-App-Version
rem reports it, and the dashboard's App versions table turns that exact string
rem on or off. Nothing is released and the dashboard is untouched if the build
rem fails.
if "%~1"=="" (
  echo Usage: release.bat ^<version^>     example: release.bat 9.1.2
  exit /b 1
)
set "VERSION=%~1"
if not defined JAVA_HOME set "JAVA_HOME=C:\Program Files\Android\Android Studio\jbr"
cd /d "%~dp0android-client"

powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0android-client\apply-brand.ps1"
if errorlevel 1 exit /b 1
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0android-client\sync-brand.ps1"

rem R8 minify + lintVitalAnalyzeRelease both want a multi-GB heap. On an
rem ~8GB Windows box they thrash each other for 20+ min at 81% EXECUTING
rem and never finish. Vital lint does not change the APK — skip it here so
rem R8 gets the RAM. Run `:app:lintVitalRelease` separately when you want
rem the gate. --max-workers=1 keeps any leftover parallel work from
rem competing with R8 on the same box.
call gradlew.bat :app:assembleRelease -PAPP_VERSION=%VERSION% --max-workers=1 -x lintVitalAnalyzeRelease -x lintVitalReportRelease
if errorlevel 1 (
  echo.
  echo release: build failed - no APK, dashboard untouched.
  exit /b 1
)

rem Name the file after the build it is. A folder of app-release.apk files is
rem unshareable: nobody can tell which one is 9.1.2.
set "OUT=%~dp0android-client\app\build\outputs\apk\release"
set "APK=%OUT%\app-%VERSION%.apk"
copy /y "%OUT%\app-release.apk" "%APK%" >nul

rem Register the built version so an admin can gate it.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0android-client\publish-version.ps1" -Version %VERSION% -Apk "%APK%"
endlocal
