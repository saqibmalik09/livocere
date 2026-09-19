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
        Envelope.ok(Live, cursor = "live:${Live.size}")
    }

    fun comments(postId: Int): Envelope<List<FeedComment>> = runFeature(
        Envelope.fail("unavailable", "comments"),
    ) {
        Envelope.ok(Comments, cursor = "c:$postId")
    }

    val countries: List<LiveCountry> = listOf(
        LiveCountry("ALL", "🌍", "Worldwide"),
        LiveCountry("US", "🇺🇸", "USA"),
        LiveCountry("UK", "🇬🇧", "UK"),
        LiveCountry("AE", "🇦🇪", "UAE"),
        LiveCountry("SA", "🇸🇦", "Saudi"),
        LiveCountry("FR", "🇫🇷", "France"),
        LiveCountry("DE", "🇩🇪", "Germany"),
        LiveCountry("BR", "🇧🇷", "Brazil"),
        LiveCountry("IN", "🇮🇳", "India"),
        LiveCountry("JP", "🇯🇵", "Japan"),
        LiveCountry("KR", "🇰🇷", "Korea"),
        LiveCountry("NG", "🇳🇬", "Nigeria"),
        LiveCountry("MX", "🇲🇽", "Mexico"),
        LiveCountry("CA", "🇨🇦", "Canada"),
        LiveCountry("AU", "🇦🇺", "Australia"),
        LiveCountry("TR", "🇹🇷", "Turkey"),
        LiveCountry("PK", "🇵🇰", "Pakistan"),
        LiveCountry("EG", "🇪🇬", "Egypt"),
        LiveCountry("ID", "🇮🇩", "Indonesia"),
        LiveCountry("PH", "🇵🇭", "Philippines"),
        LiveCountry("TH", "🇹🇭", "Thailand"),
        LiveCountry("IT", "🇮🇹", "Italy"),
        LiveCountry("ES", "🇪🇸", "Spain"),
        LiveCountry("RU", "🇷🇺", "Russia"),
        LiveCountry("ZA", "🇿🇦", "S. Africa"),
    )

    val banners: List<LiveBanner> = listOf(
        LiveBanner(0, 0xFF7C3AED, 0xFFEC4899),
        LiveBanner(1, 0xFF0EA5E9, 0xFF8B5CF6),
        LiveBanner(2, 0xFFF59E0B, 0xFFEC4899),
        LiveBanner(3, 0xFF10B981, 0xFF0EA5E9),
    )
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
    LiveTile(0, "@king_gamer99", "KingGamer", "12.4K", "Gaming", "KG", 0xFF7C3AED, "🇺🇸", "US", "45.2K"),
    LiveTile(1, "@soul_singer", "SoulSinger", "8.7K", "Music", "SS", 0xFFEC4899, "🇬🇧", "UK", "32.8K"),
    LiveTile(2, "@fit_ali", "FitWithAli", "5.2K", "Fitness", "FA", 0xFF10B981, "🇵🇰", "PK", "18.4K", kind = LiveKind.Video, pk = true),
    LiveTile(3, "@chef_marcus", "Chef Marcus", "3.1K", "Cooking", "CM", 0xFFF59E0B, "🇫🇷", "FR", "9.6K"),
    LiveTile(4, "@art_luna", "ArtByLuna", "2.8K", "Art", "AL", 0xFF0EA5E9, "🇧🇷", "BR", "7.1K", kind = LiveKind.Audio),
    LiveTile(5, "@comedy_rex", "ComedyKing", "1.9K", "Comedy", "CK", 0xFFEF4444, "🇮🇳", "IN", "5.8K", pk = true),
    LiveTile(6, "@dj_nova", "DJ Nova", "9.3K", "Music", "DN", 0xFF6366F1, "🇦🇪", "AE", "27.5K"),
    LiveTile(7, "@talk_zoe", "Zoe Talks", "4.4K", "Chat", "ZT", 0xFFF472B6, "🇹🇷", "TR", "12.9K", kind = LiveKind.Audio),
)

private val Comments = listOf(
    FeedComment(
        1, "sarah_jj", "This is literally the best video I've seen all week 😭🔥", "2h", 1240, 0xFFEC4899,
        listOf(
            FeedReply(11, "marcus_dance", "appreciate you!! 💜", "1h", "234", 0xFF7C3AED),
            FeedReply(12, "leo_street", "fr fr", "45m", "18", 0xFF10B981),
        ),
    ),
    FeedComment(2, "dev_mm", "the transition at 0:07 is so clean 👏", "3h", 856, 0xFF0EA5E9),
    FeedComment(
        3, "nova.star", "tutorial pls!! I need to learn this 🙏", "5h", 642, 0xFFF59E0B,
        listOf(FeedReply(31, "marcus_dance", "coming this weekend!", "4h", "156", 0xFF7C3AED)),
    ),
    FeedComment(4, "rex_c", "who else is here before 1M views 😂", "6h", 421, 0xFFEF4444),
    FeedComment(5, "mia_j", "the sound is stuck in my head now", "8h", 287, 0xFFA78BFA),
    FeedComment(6, "sky_lines", "POV: you've watched this 12 times already", "10h", 198, 0xFF34D399),
    FeedComment(7, "zara.k", "okay but the outfit tho ✨", "12h", 154, 0xFFF472B6),
    FeedComment(8, "jay_music", "beat goes hard 🎧", "14h", 96, 0xFF60A5FA),
)
