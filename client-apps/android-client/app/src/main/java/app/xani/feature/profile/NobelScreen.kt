package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.xani.R
import app.xani.core.net.FrameCatalogData
import app.xani.core.net.NobelItemData
import app.xani.core.net.NobelPackageData
import app.xani.core.net.Xani
import app.xani.feature.social.AssetAnimation
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private val NobelBg = Color(0xFF070504)
private val NobelGold = Color(0xFFE8C56A)
private val NobelGoldDim = Color(0xFF8A7040)
private val NobelGoldBright = Color(0xFFFFE7A3)
private val NobelPlate = Color(0xFF14100C)
private val NobelLine = Color(0xFF3A2E1C)

/** Last Nobel list for this account, so reopening paints before the network. */
private object NobelListingCache {
    @Volatile var userId = 0L
    @Volatile var packages: List<NobelPackageData> = emptyList()
}

/**
 * Nobel tiers. Each package is a bundle of store items the admin already
 * created. Buying writes the same ownership rows a single purchase writes, so
 * the frame, badge, and entrance renderers are unchanged. Give is shown to
 * match the shelf; there is no gift-an-item payment path to call.
 */
@Composable
internal fun NobelScreen(copy: Copy, onBack: () -> Unit) {
    val selfId = Xani.session.lastKnownUser?.id ?: 0L
    var packages by remember {
        mutableStateOf(if (NobelListingCache.userId == selfId) NobelListingCache.packages else emptyList())
    }
    var selected by remember { mutableIntStateOf(0) }
    var busy by remember { mutableStateOf(false) }
    var toast by remember { mutableStateOf("") }
    val scope = rememberCoroutineScope()
    // Bumped when a purchase lands, so a catalog read that started earlier
    // cannot paint the pre-purchase "not yet" line back over the receipt.
    val catalogEpoch = remember { intArrayOf(0) }

    LaunchedEffect(toast) {
        if (toast.isEmpty()) return@LaunchedEffect
        delay(2200)
        toast = ""
    }
    LaunchedEffect(selfId) {
        if (NobelListingCache.userId != selfId) {
            NobelListingCache.userId = selfId
            NobelListingCache.packages = emptyList()
            packages = emptyList()
        }
        val seen = catalogEpoch[0]
        val response = Xani.nobel.catalog()
        val data = response.value
        if (catalogEpoch[0] != seen) return@LaunchedEffect
        if (data == null) {
            if (packages.isEmpty()) toast = response.message
            return@LaunchedEffect
        }
        packages = data.packages
        NobelListingCache.packages = data.packages
        if (selected > data.packages.lastIndex) selected = 0
    }

    BackHandler(onBack = onBack)
    val index = if (packages.isEmpty()) 0 else selected.coerceAtMost(packages.lastIndex)
    val pkg = packages.getOrNull(index)

    Box(Modifier.fillMaxSize().background(NobelBg)) {
        Column(Modifier.fillMaxSize()) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .statusBarsPadding()
                    .height(rdp(48)),
            ) {
                Box(
                    Modifier
                        .align(Alignment.CenterStart)
                        .padding(start = rdp(8))
                        .size(rdp(40))
                        .pressable(onClick = onBack),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(NobelGoldBright, rdp(22)) }
                XaniText(
                    copy.t(Copy.NobelTitle),
                    Type.H2,
                    color = NobelGoldBright,
                    fontSizeOverride = 18f,
                    modifier = Modifier.align(Alignment.Center),
                )
            }
            Row(
                Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState())
                    .padding(horizontal = rdp(18), vertical = rdp(6)),
                horizontalArrangement = Arrangement.spacedBy(rdp(22)),
            ) {
                packages.forEachIndexed { i, tier ->
                    val on = i == index
                    XaniText(
                        tier.code,
                        if (on) Type.H2 else Type.LabelBold,
                        color = if (on) NobelGoldBright else NobelGoldDim,
                        fontSizeOverride = if (on) 18f else 16f,
                        modifier = Modifier.pressable { selected = i },
                    )
                }
            }
            Column(
                Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState()),
            ) {
                Box(
                    Modifier
                        .fillMaxWidth()
                        .height(rdp(250)),
                    contentAlignment = Alignment.Center,
                ) {
                    Image(
                        painter = painterResource(R.drawable.nobel_stage),
                        contentDescription = null,
                        modifier = Modifier.fillMaxSize(),
                        contentScale = ContentScale.Crop,
                        alignment = Alignment.BottomCenter,
                    )
                    Box(
                        Modifier
                            .fillMaxSize()
                            .background(
                                Brush.verticalGradient(
                                    listOf(Color(0x66000000), Color.Transparent, NobelBg),
                                ),
                            ),
                    )
                    if (pkg != null) StageMedal(pkg, Modifier.size(rdp(156)))
                }
                if (pkg == null) {
                    XaniText(
                        copy.t(Copy.NobelEmpty),
                        Type.Body,
                        color = NobelGoldDim,
                        align = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth().padding(rdp(24)),
                    )
                } else {
                    Ornament(copy.t(Copy.NobelLevelProps))
                    Spacer(Modifier.height(rdp(12)))
                    PropGrid(pkg, copy, Modifier.padding(horizontal = rdp(14)))
                    Spacer(Modifier.height(rdp(16)))
                }
            }
            if (pkg != null) {
                PurchaseBar(
                    copy = copy,
                    pkg = pkg,
                    busy = busy,
                    onGive = { toast = copy.t(Copy.NobelGiveLater) },
                    onBuy = buy@{
                        if (busy) return@buy
                        busy = true
                        val clientId = "nb-${pkg.id}-${System.currentTimeMillis()}"
                        val previous = packages
                        packages = previous.map { if (it.id == pkg.id) it.copy(owned = true) else it }
                        scope.launch {
                            val r = Xani.nobel.purchase(pkg.id, clientId)
                            val data = r.value
                            if (data == null) {
                                packages = previous
                                toast = if (r.code == "insufficient_funds") {
                                    copy.t(Copy.FramesInsufficient)
                                } else {
                                    copy.t(Copy.NobelFailed)
                                }
                            } else {
                                ProfileStore.setBalance(data.balance)
                                val next = previous.map {
                                    if (it.id == pkg.id) it.copy(owned = true, expiresAtMs = data.expiresAtMs) else it
                                }
                                packages = next
                                NobelListingCache.packages = next
                                catalogEpoch[0] = catalogEpoch[0] + 1
                                val catalog = StoreListingCache.catalog.takeIf { it.items.isNotEmpty() }
                                    ?: Xani.frames.catalog().value?.also { StoreListingCache.catalog = it }
                                    ?: FrameCatalogData.Empty
                                Xani.frames.mine().value?.let { owned ->
                                    StoreListingCache.owned = owned
                                    teachWornCosmetics(selfId, owned, catalog)
                                }
                                StoreShelfStore.invalidate()
                            }
                            busy = false
                        }
                    },
                )
            }
        }
        if (toast.isNotEmpty()) {
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .padding(bottom = rdp(108))
                    .clip(RoundedCornerShape(rdp(20)))
                    .background(Color(0xE6111111))
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
            ) {
                XaniText(toast, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
            }
        }
    }
}

@Composable
private fun StageMedal(pkg: NobelPackageData, modifier: Modifier) {
    val medal = pkg.item("medal")
    val medalMotion = medal?.assetKey.orEmpty()
    val key = when {
        pkg.assetKey.isNotEmpty() -> pkg.assetKey
        pkg.previewKey.isNotEmpty() -> pkg.previewKey
        medalMotion.isNotEmpty() -> medalMotion
        else -> medal?.previewKey.orEmpty()
    }
    val mime = when {
        pkg.assetKey.isNotEmpty() -> pkg.assetMime
        pkg.previewKey.isNotEmpty() -> pkg.previewMime
        medalMotion.isNotEmpty() -> medal?.assetMime.orEmpty()
        else -> medal?.previewMime.orEmpty()
    }
    if (key.isEmpty()) return
    AssetAnimation(url = key, mime = mime, modifier = modifier, maxEdge = 480)
}

@Composable
private fun Ornament(label: String) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = rdp(28)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.weight(1f).height(1.dp).background(NobelGold.copy(alpha = 0.45f)))
        XaniText(
            "✦  $label  ✦",
            Type.LabelBold,
            color = NobelGold,
            fontSizeOverride = 13f,
            modifier = Modifier.padding(horizontal = rdp(10)),
        )
        Box(Modifier.weight(1f).height(1.dp).background(NobelGold.copy(alpha = 0.45f)))
    }
}

@Composable
private fun PropGrid(pkg: NobelPackageData, copy: Copy, modifier: Modifier) {
    Column(modifier) {
        Row(Modifier.fillMaxWidth().height(rdp(176))) {
            PropPlate(pkg.item("medal"), copy.t(Copy.NobelSlotMedal), Modifier.weight(1f).fillMaxHeight())
            Spacer(Modifier.width(rdp(10)))
            Column(Modifier.weight(1.15f).fillMaxHeight()) {
                PropPlate(pkg.item("bubble"), copy.t(Copy.NobelSlotBubble), Modifier.weight(1f).fillMaxWidth())
                Spacer(Modifier.height(rdp(8)))
                PropPlate(pkg.item("entry"), copy.t(Copy.NobelSlotEntry), Modifier.weight(1f).fillMaxWidth())
            }
        }
        Spacer(Modifier.height(rdp(10)))
        Row(Modifier.fillMaxWidth().height(rdp(118))) {
            PropPlate(pkg.item("avatar"), copy.t(Copy.NobelSlotAvatar), Modifier.weight(1f).fillMaxHeight())
            Spacer(Modifier.width(rdp(8)))
            PropPlate(pkg.item("car"), copy.t(Copy.NobelSlotCar), Modifier.weight(1f).fillMaxHeight())
            Spacer(Modifier.width(rdp(8)))
            PropPlate(pkg.item("card"), copy.t(Copy.NobelSlotCard), Modifier.weight(1f).fillMaxHeight())
        }
    }
}

@Composable
private fun PropPlate(item: NobelItemData?, caption: String, modifier: Modifier) {
    Column(modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            Modifier
                .fillMaxWidth()
                .weight(1f)
                .clip(RoundedCornerShape(rdp(12)))
                .background(NobelPlate)
                .border(1.dp, NobelLine, RoundedCornerShape(rdp(12))),
            contentAlignment = Alignment.Center,
        ) {
            if (item != null) {
                val key = item.assetKey.ifEmpty { item.previewKey }
                val mime = if (item.assetKey.isNotEmpty()) item.assetMime else item.previewMime
                if (key.isNotEmpty()) {
                    AssetAnimation(key, mime, Modifier.fillMaxSize().padding(rdp(6)), maxEdge = 320)
                }
            }
        }
        Box(Modifier.height(rdp(18)), contentAlignment = Alignment.Center) {
            if (item != null) {
                XaniText(
                    caption,
                    Type.Micro,
                    color = NobelGold,
                    fontSizeOverride = 11f,
                    maxLines = 1,
                    align = TextAlign.Center,
                )
            }
        }
    }
}

@Composable
private fun PurchaseBar(
    copy: Copy,
    pkg: NobelPackageData,
    busy: Boolean,
    onGive: () -> Unit,
    onBuy: () -> Unit,
) {
    val per = if (pkg.durationDays <= 0) {
        copy.t(Copy.NobelPermanent)
    } else {
        copy.t(Copy.NobelPerDay, "n" to pkg.durationDays.toString())
    }
    val status = if (pkg.owned) {
        copy.t(Copy.NobelYouAre, "code" to pkg.code)
    } else {
        copy.t(Copy.NobelNotYet, "code" to pkg.code)
    }
    Column(
        Modifier
            .fillMaxWidth()
            .background(Color(0xFF050302))
            .navigationBarsPadding()
            .padding(horizontal = rdp(14), vertical = rdp(10)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        Modifier
                            .size(rdp(18))
                            .clip(CircleShape)
                            .background(Brush.radialGradient(listOf(Color(0xFFFFE08A), Color(0xFFB8860B)))),
                    )
                    Spacer(Modifier.width(rdp(6)))
                    XaniText(
                        pkg.coinPrice.toString(),
                        Type.LabelBold,
                        color = NobelGoldBright,
                        fontSizeOverride = 16f,
                        maxLines = 1,
                    )
                    Spacer(Modifier.width(rdp(4)))
                    XaniText(per, Type.Micro, color = NobelGold, fontSizeOverride = 12f, maxLines = 1)
                }
                XaniText(status, Type.Micro, color = NobelGoldDim, fontSizeOverride = 11f, maxLines = 1)
            }
            Box(
                Modifier
                    .height(rdp(34))
                    .clip(RoundedCornerShape(rdp(18)))
                    .border(1.dp, NobelGold, RoundedCornerShape(rdp(18)))
                    .pressable(onClick = onGive)
                    .padding(horizontal = rdp(16)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.NobelGive), Type.LabelBold, color = NobelGold, fontSizeOverride = 13f)
            }
            Spacer(Modifier.width(rdp(8)))
            Box(
                Modifier
                    .height(rdp(34))
                    .clip(RoundedCornerShape(rdp(18)))
                    .background(Brush.horizontalGradient(listOf(Color(0xFFF3D48A), Color(0xFFD4A24A))))
                    .pressable(enabled = !busy, onClick = onBuy)
                    .padding(horizontal = rdp(16)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.NobelPurchase), Type.LabelBold, color = Color(0xFF3A2A10), fontSizeOverride = 13f)
            }
        }
    }
}
