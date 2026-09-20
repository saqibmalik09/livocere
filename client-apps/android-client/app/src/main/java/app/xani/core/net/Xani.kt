package app.xani.core.net

import android.content.Context
import app.xani.BuildConfig

/**
 * Obtains a Google ID token from the device.
 *
 * This is an interface because the token can only come from Google's own SDK
 * (Credential Manager / `com.google.android.libraries.identity.googleid`), and this
 * module ships no third-party dependencies by policy. The rest of the Google flow —
 * the endpoint, the request, session adoption, account linking — is complete and
 * exercised by [AuthApi.signInWithGoogle]; only this one step is pluggable.
 *
 * To turn Google sign-in on:
 *  1. add to `app/build.gradle.kts`:
 *       implementation("androidx.credentials:credentials:1.6.0")
 *       implementation("androidx.credentials:credentials-play-services-auth:1.6.0")
 *       implementation("com.google.android.libraries.identity.googleid:googleid:1.1.1")
 *  2. implement this interface with `CredentialManager` + `GetGoogleIdOption`,
 *     passing the WEB client id (not the Android one — the server verifies the
 *     token's audience against `auth.google_client_ids`).
 *  3. pass it to [Xani.init].
 */
interface GoogleIdTokenProvider {
    /** Returns the ID token, or null when the user cancelled. */
    suspend fun idToken(context: Context): String?

    /** False when this build cannot do Google sign-in, so the UI hides the button. */
    val available: Boolean
}

internal object NoGoogleSignIn : GoogleIdTokenProvider {
    override suspend fun idToken(context: Context): String? = null
    override val available: Boolean = false
}

/**
 * The app's single entry point to the network layer.
 *
 * A plain object rather than a DI graph: there are exactly three long-lived
 * collaborators, they are all created at startup, and a container would add
 * indirection and cold-start cost for nothing. [init] runs once from the Activity
 * before any screen composes.
 */
object Xani {

    @Volatile
    private var initialized = false

    /** False in previews and unit tests, where [init] never ran. */
    val isReady: Boolean get() = initialized

    lateinit var api: ApiClient
        private set

    lateinit var session: SessionManager
        private set

    /** The stable per-install device key the server enforces limits against. */
    lateinit var deviceKey: String
        private set

    internal var google: GoogleIdTokenProvider = NoGoogleSignIn
        private set

    val googleAvailable: Boolean get() = google.available

    /** Typed identity endpoints bound to the live session. */
    val auth: AuthApi get() = AuthApi(api)

    fun init(context: Context, googleProvider: GoogleIdTokenProvider = NoGoogleSignIn) {
        if (initialized) return
        synchronized(this) {
            if (initialized) return
            val app = context.applicationContext
            deviceKey = DeviceIdentity.key(app)
            google = googleProvider
            api = ApiClient(baseUrl = baseUrl(), userAgent = userAgent())
            session = SessionManager(app, api)
            api.tokens = session
            initialized = true
        }
        session.restore()
    }

    /**
     * The API host comes from the build (env → gradle property → default), so the
     * same source builds against staging and production without a code change.
     */
    private fun baseUrl(): String = BuildConfig.API_BASE_URL.trim().trimEnd('/')

    private fun userAgent(): String =
        "${BuildConfig.APP_NAME}/${BuildConfig.VERSION_NAME} (Android; ${DeviceIdentity.model})"
}
