package app.xani.feature.gift

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.isolate.runFeature
import app.xani.core.media.RemoteImage
import app.xani.core.net.GiftData
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileStore
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch
import java.util.UUID

/**
 * The quiet gift sheet for a feed post: pick a gift, send it to the post's
 * creator, done. Unlike the live sheet there is NO on-screen animation — a
 * feed gift just credits the creator (or is held for claim, per the dashboard)
 * and acks with a one-line confirmation.
 *
 * Same moves as the comments sheet, so it feels familiar: it slides up over
 * the playing video (the strip above stays live and a tap there closes), the
 * pill + header is a drag handle — hold and pull down to dismiss — and the
 * host shell drops its bottom nav while it is open, so the coin bar sits on
 * the screen's bottom edge, never under the nav.
 *
 * Send is idempotent: one client key per tap, regenerated after a gift lands,
 * so a retry of the same tap debits once. The sender's coins settle from the
 * reply, before the wallet stream catches up.
 */
@Composable
internal fun PostGiftSheet(
    postId: Long,
    creatorName: String,
    copy: Copy,
    onClose: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val catalog by GiftCatalogStore.state.collectAsState()
    val profile by ProfileStore.state.collectAsState()

    var selected by remember { mutableStateOf<GiftData?>(null) }
    var sending by remember { mutableStateOf(false) }
    var notice by remember { mutableStateOf("") }
    var noticeError by remember { mutableStateOf(false) }
    // One idempotency key per send intent; a new one only after a gift lands.
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }

    LaunchedEffect(Unit) { GiftCatalogStore.load() }
    val gifts = remember(catalog) { catalog.all }

    // Enter/exit + drag, the comments-sheet way: one translationY on a
    // graphics layer — no relayout per frame, snappy to the finger.
    val enter = remember { Animatable(1f) } // 1 = below the screen, 0 = resting
    var closing by remember { mutableStateOf(false) }
    var dragY by remember { mutableFloatStateOf(0f) }
    LaunchedEffect(Unit) { enter.animateTo(0f, tween(420, easing = FastOutSlowInEasing)) }

    fun dismiss() {
        if (closing) return
        closing = true
        scope.launch {
            enter.animateTo(1f, tween(320, easing = FastOutSlowInEasing))
            onClose()
        }
    }
    BackHandler(onBack = ::dismiss)

    Column(Modifier.fillMaxSize()) {
        // The video's strip: transparent, keeps playing; tapping it closes.
        Box(
            Modifier
                .fillMaxWidth()
                .weight(1f)
                .pressable(pressedScale = 1f, onClick = ::dismiss),
        )

        // The panel. Translation only — the layout never moves.
        Column(
            Modifier
                .fillMaxWidth()
                .graphicsLayer { translationY = dragY + enter.value * size.height }
                .clip(RoundedCornerShape(topStart = rdp(20), topEnd = rdp(20)))
                .background(Brush.verticalGradient(listOf(Color(0xFF1B1430), Color(0xFF110C21)))),
        ) {
            // Drag zone: pill + title. Hold and pull down past ~72dp to close.
            Column(
                Modifier
                    .fillMaxWidth()
                    .pointerInput(Unit) {
                        detectVerticalDragGestures(
                            onDragEnd = {
                                if (dragY > 72f * density) dismiss()
                                dragY = 0f
                            },
                            onDragCancel = { dragY = 0f },
                        ) { _, delta -> dragY = (dragY + delta).coerceAtLeast(0f) }
                    },
            ) {
                Box(
                    Modifier
                        .padding(top = rdp(10), bottom = rdp(6))
                        .size(width = rdp(40), height = rdp(4))
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = 0.35f))
                        .align(Alignment.CenterHorizontally),
                )
                XaniText(
                    text = copy.t(Copy.PostGiftTitle, "name" to creatorName),
                    style = Type.LabelBold,
                    color = Color.White,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(start = rdp(16), end = rdp(16), bottom = rdp(10)),
                )
            }

            when {
                gifts.isEmpty() -> Box(
                    Modifier.fillMaxWidth().height(rdp(220)),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(
                        text = copy.t(Copy.PostGiftEmpty),
                        style = Type.Caption,
                        color = Color.White.copy(alpha = 0.6f),
                    )
                }

                else -> LazyVerticalGrid(
                    columns = GridCells.Fixed(4),
                    modifier = Modifier.fillMaxWidth().height(rdp(300)).padding(horizontal = rdp(10)),
                    horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                    verticalArrangement = Arrangement.spacedBy(rdp(6)),
                ) {
                    items(gifts, key = { it.id }) { g ->
                        PostGiftCell(
                            g = g,
                            selected = selected?.id == g.id,
                            onTap = {
                                selected = g
                                notice = ""
                            },
                        )
                    }
                }
            }

            if (notice.isNotEmpty()) {
                XaniText(
                    text = notice,
                    style = Type.Caption,
                    color = if (noticeError) Color(0xFFF87171) else Color(0xFF34D399),
                    modifier = Modifier.padding(horizontal = rdp(16), vertical = rdp(4)),
                )
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .navigationBarsPadding()
                    .padding(horizontal = rdp(16), vertical = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CoinGlyph(rdp(16))
                Spacer(Modifier.width(rdp(6)))
                XaniText(profile.coins, Type.LabelBold, color = Color(0xFFFDE68A))

                Spacer(Modifier.weight(1f))

                val canSend = selected != null && !sending
                val g = selected
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(rdp(22)))
                        .background(
                            if (canSend) Color(0xFF8B5CF6) else Color.White.copy(alpha = 0.12f),
                        )
                        .pressable(pressedScale = 0.95f, enabled = canSend) {
                            val gift = g ?: return@pressable
                            sending = true
                            scope.launch {
                                val r = runFeature(null) {
                                    Xani.gifts.sendToPost(postId, gift.id, clientId)
                                }
                                sending = false
                                val res = r?.value
                                when {
                                    r?.ok == true && res != null -> {
                                        ProfileStore.setBalance(res.balance)
                                        notice = copy.t(Copy.PostGiftSent, "gift" to res.title)
                                        noticeError = false
                                        clientId = UUID.randomUUID().toString()
                                    }

                                    r?.code == "insufficient_funds" -> {
                                        notice = copy.t(Copy.PostGiftNoCoins)
                                        noticeError = true
                                    }

                                    else -> {
                                        notice = r?.message?.takeIf { it.isNotBlank() }
                                            ?: copy.t(Copy.PostGiftFailed)
                                        noticeError = true
                                    }
                                }
                            }
                        }
                        .padding(horizontal = rdp(24), vertical = rdp(10)),
                ) {
                    XaniText(
                        text = copy.t(Copy.PostGiftSend),
                        style = Type.LabelBold,
                        color = if (canSend) Color.White else Color.White.copy(alpha = 0.4f),
                    )
                }
            }
        }
    }
}

/** One gift in the post sheet: picture, title, price. No lucky/lock chrome. */
@Composable
private fun PostGiftCell(g: GiftData, selected: Boolean, onTap: () -> Unit) {
    val shape = RoundedCornerShape(rdp(14))
    Column(
        Modifier
            .clip(shape)
            .background(if (selected) Color(0x338B5CF6) else Color.White.copy(alpha = 0.035f))
            .pressable(pressedScale = 0.95f, onClick = onTap)
            .padding(vertical = rdp(8), horizontal = rdp(4)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.fillMaxWidth().aspectRatio(1f), contentAlignment = Alignment.Center) {
            RemoteImage(
                url = giftImageUrl(g.listingUrl),
                modifier = Modifier.size(rdp(48)),
                contentScale = ContentScale.Fit,
                maxEdge = 240,
                fallback = Color.Transparent,
            )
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
