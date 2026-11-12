package app.xani.feature.home

import app.xani.feature.auth.help.DialCountries
import java.util.Locale

/**
 * Live-lane reference data: the country filter. Rooms come from [LiveDirectory];
 * promo banners under the media/country filters come from [BannerStore]; the For
 * You feed lives in [FeedRepo].
 *
 * Countries come from the same ISO table as signup ([DialCountries]) so the
 * live picker stays complete (Bangladesh, etc.) without a second hardcoded list.
 */
object FeedStore {

    val countries: List<LiveCountry> by lazy {
        val world = LiveCountry("ALL", "🌍", "Worldwide")
        val rest = DialCountries.all.map { d ->
            LiveCountry(d.iso, flagEmoji(d.iso), d.name)
        }
        listOf(world) + rest
    }

    /**
     * Search by country name, ISO code, or common aliases (uk → GB, uae → AE).
     * Empty query returns the full list; "ALL"/Worldwide only matches world-ish terms.
     */
    fun filterCountries(query: String): List<LiveCountry> {
        val q = query.trim().lowercase(Locale.getDefault())
        if (q.isEmpty()) return countries
        return countries.filter { c -> matches(c, q) }
    }

    private fun matches(c: LiveCountry, q: String): Boolean {
        if (c.code == "ALL") {
            return "worldwide".startsWith(q) || "world".startsWith(q) || q == "all" || "global".startsWith(q)
        }
        val name = c.label.lowercase(Locale.getDefault())
        val code = c.code.lowercase(Locale.US)
        if (name.contains(q) || code.contains(q)) return true
        val alias = Aliases[c.code] ?: return false
        return alias.any { it.contains(q) || q.contains(it) }
    }

    /** Regional-indicator flag emoji from an ISO 3166-1 alpha-2 code. */
    fun flagEmoji(iso: String): String {
        val c = iso.trim().uppercase(Locale.US)
        if (c.length != 2 || c[0] !in 'A'..'Z' || c[1] !in 'A'..'Z') return "🏳️"
        val first = 0x1F1E6 + (c[0] - 'A')
        val second = 0x1F1E6 + (c[1] - 'A')
        return String(intArrayOf(first, second), 0, 2)
    }

    /** Extra needles so short / alternate names hit the right ISO row. */
    private val Aliases: Map<String, List<String>> = mapOf(
        "GB" to listOf("uk", "united kingdom", "britain", "england"),
        "US" to listOf("usa", "america", "united states"),
        "AE" to listOf("uae", "emirates"),
        "KR" to listOf("korea", "south korea"),
        "KP" to listOf("north korea"),
        "RU" to listOf("russia"),
        "CZ" to listOf("czech", "czechia"),
        "CI" to listOf("ivory coast", "cote divoire", "cote d'ivoire"),
        "CD" to listOf("congo", "drc"),
        "TZ" to listOf("tanzania"),
        "VN" to listOf("vietnam"),
        "LA" to listOf("laos"),
        "MM" to listOf("myanmar", "burma"),
        "SY" to listOf("syria"),
        "IR" to listOf("iran", "persia"),
        "BD" to listOf("bangladesh", "bd"),
        "PK" to listOf("pakistan"),
        "SA" to listOf("saudi", "ksa"),
        "ZA" to listOf("south africa", "safrica"),
    )
}
