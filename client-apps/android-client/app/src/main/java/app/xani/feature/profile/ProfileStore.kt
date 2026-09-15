package app.xani.feature.profile

import androidx.compose.runtime.Immutable
import app.xani.core.isolate.runFeature
import app.xani.core.result.Envelope

@Immutable
data class ProfilePost(
    val id: Int,
    val color: Long,
    val views: String,
    val rank: Float,
)

@Immutable
data class ProfileSnapshot(
    val following: String,
    val followers: String,
    val likes: String,
    val coins: String,
    val diamonds: String,
    val posts: List<ProfilePost>,
)

object ProfileStore {
    fun load(): Envelope<ProfileSnapshot> = runFeature(Envelope.fail("unavailable", "profile")) {
        Envelope.ok(
            ProfileSnapshot(
                following = "247",
                followers = "18.4K",
                likes = "1.2M",
                coins = "12,450",
                diamonds = "3,200",
                posts = Posts,
            ),
        )
    }
}

private val Posts = listOf(
    ProfilePost(0, 0xFF7C3AED, "24.3K", 24.3f),
    ProfilePost(1, 0xFF10B981, "18.1K", 18.1f),
    ProfilePost(2, 0xFFEC4899, "41.2K", 41.2f),
    ProfilePost(3, 0xFF0EA5E9, "9.7K", 9.7f),
    ProfilePost(4, 0xFFF59E0B, "32.8K", 32.8f),
    ProfilePost(5, 0xFF8B5CF6, "15.5K", 15.5f),
)
