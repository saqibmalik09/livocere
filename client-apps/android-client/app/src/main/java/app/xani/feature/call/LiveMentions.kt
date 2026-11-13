package app.xani.feature.call

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import app.xani.core.isolate.runFeature
import app.xani.core.net.LiveChatData
import app.xani.core.net.LivePersonData
import app.xani.core.net.StageData
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileStore
import app.xani.feature.social.PersonAvatar
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * `@mentions` in room chat, for the host's and the viewer's composer alike.
 *
 * Typing `@` (at the start or after a space) opens a strip of people in the
 * room above the field; a tap drops `@username ` into the draft. The sent
 * line carries the first mentioned person as [LiveChatData.to] (the same
 * field a sticker aimed at someone uses, so the server and old clients need
 * nothing new) and every `@name` token in the body is drawn in mention ink.
 *
 * Candidates cost no network until the first `@`: the stage and the people
 * already in the chat list are instant; one `livePeople` read per room fills
 * in the quiet viewers.
 */
internal object LiveMentions {
    /** Mention ink, shared by the strip's selection ring and the chat body. */
    val Ink = Color(0xFFA78BFA)

    private const val MaxShown = 8
    private const val UsernameChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._"

    /**
     * The `@` token the finger is on: text after the trailing `@` that starts
     * the draft or follows whitespace, with no space since. Null when the
     * draft is not in the middle of a mention. "" right after the `@`.
     */
    fun query(draft: String): String? {
        val at = draft.lastIndexOf('@')
        if (at < 0) return null
        if (at > 0 && !draft[at - 1].isWhitespace()) return null
        val tail = draft.substring(at + 1)
        if (tail.any { it.isWhitespace() }) return null
        return tail
    }

    /** The draft with its trailing `@…` token replaced by `@username ` (cap kept by the caller). */
    fun apply(draft: String, person: LivePersonData): String {
        val at = draft.lastIndexOf('@')
        val head = if (at >= 0) draft.substring(0, at) else draft
        return head + "@" + handleOf(person) + " "
    }

    /** The person the first `@token` in [text] names, or null — becomes the line's `to`. */
    fun firstMentioned(text: String, people: List<LivePersonData>): LivePersonData? {
        if (people.isEmpty() || '@' !in text) return null
        var i = 0
        while (i < text.length) {
            val at = text.indexOf('@', i)
            if (at < 0) return null
            var end = at + 1
            while (end < text.length && text[end] in UsernameChars) end++
            if ((at == 0 || text[at - 1].isWhitespace()) && end > at + 1) {
                val handle = text.substring(at + 1, end)
                people.firstOrNull { handleOf(it).equals(handle, ignoreCase = true) }?.let { return it }
            }
            i = end.coerceAtLeast(at + 1)
        }
        return null
    }

    /** True when the body already names [to] inline, so the "@name" chip would double it. */
    fun bodyNames(text: String, to: LivePersonData?): Boolean {
        if (to == null || '@' !in text) return false
        return firstMentioned(text, listOf(to)) != null
    }

    /** The body with every `@token` in [Ink]; plain text when there is no `@`. */
    fun annotate(text: String, ink: Color = Ink): AnnotatedString {
        if ('@' !in text) return AnnotatedString(text)
        return buildAnnotatedString {
            var i = 0
            while (i < text.length) {
                val at = text.indexOf('@', i)
                if (at < 0) { append(text, i, text.length); break }
                var end = at + 1
                while (end < text.length && text[end] in UsernameChars) end++
                val isMention = (at == 0 || text[at - 1].isWhitespace()) && end > at + 1
                append(text, i, at)
                if (isMention) {
                    withStyle(SpanStyle(color = ink, fontWeight = FontWeight.SemiBold)) { append(text, at, end) }
                } else {
                    append(text, at, end.coerceAtLeast(at + 1))
                }
                i = end.coerceAtLeast(at + 1)
            }
        }
    }

    /** What goes after the `@`: the username, or a name without spaces for people with none. */
    fun handleOf(p: LivePersonData): String =
        p.username.ifBlank { p.fullName.filter { it in UsernameChars } }.ifBlank { p.id.toString() }

    fun matches(p: LivePersonData, q: String): Boolean =
        q.isEmpty() || p.username.startsWith(q, ignoreCase = true) ||
            p.fullName.startsWith(q, ignoreCase = true) ||
            p.fullName.split(' ').any { it.startsWith(q, ignoreCase = true) }
}

/**
 * Who can be mentioned in this room: the stage, then everyone the chat list
 * has heard from (newest first), then the rest of the room from one
 * `livePeople` read made the first time [wanted] turns true. Never yourself.
 * The list is rebuilt only when the stage or the chat's set of senders
 * changes, not on every keystroke.
 */
@Composable
internal fun rememberMentionPeople(
    roomId: Long,
    chat: List<LiveChatData>,
    stage: StageData?,
    wanted: Boolean,
): List<LivePersonData> {
    var fetched by remember(roomId) { mutableStateOf<List<LivePersonData>>(emptyList()) }
    var asked by remember(roomId) { mutableStateOf(false) }
    LaunchedEffect(roomId, wanted) {
        if (!wanted || asked || roomId == 0L) return@LaunchedEffect
        asked = true
        val r = withContext(Dispatchers.IO) { runFeature(null) { Xani.calls.livePeople(roomId, limit = 50) } }
        val items = r?.value?.items
        if (items != null) fetched = items else asked = false // offline: try again on the next `@`
    }
    val me = ProfileStore.currentUserId
    val stageRev = stage?.rev
    // The chat's senders change far less often than the chat itself; keying on
    // the id set keeps a 40-line room from rebuilding this per message.
    val senderIds = remember(chat) { chat.mapTo(LinkedHashSet()) { it.user.id } }
    return remember(stageRev, senderIds, fetched, me) {
        val out = LinkedHashMap<Long, LivePersonData>()
        stage?.members?.forEach { out.putIfAbsent(it.user.id, it.user) }
        chat.asReversed().forEach { line ->
            if (line.event.isEmpty() || line.event == "gift") out.putIfAbsent(line.user.id, line.user)
        }
        fetched.forEach { out.putIfAbsent(it.id, it) }
        out.remove(me)
        out.remove(0L)
        out.values.filter { it.username.isNotBlank() || it.fullName.isNotBlank() }
    }
}

/**
 * The suggestion strip: avatar + name pills above the composer, the first
 * eight matches for the token being typed. Nothing is drawn when nobody
 * matches, so the field never gains an empty bar.
 */
@Composable
internal fun MentionStrip(
    people: List<LivePersonData>,
    query: String,
    modifier: Modifier = Modifier,
    onPick: (LivePersonData) -> Unit,
) {
    val shown = remember(people, query) {
        people.asSequence().filter { LiveMentions.matches(it, query) }.take(8).toList()
    }
    if (shown.isEmpty()) return
    LazyRow(
        modifier.fillMaxWidth(),
        contentPadding = PaddingValues(horizontal = rdp(12)),
        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
    ) {
        items(shown, key = { it.id }) { p ->
            val name = p.fullName.ifBlank { p.username }
            Row(
                Modifier
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color.Black.copy(alpha = 0.55f))
                    .border(1.dp, LiveMentions.Ink.copy(alpha = 0.45f), RoundedCornerShape(rdp(16)))
                    .pressable(pressedScale = 0.95f, onClick = { onPick(p) })
                    .padding(start = rdp(4), end = rdp(10), top = rdp(3), bottom = rdp(3)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                PersonAvatar(p.id, name, p.avatarUrl, rdp(22), frameUrl = p.frameUrl, frameMime = p.frameMime)
                XaniText(name, Type.LabelBold, color = Color.White, fontSizeOverride = 12f, maxLines = 1)
                if (p.username.isNotBlank() && !p.username.equals(name, ignoreCase = true)) {
                    XaniText("@${p.username}", Type.Caption, color = LiveMentions.Ink, fontSizeOverride = 11f, maxLines = 1)
                }
            }
        }
    }
}
