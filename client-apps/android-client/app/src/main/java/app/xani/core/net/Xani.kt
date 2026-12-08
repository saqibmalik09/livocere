package app.xani.core.net

import android.content.Context
import app.xani.BuildConfig
import app.xani.core.isolate.CrashLog
import app.xani.core.lens.te.TeBeauty
import app.xani.i18n.AppLang
import app.xani.core.media.AssetCache
import app.xani.feature.call.CallController
import app.xani.feature.call.LiveSession
import app.xani.feature.call.PushRegistrar
import app.xani.feature.home.FeedRepo
import app.xani.feature.profile.AvatarStore
import app.xani.feature.profile.ProfileStore
import app.xani.feature.profile.StoreShelfStore
import app.xani.feature.upload.UploadManager
import app.xani.ui.brand.PromoBannerStore
import app.xani.ui.brand.SplashBannerStore

/**
 * Obtains a Google ID token from the device.
 *
 * This is an interface because the token can only come from Google's own SDK
 * (Credential Manager / `com.google.android.libraries.identity.googleid`), and this
 * module ships no third-party dependencies by policy. The rest of the Google flow —
 * the endpoint, the request, session adoption, account linking — is complete and
 * exercised by [AuthApi.signInWithGoogle]; only this one step is pluggable.
 *
 * To turn Google sign-in on, paste the OAuth web client id into Settings →
 * Branding on the dashboard: it is served on `/v1/config`, so one deployment can
 * move to another Google project without an app release. `GOOGLE_WEB_CLIENT_ID`
 * (env / gradle property) is the build-time fallback. [MainActivity] installs
 * [CredentialGoogleSignIn]; while the id is empty the provider reports
 * unavailable and the button soft-fails.
 */
sealed class GoogleTokenResult {
    data class Ok(val idToken: String) : GoogleTokenResult()
    /** User backed out of the account picker — not an error. */
    data object Cancelled : GoogleTokenResult()
    data class Failed(val message: String) : GoogleTokenResult()
}

interface GoogleIdTokenProvider {
    suspend fun idToken(context: Context): GoogleTokenResult

    /**
     * Gets the provider ready before the user taps: no UI, no sign-in, safe to
     * call repeatedly. Play Services binds its credential provider lazily, so
     * without this the first tap after an install is the one that pays for it —
     * and the one that fails. Default no-op: a provider that needs nothing
     * prepared does nothing.
     */
    suspend fun warmUp(context: Context) {}

    /** False when this build cannot do Google sign-in, so the UI hides the button. */
    val available: Boolean
}

internal object NoGoogleSignIn : GoogleIdTokenProvider {
    override suspend fun idToken(context: Context) =
        GoogleTokenResult.Failed("Google sign-in isn't available in this build.")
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

    /** Typed profile + wallet endpoints bound to the live session. */
    val profile: ProfileApi get() = ProfileApi(api)

    /** Typed upload + post endpoints bound to the live session. */
    val media: MediaApi get() = MediaApi(api)

    /** Typed people, search and follow-graph endpoints bound to the live session. */
    val people: PeopleApi get() = PeopleApi(api)

    /** Typed one-to-one chat endpoints bound to the live session. */
    val chat: ChatApi get() = ChatApi(api)

    /** Typed Wave Games catalog. */
    val games: GamesApi get() = GamesApi(api)

    /** Typed organisation roles: memberships, upline/downline, referral codes, approvals. */
    val roles: RolesApi get() = RolesApi(api)

    /** Face verification: challenge, capture upload, status. */
    val face: FaceApi get() = FaceApi(api)

    /** Typed call and live signalling endpoints bound to the live session. */
    val calls: CallApi get() = CallApi(api)

    /** Typed live gift catalog, send and ledger endpoints. */
    val gifts: GiftApi get() = GiftApi(api)

    /** Gifting engine: the rule-aware catalog tree and received / sent statements. */
    val gifting: GiftingApi get() = GiftingApi(api)

    /** The caller's verified live-time record: today / week / month, days, sessions. */
    val liveTime: LiveTimeApi get() = LiveTimeApi(api)

    /** Live-time rewards: summary, history, eligibility before going live, claims. */
    val rewards: RewardsApi get() = RewardsApi(api)

    /** Public promotional banners by placement. */
    val banners: BannerApi get() = BannerApi(api)

    /** Help centre articles + support tickets. */
    val support: SupportApi get() = SupportApi(api)

    /** Typed stories (24-hour status) and activity-lane endpoints. */
    val stories: StoryApi get() = StoryApi(api)

    /** Typed avatar-frames shop endpoints. */
    val frames: FramesApi get() = FramesApi(api)

    /** Nobel tiers: packages of store items, priced on the server. */
    val nobel: NobelApi get() = NobelApi(api)

    /** Typed gifting-level endpoints: the ladders and the caller's record. */
    val levels: LevelApi get() = LevelApi(api)

    /** Typed wallet statement + diamond withdrawal endpoints. */
    val wallet: WalletApi get() = WalletApi(api)

    /** Typed coin-seller endpoints: the seller hub and the user-side list. */
    val sellers: SellerApi get() = SellerApi(api)

    /** User → user transfers: rule-gated sends, history and disputes. */
    val transfers: TransferApi get() = TransferApi(api)

    /** Currency exchange with the system: instant conversions and history. */
    val exchange: ExchangeApi get() = ExchangeApi(api)

    /** Live leaderboards: top gift senders, hosts and agencies per period. */
    val leaderboard: LeaderboardApi get() = LeaderboardApi(api)

    /** Explicit CP pairing: look up by id, invite, accept. */
    val cp: CpApi get() = CpApi(api)

    /** Creator rewards: post-gift earnings, milestone bonuses, claim. */
    val creator: CreatorApi get() = CreatorApi(api)

    /** Paid chat & calls: my policy card, own rates, earnings record and claims. */
    val paid: PaidContactApi get() = PaidContactApi(api)

    /** Role commission: programs this account's roles qualify for, downline, claims. */
    val commission: CommissionApi get() = CommissionApi(api)

    /** Target salary: fixed diamonds when a downline hits X hosts / Y amount per team. */
    val salary: SalaryApi get() = SalaryApi(api)

    /** PK winning ranking: standing, ladder, streak, reward claim, public badge. */
    val pkRank: PkRankApi get() = PkRankApi(api)

    /** In-app moderation: capture grants, mic, warnings, block/unblock. */
    val mod: ModApi get() = ModApi(api)

    /** Find friends: opt-in contact matching (hashes only, never raw contacts). */
    val contacts: ContactsApi get() = ContactsApi(api)

    fun init(context: Context, googleProvider: GoogleIdTokenProvider = NoGoogleSignIn) {
        if (initialized) return
        synchronized(this) {
            if (initialized) return
            val app = context.applicationContext
            // Before anything else: a death during startup is the one we most
            // need the reason for.
            CrashLog.install(app)
            AppLang.attach(app)
            deviceKey = DeviceIdentity.key(app)
            google = googleProvider
            api = ApiClient(baseUrl = baseUrl(), userAgent = userAgent(), appVersion = AppGate.version)
            session = SessionManager(app, api)
            api.tokens = session
            ProfileStore.attach(app)
            StoreShelfStore.attach(app)
            AvatarStore.attach(app)
            MediaConfig.attach(app)
            // After MediaConfig, which has just loaded the cached licence: this
            // only starts the background licence fetch and resource unpack, so
            // the engine is ready by the time a camera opens instead of the
            // first open of every process falling back to in-house beauty. No
            // licence (the normal state) makes it an immediate no-op.
            TeBeauty.ensureInit(app)
            AssetCache.attach(app)
            UploadManager.attach(app)
            FeedRepo.attach(app)
            CallController.attach(app)
            LiveSession.attach(app)
            PushRegistrar.attach(app)
            ContactSync.attach(app)
            // Splash cover: dashboard-configurable image that replaces the
            // mark + wordmark on launch. Fires in parallel with the brand
            // round trip above so the image is in the ImageLoader cache by
            // the time SplashScreen composes. Empty on first install or
            // when unset — the splash falls back to the drawn mark.
            SplashBannerStore.prefetch()
            // Pre-sign-in promo: optional image or MP4 shown between
            // splash and Get Started. Also fires here so AuthFlow knows
            // whether to insert the promo screen before advancing — empty
            // = no extra screen, splash goes straight to Get Started.
            PromoBannerStore.prefetch()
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
        "${BuildConfig.APP_NAME}/${AppGate.version} (Android; ${DeviceIdentity.model})"
}
