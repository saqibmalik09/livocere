package app.xani.i18n

import android.content.Context
import android.content.SharedPreferences
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/**
 * The language the user picked in Settings. English until they tap Language.
 * Settings opens a list; the choice is kept only after Done, and the next
 * launch opens in that language. English until then.
 */
object AppLang {
    const val English = "en"
    const val Arabic = "ar"
    const val Bangla = "bn"
    const val Filipino = "fil"

    /** Listed on the language screen. A new language is a code here, a [label], and a map in Copy. */
    private val order = listOf(English, Arabic, Bangla, Filipino)
    private val _current = MutableStateFlow(English)
    val current: StateFlow<String> = _current
    private var prefs: SharedPreferences? = null

    fun attach(context: Context) {
        val p = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs = p
        val saved = p.getString(KEY, English)
        _current.value = if (saved in order) saved!! else English
    }

    /** Codes in the order the language screen lists them. */
    fun choices(): List<String> = order

    /** Persist [code] when the user taps Done. Unknown codes are ignored. */
    fun select(code: String) {
        if (code !in order || code == _current.value) return
        _current.value = code
        prefs?.edit()?.putString(KEY, code)?.apply()
    }

    /** Name in its own script, so the row is readable in every language. */
    fun label(code: String): String = when (code) {
        Arabic -> "العربية"
        Bangla -> "বাংলা"
        Filipino -> "Filipino"
        else -> "English"
    }

    fun rtl(code: String): Boolean = code == Arabic

    private const val PREFS = "xani.lang"
    private const val KEY = "lang"
}
