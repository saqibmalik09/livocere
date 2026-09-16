package app.xani.feature.inbox

import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.snapshots.SnapshotStateList
import app.xani.core.result.Envelope
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.atomic.AtomicLong

/**
 * In-memory inbox until the messaging backend lands. Seed is an [Envelope] so a
 * later cache/network hop maps onto the same shape. Lists stay windowed; send is
 * optimistic and never waits on IO.
 */
class InboxController(snapshot: InboxSnapshot) {
    private val clock = AtomicLong(1_000L)
    private val stamp = SimpleDateFormat("HH:mm", Locale.US)

    val chats = mutableStateListOf<InboxChat>().also { it.addAll(snapshot.chats) }
    val activity = snapshot.activity
    val followers = snapshot.followers
    val system = snapshot.system
    val stories = snapshot.stories

    private val threads = mutableMapOf<Int, SnapshotStateList<ChatMessage>>()

    val pinned = mutableStateOf(setOf(4))
    val muted = mutableStateOf(emptySet<Int>())
    val archived = mutableStateOf(emptySet<Int>())
    val nicknames = mutableStateMapOf<String, String>()
    val themes = mutableStateMapOf<Int, Int>()
    val wallpapers = mutableStateMapOf<Int, String>()
    val bubbleColors = mutableStateMapOf<Int, Long>()
    val vanish = mutableStateOf(VanishTimer.Off)
    val mediaVisibility = mutableStateOf(true)
    val readReceipts = mutableStateOf(true)
    val followingBack = mutableStateOf(emptySet<String>())
    val myStory = mutableStateOf<String?>(null)
    val seq = mutableLongStateOf(0L)
    val pollMine = mutableStateMapOf<Long, Set<Int>>()
    val pollTally = mutableStateMapOf<Long, List<Int>>()

    val unreadTotal: Int
        get() {
            val mute = muted.value
            return chats.sumOf { if (it.id in mute) 0 else it.unread }
        }

    init {
        snapshot.chats.forEach { chat ->
            threads[chat.id] = mutableStateListOf<ChatMessage>().also { it.addAll(seedMessages(chat)) }
        }
    }

    fun thread(chatId: Int): SnapshotStateList<ChatMessage> =
        threads.getOrPut(chatId) { mutableStateListOf() }

    fun chat(id: Int): InboxChat? = chats.firstOrNull { it.id == id }

    fun displayName(chat: InboxChat): String =
        nicknames[chat.handle]?.takeIf { it.isNotBlank() } ?: chat.name

    fun themeOf(chatId: Int): Int = (themes[chatId] ?: 0).coerceIn(ChatThemes.indices)

    fun pin(id: Int) {
        pinned.value = if (id in pinned.value) pinned.value - id else pinned.value + id
    }

    fun mute(id: Int) {
        muted.value = if (id in muted.value) muted.value - id else muted.value + id
    }

    fun archive(id: Int) {
        archived.value = if (id in archived.value) archived.value - id else archived.value + id
    }

    fun markRead(id: Int) {
        val i = chats.indexOfFirst { it.id == id }
        if (i >= 0 && chats[i].unread != 0) chats[i] = chats[i].copy(unread = 0)
    }

    fun follow(handle: String) {
        followingBack.value = followingBack.value + handle
    }

    fun send(
        chatId: Int,
        text: String,
        kind: MsgKind = MsgKind.Text,
        mediaUri: String? = null,
        replyTo: Long? = null,
    ) {
        val trimmed = text.trim()
        if (trimmed.isEmpty() && mediaUri == null && kind == MsgKind.Text) return
        val list = thread(chatId)
        val id = clock.incrementAndGet()
        val msg = ChatMessage(
            id = id,
            chatId = chatId,
            mine = true,
            from = "You",
            initials = "ME",
            color = 0xFF8B5CF6,
            text = trimmed,
            time = stamp.format(Date()),
            kind = kind,
            mediaUri = mediaUri,
            replyTo = replyTo,
            delivery = Delivery.Sent,
        )
        list.add(msg)
        trim(list)
        bumpPreview(chatId, previewOf(msg))
        seq.longValue = id
        if (kind == MsgKind.Poll) {
            pollMine[id] = emptySet()
            pollTally[id] = List(pollOptions(trimmed).size) { 0 }
        }
    }

    fun patch(chatId: Int, msgId: Long, text: String) {
        val list = thread(chatId)
        val i = list.indexOfFirst { it.id == msgId }
        if (i < 0) return
        val next = text.trim()
        val cur = list[i]
        if (next == cur.text) return
        list[i] = cur.copy(text = next, edited = true)
        bumpPreview(chatId, previewOf(list[i]))
    }

    fun votePoll(msgId: Long, index: Int, optionCount: Int, multi: Boolean) {
        if (index !in 0 until optionCount) return
        val mine = (pollMine[msgId] ?: emptySet()).toMutableSet()
        val counts = (pollTally[msgId] ?: List(optionCount) { 0 }).toMutableList()
        while (counts.size < optionCount) counts.add(0)
        if (multi) {
            if (index in mine) {
                mine.remove(index)
                counts[index] = (counts[index] - 1).coerceAtLeast(0)
            } else {
                mine.add(index)
                counts[index] += 1
            }
        } else {
            mine.forEach { counts[it] = (counts[it] - 1).coerceAtLeast(0) }
            mine.clear()
            mine.add(index)
            counts[index] += 1
        }
        pollMine[msgId] = mine
        pollTally[msgId] = counts
    }

    fun react(chatId: Int, msgId: Long, emoji: String) {
        val list = thread(chatId)
        val i = list.indexOfFirst { it.id == msgId }
        if (i < 0) return
        val cur = list[i]
        val others = cur.reactors.filterNot { it.mine }
        val mine = cur.reactors.firstOrNull { it.mine }
        val next = if (mine?.emoji == emoji) others
        else others + MsgReactor("You", "ME", 0xFF8B5CF6, emoji, mine = true)
        list[i] = cur.copy(reactors = next, reaction = next.lastOrNull()?.emoji)
    }

    fun clearMineReaction(chatId: Int, msgId: Long) {
        val list = thread(chatId)
        val i = list.indexOfFirst { it.id == msgId }
        if (i < 0) return
        val next = list[i].reactors.filterNot { it.mine }
        list[i] = list[i].copy(reactors = next, reaction = next.lastOrNull()?.emoji)
    }

    fun unsend(chatId: Int, msgId: Long) {
        thread(chatId).removeAll { it.id == msgId && it.mine }
    }

    fun clear(chatId: Int) {
        thread(chatId).clear()
        bumpPreview(chatId, "")
    }

    fun createGroup(name: String, members: List<InboxChat>): InboxChat {
        val id = (chats.maxOfOrNull { it.id } ?: 0) + 1
        val chat = InboxChat(
            id = id,
            name = name,
            handle = "group",
            preview = "You created this group",
            time = "now",
            unread = 0,
            initials = name.take(2).uppercase(Locale.US),
            color = 0xFF7C3AED,
            group = true,
            members = members.map { Member(it.name, it.handle, it.initials, it.color) },
        )
        chats.add(0, chat)
        threads[id] = mutableStateListOf()
        return chat
    }

    fun openDirect(name: String): InboxChat {
        val n = name.trim()
        chats.firstOrNull { !it.group && it.name.equals(n, ignoreCase = true) }?.let { return it }
        val id = (chats.maxOfOrNull { it.id } ?: 0) + 1
        val initials = n.filter { it.isLetterOrDigit() }.take(2).ifBlank { n.take(2) }.uppercase(Locale.US)
        val handle = "@" + n.lowercase(Locale.US).replace(Regex("[^a-z0-9]+"), "").take(24).ifBlank { "user$id" }
        val chat = InboxChat(
            id = id,
            name = n.ifBlank { "Chat" },
            handle = handle,
            preview = "",
            time = "now",
            unread = 0,
            initials = initials.ifBlank { "?" },
            color = 0xFF7C3AED,
            group = false,
        )
        chats.add(0, chat)
        threads[id] = mutableStateListOf()
        return chat
    }

    private fun bumpPreview(chatId: Int, preview: String) {
        val i = chats.indexOfFirst { it.id == chatId }
        if (i < 0) return
        chats[i] = chats[i].copy(preview = preview, time = "now", unread = 0)
        if (i > 0) {
            val row = chats.removeAt(i)
            chats.add(0, row)
        }
    }

    private fun trim(list: SnapshotStateList<ChatMessage>) {
        val extra = list.size - MessageWindow
        if (extra > 0) repeat(extra) { list.removeAt(0) }
    }

    companion object {
        fun seed(appName: String): Envelope<InboxSnapshot> = Envelope.ok(catalog(appName), cursor = "inbox:v1")

        fun from(envelope: Envelope<InboxSnapshot>): InboxController =
            InboxController(envelope.data ?: catalog("App"))
    }
}

internal fun previewOf(msg: ChatMessage): String = when (msg.kind) {
    MsgKind.Image -> msg.text.ifBlank { "📷 Photo" }
    MsgKind.Video -> msg.text.ifBlank { "🎥 Video" }
    MsgKind.Voice -> "🎤 ${msg.text.ifBlank { "Voice message" }}"
    MsgKind.Contact -> if (msg.text.isNotBlank()) msg.text else "👤 Contact"
    MsgKind.Location -> "📍 ${msg.text.ifBlank { "Location" }}"
    MsgKind.Document -> if (msg.text.isNotBlank()) msg.text else "📄 Document"
    MsgKind.Poll -> "📊 ${msg.text}"
    MsgKind.Event -> "📅 ${msg.text}"
    MsgKind.Ai -> msg.text.ifBlank { "✨ AI image" }
    MsgKind.Text -> msg.text
}

private fun catalog(app: String): InboxSnapshot {
    val oneToOne = listOf(
        InboxChat(0, "Maya Laurent", "@maya_creates", "Omg that collab was 🔥", "2m", 3, "ML", 0xFFEC4899),
        InboxChat(1, "Jay Ramos", "@jay_music", "Bro check this new beat 🎧", "18m", 0, "JR", 0xFF0EA5E9),
        InboxChat(2, "Zara K.", "@zara_festivals", "Are you going to the event?", "1h", 1, "ZK", 0xFFF59E0B),
        InboxChat(3, "Leo M.", "@leo_street", "Practice session tmrw 10am 🕺", "3h", 0, "LM", 0xFF10B981),
        InboxChat(4, "$app Team", "@${app.lowercase(Locale.US)}_official", "Your video got featured! 🎉", "1d", 1, "X", 0xFF8B5CF6),
    )
    val groups = listOf(
        InboxChat(
            id = 100,
            name = "Dance Crew 🕺",
            handle = "group",
            preview = "Marcus: Let's practice tmrw!",
            time = "5m",
            unread = 7,
            initials = "DC",
            color = 0xFF7C3AED,
            group = true,
            members = listOf(
                Member("Marcus B.", "@marcus_dance", "MB", 0xFF7C3AED),
                Member("Maya L.", "@maya_creates", "ML", 0xFFEC4899),
                Member("Leo M.", "@leo_street", "LM", 0xFF10B981),
            ),
        ),
        InboxChat(
            id = 101,
            name = "Music Vibes 🎵",
            handle = "group",
            preview = "Jay: New track dropping Friday 🔥",
            time = "1h",
            unread = 0,
            initials = "MV",
            color = 0xFFEC4899,
            group = true,
            members = listOf(
                Member("Jay Ramos", "@jay_music", "JR", 0xFF0EA5E9),
                Member("SoulSinger", "@soul_singer", "SS", 0xFFEC4899),
            ),
        ),
    )
    return InboxSnapshot(
        chats = oneToOne + groups,
        activity = listOf(
            ActivityItem(0, "like", "Maya Laurent", "@maya_creates", "liked your video", "2m", "ML", 0xFFEC4899),
            ActivityItem(1, "follow", "KingGamer", "@king_gamer99", "started following you", "14m", "KG", 0xFF7C3AED),
            ActivityItem(2, "comment", "Jay Ramos", "@jay_music", "commented on your video: \"Bro this is fire 🔥\"", "1h", "JR", 0xFF0EA5E9),
            ActivityItem(3, "save", "Zara K.", "@zara_festivals", "saved your video", "2h", "ZK", 0xFFF59E0B),
            ActivityItem(4, "profile", "Leo M.", "@leo_street", "viewed your profile", "3h", "LM", 0xFF10B981),
            ActivityItem(5, "system", app, "@${app.lowercase(Locale.US)}_official", "Your video 'Dance challenge 🔥' was featured on For You!", "1d", "X", 0xFF8B5CF6),
            ActivityItem(6, "system", "$app Weekly", "@${app.lowercase(Locale.US)}_official", "You spent 4h 32m on $app this week. Set a screen time goal?", "2d", "X", 0xFF8B5CF6),
        ),
        followers = listOf(
            FollowNotice("SoulSinger", "@soul_singer", "SS", 0xFFEC4899, "5m"),
            FollowNotice("FitWithAli", "@fit_ali", "FA", 0xFF10B981, "22m"),
        ),
        system = listOf(
            SystemNotice("Weekly screen time", "You spent 4h 32m on $app this week.", "1d", "time"),
            SystemNotice("$app Update", "New filters & effects are now available in Create!", "2d", "megaphone"),
            SystemNotice("Report update", "We reviewed content you reported. Thank you.", "3d", "flag"),
        ),
        stories = oneToOne.take(4),
    )
}

private fun seedMessages(chat: InboxChat): List<ChatMessage> {
    if (chat.group) {
        val m = chat.members
        fun row(id: Long, member: Member?, text: String, time: String, mine: Boolean = false) = ChatMessage(
            id = id,
            chatId = chat.id,
            mine = mine,
            from = if (mine) "You" else member?.name ?: chat.name,
            initials = if (mine) "ME" else member?.initials ?: chat.initials,
            color = if (mine) 0xFF8B5CF6 else member?.color ?: chat.color,
            text = text,
            time = time,
        )
        val a = m.getOrNull(0)
        val b = m.getOrNull(1)
        val c = m.getOrNull(2)
        return listOf(
            row(1, a, "yo everyone free this weekend?", "11:00"),
            row(2, null, "I'm free Saturday!", "11:01", mine = true),
            row(3, b, "Same! what are we doing 👀", "11:02"),
            row(4, a, "Let's practice the collab choreo 🔥🔥", "11:03"),
            row(5, c, "I'm in but late, maybe 3pm?", "11:05"),
            row(6, null, "3pm works for me!", "11:06", mine = true),
            row(7, b, "Let's gooo 🙌🙌", "11:07"),
        )
    }
    return listOf(
        ChatMessage(1, chat.id, false, chat.name, chat.initials, chat.color, "Hey! Did you see that new dance trend? 🔥", "10:24"),
        ChatMessage(2, chat.id, true, "You", "ME", 0xFF8B5CF6, "Yes omg!! I've been practicing it all morning 😂", "10:25"),
        ChatMessage(3, chat.id, false, chat.name, chat.initials, chat.color, "We should collab on it! Could go viral fr", "10:26"),
        ChatMessage(4, chat.id, true, "You", "ME", 0xFF8B5CF6, "I'm in! My place this weekend?", "10:27"),
        ChatMessage(5, chat.id, false, chat.name, chat.initials, chat.color, "", "10:28", MsgKind.Image),
        ChatMessage(6, chat.id, true, "You", "ME", 0xFF8B5CF6, "HAHA yes we're professionals now 😭✨", "10:29"),
        ChatMessage(7, chat.id, true, "You", "ME", 0xFF8B5CF6, "", "10:30", MsgKind.Video),
        ChatMessage(8, chat.id, false, chat.name, chat.initials, chat.color, "Send me the audio link when you get a chance", "10:31"),
    )
}
