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

rem Ctrl+C leaves Gradle daemons holding 2–4GB each. Kill them first.
call gradlew.bat --stop >nul 2>&1

rem Vital lint is off in app/build.gradle.kts (checkReleaseBuilds = false).
rem Do not -x those tasks: Gradle 9 fails if they are not registered.
rem --no-daemon: this JVM exits when the AAB is done — nothing stays in the
rem background. --max-workers=1 keeps leftover work from competing with R8.
call gradlew.bat :app:bundleRelease -PAPP_VERSION=%VERSION% --no-daemon --max-workers=1
set "ERR=%ERRORLEVEL%"
call gradlew.bat --stop >nul 2>&1
if not "%ERR%"=="0" (
  echo.
  echo playstore: build failed - no AAB.
  exit /b %ERR%
)

rem Name the file after the build it is, same reason as release.bat.
set "OUT=%~dp0android-client\app\build\outputs\bundle\release"
set "AAB=%OUT%\app-%VERSION%.aab"
copy /y "%OUT%\app-release.aab" "%AAB%" >nul
echo.
echo AAB ready for Play Console upload: %AAB%
endlocal
