package app.xani.feature.home

import androidx.compose.runtime.Immutable

@Immutable
data class Creator(
    val handle: String,
    val name: String,
    val verified: Boolean,
    val initials: String,
    val color: Long,
)

@Immutable
data class FeedPost(
    val id: Int,
    val creator: Creator,
    val description: String,
    val sound: String,
    val likes: String,
    val comments: String,
    val shares: String,
    val saves: String,
)

@Immutable
data class LiveTile(
    val id: Int,
    val host: String,
    val name: String,
    val viewers: String,
    val category: String,
    val initials: String,
    val color: Long,
)

@Immutable
data class FeedPage(
    val items: List<FeedPost>,
    val cursor: String?,
)

enum class HomeLane {
    Following,
    ForYou,
    Live,
}
