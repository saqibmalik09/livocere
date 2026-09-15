package app.xani.feature.home

import app.xani.core.isolate.runFeature
import app.xani.core.result.Envelope

/**
 * Offline-first first page. Typed at compile time — no JSON, no image URLs, no
 * Unsplash. A later repository swaps this for a cache-then-network cursor read
 * without changing [Envelope] or the UI.
 */
object FeedStore {

    fun forYou(): Envelope<FeedPage> = runFeature(Envelope.fail("unavailable", "feed")) {
        Envelope.ok(FeedPage(ForYou, cursor = "fy:5"), cursor = "fy:5")
    }

    fun following(followed: Set<String>): Envelope<FeedPage> = runFeature(
        Envelope.fail("unavailable", "feed"),
    ) {
        val items = ForYou.filter { it.creator.handle in followed }
        if (items.isEmpty()) Envelope.empty("fol:0")
        else Envelope.ok(FeedPage(items, "fol:${items.size}"), cursor = "fol:${items.size}")
    }

    fun live(): Envelope<List<LiveTile>> = runFeature(Envelope.fail("unavailable", "live")) {
        Envelope.ok(Live, cursor = "live:6")
    }
}

private val ForYou = listOf(
    FeedPost(
        id = 0,
        creator = Creator("@marcus_dance", "Marcus B.", true, "MB", 0xFF7C3AED),
        description = "Best dance challenge of 2024 🔥 who's doing it with me?? #fyp #dancechallenge #viral",
        sound = "As It Was – Harry Styles (Remix)",
        likes = "847.3K", comments = "12.4K", shares = "28.6K", saves = "41.2K",
    ),
    FeedPost(
        id = 1,
        creator = Creator("@maya_creates", "Maya Laurent", true, "ML", 0xFFEC4899),
        description = "GRWM for my first brand collab 💜✨ details in bio! #fashion #grwm #lifestyle",
        sound = "Espresso – Sabrina Carpenter",
        likes = "523.1K", comments = "8.7K", shares = "15.2K", saves = "67.8K",
    ),
    FeedPost(
        id = 2,
        creator = Creator("@jay_music", "Jay Ramos", false, "JR", 0xFF0EA5E9),
        description = "Dropped the new verse 🎤 what do y'all think?? 👇 #music #rap #newmusic",
        sound = "Original Sound – Jay Ramos",
        likes = "1.2M", comments = "34.5K", shares = "89.3K", saves = "102.4K",
    ),
    FeedPost(
        id = 3,
        creator = Creator("@zara_festivals", "Zara K.", true, "ZK", 0xFFF59E0B),
        description = "This concert was INSANE 🎪🔊 you had to be there!! #concert #festival #music",
        sound = "Blinding Lights – The Weeknd",
        likes = "382.7K", comments = "5.1K", shares = "11.4K", saves = "29.6K",
    ),
    FeedPost(
        id = 4,
        creator = Creator("@leo_street", "Leo M.", false, "LM", 0xFF10B981),
        description = "Street freestyle 🕺 catch me every Friday downtown! #streetdance #freestyle",
        sound = "HIGHEST IN THE ROOM – Travis Scott",
        likes = "291.4K", comments = "3.8K", shares = "9.7K", saves = "18.3K",
    ),
)

private val Live = listOf(
    LiveTile(0, "@king_gamer99", "KingGamer", "12.4K", "Gaming", "KG", 0xFF7C3AED),
    LiveTile(1, "@soul_singer", "SoulSinger", "8.7K", "Music", "SS", 0xFFEC4899),
    LiveTile(2, "@fit_ali", "FitWithAli", "5.2K", "Fitness", "FA", 0xFF10B981),
    LiveTile(3, "@chef_marcus", "Chef Marcus", "3.1K", "Cooking", "CM", 0xFFF59E0B),
    LiveTile(4, "@art_luna", "ArtByLuna", "2.8K", "Art", "AL", 0xFF0EA5E9),
    LiveTile(5, "@comedy_rex", "ComedyKing", "1.9K", "Comedy", "CK", 0xFFEF4444),
)
