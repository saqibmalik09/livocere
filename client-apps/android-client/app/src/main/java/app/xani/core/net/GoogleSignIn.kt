package app.xani.core.net

import android.app.Activity
import android.content.Context
import android.os.Build
import android.util.Log
import androidx.credentials.CredentialManager
import androidx.credentials.CustomCredential
import androidx.credentials.GetCredentialRequest
import androidx.credentials.exceptions.GetCredentialCancellationException
import androidx.credentials.exceptions.GetCredentialException
import androidx.credentials.exceptions.NoCredentialException
import com.google.android.libraries.identity.googleid.GetGoogleIdOption
import com.google.android.libraries.identity.googleid.GoogleIdTokenCredential
import com.google.android.libraries.identity.googleid.GoogleIdTokenParsingException
import java.util.UUID
import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Google Sign-In via Credential Manager. Produces an ID token whose `aud` is the
 * **web** client id — the same value the identity service verifies against
 * `auth.google_client_ids` / `GOOGLE_CLIENT_IDS`.
 *
 * The client id comes from [MediaConfig.googleWebClientId] — the dashboard's
 * value, read fresh on every tap, so rotating the Google project does not need
 * an app release. Unavailable (button stays hidden / soft-fails) while it is
 * empty, so a deployment without credentials still runs.
 *
 * Play Services finishes its first-run setup lazily, so on a fresh install the
 * first tap is the one that pays for it — and the one that failed with
 * [NoCredentialException], the "no account on this device" that cleared when
 * the user tapped again seconds later. Three things answer that: the config
 * refresh runs beside the picker instead of in front of it, so the first
 * attempt starts at once; [warmUp] prepares the provider while the auth screen
 * is still being read (Android 14+, the only place preparation exists); and the
 * attempt is repeated across [COLD_BACKOFF_MS] — roughly the window the user's
 * second tap used to land in — without anything on screen, because a missing
 * credential raises no UI.
 *
 * The picker always lists every Google account on the device (no
 * authorized-only filter): this app supports multiple accounts per device and
 * must never hide accounts that have not signed in here yet.
 */
class CredentialGoogleSignIn(
    private val clientId: () -> String = { MediaConfig.googleWebClientId },
) : GoogleIdTokenProvider {

    override val available: Boolean
        get() = clientId().isNotEmpty()

    /** Set once the provider has been prepared; nothing to gain from doing it twice. */
    @Volatile
    private var warmed = false

    private val warming = AtomicBoolean(false)

    /**
     * Lets the provider bind and build its account list with nothing on screen,
     * so the first tap does not have to. Does nothing below Android 14, where
     * no provider implements preparation — see [prepare].
     */
    override suspend fun warmUp(context: Context) {
        val webClientId = clientId()
        if (!CAN_PREPARE || webClientId.isEmpty() || warmed || !warming.compareAndSet(false, true)) return
        try {
            prepare(CredentialManager.create(context), webClientId)
        } finally {
            warming.set(false)
        }
    }

    override suspend fun idToken(context: Context): GoogleTokenResult {
        // The dashboard's client id has to be current on this tap, but waiting
        // for the config round trip in front of the picker delays every tap by
        // up to MediaConfig's deadline. Refresh beside the attempt instead and
        // re-read the id before each retry: a key rotated a minute ago still
        // applies within this tap. Only an empty id has to wait for it.
        var webClientId = clientId()
        if (webClientId.isEmpty()) {
            MediaConfig.freshen()
            webClientId = clientId()
        } else {
            MediaConfig.freshenAsync()
        }
        if (webClientId.isEmpty()) {
            return GoogleTokenResult.Failed("Google sign-in isn't set up yet. Use your email.")
        }
        val activity = context.findActivity()
            ?: return GoogleTokenResult.Failed("Google sign-in needs an activity.")
        val cm = CredentialManager.create(context)

        // Always ask for every Google account on the device. Filtering to
        // previously-authorized accounts would pin the picker to the one or
        // two accounts that ever signed in here and hide the rest — this app
        // supports several accounts per device, so the user must see them all.
        // Retries cover a cold Credential Manager after process start.
        var lastMessage = MSG_TRY_AGAIN
        val attempts = COLD_BACKOFF_MS.size + 1
        repeat(attempts) { attempt ->
            when (val got = request(cm, activity, webClientId, authorizedOnly = false)) {
                is Attempt.Ok -> return GoogleTokenResult.Ok(got.token)
                Attempt.Cancelled -> return GoogleTokenResult.Cancelled
                is Attempt.HardFail -> return GoogleTokenResult.Failed(got.message)
                is Attempt.NoCredential -> {
                    lastMessage = got.message
                    // Google reports an unregistered package/signing key the same
                    // way it reports "no account on the device", so log what this
                    // build actually is: the two values a Google Android OAuth
                    // client is keyed on. `adb logcat -s GoogleSignIn` then says
                    // exactly what to register, instead of leaving a dead button.
                    Log.w(
                        TAG,
                        "no credential (attempt ${attempt + 1}/$attempts) " +
                            "package=${context.packageName} sha1=${SigningIdentity.sha1(context)} " +
                            "audience=$webClientId",
                    )
                    if (attempt < COLD_BACKOFF_MS.size) {
                        // Almost always a provider that has not finished binding:
                        // prepare it where that is supported, rather than only
                        // sleeping and hoping. Then take any client id the
                        // background refresh has landed.
                        prepare(cm, webClientId)
                        webClientId = clientId().ifEmpty { webClientId }
                        delay(COLD_BACKOFF_MS[attempt])
                    }
                }
            }
        }
        return GoogleTokenResult.Failed(lastMessage)
    }

    /**
     * One request shape for the warm-up and the real call, so what is prepared
     * is what is asked for. A fresh nonce per call, as the server expects.
     */
    private fun buildRequest(webClientId: String, authorizedOnly: Boolean = false): GetCredentialRequest {
        val option = GetGoogleIdOption.Builder()
            .setFilterByAuthorizedAccounts(authorizedOnly)
            .setServerClientId(webClientId)
            .setAutoSelectEnabled(false)
            .setNonce(UUID.randomUUID().toString())
            .build()
        return GetCredentialRequest.Builder()
            .addCredentialOption(option)
            .build()
    }

    /**
     * Best effort and bounded: the real request decides the outcome, so a
     * provider that refuses to prepare (no account yet, a device without the
     * provider at all) must cost a moment and nothing else.
     *
     * Only the platform provider implements preparation. Routed through Play
     * Services — every device below Android 14 — `onPrepareCredential` is an
     * empty default whose callback never fires, so asking there would hang
     * until the timeout for nothing; those devices are covered by the backoff
     * in [idToken] instead.
     */
    private suspend fun prepare(cm: CredentialManager, webClientId: String) {
        if (!CAN_PREPARE) return
        try {
            if (withTimeoutOrNull(PREPARE_TIMEOUT_MS) { cm.prepareGetCredential(buildRequest(webClientId)) } != null) {
                warmed = true
            }
        } catch (c: CancellationException) {
            throw c
        } catch (t: Throwable) {
            Log.d(TAG, "warm-up skipped: ${t.javaClass.simpleName}")
        }
    }

    private suspend fun request(
        cm: CredentialManager,
        activity: Activity,
        webClientId: String,
        authorizedOnly: Boolean,
    ): Attempt {
        val request = buildRequest(webClientId, authorizedOnly)
        return try {
            val response = cm.getCredential(activity, request)
            val credential = response.credential
            if (credential is CustomCredential &&
                credential.type == GoogleIdTokenCredential.TYPE_GOOGLE_ID_TOKEN_CREDENTIAL
            ) {
                val token = GoogleIdTokenCredential.createFrom(credential.data).idToken
                if (token.isNullOrBlank()) {
                    Attempt.HardFail("Google returned an empty token.")
                } else {
                    Attempt.Ok(token)
                }
            } else {
                Log.w(TAG, "unexpected credential type: ${credential.type}")
                Attempt.HardFail("Unexpected Google credential type.")
            }
        } catch (_: GetCredentialCancellationException) {
            Attempt.Cancelled
        } catch (e: NoCredentialException) {
            Log.w(TAG, "no credential authorizedOnly=$authorizedOnly", e)
            Attempt.NoCredential(
                if (authorizedOnly) MSG_TRY_AGAIN
                else MSG_NO_ACCOUNT,
            )
        } catch (t: GoogleIdTokenParsingException) {
            Log.w(TAG, "google id token parse failed", t)
            Attempt.HardFail("Could not read the Google token. Please try again.")
        } catch (t: GetCredentialException) {
            Log.w(TAG, "google credential failed", t)
            val raw = t.message.orEmpty()
            // Provider/config races look like permanent failures but often clear on retry.
            if (looksTransient(raw)) {
                Attempt.NoCredential(MSG_TRY_AGAIN)
            } else {
                Attempt.HardFail(friendlyCredentialMessage(raw))
            }
        } catch (t: Throwable) {
            Log.w(TAG, "google sign-in failed", t)
            Attempt.HardFail(MSG_TRY_AGAIN)
        }
    }

    private sealed class Attempt {
        data class Ok(val token: String) : Attempt()
        data object Cancelled : Attempt()
        /** Permanent for this tap (bad token, cancel-like hard errors). */
        data class HardFail(val message: String) : Attempt()
        /** Worth another attempt (cold Play Services / no account yet). */
        data class NoCredential(val message: String) : Attempt()
    }

    private companion object {
        const val TAG = "GoogleSignIn"
        /**
         * Backoff between cold attempts, in ms; one attempt more than entries.
         * Spread over about four seconds because the cause is Play Services
         * finishing its first-run setup after an install: 400/800 ms gave up
         * before that was done, and the user's second tap — seconds later —
         * was the one that worked. None of this shows: a missing credential
         * raises [NoCredentialException] without putting anything on screen,
         * so the user sees one spinner instead of an error and a retry.
         */
        val COLD_BACKOFF_MS = longArrayOf(250, 600, 1_200, 2_000)
        const val PREPARE_TIMEOUT_MS = 1_500L

        /** Preparation exists only in the platform provider (Android 14+). */
        val CAN_PREPARE = Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE

        const val MSG_TRY_AGAIN =
            "Google sign-in isn't ready yet. Please try again in a moment."
        // Google gives the same answer for "no account on this device" and "this
        // package and signing key are not registered in the Google project", so
        // the message has to hold both without reading like a developer error.
        const val MSG_NO_ACCOUNT =
            "Google couldn't sign you in on this device. Check that a Google account is added in " +
                "Settings, or use your email instead."

        fun looksTransient(raw: String): Boolean {
            val m = raw.lowercase()
            return m.contains("not available") ||
                m.contains("temporarily") ||
                m.contains("timeout") ||
                m.contains("connection") ||
                m.contains("interrupted") ||
                m.contains("provider")
        }

        fun friendlyCredentialMessage(raw: String): String {
            val m = raw.lowercase()
            return when {
                m.contains("sha") || m.contains("package") || m.contains("oauth") || m.contains("client") ->
                    MSG_TRY_AGAIN
                raw.isNotBlank() && raw.length <= 120 && !m.contains("exception") -> raw
                else -> MSG_TRY_AGAIN
            }
        }
    }
}

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is android.content.ContextWrapper -> baseContext.findActivity()
    else -> null
}
