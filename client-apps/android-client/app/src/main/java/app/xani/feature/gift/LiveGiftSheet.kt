package app.xani.feature.gift

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.isolate.runFeature
import app.xani.core.media.RemoteImage
import app.xani.core.net.GiftData
import app.xani.core.net.LivePersonData
import app.xani.core.net.Xani
import app.xani.feature.call.LiveSession
import app.xani.feature.profile.ProfileStore
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.Locale

/**
 * The gift sheet: who to send to (host first, selected), categories, the
 * grid, and a bar with the sender's coins bottom-left and Send bottom-right.
 *
 * Send is optimistic: the tap plays the gift and drops the coin pill by the
 * price at once; the server's balance replaces the pill on reply and a refusal
 * puts the coins back with a one-line reason. A lucky gift (or any gift, once
 * sent) turns Send into a combo button with a 3 s ring: each tap sends again
 * with combo+1, and everybody's banner counts along.
 */
@Composable
internal fun LiveGiftSheet(
    roomId: Long,
    hostId: Long,
    copy: Copy,
    onClose: () -> Unit,
    onRecharge: (() -> Unit)? = null,
) {
    val scope = rememberCoroutineScope()
    val catalog by GiftCatalogStore.state.collectAsState()
    val profile by ProfileStore.state.collectAsState()
    var people by remember(roomId) { mutableStateOf<List<LivePersonData>>(emptyList()) }
    var receiverId by remember(roomId) { mutableLongStateOf(hostId.takeIf { it != ProfileStore.currentUserId } ?: 0L) }
    var categoryId by remember { mutableLongStateOf(0L) }
    var selectedId by remember { mutableLongStateOf(0L) }
    var loading by remember { mutableStateOf(catalog.categories.isEmpty()) }
    var notice by remember { mutableStateOf("") }
    var noticeJob by remember { mutableStateOf<Job?>(null) }

    // Coins in flight: what this sheet has spent that the server has not
    // confirmed yet. Cleared per clientId on the echo or the refusal.
    val pending = remember { HashMap<String, Long>() }
    var pendingTotal by remember { mutableLongStateOf(0L) }

    var combo by remember { mutableIntStateOf(0) }
    val comboRing = remember { Animatable(0f) }
    var comboGift by remember { mutableLongStateOf(0L) }

    BackHandler(onBack = onClose)

    LaunchedEffect(roomId) {
        launch {
            withContext(Dispatchers.IO) { GiftCatalogStore.load() }
            loading = false
        }
        launch {
            val r = withContext(Dispatchers.IO) { runFeature(null) { Xani.calls.livePeople(roomId, limit = 50) } }
            val items = r?.value?.items ?: emptyList()
            // Host first; then guests; then viewers in join order. Never myself.
            val me = ProfileStore.currentUserId
            val host = items.firstOrNull { it.role == "host" }
                ?: LivePersonData(hostId, "", "", "", "host").takeIf { hostId > 0L }
            val rest = items.filter { it.role != "host" }.sortedBy { if (it.role == "guest") 0 else 1 }
            val list = (listOfNotNull(host) + rest).filter { it.id != me }
            people = list
            if (receiverId == 0L || receiverId == me || list.none { it.id == receiverId }) {
                receiverId = list.firstOrNull()?.id ?: 0L
            }
        }
    }
    // Auto-select: the first category and its first gift, once the catalog is here.
    LaunchedEffect(catalog.rev, catalog.categories.size) {
        if (catalog.categories.isEmpty()) return@LaunchedEffect
        if (catalog.categories.none { it.id == categoryId }) categoryId = catalog.categories[0].id
        val cat = catalog.categories.first { it.id == categoryId }
        if (cat.gifts.none { it.id == selectedId }) selectedId = cat.gifts.firstOrNull()?.id ?: 0L
    }
    LaunchedEffect(selectedId) {
        catalog.all.firstOrNull { it.id == selectedId }?.let(GiftCatalogStore::warm)
    }
    // Server replies settle the pending spend; refusals also explain themselves.
    LaunchedEffect(Unit) {
        launch {
            LiveSession.gifts.collect { ev ->
                if (ev.id != 0L && ev.clientId.isNotEmpty() && pending.remove(ev.clientId) != null) {
                    pendingTotal = pending.values.sum()
                }
            }
        }
        launch {
            LiveSession.giftErrors.collect { f ->
                if (pending.remove(f.clientId) != null) pendingTotal = pending.values.sum()
                combo = 0
                notice = if (f.code == "insufficient_funds") copy.t(Copy.LiveGiftNotEnough) else copy.t(Copy.LiveGiftFailed)
                noticeJob?.cancel()
                noticeJob = scope.launch { delay(2_600); notice = "" }
            }
        }
    }
    // The server's balance arrived: nothing is pending against it any more.
    LaunchedEffect(profile.coins) {
        if (pending.isNotEmpty()) { pending.clear(); pendingTotal = 0L }
    }

    val selected = remember(selectedId, catalog) { catalog.all.firstOrNull { it.id == selectedId } }
    val coins = (ProfileStore.coins - pendingTotal).coerceAtLeast(0L)

    fun send() {
        val g = selected ?: return
        if (receiverId == 0L || receiverId == ProfileStore.currentUserId) return
        val price = g.coinPrice
        if (coins < price) {
            notice = copy.t(Copy.LiveGiftNotEnough)
            noticeJob?.cancel()
            noticeJob = scope.launch { delay(2_600); notice = "" }
            combo = 0
            return
        }
        val next = if (combo > 0 && comboGift == g.id) combo + 1 else 1
        val clientId = LiveSession.sendGift(g, receiverId, combo = next) ?: return
        pending[clientId] = price
        pendingTotal += price
        combo = next
        comboGift = g.id
        scope.launch {
            comboRing.snapTo(1f)
            comboRing.animateTo(0f, tween(3_000, easing = LinearEasing))
            if (comboGift == g.id) combo = 0
        }
    }

    val sheetShape = RoundedCornerShape(topStart = rdp(24), topEnd = rdp(24))
    Box(Modifier.fillMaxSize()) {
        Box(
            Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.35f))
                .pressable(pressedScale = 1f, onClick = onClose),
        )
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .clip(sheetShape)
                .background(Brush.verticalGradient(listOf(Color(0xFF1B1430), Color(0xFF110C21))))
                .border(1.dp, Color(0x408B5CF6), sheetShape)
                .padding(top = rdp(10))
                .navigationBarsPadding(),
        ) {
            Box(
                Modifier
                    .align(Alignment.CenterHorizontally)
                    .size(width = rdp(36), height = rdp(4))
                    .clip(CircleShape)
                    .background(Color.White.copy(alpha = 0.2f)),
            )

            // Receivers: everyone in the room, host selected by default.
            ReceiverRow(people, receiverId, copy) { receiverId = it }

            // Categories
            if (catalog.categories.isNotEmpty()) {
                LazyRow(
                    Modifier.fillMaxWidth().padding(top = rdp(6)),
                    contentPadding = PaddingValues(horizontal = rdp(14)),
                    horizontalArrangement = Arrangement.spacedBy(rdp(18)),
                ) {
                    items(catalog.categories, key = { it.id }) { c ->
                        val on = c.id == categoryId
                        Column(
                            Modifier.pressable(pressedScale = 0.96f, onClick = {
                                categoryId = c.id
                                selectedId = c.gifts.firstOrNull()?.id ?: 0L
                            }),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            XaniText(
                                if (c.lucky) "🍀 " + c.title else c.title,
                                Type.LabelBold,
                                color = if (on) Color.White else Color.White.copy(alpha = 0.5f),
                                fontSizeOverride = 13f,
                                modifier = Modifier.padding(vertical = rdp(8)),
                            )
                            Box(
                                Modifier
                                    .height(rdp(2))
                                    .width(rdp(22))
                                    .clip(CircleShape)
                                    .background(if (on) Color(0xFFA78BFA) else Color.Transparent),
                            )
                        }
                    }
                }
            }

            // Grid
            val cat = catalog.categories.firstOrNull { it.id == categoryId }
            Box(Modifier.fillMaxWidth().height(rdp(268))) {
                when {
                    loading && catalog.categories.isEmpty() -> Centered(copy.t(Copy.LiveGiftLoading))
                    cat == null || cat.gifts.isEmpty() -> Centered(copy.t(Copy.LiveGiftEmpty))
                    else -> LazyVerticalGrid(
                        columns = GridCells.Fixed(4),
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(horizontal = rdp(10), vertical = rdp(8)),
                        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                        verticalArrangement = Arrangement.spacedBy(rdp(6)),
                    ) {
                        items(cat.gifts, key = { it.id }) { g ->
                            GiftCell(
                                g,
                                selected = g.id == selectedId,
                                lucky = cat.lucky || g.lucky,
                                onTap = {
                                    if (selectedId == g.id && combo > 0) send() else { selectedId = g.id; combo = 0 }
                                },
                            )
                        }
                    }
                }
            }

            // Notice line (insufficient coins, failure) — sits above the bar so
            // the bar never jumps.
            Box(Modifier.fillMaxWidth().height(rdp(20)), contentAlignment = Alignment.Center) {
                if (notice.isNotEmpty()) {
                    XaniText(notice, Type.Caption, color = Color(0xFFFCA5A5), fontSizeOverride = 12f, maxLines = 1)
                }
            }

            // Bottom bar: coins (left) · Send / combo (right)
            Row(
                Modifier
                    .fillMaxWidth()
                    .background(Color.Black.copy(alpha = 0.25f))
                    .padding(horizontal = rdp(14), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    Modifier
                        .clip(RoundedCornerShape(rdp(18)))
                        .background(Color.White.copy(alpha = 0.06f))
                        .pressable(pressedScale = 0.97f, onClick = { onRecharge?.invoke() })
                        .padding(horizontal = rdp(12), vertical = rdp(7)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                ) {
                    CoinGlyph(rdp(16))
                    XaniText(formatCoins(coins), Type.LabelBold, color = Color(0xFFFDE68A), fontSizeOverride = 14f)
                    if (onRecharge != null) {
                        XaniText(
                            copy.t(Copy.LiveGiftRecharge) + " ›",
                            Type.Caption,
                            color = Color.White.copy(alpha = 0.55f),
                            fontSizeOverride = 12f,
                        )
                    }
                }
                Spacer(Modifier.weight(1f))
                if (selected != null) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(4))) {
                        CoinGlyph(rdp(12))
                        XaniText(formatCoins(selected.coinPrice), Type.LabelBold, color = Color.White.copy(alpha = 0.8f), fontSizeOverride = 13f)
                    }
                    Spacer(Modifier.width(rdp(10)))
                }
                if (combo > 0 && selected != null && comboGift == selected.id) {
                    ComboButton(combo, comboRing.value, copy, onTap = ::send)
                } else {
                    Box(
                        Modifier
                            .height(rdp(40))
                            .clip(RoundedCornerShape(rdp(20)))
                            .background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899))))
                            .pressable(enabled = selected != null && receiverId != 0L, pressedScale = 0.94f, onClick = ::send)
                            .padding(horizontal = rdp(26)),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(copy.t(Copy.LiveGiftSend), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                    }
                }
            }
        }
    }
}

@Composable
private fun ReceiverRow(people: List<LivePersonData>, receiverId: Long, copy: Copy, onPick: (Long) -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(top = rdp(12), start = rdp(14), end = rdp(14)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText(copy.t(Copy.LiveGiftSendTo), Type.Caption, color = Color.White.copy(alpha = 0.5f), fontSizeOverride = 12f)
        Spacer(Modifier.width(rdp(10)))
        LazyRow(
            Modifier.weight(1f),
            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
        ) {
            items(people, key = { it.id }) { p ->
                val on = p.id == receiverId
                val name = p.fullName.ifBlank { p.username }.ifBlank { if (p.role == "host") copy.t(Copy.LiveGiftHost) else "…" }
                val scale = remember { Animatable(1f) }
                LaunchedEffect(on) { scale.animateTo(if (on) 1.08f else 1f, spring(dampingRatio = Spring.DampingRatioMediumBouncy)) }
                Box(
                    Modifier
                        .graphicsLayer { scaleX = scale.value; scaleY = scale.value }
                        .size(rdp(46))
                        .clip(CircleShape)
                        .then(
                            if (on) Modifier.border(2.dp, Brush.linearGradient(listOf(Color(0xFFA78BFA), Color(0xFFF472B6))), CircleShape)
                            else Modifier.border(1.dp, Color.White.copy(alpha = 0.12f), CircleShape),
                        )
                        .padding(3.dp)
                        .pressable(pressedScale = 0.92f, onClick = { onPick(p.id) }),
                    contentAlignment = Alignment.Center,
                ) {
                    PersonAvatar(p.id, name, p.avatarUrl, rdp(40))
                    if (p.role == "host") {
                        Box(
                            Modifier
                                .align(Alignment.BottomCenter)
                                .clip(RoundedCornerShape(rdp(6)))
                                .background(Color(0xFF7C3AED))
                                .padding(horizontal = rdp(4), vertical = 1.dp),
                        ) {
                            XaniText(copy.t(Copy.LiveGiftHost), Type.LabelBold, color = Color.White, fontSizeOverride = 8f)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun GiftCell(g: GiftData, selected: Boolean, lucky: Boolean, onTap: () -> Unit) {
    val scale = remember { Animatable(1f) }
    LaunchedEffect(selected) {
        scale.animateTo(if (selected) 1.06f else 1f, spring(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessMedium))
    }
    val shape = RoundedCornerShape(rdp(14))
    Column(
        Modifier
            .graphicsLayer { scaleX = scale.value; scaleY = scale.value }
            .clip(shape)
            .background(if (selected) Color(0x338B5CF6) else Color.White.copy(alpha = 0.035f))
            .then(
                if (selected) Modifier.border(1.5.dp, Brush.linearGradient(listOf(Color(0xFFA78BFA), Color(0xFFF472B6))), shape)
                else Modifier,
            )
            .pressable(pressedScale = 0.95f, onClick = onTap)
            .padding(vertical = rdp(8), horizontal = rdp(4)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.fillMaxWidth().aspectRatio(1f), contentAlignment = Alignment.Center) {
            RemoteImage(
                url = giftImageUrl(g.listingUrl),
                modifier = Modifier.fillMaxSize(0.82f),
                contentScale = ContentScale.Fit,
                maxEdge = 240,
                fallback = Color.Transparent,
            )
            if (lucky) {
                XaniText("🍀", Type.Caption, fontSizeOverride = 10f, modifier = Modifier.align(Alignment.TopEnd))
            }
        }
        XaniText(
            g.title,
            Type.Caption,
            color = Color.White.copy(alpha = 0.9f),
            fontSizeOverride = 11f,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = rdp(4)),
        )
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(3))) {
            CoinGlyph(rdp(9))
            XaniText(formatCoins(g.coinPrice), Type.LabelBold, color = Color(0xFFFDE68A), fontSizeOverride = 11f)
        }
    }
}

/** Send-again button: count in the middle, a ring that empties over 3 s. */
@Composable
private fun ComboButton(count: Int, ring: Float, copy: Copy, onTap: () -> Unit) {
    val pop = remember { Animatable(1f) }
    LaunchedEffect(count) {
        pop.snapTo(1.18f)
        pop.animateTo(1f, spring(dampingRatio = Spring.DampingRatioMediumBouncy))
    }
    Box(
        Modifier
            .graphicsLayer { scaleX = pop.value; scaleY = pop.value }
            .size(rdp(58))
            .clip(CircleShape)
            .background(Brush.radialGradient(listOf(Color(0xFFF59E0B), Color(0xFFEC4899))))
            .pressable(pressedScale = 0.9f, onClick = onTap),
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.fillMaxSize().padding(3.dp)) {
            val stroke = 3.dp.toPx()
            drawArc(
                color = Color.White.copy(alpha = 0.25f),
                startAngle = -90f, sweepAngle = 360f, useCenter = false,
                style = Stroke(stroke, cap = StrokeCap.Round),
                topLeft = Offset(stroke / 2, stroke / 2),
                size = androidx.compose.ui.geometry.Size(size.width - stroke, size.height - stroke),
            )
            drawArc(
                color = Color.White,
                startAngle = -90f, sweepAngle = 360f * ring, useCenter = false,
                style = Stroke(stroke, cap = StrokeCap.Round),
                topLeft = Offset(stroke / 2, stroke / 2),
                size = androidx.compose.ui.geometry.Size(size.width - stroke, size.height - stroke),
            )
        }
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            XaniText("×$count", Type.LabelBold, color = Color.White, fontSizeOverride = 16f)
            XaniText(copy.t(Copy.LiveGiftCombo), Type.Caption, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 8f)
        }
    }
}

@Composable
private fun Centered(text: String) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        XaniText(text, Type.Caption, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 13f)
    }
}

@Composable
internal fun CoinGlyph(size: androidx.compose.ui.unit.Dp) {
    Box(
        Modifier
            .size(size)
            .clip(CircleShape)
            .background(Brush.linearGradient(listOf(Color(0xFFFDE68A), Color(0xFFF59E0B))))
            .border(1.dp, Color(0x66FFFFFF), CircleShape),
    )
}

internal fun formatCoins(n: Long): String = when {
    n >= 1_000_000L -> String.format(Locale.US, "%.1fM", n / 1_000_000f)
    n >= 100_000L -> "${n / 1000}K"
    else -> String.format(Locale.US, "%,d", n)
}
