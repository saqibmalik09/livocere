package app.xani.i18n

import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalConfiguration
import java.util.Locale

/**
 * Compact in-process catalogue. Resource XML would split by App Bundle language
 * later; until then one table is smaller than nine XML files and has no I/O on
 * first frame. Unknown locales fall back to English.
 */
@Immutable
class Copy(private val lang: String) {
    fun t(key: String, vararg args: Pair<String, String>): String {
        val raw = table(lang)[key] ?: En[key] ?: key
        if (args.isEmpty()) return raw
        var out = raw
        for ((k, v) in args) out = out.replace("{$k}", v)
        return out
    }

    companion object {
        const val TabHome = "tab.home"
        const val TabGames = "tab.games"
        const val TabCreate = "tab.create"
        const val TabInbox = "tab.inbox"
        const val TabProfile = "tab.profile"
        const val HomeForYou = "home.foryou"
        const val HomeFollowing = "home.following"
        const val HomeLive = "home.live"
        const val HomeFollowEmpty = "home.follow_empty"
        const val LiveBadge = "home.live_badge"
        const val GamesTitle = "games.title"
        const val GamesBody = "games.body"
        const val ComingSoon = "reserved.badge"
        const val CreateTitle = "create.title"
        const val CreateBody = "create.body"
        const val InboxTitle = "inbox.title"
        const val InboxBody = "inbox.body"
        const val ProfileCopy = "profile.copy"
        const val ProfileVerified = "profile.verified"
        const val ProfileFollowing = "profile.following"
        const val ProfileFollowers = "profile.followers"
        const val ProfileLikes = "profile.likes"
        const val ProfileCoins = "profile.coins"
        const val ProfileDiamonds = "profile.diamonds"
        const val ProfileEdit = "profile.edit"
        const val ProfileShare = "profile.share"
        const val ProfileLatest = "profile.latest"
        const val ProfilePopular = "profile.popular"
        const val ProfileSearch = "profile.search"
        const val ProfileName = "profile.name"
        const val ProfileStatus = "profile.status"
        const val ProfileBio = "profile.bio"
        const val ProfileSave = "profile.save"
        const val FeatureUnavailable = "feature.unavailable"
        const val YouHandle = "profile.handle"
    }
}

@Composable
fun rememberCopy(): Copy {
    val locale = LocalConfiguration.current.locales[0] ?: Locale.ENGLISH
    return remember(locale.language) { Copy(locale.language) }
}

private fun table(lang: String): Map<String, String> = when (lang) {
    "zh" -> Zh
    "ar" -> Ar
    "ru" -> Ru
    "ur" -> Ur
    "hi" -> Hi
    "fr" -> Fr
    "nl" -> Nl
    else -> En
}

private val En = mapOf(
    Copy.TabHome to "Home",
    Copy.TabGames to "Games",
    Copy.TabCreate to "Create",
    Copy.TabInbox to "Inbox",
    Copy.TabProfile to "Profile",
    Copy.HomeForYou to "For You",
    Copy.HomeFollowing to "Following",
    Copy.HomeLive to "Live",
    Copy.HomeFollowEmpty to "Follow creators to see their videos",
    Copy.LiveBadge to "LIVE",
    Copy.GamesTitle to "Games",
    Copy.GamesBody to "Third-party games integration coming soon.",
    Copy.ComingSoon to "COMING SOON",
    Copy.CreateTitle to "Create",
    Copy.CreateBody to "Photo, text, and video capture arrive next.",
    Copy.InboxTitle to "Inbox",
    Copy.InboxBody to "Chats, notifications, and activity arrive next.",
    Copy.ProfileCopy to "Copy",
    Copy.ProfileVerified to "Verified",
    Copy.ProfileFollowing to "Following",
    Copy.ProfileFollowers to "Followers",
    Copy.ProfileLikes to "Likes",
    Copy.ProfileCoins to "Coins",
    Copy.ProfileDiamonds to "Diamonds",
    Copy.ProfileEdit to "Edit Profile",
    Copy.ProfileShare to "Share",
    Copy.ProfileLatest to "Latest",
    Copy.ProfilePopular to "Popular",
    Copy.ProfileSearch to "Search profile, posts, sounds…",
    Copy.ProfileName to "Your Name",
    Copy.ProfileStatus to "Living the moment",
    Copy.ProfileBio to "Creator · Dancer · Dreamer",
    Copy.ProfileSave to "Save",
    Copy.FeatureUnavailable to "This section is temporarily unavailable.",
    Copy.YouHandle to "@you_{wordmark}",
)

private val Zh = mapOf(
    Copy.TabHome to "首页",
    Copy.TabGames to "游戏",
    Copy.TabCreate to "创作",
    Copy.TabInbox to "消息",
    Copy.TabProfile to "我",
    Copy.HomeForYou to "推荐",
    Copy.HomeFollowing to "关注",
    Copy.HomeLive to "直播",
    Copy.HomeFollowEmpty to "关注创作者后即可看到他们的视频",
    Copy.LiveBadge to "直播",
    Copy.GamesTitle to "游戏",
    Copy.GamesBody to "第三方游戏即将接入。",
    Copy.ComingSoon to "即将推出",
    Copy.CreateTitle to "创作",
    Copy.CreateBody to "拍照、文字和视频拍摄即将推出。",
    Copy.InboxTitle to "消息",
    Copy.InboxBody to "聊天、通知和动态即将推出。",
    Copy.ProfileCopy to "复制",
    Copy.ProfileVerified to "已认证",
    Copy.ProfileFollowing to "关注",
    Copy.ProfileFollowers to "粉丝",
    Copy.ProfileLikes to "获赞",
    Copy.ProfileCoins to "金币",
    Copy.ProfileDiamonds to "钻石",
    Copy.ProfileEdit to "编辑资料",
    Copy.ProfileShare to "分享",
    Copy.ProfileLatest to "最新",
    Copy.ProfilePopular to "热门",
    Copy.ProfileSearch to "搜索资料、作品、声音…",
    Copy.ProfileName to "你的名字",
    Copy.ProfileStatus to "活在当下",
    Copy.ProfileBio to "创作者 · 舞者 · 追梦人",
    Copy.ProfileSave to "保存",
    Copy.FeatureUnavailable to "该功能暂时不可用。",
    Copy.YouHandle to "@you_{wordmark}",
)

private val Ar = mapOf(
    Copy.TabHome to "الرئيسية",
    Copy.TabGames to "ألعاب",
    Copy.TabCreate to "إنشاء",
    Copy.TabInbox to "الوارد",
    Copy.TabProfile to "الملف",
    Copy.HomeForYou to "لك",
    Copy.HomeFollowing to "المتابَعون",
    Copy.HomeLive to "مباشر",
    Copy.HomeFollowEmpty to "تابع صنّاع المحتوى لمشاهدة فيديوهاتهم",
    Copy.LiveBadge to "مباشر",
    Copy.GamesTitle to "ألعاب",
    Copy.GamesBody to "دمج الألعاب من أطراف ثالثة قريبًا.",
    Copy.ComingSoon to "قريبًا",
    Copy.CreateTitle to "إنشاء",
    Copy.CreateBody to "التقاط الصور والنصوص والفيديو قريبًا.",
    Copy.InboxTitle to "الوارد",
    Copy.InboxBody to "الدردشات والإشعارات والنشاط قريبًا.",
    Copy.ProfileCopy to "نسخ",
    Copy.ProfileVerified to "موثّق",
    Copy.ProfileFollowing to "يتابع",
    Copy.ProfileFollowers to "المتابعون",
    Copy.ProfileLikes to "الإعجابات",
    Copy.ProfileCoins to "عملات",
    Copy.ProfileDiamonds to "ألماس",
    Copy.ProfileEdit to "تعديل الملف",
    Copy.ProfileShare to "مشاركة",
    Copy.ProfileLatest to "الأحدث",
    Copy.ProfilePopular to "الأشهر",
    Copy.ProfileSearch to "ابحث في الملف والمنشورات والأصوات…",
    Copy.ProfileName to "اسمك",
    Copy.ProfileStatus to "أعيش اللحظة",
    Copy.ProfileBio to "صانع محتوى · راقص · حالم",
    Copy.ProfileSave to "حفظ",
    Copy.FeatureUnavailable to "هذا القسم غير متاح مؤقتًا.",
    Copy.YouHandle to "@you_{wordmark}",
)

private val Ru = mapOf(
    Copy.TabHome to "Главная",
    Copy.TabGames to "Игры",
    Copy.TabCreate to "Создать",
    Copy.TabInbox to "Входящие",
    Copy.TabProfile to "Профиль",
    Copy.HomeForYou to "Реки",
    Copy.HomeFollowing to "Подписки",
    Copy.HomeLive to "Эфир",
    Copy.HomeFollowEmpty to "Подпишитесь на авторов, чтобы видеть их видео",
    Copy.LiveBadge to "ЭФИР",
    Copy.GamesTitle to "Игры",
    Copy.GamesBody to "Сторонние игры появятся позже.",
    Copy.ComingSoon to "СКОРО",
    Copy.CreateTitle to "Создать",
    Copy.CreateBody to "Фото, текст и запись видео появятся позже.",
    Copy.InboxTitle to "Входящие",
    Copy.InboxBody to "Чаты, уведомления и активность появятся позже.",
    Copy.ProfileCopy to "Копировать",
    Copy.ProfileVerified to "Подтверждён",
    Copy.ProfileFollowing to "Подписки",
    Copy.ProfileFollowers to "Подписчики",
    Copy.ProfileLikes to "Лайки",
    Copy.ProfileCoins to "Монеты",
    Copy.ProfileDiamonds to "Алмазы",
    Copy.ProfileEdit to "Изменить профиль",
    Copy.ProfileShare to "Поделиться",
    Copy.ProfileLatest to "Новые",
    Copy.ProfilePopular to "Популярные",
    Copy.ProfileSearch to "Поиск профиля, постов, звуков…",
    Copy.ProfileName to "Ваше имя",
    Copy.ProfileStatus to "Живу моментом",
    Copy.ProfileBio to "Автор · Танцор · Мечтатель",
    Copy.ProfileSave to "Сохранить",
    Copy.FeatureUnavailable to "Раздел временно недоступен.",
    Copy.YouHandle to "@you_{wordmark}",
)

private val Ur = mapOf(
    Copy.TabHome to "ہوم",
    Copy.TabGames to "گیمز",
    Copy.TabCreate to "بنائیں",
    Copy.TabInbox to "انباکس",
    Copy.TabProfile to "پروفائل",
    Copy.HomeForYou to "آپ کے لیے",
    Copy.HomeFollowing to "فالو잉",
    Copy.HomeLive to "لائیو",
    Copy.HomeFollowEmpty to "کریٹرز کو فالو کریں تاکہ ان کی ویڈیوز نظر آئیں",
    Copy.LiveBadge to "لائیو",
    Copy.GamesTitle to "گیمز",
    Copy.GamesBody to "تھرڈ پارٹی گیمز جلد آ رہی ہیں۔",
    Copy.ComingSoon to "جلد آرہا ہے",
    Copy.CreateTitle to "بنائیں",
    Copy.CreateBody to "تصویر، متن اور ویڈیو جلد آئے گی۔",
    Copy.InboxTitle to "انباکس",
    Copy.InboxBody to "چیٹس، نوٹیفکیشنز اور سرگرمی جلد آئے گی۔",
    Copy.ProfileCopy to "کاپی",
    Copy.ProfileVerified to "تصدیق شدہ",
    Copy.ProfileFollowing to "فالونگ",
    Copy.ProfileFollowers to "فالوورز",
    Copy.ProfileLikes to "لائکس",
    Copy.ProfileCoins to "سکے",
    Copy.ProfileDiamonds to "ہیرے",
    Copy.ProfileEdit to "پروفائل ترمیم",
    Copy.ProfileShare to "شیئر",
    Copy.ProfileLatest to "تازہ ترین",
    Copy.ProfilePopular to "مقبول",
    Copy.ProfileSearch to "پروفائل، پوسٹس، آوازیں تلاش کریں…",
    Copy.ProfileName to "آپ کا نام",
    Copy.ProfileStatus to "لمحے میں جی رہا ہوں",
    Copy.ProfileBio to "کریٹر · ڈانسر · خواب دیکھنے والا",
    Copy.ProfileSave to "محفوظ",
    Copy.FeatureUnavailable to "یہ حصہ عارضی طور پر دستیاب نہیں۔",
    Copy.YouHandle to "@you_{wordmark}",
)

private val Hi = mapOf(
    Copy.TabHome to "होम",
    Copy.TabGames to "गेम्स",
    Copy.TabCreate to "बनाएँ",
    Copy.TabInbox to "इनबॉक्स",
    Copy.TabProfile to "प्रोफ़ाइल",
    Copy.HomeForYou to "आपके लिए",
    Copy.HomeFollowing to "फ़ॉलोइंग",
    Copy.HomeLive to "लाइव",
    Copy.HomeFollowEmpty to "क्रिएटर्स को फ़ॉलो करें ताकि उनके वीडियो दिखें",
    Copy.LiveBadge to "लाइव",
    Copy.GamesTitle to "गेम्स",
    Copy.GamesBody to "थर्ड-पार्टी गेम्स जल्द आएँगी।",
    Copy.ComingSoon to "जल्द आ रहा है",
    Copy.CreateTitle to "बनाएँ",
    Copy.CreateBody to "फ़ोटो, टेक्स्ट और वीडियो जल्द आएगा।",
    Copy.InboxTitle to "इनबॉक्स",
    Copy.InboxBody to "चैट, सूचनाएँ और गतिविधि जल्द आएगी।",
    Copy.ProfileCopy to "कॉपी",
    Copy.ProfileVerified to "वेरिफ़ाइड",
    Copy.ProfileFollowing to "फ़ॉलोइंग",
    Copy.ProfileFollowers to "फ़ॉलोअर्स",
    Copy.ProfileLikes to "लाइक",
    Copy.ProfileCoins to "सिक्के",
    Copy.ProfileDiamonds to "हीरे",
    Copy.ProfileEdit to "प्रोफ़ाइल बदलें",
    Copy.ProfileShare to "शेयर",
    Copy.ProfileLatest to "नवीनतम",
    Copy.ProfilePopular to "लोकप्रिय",
    Copy.ProfileSearch to "प्रोफ़ाइल, पोस्ट, साउंड खोजें…",
    Copy.ProfileName to "आपका नाम",
    Copy.ProfileStatus to "पल में जी रहा हूँ",
    Copy.ProfileBio to "क्रिएटर · डांसर · सपने देखने वाला",
    Copy.ProfileSave to "सेव",
    Copy.FeatureUnavailable to "यह भाग अभी उपलब्ध नहीं है।",
    Copy.YouHandle to "@you_{wordmark}",
)

private val Fr = mapOf(
    Copy.TabHome to "Accueil",
    Copy.TabGames to "Jeux",
    Copy.TabCreate to "Créer",
    Copy.TabInbox to "Boîte",
    Copy.TabProfile to "Profil",
    Copy.HomeForYou to "Pour toi",
    Copy.HomeFollowing to "Abonnements",
    Copy.HomeLive to "Live",
    Copy.HomeFollowEmpty to "Abonnez-vous pour voir leurs vidéos",
    Copy.LiveBadge to "LIVE",
    Copy.GamesTitle to "Jeux",
    Copy.GamesBody to "Les jeux tiers arrivent bientôt.",
    Copy.ComingSoon to "BIENTÔT",
    Copy.CreateTitle to "Créer",
    Copy.CreateBody to "Photo, texte et vidéo arrivent ensuite.",
    Copy.InboxTitle to "Boîte",
    Copy.InboxBody to "Chats, notifications et activité arrivent ensuite.",
    Copy.ProfileCopy to "Copier",
    Copy.ProfileVerified to "Vérifié",
    Copy.ProfileFollowing to "Abonnements",
    Copy.ProfileFollowers to "Abonnés",
    Copy.ProfileLikes to "J’aime",
    Copy.ProfileCoins to "Pièces",
    Copy.ProfileDiamonds to "Diamants",
    Copy.ProfileEdit to "Modifier le profil",
    Copy.ProfileShare to "Partager",
    Copy.ProfileLatest to "Récents",
    Copy.ProfilePopular to "Populaires",
    Copy.ProfileSearch to "Rechercher profil, posts, sons…",
    Copy.ProfileName to "Votre nom",
    Copy.ProfileStatus to "Je vis l’instant",
    Copy.ProfileBio to "Créateur · Danseur · Rêveur",
    Copy.ProfileSave to "Enregistrer",
    Copy.FeatureUnavailable to "Cette section est temporairement indisponible.",
    Copy.YouHandle to "@you_{wordmark}",
)

private val Nl = mapOf(
    Copy.TabHome to "Home",
    Copy.TabGames to "Games",
    Copy.TabCreate to "Maken",
    Copy.TabInbox to "Inbox",
    Copy.TabProfile to "Profiel",
    Copy.HomeForYou to "Voor jou",
    Copy.HomeFollowing to "Volgend",
    Copy.HomeLive to "Live",
    Copy.HomeFollowEmpty to "Volg makers om hun video’s te zien",
    Copy.LiveBadge to "LIVE",
    Copy.GamesTitle to "Games",
    Copy.GamesBody to "Games van derden komen binnenkort.",
    Copy.ComingSoon to "BINNENKORT",
    Copy.CreateTitle to "Maken",
    Copy.CreateBody to "Foto, tekst en video volgen later.",
    Copy.InboxTitle to "Inbox",
    Copy.InboxBody to "Chats, meldingen en activiteit volgen later.",
    Copy.ProfileCopy to "Kopieer",
    Copy.ProfileVerified to "Geverifieerd",
    Copy.ProfileFollowing to "Volgend",
    Copy.ProfileFollowers to "Volgers",
    Copy.ProfileLikes to "Likes",
    Copy.ProfileCoins to "Munten",
    Copy.ProfileDiamonds to "Diamanten",
    Copy.ProfileEdit to "Profiel bewerken",
    Copy.ProfileShare to "Delen",
    Copy.ProfileLatest to "Nieuwste",
    Copy.ProfilePopular to "Populair",
    Copy.ProfileSearch to "Zoek profiel, posts, sounds…",
    Copy.ProfileName to "Jouw naam",
    Copy.ProfileStatus to "Leef het moment",
    Copy.ProfileBio to "Maker · Danser · Dromer",
    Copy.ProfileSave to "Bewaar",
    Copy.FeatureUnavailable to "Dit onderdeel is tijdelijk niet beschikbaar.",
    Copy.YouHandle to "@you_{wordmark}",
)
