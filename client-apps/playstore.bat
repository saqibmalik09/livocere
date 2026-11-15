@echo off
setlocal
rem Play Store AAB for one version:  playstore.bat 10.6.1
rem
rem Signs with the Play upload keystore from android-client\keystore.properties
rem (required - Play rejects debug-signed bundles). Output is an .aab for the
rem Play Console; for a sideload APK use release.bat instead.
if "%~1"=="" (
  echo Usage: playstore.bat ^<version^>     example: playstore.bat 10.6.1
  exit /b 1
)
set "VERSION=%~1"
if not defined JAVA_HOME set "JAVA_HOME=C:\Program Files\Android\Android Studio\jbr"
cd /d "%~dp0android-client"

if not exist "%~dp0android-client\keystore.properties" (
  echo playstore: android-client\keystore.properties missing - Play needs the upload keystore.
  exit /b 1
)

rem Apply ../brand.env into gradle.properties (APP_ID / API), then pull
rem home-screen name + icon from that brand's dashboard.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0android-client\apply-brand.ps1"
if errorlevel 1 exit /b 1
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0android-client\sync-brand.ps1"

call gradlew.bat :app:bundleRelease -PAPP_VERSION=%VERSION%
if errorlevel 1 (
  echo.
  echo playstore: build failed - no AAB.
  exit /b 1
)

rem Name the file after the build it is, same reason as release.bat.
set "OUT=%~dp0android-client\app\build\outputs\bundle\release"
set "AAB=%OUT%\app-%VERSION%.aab"
copy /y "%OUT%\app-release.aab" "%AAB%" >nul
echo.
echo AAB ready for Play Console upload: %AAB%
endlocal
