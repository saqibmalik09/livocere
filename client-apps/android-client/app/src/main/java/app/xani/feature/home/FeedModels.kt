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

enum class LiveKind { Video, Audio }

/** Browse category — server sends these as data; enum is the client's typed view. */
enum class LiveCategory { Explore, Live, Pk, Audio }

enum class LiveMedia { All, Video, Audio }

@Immutable
data class LiveTile(
    val id: Int,
    val host: String,
    val name: String,
    val viewers: String,
    val category: String,
    val initials: String,
    val color: Long,
    val flag: String = "🌍",
    val country: String = "ALL",
    val diamonds: String = "0",
    val kind: LiveKind = LiveKind.Video,
    val pk: Boolean = false,
)

@Immutable
data class LiveCountry(val code: String, val flag: String, val label: String)

@Immutable
data class LiveBanner(val id: Int, val a: Long, val b: Long)

@Immutable
data class LiveChatLine(val id: Int, val user: String, val text: String, val tint: Long)

@Immutable
data class FeedReply(
    val id: Int,
    val user: String,
    val text: String,
    val time: String,
    val likes: String,
    val color: Long,
)

@Immutable
data class FeedComment(
    val id: Int,
    val user: String,
    val text: String,
    val time: String,
    val likes: Int,
    val color: Long,
    val replies: List<FeedReply> = emptyList(),
)

@Immutable
data class FeedPage(
    val items: List<FeedPost>,
    val cursor: String?,
)

enum class HomeLane {
    Live,
    Following,
    ForYou,
}
