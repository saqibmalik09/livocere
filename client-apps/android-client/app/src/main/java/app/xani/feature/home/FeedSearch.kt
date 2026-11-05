package app.xani.feature.home

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import app.xani.core.net.AuthState
import app.xani.core.net.PersonData
import app.xani.core.net.Xani
import app.xani.feature.social.FollowStore
import app.xani.feature.social.PersonAvatar
import app.xani.feature.social.PersonRouter
import app.xani.feature.social.PersonRow
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.stroke
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** Figma search page: white slide-up over the feed. Recents are queries and profiles this account opened. */
@Composable
internal fun FeedSearchPage(
    copy: Copy,
    onClose: () -> Unit,
) {
    val enter = remember { Animatable(1f) }
    val scope = rememberCoroutineScope()
    var closing by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val auth by Xani.session.state.collectAsState()
    val uid = (auth as? AuthState.SignedIn)?.user?.id ?: 0L
    var query by remember { mutableStateOf("") }
    // Real history only. A signed-out or fresh account sees an empty page, not sample names.
    var recents by remember(uid) { mutableStateOf(SearchRecents.load(context, uid)) }
    var showAllRecents by remember(uid) { mutableStateOf(false) }
    // People results for the current query. Searches fire per keystroke after a
    // short settle so the list tracks typing without a request per character;
    // a stale answer (older query) is dropped by the key check.
    var people by remember { mutableStateOf<List<PersonData>>(emptyList()) }
    var searched by remember { mutableStateOf("") }
    var searching by remember { mutableStateOf(false) }
    val trimmed = query.trim()
    LaunchedEffect(trimmed) {
        if (trimmed.length < 2) {
            people = emptyList()
            searched = ""
            searching = false
            return@LaunchedEffect
        }
        searching = true
        delay(180)
        val r = Xani.people.search(trimmed)
        r.value?.let {
            FollowStore.learn(it)
            people = it
            searched = trimmed
        }
        searching = false
    }

    LaunchedEffect(Unit) { enter.animateTo(0f, tween(280, easing = FastOutSlowInEasing)) }
    fun dismiss() {
        if (closing) return
        closing = true
        scope.launch {
            enter.animateTo(1f, tween(260, easing = FastOutSlowInEasing))
            onClose()
        }
    }
    BackHandler(onBack = ::dismiss)

    Column(
        Modifier
            .fillMaxSize()
            .graphicsLayer { translationY = size.height * enter.value }
            .background(Color.White)
            .statusBarsPadding(),
    ) {
        // Search bar
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(14), vertical = rdp(10)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
        ) {
            Box(Modifier.size(rdp(32)).pressable(onClick = ::dismiss), contentAlignment = Alignment.Center) {
                BackChevron(Color(0xFF111111))
            }
            Row(
                Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(rdp(22)))
                    .background(Color(0xFFF3F3F3))
                    .padding(horizontal = rdp(14), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                SearchGlyph(Color(0xFF888888), rdp(15))
                BasicTextField(
                    value = query,
                    onValueChange = { query = it.take(80) },
                    textStyle = Type.Caption.copy(color = Color(0xFF111111)),
                    cursorBrush = SolidColor(Color(0xFF7C3AED)),
                    singleLine = true,
                    modifier = Modifier.weight(1f),
                    decorationBox = { inner ->
                        Box {
                            if (query.isEmpty()) {
                                XaniText(copy.t(Copy.HomeSearchHint), Type.Caption, color = Color(0xFF888888), fontSizeOverride = 15f)
                            }
                            inner()
                        }
                    },
                )
            }
            XaniText(
                copy.t(Copy.HomeSearchGo),
                Type.LabelBold,
                color = Color(0xFF7C3AED),
                fontSizeOverride = 14f,
                modifier = Modifier.pressable(onClick = {
                    if (trimmed.length >= 2) recents = SearchRecents.rememberQuery(context, uid, trimmed)
                }),
            )
        }

        if (trimmed.length >= 2) {
            LazyColumn(Modifier.fillMaxSize()) {
                item(key = "peopleHead") {
                    XaniText(
                        copy.t(Copy.HomeSearchPeople),
                        Type.LabelBold,
                        color = Color(0xFF111111),
                        fontSizeOverride = 16f,
                        modifier = Modifier.padding(horizontal = rdp(18)).padding(top = rdp(10), bottom = rdp(4)),
                    )
                }
                if (people.isEmpty() && searched == trimmed && !searching) {
                    item(key = "none") {
                        XaniText(
                            copy.t(Copy.HomeSearchNoPeople, "q" to trimmed),
                            Type.Caption,
                            color = Color(0xFF888888),
                            fontSizeOverride = 14f,
                            modifier = Modifier.fillMaxWidth().padding(rdp(24)),
                            align = androidx.compose.ui.text.style.TextAlign.Center,
                        )
                    }
                }
                items(people, key = { it.id }) { p ->
                    // Tapping a hit opens that account's profile, which is also
                    // what records the visit on their side, and keeps the query
                    // and the profile in this account's real recent list.
                    PersonRow(
                        person = p,
                        copy = copy,
                        onOpen = {
                            if (trimmed.length >= 2) SearchRecents.rememberQuery(context, uid, trimmed)
                            recents = SearchRecents.rememberPerson(context, uid, it)
                            PersonRouter.open(it.id)
                        },
                    )
                }
                item(key = "pad") { Spacer(Modifier.size(rdp(40))) }
            }
            return@Column
        }

        val shown = if (showAllRecents) recents else recents.take(SearchRecents.PREVIEW)
        LazyColumn(Modifier.fillMaxSize()) {
            items(shown, key = { it.key }) { r ->
                Row(
                    Modifier
                        .fillMaxWidth()
                        .pressable(onClick = {
                            recents = SearchRecents.touch(context, uid, r)
                            if (r.isPerson) PersonRouter.open(r.personId) else query = r.text
                        })
                        .padding(horizontal = rdp(18), vertical = rdp(11)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(12)),
                ) {
                    if (r.isPerson) {
                        PersonAvatar(
                            r.personId,
                            r.text.ifBlank { r.username },
                            r.avatarUrl,
                            rdp(32),
                        )
                    } else {
                        Box(
                            Modifier
                                .size(rdp(32))
                                .clip(CircleShape)
                                .background(Color(0xFFF3F3F3)),
                            contentAlignment = Alignment.Center,
                        ) {
                            VectorCanvas(
                                shapes = listOf(
                                    VShape.Circle(12f, 12f, 9f, stroke(Color(0xFF888888), 1.6f)),
                                    VShape.D("M12 7v5l3 3", stroke(Color(0xFF888888), 1.6f)),
                                ),
                                viewport = 24f,
                                modifier = Modifier.size(rdp(16)),
                            )
                        }
                    }
                    Column(Modifier.weight(1f)) {
                        XaniText(
                            r.text,
                            Type.Caption,
                            color = Color(0xFF111111),
                            fontSizeOverride = 15f,
                        )
                        if (r.isPerson && r.username.isNotBlank()) {
                            XaniText(
                                "@${r.username}",
                                Type.Caption,
                                color = Color(0xFF888888),
                                fontSizeOverride = 12f,
                                modifier = Modifier.padding(top = rdp(2)),
                            )
                        }
                    }
                    XaniText(
                        "×",
                        Type.Label,
                        color = Color(0xFF888888),
                        fontSizeOverride = 18f,
                        modifier = Modifier.pressable(onClick = {
                            recents = SearchRecents.remove(context, uid, r)
                        }),
                    )
                }
            }
            if (!showAllRecents && recents.size > shown.size) {
                item(key = "seeMore") {
                    XaniText(
                        copy.t(Copy.HomeSearchSeeMore) + " ▾",
                        Type.Caption,
                        color = Color(0xFF888888),
                        fontSizeOverride = 14f,
                        modifier = Modifier
                            .fillMaxWidth()
                            .pressable(onClick = { showAllRecents = true })
                            .padding(vertical = rdp(10)),
                        align = androidx.compose.ui.text.style.TextAlign.Center,
                    )
                }
            }
            item(key = "pad") { Spacer(Modifier.size(rdp(40))) }
        }
    }
}
