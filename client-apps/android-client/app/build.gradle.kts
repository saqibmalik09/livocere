import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

// FCM: apply only when the Firebase config file is present so a clean checkout
// still builds. Drop `app/google-services.json` from the Firebase console to
// turn background call rings on.
val googleServicesFile = file("google-services.json")
if (googleServicesFile.exists()) {
    apply(plugin = "com.google.gms.google-services")
}

/**
 * Environment first, then Gradle property, then default. Read through `providers` so
 * Gradle tracks them as configuration-cache inputs: a plain `System.getenv` would
 * either break the cache or silently serve a stale brand.
 */
fun brand(key: String, fallback: String): String =
    providers.environmentVariable(key).orNull?.takeIf { it.isNotBlank() }
        ?: syncedBrand[key]?.takeIf { it.isNotBlank() }
        ?: providers.gradleProperty(key).orNull?.takeIf { it.isNotBlank() }
        ?: fallback

/**
 * What `sync-brand.ps1` last pulled from the dashboard (Settings → Branding):
 * the launcher label. The home-screen name and icon live in the APK manifest,
 * so they follow the dashboard only on a rebuild; everything inside the app
 * follows it live through `/v1/config`.
 */
val syncedBrand: Map<String, String> = run {
    val text = providers.fileContents(layout.projectDirectory.file("brand/brand.properties"))
        .asText.orNull.orEmpty()
    text.lineSequence()
        .map { it.trim() }
        .filter { it.isNotEmpty() && !it.startsWith("#") && it.contains('=') }
        .associate { line ->
            val i = line.indexOf('=')
            line.substring(0, i).trim() to line.substring(i + 1).trim()
                .replace("\\=", "=")
                .replace("\\:", ":")
                .replace("\\\\", "\\")
        }
}

/**
 * The version this build reports and shows: `-PAPP_VERSION=9.1.2`, or
 * `APP_VERSION` in the environment, falling back to gradle.properties.
 *
 * It is one string with three jobs, which is why it is set in one place: the
 * drawer prints it, `X-App-Version` reports it, and the dashboard's App
 * versions table gates on it. A build whose reported version is not the one
 * typed on the dashboard cannot be turned off.
 */
val appVersion = brand("APP_VERSION", "1.0.0").trim()

/**
 * One ascending integer from the version, three digits per segment: 9.1.2 is
 * 9_001_002. Installs are ordered on this, so it has to be monotonic — which it
 * is as long as minor and patch stay under 1000, checked below.
 */
fun versionCodeOf(name: String): Int {
    val p = name.split('.')
    return p[0].toInt() * 1_000_000 + p[1].toInt() * 1_000 + p[2].toInt()
}

// `major.minor.patch` only. Checked here rather than trusted, because a loose
// string would produce a version code that silently goes backwards and an APK
// that then refuses to install over the last one. `matches` spans the whole
// string, so no anchors are needed.
if (!Regex("""\d{1,4}\.\d{1,3}\.\d{1,3}""").matches(appVersion)) {
    throw GradleException(
        "APP_VERSION must be major.minor.patch (for example 9.1.2), got \"$appVersion\". " +
            "Pass it as -PAPP_VERSION=9.1.2 or set it in gradle.properties.",
    )
}

val rtcEnabled = brand("XANI_RTC", "0") == "1"
val googleWebClientIdDebug = brand("GOOGLE_WEB_CLIENT_ID", "")
val googleWebClientIdRelease = brand("GOOGLE_WEB_CLIENT_ID_RELEASE", googleWebClientIdDebug)

// Snap Camera Kit (free; no MAU fees). Brand-specific credentials live in
// gradle.properties like the Google client id — never in source, never ported
// across brands. Empty values disable the integration and every camera takes
// the in-house beauty path, so a brand without a Snap app still builds and runs.
// Staging token draws Snap's watermark; the production token (after Snap's app
// review) is used for release builds when present.
val snapApiTokenStaging = brand("SNAP_API_TOKEN_STAGING", "")
val snapApiTokenProduction = brand("SNAP_API_TOKEN_PRODUCTION", snapApiTokenStaging)
val snapLensGroupId = brand("SNAP_LENS_GROUP_ID", "")
val snapLensId = brand("SNAP_LENS_ID", "")
// Flip once Snap's app review (free, ~1-2 business days) approves the
// production token, to see the final no-watermark build on a debug install
// without also shipping release's minify/shrink. Defaults off so an
// unreviewed brand's debug builds keep drawing the staging watermark, which
// is the correct, ToS-compliant state pre-approval.
val snapProductionInDebug = brand("SNAP_PRODUCTION_IN_DEBUG", "false").toBoolean()
// Until Snap approves the review the production token is refused, so a release
// built with it would silently drop to in-house; staging works (watermarked).
val snapProductionApproved = brand("SNAP_PRODUCTION_APPROVED", "false").toBoolean()
val snapReleaseToken = if (snapProductionApproved) snapApiTokenProduction else snapApiTokenStaging
val snapDebugToken = if (snapProductionApproved && snapProductionInDebug) snapApiTokenProduction else snapApiTokenStaging

// Tencent Effect beauty: the stopgap provider while Snap's app review is
// pending. Only ever used when Snap is unavailable — see TeBeauty.shouldUse.
// The licence is normally delivered by the dashboard (Settings → Camera
// beauty), because it expires on a fixed date and renewing it must not need a
// release; these are only the build-time fallback for a brand that wants it
// baked. Empty on both = every camera takes the in-house beauty path.
// The licence is bound to the applicationId, so a licence issued for the
// release package is refused wherever a build type appends a suffix — see
// DEBUG_APP_ID_SUFFIX below and applicationIdSuffix on the benchmark type.
val teLicenseUrl = brand("TE_LICENSE_URL", "")
val teLicenseKey = brand("TE_LICENSE_KEY", "")

// What the debug build appends to the package name. Empty = no suffix, so a
// debug build runs under the licensed package name; see the debug buildType.
val debugIdSuffix = brand("DEBUG_APP_ID_SUFFIX", ".debug")

android {
    namespace = "app.xani"
    compileSdk = 37

    defaultConfig {
        applicationId = brand("APP_ID", "app.xani")
        minSdk = 26
        targetSdk = 37
        versionCode = versionCodeOf(appVersion)
        versionName = appVersion

        val appName = brand("APP_NAME", "App")
        resValue("string", "app_name", appName)
        buildConfigField("String", "APP_NAME", "\"$appName\"")
        buildConfigField("String", "APP_WORDMARK", "\"${brand("APP_WORDMARK", appName.lowercase())}\"")
        buildConfigField("String", "APP_TAGLINE", "\"${brand("APP_TAGLINE", "")}\"")
        buildConfigField("String", "API_BASE_URL", "\"${brand("API_BASE_URL", "")}\"")
        buildConfigField("long", "SPLASH_MIN_MS", "${brand("SPLASH_MIN_MS", "900").toLong()}L")
        // Overridden per buildType: debug package vs release app.xani.
        buildConfigField("String", "GOOGLE_WEB_CLIENT_ID", "\"$googleWebClientIdDebug\"")

        // Snap Camera Kit; token overridden per buildType (staging/production).
        buildConfigField("String", "SNAP_API_TOKEN", "\"$snapApiTokenStaging\"")
        buildConfigField("String", "SNAP_LENS_GROUP_ID", "\"$snapLensGroupId\"")
        buildConfigField("String", "SNAP_LENS_ID", "\"$snapLensId\"")

        // Tencent Effect beauty fallback licence; dashboard value wins at runtime.
        buildConfigField("String", "TE_LICENSE_URL", "\"$teLicenseUrl\"")
        buildConfigField("String", "TE_LICENSE_KEY", "\"$teLicenseKey\"")

        // Custom-scheme deep links (scheme://join/…, scheme://u/…). Domain for
        // https share links comes from /v1/config (dashboard Website URL) — never
        // baked here, so a domain move needs no APK rebuild.
        // Optional DEEP_LINK_HOST enables verified https App Links for one host.
        val deepHost = brand("DEEP_LINK_HOST", "")
            .removePrefix("https://").removePrefix("http://").substringBefore("/")
        manifestPlaceholders["deepLinkHost"] = deepHost.ifEmpty { "app.invalid" }
        manifestPlaceholders["deepLinkScheme"] = brand("APP_WORDMARK", appName.lowercase()).lowercase()
        buildConfigField("String", "APP_LINK_SCHEME", "\"${brand("APP_WORDMARK", appName.lowercase()).lowercase()}\"")
    }

    // Media stack for calls/live. `XANI_RTC=1` (env or gradle.properties) compiles
    // the libwebrtc + SFU client adapter from src/rtc; otherwise src/rtc-stub reports
    // calling as unavailable and the build needs no native artifacts.
    sourceSets["main"].kotlin.directories.add(
        if (rtcEnabled) "src/rtc/java" else "src/rtc-stub/java",
    )

    // Dashboard launcher icon from sync-brand.ps1. A build-type source set wins
    // the resource merge over main, so the synced foreground replaces the
    // shipped one without a duplicate-resource clash; absent = shipped icon.
    listOf("debug", "release", "benchmark").forEach {
        sourceSets.maybeCreate(it).res.directories.add("brand/res")
    }

    // Play upload keystore (android-client/keystore.properties). Required for
    // bundleRelease — Play rejects debug-signed AABs.
    val keystorePropsFile = rootProject.file("keystore.properties")
    val keystoreProps = Properties()
    if (keystorePropsFile.exists()) {
        keystorePropsFile.reader().use { reader -> keystoreProps.load(reader) }
    }
    signingConfigs {
        create("release") {
            if (!keystorePropsFile.exists()) {
                throw GradleException(
                    "keystore.properties missing — Play / release signing needs the upload keystore.",
                )
            }
            storeFile = rootProject.file(keystoreProps.getProperty("storeFile"))
            storePassword = keystoreProps.getProperty("storePassword")
            keyAlias = keystoreProps.getProperty("keyAlias")
            keyPassword = keystoreProps.getProperty("keyPassword")
        }
    }

    buildTypes {
        debug {
            // Lets a debug build sit alongside a store build on the same device, which
            // is the usual cause of "the APK won't install".
            //
            // Set DEBUG_APP_ID_SUFFIX= (empty) to build debug under the plain
            // applicationId instead. The one reason to: a third-party licence is
            // issued against an exact package name, so a licence for app.xani is
            // refused on app.xani.debug and that feature silently falls back.
            // The costs are real, which is why this is opt-in and not the
            // default — it cannot be installed next to a store build, and the
            // debug Google OAuth client is registered for the suffixed package,
            // so Google sign-in stops working on such a build.
            if (debugIdSuffix.isNotEmpty()) applicationIdSuffix = debugIdSuffix
            isPseudoLocalesEnabled = false
            buildConfigField("String", "GOOGLE_WEB_CLIENT_ID", "\"$googleWebClientIdDebug\"")
            buildConfigField("String", "SNAP_API_TOKEN", "\"$snapDebugToken\"")
            // Local AVDs are x86_64 (sdk_gphone64_x86_64). Release/AAB ABI set is
            // unchanged — ndk.abiFilters is not set on release, and Play still
            // slices ABI via bundle { abi } below.
            ndk {
                abiFilters += listOf("arm64-v8a", "armeabi-v7a", "x86_64", "x86")
            }
        }

        release {
            isMinifyEnabled = true
            isShrinkResources = true
            isDebuggable = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            // Play Console + release.bat: upload keystore from keystore.properties.
            signingConfig = signingConfigs.getByName("release")
            buildConfigField("String", "GOOGLE_WEB_CLIENT_ID", "\"$googleWebClientIdRelease\"")
            buildConfigField("String", "SNAP_API_TOKEN", "\"$snapReleaseToken\"")
        }

        /**
         * Measure here, never on debug. Debug builds are unoptimised and unshrunk, so
         * their startup and scroll numbers are meaningless; this type is release-shaped
         * but installable with debug signing.
         */
        create("benchmark") {
            initWith(getByName("release"))
            signingConfig = signingConfigs.getByName("debug")
            matchingFallbacks += listOf("release")
            isDebuggable = false
            applicationIdSuffix = ".benchmark"
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
        // AGP 9 disables generated resource values by default; the launcher label is
        // the one place a resource has to carry the env-supplied app name.
        resValues = true
    }

    // installDebug asks ddmlib for density/ABI. When PropertyFetcher times out
    // the emulator reports density -1 and an empty ABI list, and AGP skips the
    // device. APK ABI splits stay off so debug is one fat APK (x86_64 included
    // via debug ndk.abiFilters). Do not set universalApk — that only exists
    // when ABI splits are on, and must stay off for release sideload. Play
    // delivery still slices language/density/ABI through bundle {} below.
    // AGP 9 removed APK density splits from this DSL; bundle density remains.
    splits {
        abi {
            isEnable = false
            isUniversalApk = false
        }
    }

    installation {
        // PropertyFetcher uses this timeout for getprop. The default is too
        // short on a RAM-starved emulator and yields density -1 / empty ABI.
        timeOutInMs = 180_000
    }

    bundle {
        language { enableSplit = true }
        density { enableSplit = true }
        abi { enableSplit = true }
    }

    // Strips the dependency-metadata blob that is otherwise signed into the artifact.
    dependenciesInfo {
        includeInApk = false
        includeInBundle = false
    }

    // bundleRelease / assembleRelease otherwise run lintVitalAnalyzeRelease
    // next to R8. On an ~8GB box those two tasks sit at 78–88% for 15+ min.
    // Vital lint does not change the AAB; run `:app:lint` / `:app:lintVitalRelease`
    // on their own when you want the gate.
    lint {
        checkReleaseBuilds = false
        abortOnError = false
    }

    packaging {
        resources.excludes += setOf(
            "/META-INF/{AL2.0,LGPL2.1}",
            "/META-INF/*.version",
            "DebugProbesKt.bin",
            "kotlin-tooling-metadata.json",
        )
        jniLibs.useLegacyPackaging = false
    }
}

dependencies {
    val bom = platform("androidx.compose:compose-bom:2025.09.01")
    implementation(bom)

    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.activity:activity-compose:1.11.0")
    implementation("androidx.core:core-ktx:1.17.0")

    // Google Sign-In (Credential Manager). Only used when GOOGLE_WEB_CLIENT_ID is set.
    implementation("androidx.credentials:credentials:1.5.0")
    implementation("androidx.credentials:credentials-play-services-auth:1.5.0")
    implementation("com.google.android.libraries.identity.googleid:googleid:1.1.1")

    // Lottie for gift animations uploaded as JSON (SVGA has its own player).
    implementation("com.airbnb.android:lottie-compose:6.5.2")

    // Bundled ML Kit: face mesh + selfie mask for Xani Lens. No download, works
    // offline. The GPU pipeline is a no-op without these, never a crash.
    implementation("com.google.mlkit:face-detection:16.1.7")
    implementation("com.google.mlkit:segmentation-selfie:16.0.0-beta6")

    // MediaPipe Face Landmarker: the AR-effects-grade tracker (GPU delegate,
    // 478 3D landmarks, LIVE_STREAM mode) that keeps masks locked to fast head
    // movement where ML Kit's contour detector lags. Bundled model lives at
    // assets/face_landmarker.task. LensTracking falls back to ML Kit at
    // runtime if this ever fails to load, so removing the dep/model is still
    // safe and never a crash.
    implementation("com.google.mediapipe:tasks-vision:0.10.26.1")

    // Snap Camera Kit: Snapchat's beauty/AR engine (free, no MAU fees). Used
    // headless — camera Surface in, beautified Surface out — by
    // core/lens/snap/SnapBeauty.kt; inert without brand credentials above.
    implementation("com.snap.camerakit:camerakit:1.50.0")
    // "Powered by Snapchat" mark (optional for a mobile app, but on the
    // production-review checklist) — see core/lens/snap/SnapAttribution.kt.
    implementation("com.snap.camerakit:support-snap-attribution:1.50.0")

    // Tencent Effect S1-00 (beauty only — no segmentation, gesture or AR tiers,
    // which keeps it near 7MB arm64 instead of 19MB). Stopgap provider used only
    // while Snap is unavailable, through core/lens/te/TeBeautyStage.kt: texture in,
    // texture out, on our existing GL context. Ships arm64-v8a and armeabi-v7a
    // only, so on any other ABI the native load fails and TeBeauty reports
    // unavailable rather than crashing. Inert without a licence.
    implementation("com.tencent.mediacloud:TencentEffect_S1-00:4.3.0.31")
    // The vendor's own beauty panel (Apache-2.0, 0.26MB), so the parameter list,
    // names, icons, grouping and default levels are all the vendor's and none of
    // them are written down in this app. Hosted in Compose by
    // core/lens/te/TeBeautyPanel.kt. Its first three version digits must match
    // the engine above.
    implementation("com.tencent.mediacloud:TEBeautyKit:4.3.0.5")
    // The panel's own dependencies. It declares none of these in its POM, so they
    // are listed here from its build.gradle; versions are this app's, not the
    // vendor demo's older ones. The app is otherwise pure Compose and uses none
    // of them, which is why the panel is the only thing that pulls them in.
    implementation("androidx.appcompat:appcompat:1.7.1")
    implementation("androidx.constraintlayout:constraintlayout:2.2.1")
    implementation("androidx.recyclerview:recyclerview:1.4.0")
    implementation("com.google.android.material:material:1.12.0")
    implementation("com.github.bumptech.glide:glide:4.16.0")
    implementation("com.google.code.gson:gson:2.11.0")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")

    // Installs the merged baseline profile (ours from src/main/baseline-prof.txt plus
    // the ones shipped inside the Compose artifacts) on API 26-30, where the platform
    // will not do it itself. Without this, the first run of every install interprets
    // and JITs the entire startup path.
    implementation("androidx.profileinstaller:profileinstaller:1.4.1")

    // FCM for killed/background call invites. Needs app/google-services.json to
    // initialise at runtime; without it PushRegistrar is a quiet no-op.
    implementation(platform("com.google.firebase:firebase-bom:33.7.0"))
    implementation("com.google.firebase:firebase-messaging")

    if (rtcEnabled) {
        // Self-hosted SFU (infra/rtc) + libwebrtc via LiveKit's client AAR.
        // Optional local AARs in app/libs still win for a custom webrtc build.
        implementation("io.livekit:livekit-android:2.28.1")
        implementation(fileTree("libs") { include("*.aar") })
    }

    debugImplementation(bom)
    debugImplementation("androidx.compose.ui:ui-tooling")
    debugImplementation("androidx.compose.ui:ui-tooling-preview")
}
