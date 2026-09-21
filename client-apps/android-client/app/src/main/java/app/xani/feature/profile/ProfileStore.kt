package app.xani.feature.profile

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import app.xani.ui.theme.Dark

/**
 * Profile visual tokens — UpdatedFigma light profile surface.
 * Keep magic colors here so API-driven screens stay rethemeable.
 */
internal object ProfileTokens {
    val Bg = Color(0xFFFFFFFF)
    val Bg2 = Color(0xFFF7F7F7)
    val Bg3 = Color(0xFFF0F0F0)
    val Text = Color(0xFF111111)
    val Sub = Color(0xFF888888)
    val Muted = Color(0xFFBBBBBB)
    val Border = Color(0xFFEBEBEB)
    val BorderStrong = Color(0xFFDBDBDB)
    val Hairline = Color(0xFFF0F0F0)
    val RowLine = Color(0xFFF5F5F5)
    val Accent = Dark.Primary // #8B5CF6
    val AccentDeep = Color(0xFF7C3AED)
    val AccentSoft = Accent.copy(alpha = 0.08f)
    val AccentWash = Accent.copy(alpha = 0.1f)
    val Online = Color(0xFF10B981)
    val Danger = Color(0xFFEF4444)
    val DangerSoft = Danger.copy(alpha = 0.06f)
    val AvatarRing = Brush.linearGradient(listOf(Dark.Primary, Dark.Accent))
    val Cta = Brush.linearGradient(listOf(Dark.Primary, Dark.Accent))
    val ReceivingWash = Brush.linearGradient(
        listOf(Color(0x146D28D9), Color(0x0FDB2777)),
    )
    val Scrim = Color.Black.copy(alpha = 0.4f)
    val SheetScrim = Color.Black.copy(alpha = 0.35f)
}

enum class ProfileFilter { Posts, Private, Saved, Liked }

enum class ProfileSort { Latest, Popular }

enum class ProfileStatsKind { Following, Followers, Receiving }

enum class ProfileGender { Male, Female, PreferNot }

enum class ReceivingPeriod { Daily, Weekly, Monthly }

/** Destination inside Profile — keeps overlays out of the scroll tree. */
enum class ProfileRoute {
    Home,
    Edit,
    Settings,
    Stats,
}

@Immutable
data class ProfilePost(
    val id: Int,
    val color: Long,
    val views: String,
    val rank: Float,
)

@Immutable
data class ProfilePerson(
    val id: String,
    val name: String,
    val handle: String,
    val initials: String,
    val tintA: Long,
    val tintB: Long,
    val mutual: Boolean = false,
    val diamonds: String = "",
)

@Immutable
data class ProfileReceivingSummary(
    val diamonds: String,
    val coins: String,
    val gifts: String,
)

@Immutable
data class ProfileDraft(
    val displayName: String,
    val username: String,
    val bio: String,
    val gender: ProfileGender,
    val status: String,
)

/**
 * Snapshot shaped for cache + future API mapping.
 * Counters stay strings for display; wire numeric types at the repository edge.
 */
@Immutable
data class ProfileSnapshot(
    val displayName: String,
    val username: String,
    val email: String,
    val bio: String,
    val status: String,
    val gender: ProfileGender,
    val verified: Boolean,
    val following: String,
    val followers: String,
    val receiving: String,
    val coins: String,
    val diamonds: String,
    val balanceCoins: String,
    val posts: List<ProfilePost>,
    val people: List<ProfilePerson>,
    val receivingDaily: ProfileReceivingSummary,
    val receivingWeekly: ProfileReceivingSummary,
    val receivingMonthly: ProfileReceivingSummary,
)

/**
 * Local façade until outbox + profile API land.
 * UI never talks SQL/HTTP — swap [transport] later without remount churn.
 */
fun interface ProfileTransport {
    fun enqueue(draft: ProfileDraft)
}

object ProfileStore {
    @Volatile
    private var transport: ProfileTransport? = null

    @Volatile
    private var cached: ProfileSnapshot = Seed

    fun bind(transport: ProfileTransport) {
        this.transport = transport
    }

    fun load(): ProfileSnapshot = cached

    /** Seeds display fields from the signed-in account (Google / email). */
    fun applyAccount(
        displayName: String,
        username: String,
        email: String,
        bio: String = "",
    ) {
        if (displayName.isBlank() && username.isBlank()) return
        cached = cached.copy(
            displayName = displayName.ifBlank { cached.displayName },
            username = username.ifBlank { cached.username },
            email = email.ifBlank { cached.email },
            bio = bio.ifBlank { cached.bio },
        )
    }

    fun save(draft: ProfileDraft) {
        cached = cached.copy(
            displayName = draft.displayName,
            username = draft.username,
            bio = draft.bio,
            gender = draft.gender,
            status = draft.status,
        )
        transport?.enqueue(draft)
    }

    fun updateStatus(status: String) {
        cached = cached.copy(status = status)
        val snap = cached
        transport?.enqueue(
            ProfileDraft(
                displayName = snap.displayName,
                username = snap.username,
                bio = snap.bio,
                gender = snap.gender,
                status = status,
            ),
        )
    }
}

private val SeedPeople = listOf(
    ProfilePerson("1", "alex_k", "@alex_k", "AK", 0xFF8B5CF6, 0xFFEC4899, mutual = true, diamonds = "124"),
    ProfilePerson("2", "zara_w", "@zara_w", "ZW", 0xFF10B981, 0xFF3B82F6, mutual = true, diamonds = "62"),
    ProfilePerson("3", "leo99", "@leo99", "LO", 0xFFF59E0B, 0xFFEF4444, mutual = false, diamonds = "98"),
    ProfilePerson("4", "mika_v", "@mika_v", "MV", 0xFF06B6D4, 0xFF8B5CF6, mutual = false, diamonds = "12"),
    ProfilePerson("5", "sky_9", "@sky_9", "S9", 0xFFEC4899, 0xFFF59E0B, mutual = true, diamonds = "44"),
    ProfilePerson("6", "pure_", "@pure_", "PU", 0xFF34D399, 0xFF60A5FA, mutual = false, diamonds = "8"),
)

private val Seed = ProfileSnapshot(
    displayName = "Your Name",
    username = "you_xani",
    email = "",
    bio = "✨ Creator · Dancer · Dreamer\n📍 Los Angeles, CA\n🔗 xani.app/you",
    status = "✨ Living the moment",
    gender = ProfileGender.PreferNot,
    verified = true,
    following = "247",
    followers = "18.4K",
    receiving = "3.2K",
    coins = "12,450",
    diamonds = "3,200",
    balanceCoins = "1,240",
    posts = listOf(
        ProfilePost(0, 0xFF7C3AED, "24.3K", 24.3f),
        ProfilePost(1, 0xFF10B981, "18.1K", 18.1f),
        ProfilePost(2, 0xFFEC4899, "41.2K", 41.2f),
        ProfilePost(3, 0xFF0EA5E9, "9.7K", 9.7f),
        ProfilePost(4, 0xFFF59E0B, "32.8K", 32.8f),
        ProfilePost(5, 0xFF8B5CF6, "15.5K", 15.5f),
    ),
    people = SeedPeople,
    receivingDaily = ProfileReceivingSummary("340", "1,240", "18"),
    receivingWeekly = ProfileReceivingSummary("2.1K", "7.8K", "112"),
    receivingMonthly = ProfileReceivingSummary("8.4K", "31K", "448"),
)
