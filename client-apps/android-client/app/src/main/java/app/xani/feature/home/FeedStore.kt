package app.xani.feature.home

/**
 * Live-lane reference data: the country filter and the banner palette. The
 * rooms themselves come from [LiveDirectory]; the For You feed lives in
 * [FeedRepo]: cache-then-network, cursor paged.
 */
object FeedStore {

    val countries: List<LiveCountry> = listOf(
        LiveCountry("ALL", "🌍", "Worldwide"),
        LiveCountry("US", "🇺🇸", "USA"),
        LiveCountry("GB", "🇬🇧", "UK"),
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
