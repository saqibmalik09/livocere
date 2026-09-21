package app.xani.feature.home

import app.xani.core.isolate.runFeature
import app.xani.core.result.Envelope

/**
 * Live-lane reference data (typed seed until the live service ships). The For You
 * feed itself lives in [FeedRepo]: cache-then-network, cursor paged.
 */
object FeedStore {

    fun live(): Envelope<List<LiveTile>> = runFeature(Envelope.fail("unavailable", "live")) {
        Envelope.ok(Live, cursor = "live:${Live.size}")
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
