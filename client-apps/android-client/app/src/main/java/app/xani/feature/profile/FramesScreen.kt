package app.xani.feature.profile

import android.media.AudioManager
import android.media.ToneGenerator
import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.device.rememberReduceMotion
import app.xani.core.media.AssetCache
import app.xani.core.media.RemoteImage
import app.xani.core.net.FrameCatalogData
import app.xani.core.net.FrameItemData
import app.xani.core.net.FramePriceData
import app.xani.core.net.MediaConfig
import app.xani.core.net.OwnedFrameData
import app.xani.core.net.PersonData
import app.xani.core.net.Xani
import app.xani.feature.gift.GiftSound
import app.xani.feature.gift.LottieLoader
import app.xani.feature.gift.SvgaLoader
import app.xani.feature.gift.giftImageUrl
import app.xani.feature.home.FeedRepo
import app.xani.feature.social.AssetAnimation
import app.xani.feature.social.AvatarFrame
import app.xani.feature.social.FrameStore
import app.xani.i18n.Copy
import app.xani.ui.components.LiveSheet
import app.xani.ui.components.SearchIcon
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** Something acquired this recently carries a "New" tag in the listing. */
private const val NEW_TAG_MS = 48 * 3_600_000L

private val MallBg = Color(0xFF3A1218)
private val MallCard = Color(0xFF54242C)
private val MallGold = Color(0xFFE8B84A)
private val MallGoldDeep = Color(0xFFC9A227)

/**
 * Last listing seen, so reopening a box paints at once and only revalidates.
 * One process-wide copy: the catalog is the same for every category box.
 */
internal object StoreListingCache {
    @Volatile var catalog: FrameCatalogData = FrameCatalogData.Empty
    @Volatile var owned: List<OwnedFrameData> = emptyList()
    @Volatile var userId = 0L
    @Volatile var loaded = false

    fun forUser(id: Long) {
        if (id == userId) return
        userId = id
        catalog = FrameCatalogData.Empty
        owned = emptyList()
        loaded = false
    }
}

/**
 * One mall / store screen: category tabs from the real catalog, the signed-in
 * user's avatar in the centre with a try-on of the selected frame, a 3-col
 * shop grid, and Buy (existing purchase) / Send (pick someone to preview on).
 * Opened from the Live Mall tile or from a profile store box. Buying a frame
 * or badge still teaches [FrameStore]. Buying an entry does not: an entry
 * plays when a live starts or someone enters the room, and the profile keeps
 * its frame. A tap on a grid cell only previews.
 */
@Composable
internal fun FramesScreen(
    copy: Copy,
    scope: StoreScope = StoreScope.All,
    onBack: () -> Unit,
    /** Profile "My Props" opens the owned tab; Live Mall stays on the shop. */
    initialMine: Boolean = false,
) {
    val co = rememberCoroutineScope()
    val reduceMotion = rememberReduceMotion()
    val selfId = Xani.session.lastKnownUser?.id ?: 0L
    StoreListingCache.forUser(selfId)

    var catalog by remember { mutableStateOf(StoreListingCache.catalog) }
    var owned by remember { mutableStateOf(StoreListingCache.owned) }
    var loaded by remember { mutableStateOf(StoreListingCache.loaded) }
    var buying by remember { mutableStateOf<FrameItemData?>(null) }
    /** Full-screen entrance playback, only after an entry purchase on this mall. */
    var entrancePlay by remember { mutableStateOf<FrameItemData?>(null) }
    var busy by remember { mutableStateOf(false) }
    var toast by remember { mutableStateOf("") }
    var sending by remember { mutableStateOf(false) }
    var tryOnPerson by remember { mutableStateOf<PersonData?>(null) }
    var selectedShop by remember { mutableStateOf<FrameItemData?>(null) }
    var selectedOwned by remember { mutableStateOf<OwnedFrameData?>(null) }

    val roots = remember(catalog) {
        catalog.categories.filter { it.parentId == 0L }.sortedWith(compareBy({ it.sortOrder }, { it.id }))
    }
    // A confined scope (the SVIP box) is that area and nothing else: its own
    // category and whatever the admin nested under it. Every other opener —
    // the Mall box above all — still gets the full set of root tabs.
    val tabs = remember(roots, catalog, scope) {
        if (!scope.confined || scope.categoryId == 0L) {
            roots
        } else {
            val ids = scopeCategoryIds(catalog, scope)
            catalog.categories.filter { it.id in ids }.sortedWith(compareBy({ it.sortOrder }, { it.id }))
        }
    }
    // One area with no sub-categories needs no strip; the title already names it.
    val oneArea = scope.confined && scope.categoryId != 0L && tabs.size <= 1
    var selectedCatId by remember(scope) {
        mutableStateOf(if (scope.categoryId != 0L) scope.categoryId else 0L)
    }
    LaunchedEffect(roots, scope) {
        if (selectedCatId != 0L) return@LaunchedEffect
        if (scope.categoryId != 0L) {
            selectedCatId = scope.categoryId
            return@LaunchedEffect
        }
        // Prefer a Frame tab when the admin named one; otherwise the first box.
        selectedCatId = roots.firstOrNull {
            it.icon.equals("frame", true) || it.title.contains("frame", true)
        }?.id ?: roots.firstOrNull()?.id ?: 0L
    }

    val activeScope = remember(selectedCatId, catalog, scope) {
        if (selectedCatId == 0L) scope
        else {
            val cat = catalog.categories.firstOrNull { it.id == selectedCatId }
            val title = cat?.let { shelfTitle(copy, it.icon, it.title) } ?: scope.title
            StoreScope(selectedCatId, title, cat?.icon.orEmpty(), free = scope.free, confined = scope.confined)
        }
    }

    val catIds = remember(catalog, activeScope) { scopeCategoryIds(catalog, activeScope) }
    val shopItems = remember(catalog, catIds, activeScope) {
        when {
            activeScope.free -> emptyList()
            activeScope.categoryId == 0L -> catalog.items
            else -> catalog.items.filter { it.categoryId in catIds }
        }
    }
    val heldHere = remember(owned, catalog, catIds, activeScope) {
        val itemCat = catalog.items.associate { it.id to it.categoryId }
        when {
            activeScope.free -> owned.filter { it.isFree }
            activeScope.categoryId == 0L -> owned
            else -> {
                val kindsHere = catalog.items.filter { it.categoryId in catIds }.map { it.kind }.toSet()
                owned.filter { o ->
                    val cat = if (o.categoryId != 0L) o.categoryId else (itemCat[o.itemId] ?: 0L)
                    cat in catIds || (cat == 0L && o.isFree && o.kind in kindsHere)
                }
            }
        }
    }
    // CP is an entitlement: it can be bought from its shelf, and it is not a bag row.
    val mineItems = remember(heldHere) { heldHere.filter { it.kind != "cp" } }
    val ownedByItem = remember(heldHere) { heldHere.filter { !it.expired }.associateBy { it.itemId } }
    var mineTab by remember(scope, initialMine) { mutableStateOf(scope.free || initialMine) }

    fun ownedNow(list: List<OwnedFrameData>) {
        owned = list
        StoreListingCache.owned = list
        teachWornCosmetics(selfId, list, catalog)
    }

    /** Splice one owned row in. A one-item purchase reply must not become the whole shelf. */
    fun mergeOwned(incoming: OwnedFrameData, parkSiblings: Boolean) {
        if (incoming.itemId == 0L) return
        ownedNow(mergeOwnedRow(owned, incoming, parkSiblings, catalog))
    }

    /**
     * A full inventory replaces the owned rows. A single row (the purchase
     * payload, or a short read) is merged so siblings stay on screen.
     */
    fun reconcileOwned(fresh: List<OwnedFrameData>) {
        if (fresh.isEmpty()) return
        val held = owned.count { it.id > 0 }
        if (fresh.size == 1 || fresh.size < held) {
            for (row in fresh) mergeOwned(row, parkSiblings = row.active && !row.expired)
            return
        }
        ownedNow(fresh)
    }

    LaunchedEffect(Unit) {
        Xani.frames.catalog().value?.let {
            catalog = it
            StoreListingCache.catalog = it
            warmMallEntrances(it.items, it)
        }
        Xani.frames.mine().value?.let { ownedNow(it) }
        loaded = true
        StoreListingCache.loaded = true
    }
    LaunchedEffect(toast) {
        if (toast.isEmpty()) return@LaunchedEffect
        delay(2000)
        toast = ""
    }
    LaunchedEffect(buying?.id) {
        val item = buying ?: return@LaunchedEffect
        if (isEntrancePurchase(item, catalog)) warmMallEntrances(listOf(item), catalog)
    }
    BackHandler {
        if (entrancePlay != null) entrancePlay = null else onBack()
    }

    val snapshot by ProfileStore.state.collectAsState()
    val shopPick = selectedShop
    val ownedPick = selectedOwned
    val previewIsEntrance = shopPick?.let { isEntrancePurchase(it, catalog) }
        ?: (ownedPick?.let { isOwnedEntrance(it, catalog) } == true)
    // VIP frame and VIP badge wear the same two slots maxlive draws on the profile.
    val cpPreview = shopPick?.kind == "cp" || ownedPick?.kind == "cp"
    val previewKind = when {
        previewIsEntrance || cpPreview -> ""
        shopPick != null -> shopWearSlot(shopPick, catalog)
        ownedPick != null -> ownedWearSlot(ownedPick, catalog)
        else -> ""
    }
    val previewUrl = if (previewIsEntrance || cpPreview) {
        ""
    } else {
        selectedShop?.assetKey ?: selectedOwned?.takeIf { !it.expired }?.assetKey.orEmpty()
    }
    val previewMime = if (previewIsEntrance || cpPreview) "" else selectedShop?.assetMime ?: selectedOwned?.assetMime.orEmpty()
    val previewStill = if (previewIsEntrance || cpPreview) "" else selectedShop?.previewKey ?: selectedOwned?.previewKey.orEmpty()

    fun buySelected() {
        if (busy) return
        val shop = selectedShop
        if (shop != null) {
            buying = shop
            return
        }
        val have = selectedOwned ?: return
        if (have.expired) return
        wearOwned(have, on = !have.active)
    }

    /** Wear [have] or take it off. Activating parks other owned items of the same slot. */
    fun wearOwned(have: OwnedFrameData, on: Boolean) {
        if (busy || have.expired || have.id <= 0L) return
        busy = true
        if (on) {
            val activatingEntrance = isOwnedEntrance(have, catalog)
            ownedNow(owned.map { row ->
                val sameSlot = if (activatingEntrance) {
                    isOwnedEntrance(row, catalog)
                } else {
                    row.kind == have.kind && !isOwnedEntrance(row, catalog)
                }
                if (sameSlot) row.copy(active = row.id == have.id && !row.expired) else row
            })
        } else {
            ownedNow(owned.map { row -> if (row.id == have.id) row.copy(active = false) else row })
        }
        selectedOwned = have.copy(active = on)
        co.launch {
            val r = if (on) Xani.frames.activate(have.id) else Xani.frames.deactivate(have.id)
            if (r.value == null) toast = r.message
            Xani.frames.mine().value?.let { list ->
                ownedNow(list)
                selectedOwned = list.firstOrNull { it.id == have.id } ?: selectedOwned
            }
            StoreShelfStore.invalidate()
            busy = false
        }
    }

    Box(Modifier.fillMaxSize().background(MallBg)) {
        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .size(rdp(32))
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = 0.08f))
                        .pressable(onClick = onBack),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(Color.White, rdp(18)) }
                XaniText(
                    // A confined scope says where it is ("SVIP"); the mall says Mall.
                    if (scope.confined && scope.title.isNotEmpty()) scope.title else copy.t(Copy.StoreMall),
                    Type.H2,
                    color = Color.White,
                    fontSizeOverride = 18f,
                    align = TextAlign.Center,
                    modifier = Modifier.weight(1f),
                )
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(16)))
                        .background(if (mineTab) MallGold.copy(alpha = 0.22f) else Color.White.copy(alpha = 0.08f))
                        .pressable(onClick = {
                            mineTab = !mineTab
                            selectedShop = null
                            selectedOwned = null
                        })
                        .padding(horizontal = rdp(12), vertical = rdp(6)),
                ) {
                    XaniText(
                        copy.t(Copy.StoreMyProps),
                        Type.LabelBold,
                        color = if (mineTab) MallGold else Color.White,
                        fontSizeOverride = 12f,
                    )
                }
            }

            if (tabs.isNotEmpty() && !scope.free && !oneArea) {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState())
                        .padding(start = rdp(12), end = rdp(12), bottom = rdp(4)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                ) {
                    for (c in tabs) {
                        val on = selectedCatId == c.id
                        val title = shelfTitle(copy, c.icon, c.title)
                        Column(
                            Modifier
                                .pressable(onClick = {
                                    selectedCatId = c.id
                                    selectedShop = null
                                    selectedOwned = null
                                })
                                .padding(horizontal = rdp(10), vertical = rdp(8)),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            XaniText(
                                title,
                                if (on) Type.LabelBold else Type.Label,
                                color = if (on) Color.White else Color.White.copy(alpha = 0.45f),
                                fontSizeOverride = 13f,
                                maxLines = 1,
                            )
                            Box(
                                Modifier
                                    .padding(top = rdp(4))
                                    .size(width = rdp(18), height = rdp(2))
                                    .clip(CircleShape)
                                    .background(if (on) MallGold else Color.Transparent),
                            )
                        }
                    }
                }
            }

            Row(
                Modifier.padding(start = rdp(16), top = rdp(4), bottom = rdp(8)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                XaniText("🪙", Type.Label, fontSizeOverride = 14f)
                XaniText(
                    snapshot.balanceCoins.toString(),
                    Type.LabelBold,
                    color = MallGold,
                    fontSizeOverride = 14f,
                )
            }

            TryOnStage(
                selfId = selfId,
                selfName = snapshot.displayName.ifBlank { snapshot.username },
                selfAvatar = snapshot.avatarUrl,
                other = tryOnPerson,
                kind = previewKind,
                assetUrl = previewUrl,
                assetMime = previewMime,
                stillKey = previewStill,
                reduceMotion = reduceMotion,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = rdp(8)),
            )

            val cpShelf = remember(selectedCatId, catalog) {
                val cat = catalog.categories.firstOrNull { it.id == selectedCatId }
                cat != null && (
                    cat.title.equals("CP", ignoreCase = true) ||
                        catalog.items.any { it.categoryId == cat.id && it.kind == "cp" }
                    )
            }
            if (cpShelf) {
                CpPairBar(copy = copy, onToast = { toast = it })
            }

            val gridItems = if (mineTab) mineItems else emptyList()
            LazyVerticalGrid(
                columns = GridCells.Fixed(3),
                modifier = Modifier.weight(1f),
                contentPadding = PaddingValues(start = rdp(12), end = rdp(12), bottom = rdp(8)),
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                verticalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                if (mineTab) {
                    items(gridItems, key = { "own-${it.id}" }) { f ->
                        MallOwnedCell(
                            frame = f,
                            copy = copy,
                            selected = selectedOwned?.id == f.id,
                            onClick = {
                                selectedOwned = f
                                selectedShop = null
                            },
                        )
                    }
                    if (loaded && mineItems.isEmpty()) {
                        item(span = { GridItemSpan(3) }, key = "mine-empty") {
                            XaniText(
                                if (scope.free) copy.t(Copy.StoreFreeEmpty) else copy.t(Copy.StoreMineEmpty, "name" to copy.t(Copy.StoreMyProps)),
                                Type.Caption,
                                color = Color.White.copy(alpha = 0.45f),
                                align = TextAlign.Center,
                                modifier = Modifier.fillMaxWidth().padding(vertical = rdp(24)),
                            )
                        }
                    }
                } else {
                    items(shopItems, key = { "shop-${it.id}" }) { item ->
                        MallShopCell(
                            item = item,
                            copy = copy,
                            owned = ownedByItem[item.id],
                            selected = selectedShop?.id == item.id,
                            onClick = {
                                selectedShop = item
                                selectedOwned = null
                            },
                        )
                    }
                    if (loaded && shopItems.isEmpty()) {
                        item(span = { GridItemSpan(3) }, key = "shop-empty") {
                            XaniText(
                                // A confined area (e.g. SVIP) names itself; the
                                // Mall carries no title, so it stays "Mall".
                                copy.t(Copy.StoreShopEmpty, "name" to scope.title.ifEmpty { copy.t(Copy.StoreMall) }),
                                Type.Caption,
                                color = Color.White.copy(alpha = 0.45f),
                                align = TextAlign.Center,
                                modifier = Modifier.fillMaxWidth().padding(vertical = rdp(24)),
                            )
                        }
                    }
                }
            }

            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(16), vertical = rdp(12)),
                horizontalArrangement = Arrangement.spacedBy(rdp(12)),
            ) {
                Box(
                    Modifier
                        .weight(1f)
                        .height(rdp(46))
                        .clip(RoundedCornerShape(rdp(24)))
                        .border(1.5.dp, MallGold, RoundedCornerShape(rdp(24)))
                        .pressable(onClick = { sending = true })
                        .padding(vertical = rdp(12)),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(copy.t(Copy.StoreSend), Type.LabelBold, color = MallGold, fontSizeOverride = 15f)
                }
                Box(
                    Modifier
                        .weight(1f)
                        .height(rdp(46))
                        .clip(RoundedCornerShape(rdp(24)))
                        .background(Brush.linearGradient(listOf(MallGold, MallGoldDeep)))
                        .pressable(enabled = !busy && (selectedShop != null || selectedOwned != null), onClick = { buySelected() })
                        .padding(vertical = rdp(12)),
                    contentAlignment = Alignment.Center,
                ) {
                    val cta = when {
                        shopPick != null || ownedPick == null || ownedPick.expired -> Copy.StoreBuy
                        ownedPick.active -> Copy.FramesDeactivate
                        else -> Copy.FramesActivate
                    }
                    XaniText(copy.t(cta), Type.LabelBold, color = Color(0xFF3A1218), fontSizeOverride = 15f)
                }
            }
        }

        buying?.let { item ->
            DurationSheet(
                item = item,
                copy = copy,
                busy = busy,
                onPick = { price ->
                    if (busy) return@DurationSheet
                    busy = true
                    val previous = owned
                    // The shop row flips to owned before the round trip. The
                    // catalog list itself is left alone; failure puts the row back.
                    mergeOwned(shopOwned(item, price), parkSiblings = false)
                    val clientId = "fr-${item.id}-${price.id}-${System.currentTimeMillis()}"
                    co.launch {
                        val r = Xani.frames.purchase(item.id, price.id, clientId)
                        val data = r.value
                        if (data == null) {
                            ownedNow(previous)
                            toast = if (r.code == "insufficient_funds") copy.t(Copy.FramesInsufficient) else r.message
                        } else {
                            ProfileStore.setBalance(data.balance)
                            val bought = data.frame.filledFrom(item)
                            mergeOwned(bought, parkSiblings = true)
                            // Close the sheet before the inventory read so the
                            // shelf the user was looking at stays up. An entry
                            // stays on that shop grid and plays over it; other
                            // kinds still land on My Props, as they did before.
                            buying = null
                            if (isEntrancePurchase(item, catalog)) entrancePlay = item
                            else if (item.kind != "cp") mineTab = true
                            Xani.frames.mine().value?.let { reconcileOwned(it) }
                            StoreShelfStore.invalidate()
                        }
                        busy = false
                    }
                },
                onClose = { buying = null },
            )
        }

        if (sending) {
            SendRecipientSheet(
                copy = copy,
                onPick = { person ->
                    tryOnPerson = person
                    sending = false
                },
                onClose = { sending = false },
            )
        }

        if (toast.isNotEmpty()) {
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = rdp(72))
                    .clip(RoundedCornerShape(rdp(20)))
                    .background(Color(0xE6111111))
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
            ) {
                XaniText(toast, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
            }
        }

        entrancePlay?.let { item ->
            MallEntrancePlayback(item = item, onDismiss = { entrancePlay = null })
        }
    }
}

/**
 * Centre avatar with one try-on overlay. A new [assetUrl] cancels the previous
 * animator (LaunchedEffect key) and remounts the gift/frame player.
 */
@Composable
private fun TryOnStage(
    selfId: Long,
    selfName: String,
    selfAvatar: String,
    other: PersonData?,
    kind: String,
    assetUrl: String,
    assetMime: String,
    stillKey: String,
    reduceMotion: Boolean,
    modifier: Modifier = Modifier,
) {
    val faceId = other?.id ?: selfId
    val faceName = other?.let { it.fullName.ifBlank { it.username } } ?: selfName
    val faceUrl = other?.avatarUrl ?: selfAvatar
    val worn by FrameStore.frames.collectAsState()
    val wornFrame = worn[faceId]
    val playUrl = assetUrl.ifEmpty { other?.frameUrl?.ifEmpty { null } ?: wornFrame?.url.orEmpty() }
    val playMime = if (assetUrl.isNotEmpty()) assetMime else other?.frameMime?.ifEmpty { null } ?: wornFrame?.mime.orEmpty()
    val playKind = if (assetUrl.isNotEmpty()) kind.ifEmpty { "frame" } else "frame"
    val token = "$playKind:$playUrl:$stillKey:$faceId"
    val scale = remember { Animatable(1f) }
    val alpha = remember { Animatable(1f) }
    LaunchedEffect(token) {
        // Worn look sits still; a catalog tap is the only try-on that scales on.
        if (assetUrl.isEmpty() || reduceMotion) {
            scale.snapTo(1f)
            alpha.snapTo(1f)
            return@LaunchedEffect
        }
        scale.stop()
        alpha.stop()
        scale.snapTo(0.58f)
        alpha.snapTo(0f)
        launch { scale.animateTo(1f, spring(dampingRatio = 0.68f, stiffness = Spring.StiffnessMediumLow)) }
        launch { alpha.animateTo(1f, tween(320)) }
    }
    LaunchedEffect(Unit) {
        try {
            awaitCancellation()
        } finally {
            scale.stop()
            alpha.stop()
        }
    }
    val avatarSize = rdp(96)
    Column(modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.size(rdp(140)), contentAlignment = Alignment.Center) {
            Box(
                Modifier
                    .size(avatarSize)
                    .clip(CircleShape)
                    .background(Brush.linearGradient(listOf(ProfileTokens.Accent, ProfileTokens.AccentDeep))),
                contentAlignment = Alignment.Center,
            ) {
                val url = MediaConfig.avatarUrl(faceUrl)
                if (url.isNotEmpty()) {
                    RemoteImage(
                        url = url,
                        modifier = Modifier.fillMaxSize(),
                        maxEdge = 320,
                        fallback = Color.Transparent,
                        contentScale = ContentScale.Crop,
                    )
                } else {
                    XaniText(
                        FeedRepo.initials(faceName),
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 32f,
                    )
                }
            }
            key(token) {
                Box(
                    Modifier.graphicsLayer {
                        scaleX = scale.value
                        scaleY = scale.value
                        this.alpha = alpha.value
                    },
                    contentAlignment = Alignment.Center,
                ) {
                    when {
                        playKind == "frame" && playUrl.isNotEmpty() -> AvatarFrame(playUrl, playMime, avatarSize)
                        playKind == "frame" && stillKey.isNotEmpty() -> AvatarFrame(stillKey, "", avatarSize)
                        playKind == "badge" && playUrl.isNotEmpty() ->
                            AssetAnimation(playUrl, playMime, Modifier.size(rdp(36)), maxEdge = 160)
                        playUrl.isNotEmpty() ->
                            AssetAnimation(playUrl, playMime, Modifier.size(rdp(140)), maxEdge = 320)
                        stillKey.isNotEmpty() ->
                            RemoteImage(
                                url = MediaConfig.url(stillKey),
                                modifier = Modifier.size(rdp(140)),
                                maxEdge = 320,
                                fallback = Color.Transparent,
                            )
                    }
                }
            }
        }
    }
}

@Composable
private fun MallShopCell(
    item: FrameItemData,
    copy: Copy,
    owned: OwnedFrameData?,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val cheapest = item.prices.minByOrNull { it.coinPrice }
    Column(
        Modifier.pressable(pressedScale = 0.97f, onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(1f)
                .clip(RoundedCornerShape(rdp(14)))
                .background(MallCard)
                .border(
                    if (selected) 1.5.dp else 1.dp,
                    if (selected) MallGold else Color.White.copy(alpha = 0.08f),
                    RoundedCornerShape(rdp(14)),
                ),
            contentAlignment = Alignment.Center,
        ) {
            FramePreview(item.kind, item.previewKey, item.assetKey, item.assetMime, rdp(72))
        }
        XaniText(
            item.title,
            Type.LabelBold,
            color = Color.White,
            fontSizeOverride = 11f,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = rdp(6)),
        )
        if (cheapest != null) {
            val days = if (cheapest.days == 0) copy.t(Copy.FramesPermanent) else "${cheapest.days}d"
            XaniText(
                "🪙 ${cheapest.coinPrice}/$days",
                Type.Caption,
                color = MallGold,
                fontSizeOverride = 10f,
                maxLines = 1,
            )
        }
        if (owned != null) {
            XaniText(
                copy.t(if (owned.active) Copy.FramesActive else Copy.StoreOwned),
                Type.Micro,
                color = Color.White.copy(alpha = 0.5f),
                fontSizeOverride = 9f,
            )
        }
    }
}

@Composable
private fun MallOwnedCell(
    frame: OwnedFrameData,
    copy: Copy,
    selected: Boolean,
    onClick: () -> Unit,
) {
    Column(
        Modifier.pressable(pressedScale = 0.97f, onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(1f)
                .clip(RoundedCornerShape(rdp(14)))
                .background(MallCard)
                .border(
                    if (selected) 1.5.dp else 1.dp,
                    if (selected) MallGold else Color.White.copy(alpha = 0.08f),
                    RoundedCornerShape(rdp(14)),
                ),
            contentAlignment = Alignment.Center,
        ) {
            FramePreview(frame.kind, frame.previewKey, if (frame.expired) "" else frame.assetKey, frame.assetMime, rdp(72))
            if (!frame.expired) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .padding(rdp(6))
                        .clip(RoundedCornerShape(rdp(6)))
                        .background(if (frame.active) MallGold.copy(alpha = 0.92f) else Color.Black.copy(alpha = 0.55f))
                        .padding(horizontal = rdp(6), vertical = rdp(2)),
                ) {
                    XaniText(
                        copy.t(if (frame.active) Copy.FramesActive else Copy.StoreOwned),
                        Type.Micro,
                        color = if (frame.active) Color(0xFF3A1218) else Color.White.copy(alpha = 0.85f),
                        fontSizeOverride = 8.5f,
                        maxLines = 1,
                    )
                }
            }
        }
        XaniText(
            frame.title,
            Type.LabelBold,
            color = Color.White.copy(alpha = if (frame.expired) 0.45f else 1f),
            fontSizeOverride = 11f,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = rdp(6)),
        )
        val sub = when {
            frame.expired -> copy.t(Copy.FramesExpired)
            frame.expiresAtMs <= 0L -> copy.t(Copy.FramesPermanent)
            else -> {
                val left = ((frame.expiresAtMs - System.currentTimeMillis()) / 86_400_000L + 1).coerceAtLeast(1)
                copy.t(Copy.FramesDaysLeft, "n" to left.toString())
            }
        }
        XaniText(sub, Type.Caption, color = MallGold.copy(alpha = 0.85f), fontSizeOverride = 10f, maxLines = 1)
    }
}

/**
 * Pick someone to preview the selected frame on. Store items have no
 * send-to-other purchase; this only changes the try-on face. Buy still
 * purchases for the signed-in account.
 */
@Composable
private fun SendRecipientSheet(copy: Copy, onPick: (PersonData) -> Unit, onClose: () -> Unit) {
    var query by remember { mutableStateOf("") }
    var people by remember { mutableStateOf<List<PersonData>>(emptyList()) }
    val trimmed = query.trim()
    LaunchedEffect(trimmed) {
        if (trimmed.length < 2) {
            people = emptyList()
            return@LaunchedEffect
        }
        delay(180)
        Xani.people.search(trimmed).value?.let { people = it }
    }
    LiveSheet(onClose = onClose) {
        Column(Modifier.fillMaxWidth().padding(bottom = rdp(12))) {
            XaniText(
                copy.t(Copy.LiveGiftSendTo),
                Type.H2,
                color = Color.White,
                fontSizeOverride = 16f,
                modifier = Modifier.padding(horizontal = rdp(20), vertical = rdp(8)),
            )
            Row(
                Modifier
                    .padding(horizontal = rdp(20), vertical = rdp(6))
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(Color(0xFF1B1B22))
                    .padding(horizontal = rdp(12), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                SearchIcon(size = rdp(16), tint = Color.White.copy(alpha = 0.45f))
                BasicTextField(
                    value = query,
                    onValueChange = { query = it.take(40) },
                    textStyle = Type.Caption.copy(color = Color.White),
                    cursorBrush = SolidColor(MallGold),
                    singleLine = true,
                    modifier = Modifier.weight(1f),
                    decorationBox = { inner ->
                        Box {
                            if (query.isEmpty()) {
                                XaniText(
                                    copy.t(Copy.HomeSearchHint),
                                    Type.Caption,
                                    color = Color.White.copy(alpha = 0.35f),
                                    fontSizeOverride = 13f,
                                )
                            }
                            inner()
                        }
                    },
                )
            }
            LazyColumn(Modifier.fillMaxWidth().height(rdp(280))) {
                items(people.size, key = { people[it].id }) { i ->
                    val p = people[i]
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .pressable(onClick = { onPick(p) })
                            .padding(horizontal = rdp(20), vertical = rdp(10)),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(12)),
                    ) {
                        Box(
                            Modifier
                                .size(rdp(40))
                                .clip(CircleShape)
                                .background(ProfileTokens.AccentSoft),
                            contentAlignment = Alignment.Center,
                        ) {
                            val url = MediaConfig.avatarUrl(p.avatarUrl)
                            if (url.isNotEmpty()) {
                                RemoteImage(url = url, modifier = Modifier.fillMaxSize(), maxEdge = 120, fallback = Color.Transparent)
                            } else {
                                XaniText(FeedRepo.initials(p.fullName.ifBlank { p.username }), Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
                            }
                        }
                        Column(Modifier.weight(1f)) {
                            XaniText(
                                p.fullName.ifBlank { p.username },
                                Type.LabelBold,
                                color = Color.White,
                                fontSizeOverride = 14f,
                                maxLines = 1,
                            )
                            if (p.username.isNotEmpty()) {
                                XaniText("@${p.username}", Type.Caption, color = Color.White.copy(alpha = 0.45f), fontSizeOverride = 12f, maxLines = 1)
                            }
                        }
                    }
                }
            }
        }
    }
}

/** The scope's category plus every descendant the catalog knows about. */
private fun scopeCategoryIds(catalog: FrameCatalogData, scope: StoreScope): Set<Long> {
    if (scope.categoryId == 0L) return emptySet()
    val out = HashSet<Long>()
    out += scope.categoryId
    // Categories arrive parents-first (server orders parent_id NULLS FIRST),
    // but a couple of passes make the walk independent of that.
    repeat(4) {
        var grew = false
        for (c in catalog.categories) {
            if (c.parentId in out && out.add(c.id)) grew = true
        }
        if (!grew) return out
    }
    return out
}

@Composable
private fun SegTab(label: String, on: Boolean, modifier: Modifier, onClick: () -> Unit) {
    Box(
        modifier
            .clip(RoundedCornerShape(rdp(10)))
            .background(if (on) ProfileTokens.Bg else Color.Transparent)
            .pressable(onClick = onClick)
            .padding(vertical = rdp(8)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(
            label,
            Type.LabelBold,
            color = if (on) ProfileTokens.Text else ProfileTokens.Sub,
            fontSizeOverride = 12f,
            maxLines = 1,
        )
    }
}

/** Kinds in the order the shop lists them; unknown kinds trail alphabetically. */
private val kindOrder = listOf("frame", "badge", "entrance", "vip", "bubble")

private fun kindTitle(copy: Copy, kind: String): String = when (kind) {
    "frame" -> copy.t(Copy.StoreKindFrames)
    "badge" -> copy.t(Copy.StoreKindBadges)
    "entrance" -> copy.t(Copy.StoreKindEntrance)
    "vip" -> copy.t(Copy.StoreKindVip)
    "bubble" -> copy.t(Copy.StoreKindBubbles)
    "cp" -> copy.t(Copy.StoreKindCp)
    else -> kind.replaceFirstChar { it.uppercase() }
}

private fun durationLabel(copy: Copy, days: Int): String = when (days) {
    0 -> copy.t(Copy.FramesPermanent)
    1 -> copy.t(Copy.FramesDay1)
    7 -> copy.t(Copy.FramesWeek1)
    30 -> copy.t(Copy.FramesMonth1)
    90 -> copy.t(Copy.FramesMonths3)
    else -> copy.t(Copy.FramesDays, "n" to days.toString())
}

@Composable
private fun SectionHead(text: String) {
    XaniText(
        text,
        Type.LabelBold,
        color = ProfileTokens.Sub,
        fontSizeOverride = 13f,
        modifier = Modifier.padding(start = rdp(20), top = rdp(14), bottom = rdp(6)),
    )
}

/** Small coloured tag: New · Active · Owned. */
@Composable
private fun Tag(text: String, bg: Color, fg: Color) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(6)))
            .background(bg)
            .padding(horizontal = rdp(6), vertical = rdp(2)),
    ) {
        XaniText(text, Type.Micro, color = fg, fontSizeOverride = 9.5f, maxLines = 1)
    }
}

/**
 * The item drawn live in the listing. A frame rings a neutral disc — the
 * listing shows the real thing; badges and entrance effects show their own
 * preview (or asset) with nothing underneath.
 */
@Composable
private fun FramePreview(kind: String, previewKey: String, assetKey: String, assetMime: String, size: androidx.compose.ui.unit.Dp) {
    if (kind == "cp") {
        Box(Modifier.size(size), contentAlignment = Alignment.Center) {
            if (previewKey.isNotEmpty()) {
                RemoteImage(url = MediaConfig.url(previewKey), modifier = Modifier.size(size), maxEdge = 240, fallback = Color.Transparent)
            }
        }
        return
    }
    Box(Modifier.size(size), contentAlignment = Alignment.Center) {
        if (kind == "frame") {
            Box(
                Modifier
                    .size(size * 0.72f)
                    .clip(CircleShape)
                    .background(Color.White.copy(alpha = 0.12f)),
            )
        }
        when {
            previewKey.isNotEmpty() ->
                RemoteImage(url = MediaConfig.url(previewKey), modifier = Modifier.size(size), maxEdge = 240, fallback = Color.Transparent)
            assetKey.isNotEmpty() -> AvatarFrame(assetKey, assetMime, size * 0.72f)
        }
    }
}

@Composable
private fun OwnedFrameRow(frame: OwnedFrameData, copy: Copy, busy: Boolean, isNew: Boolean, onActivate: () -> Unit) {
    val faded = if (frame.expired) 0.45f else 1f
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(20), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(rdp(56)), contentAlignment = Alignment.Center) {
            FramePreview(frame.kind, frame.previewKey, if (frame.expired) "" else frame.assetKey, frame.assetMime, rdp(56))
        }
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                XaniText(
                    frame.title,
                    Type.LabelBold,
                    color = ProfileTokens.Text.copy(alpha = faded),
                    fontSizeOverride = 14f,
                    maxLines = 1,
                    modifier = Modifier.weight(1f, fill = false),
                )
                if (isNew && !frame.expired) {
                    Spacer(Modifier.width(rdp(6)))
                    Tag(copy.t(Copy.StoreNew), Color(0xFFEF4444), Color.White)
                }
                if (frame.isFree && !frame.expired) {
                    Spacer(Modifier.width(rdp(6)))
                    Tag(copy.t(Copy.StoreFree), Color(0xFFE4F5FE), Color(0xFF0369A1))
                }
            }
            val sub = when {
                frame.expired -> copy.t(Copy.FramesExpired)
                frame.expiresAtMs <= 0L -> copy.t(Copy.FramesPermanent)
                else -> {
                    val left = ((frame.expiresAtMs - System.currentTimeMillis()) / 86_400_000L + 1).coerceAtLeast(1)
                    copy.t(Copy.FramesDaysLeft, "n" to left.toString())
                }
            }
            XaniText(
                "${kindTitle(copy, frame.kind)} · $sub",
                Type.Micro,
                color = ProfileTokens.Sub.copy(alpha = faded),
                fontSizeOverride = 11f,
            )
        }
        Spacer(Modifier.width(rdp(10)))
        when {
            frame.expired -> XaniText(copy.t(Copy.FramesExpired), Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 11f)
            frame.active -> Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(ProfileTokens.AccentSoft)
                    .padding(horizontal = rdp(12), vertical = rdp(6)),
            ) {
                XaniText(copy.t(Copy.FramesActive), Type.LabelBold, color = ProfileTokens.AccentDeep, fontSizeOverride = 11f)
            }
            else -> Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(if (busy) ProfileTokens.Bg3 else ProfileTokens.AccentDeep)
                    .pressable(onClick = onActivate)
                    .padding(horizontal = rdp(12), vertical = rdp(6)),
            ) {
                XaniText(copy.t(Copy.FramesActivate), Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
            }
        }
    }
}

@Composable
private fun ShopFrameRow(item: FrameItemData, copy: Copy, owned: OwnedFrameData?, onBuy: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .pressable(onClick = onBuy)
            .padding(horizontal = rdp(20), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        FramePreview(item.kind, item.previewKey, item.assetKey, item.assetMime, rdp(56))
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                XaniText(item.title, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, maxLines = 1, modifier = Modifier.weight(1f, fill = false))
                if (owned != null) {
                    Spacer(Modifier.width(rdp(6)))
                    if (owned.active) {
                        Tag(copy.t(Copy.FramesActive), ProfileTokens.AccentSoft, ProfileTokens.AccentDeep)
                    } else {
                        Tag(copy.t(Copy.StoreOwned), ProfileTokens.Bg3, ProfileTokens.Sub)
                    }
                }
            }
            val cheapest = item.prices.minByOrNull { it.coinPrice }
            if (cheapest != null) {
                XaniText(
                    "${durationLabel(copy, cheapest.days)} · ${cheapest.coinPrice} 🪙" +
                        if (item.prices.size > 1) "  +${item.prices.size - 1}" else "",
                    Type.Micro,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 11f,
                )
            }
        }
        Spacer(Modifier.width(rdp(10)))
        ProfileIco.Chevron(Color(0xFFCCCCCC), rdp(15))
    }
}

/** Same hold window the live room uses for an entrance effect. */
private const val MALL_ENTRANCE_DEFAULT_MS = 5_000L
private const val MALL_ENTRANCE_MIN_MS = 1_500L
private const val MALL_ENTRANCE_MAX_MS = 30_000L

private fun mallEntranceHoldMs(item: FrameItemData): Long =
    if (item.durationMs > 0) item.durationMs.toLong().coerceIn(MALL_ENTRANCE_MIN_MS, MALL_ENTRANCE_MAX_MS)
    else MALL_ENTRANCE_DEFAULT_MS

/** Warm the effect and its sound the way a live entrance does, so play does not wait on the network. */
private fun warmMallEntrances(items: List<FrameItemData>, catalog: FrameCatalogData) {
    for (item in items) {
        if (!isEntrancePurchase(item, catalog)) continue
        val raw = item.assetKey
        if (raw.isNotEmpty()) {
            val url = giftImageUrl(raw)
            val mime = item.assetMime
            when {
                mime.contains("svga", true) || raw.endsWith(".svga", true) || url.endsWith(".svga", true) ->
                    SvgaLoader.prefetch(raw)
                mime == "application/json" || mime.contains("lottie", true) || raw.endsWith(".json", true) ->
                    LottieLoader.prefetch(url)
                url.isNotEmpty() -> AssetCache.prefetch(url)
            }
        }
        if (item.soundKey.isNotEmpty()) GiftSound.prefetch(item.soundKey)
    }
}

/** Owned row for a tap that has not been acknowledged yet. Negative id marks it as local. */
private fun shopOwned(item: FrameItemData, price: FramePriceData) = OwnedFrameData(
    id = -item.id,
    itemId = item.id,
    kind = item.kind,
    title = item.title,
    previewKey = item.previewKey,
    assetKey = item.assetKey,
    assetMime = item.assetMime,
    source = "purchase",
    pricePaid = price.coinPrice,
    days = price.days,
    active = true,
    expired = false,
    expiresAtMs = 0L,
    categoryId = item.categoryId,
    createdAtMs = System.currentTimeMillis(),
)

/** Fill gaps when the purchase row omits fields the shop card already has. */
private fun OwnedFrameData.filledFrom(item: FrameItemData) = copy(
    itemId = if (itemId != 0L) itemId else item.id,
    kind = kind.ifEmpty { item.kind },
    title = title.ifEmpty { item.title },
    previewKey = previewKey.ifEmpty { item.previewKey },
    assetKey = assetKey.ifEmpty { item.assetKey },
    assetMime = assetMime.ifEmpty { item.assetMime },
    categoryId = if (categoryId != 0L) categoryId else item.categoryId,
)

/**
 * Insert or replace [incoming] inside [current]. Other rows stay.
 * [parkSiblings] clears the active flag on the same slot, which is what a
 * confirmed purchase does; the optimistic row does not. An entry parks other
 * entries only — it does not take the avatar frame off.
 */
private fun mergeOwnedRow(
    current: List<OwnedFrameData>,
    incoming: OwnedFrameData,
    parkSiblings: Boolean,
    catalog: FrameCatalogData,
): List<OwnedFrameData> {
    val incomingEntrance = isOwnedEntrance(incoming, catalog)
    val base = if (parkSiblings && incoming.active && !incoming.expired) {
        current.map { cur ->
            val sameSlot = if (incomingEntrance) {
                isOwnedEntrance(cur, catalog)
            } else {
                cur.kind == incoming.kind && !isOwnedEntrance(cur, catalog)
            }
            if (sameSlot && cur.itemId != incoming.itemId && cur.active) cur.copy(active = false) else cur
        }
    } else {
        current
    }
    val idx = replaceIndex(base, incoming)
    if (idx < 0) return listOf(incoming) + base
    val prev = base[idx]
    val row = if (incoming.id < 0 && prev.id > 0) incoming.copy(id = prev.id) else incoming
    return ArrayList(base).also { it[idx] = row }
}

private fun replaceIndex(base: List<OwnedFrameData>, incoming: OwnedFrameData): Int {
    val placeholder = base.indexOfFirst { it.itemId == incoming.itemId && it.id < 0 }
    if (placeholder >= 0) return placeholder
    if (incoming.id > 0) {
        val same = base.indexOfFirst { it.id == incoming.id }
        if (same >= 0) return same
    }
    return base.indexOfFirst { it.itemId == incoming.itemId && !it.expired }
}

/**
 * The entry the user just bought, full screen over this mall — the same
 * asset player the live room uses for an entrance, with that item's sound.
 * A tap or the end of the hold dismisses it. The shop grid underneath is
 * not filtered.
 */
@Composable
private fun MallEntrancePlayback(item: FrameItemData, onDismiss: () -> Unit) {
    val hold = mallEntranceHoldMs(item)
    val enter = remember(item.id) { Animatable(0f) }
    LaunchedEffect(item.id) { enter.animateTo(1f, tween(220, easing = FastOutSlowInEasing)) }
    LaunchedEffect(item.id) {
        var playedGift = false
        var tone: ToneGenerator? = null
        try {
            val key = item.soundKey
            val url = if (key.isNotEmpty()) giftImageUrl(key) else ""
            // Warmed with the catalog, so the entrance file is on disk and
            // starts with the animation. GiftSound will not play a file it
            // does not already have; the acknowledgement tone covers that.
            if (url.isNotEmpty() && AssetCache.cached(url) != null) {
                GiftSound.play(key, hold)
                playedGift = true
            } else {
                if (url.isNotEmpty()) AssetCache.prefetch(url)
                tone = mallAckTone()
            }
            delay(hold)
            onDismiss()
        } finally {
            if (playedGift) GiftSound.stop()
            tone?.release()
        }
    }
    Box(
        Modifier
            .fillMaxSize()
            .background(Color(0x99000000))
            .graphicsLayer { alpha = enter.value }
            .pressable(pressedScale = 1f, onClick = onDismiss),
    ) {
        if (item.assetKey.isNotEmpty()) {
            AssetAnimation(
                url = item.assetKey,
                mime = item.assetMime,
                modifier = Modifier.fillMaxSize().padding(rdp(24)),
                maxEdge = 1080,
            )
        }
    }
}

/** Short UI acknowledgement when the entrance file has no sound of its own, or it is not on disk yet. */
private fun mallAckTone(): ToneGenerator? {
    val tone = try {
        ToneGenerator(AudioManager.STREAM_MUSIC, 80)
    } catch (_: RuntimeException) {
        return null
    }
    return try {
        tone.startTone(ToneGenerator.TONE_PROP_ACK, 280)
        tone
    } catch (_: RuntimeException) {
        tone.release()
        null
    }
}

/** Pick a duration package: each row is "the length — its price"; a tap buys. */
@Composable
private fun DurationSheet(
    item: FrameItemData,
    copy: Copy,
    busy: Boolean,
    onPick: (FramePriceData) -> Unit,
    onClose: () -> Unit,
) {
    LiveSheet(onClose = onClose) {
        Column(Modifier.fillMaxWidth().padding(bottom = rdp(18))) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(20), vertical = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                FramePreview(item.kind, item.previewKey, item.assetKey, item.assetMime, rdp(64))
                Spacer(Modifier.width(rdp(14)))
                Column {
                    XaniText(item.title, Type.H2, color = Color.White, fontSizeOverride = 17f)
                    XaniText(copy.t(Copy.FramesPickDuration), Type.Caption, color = Color(0xFFAAAAAA), fontSizeOverride = 12f)
                }
            }
            val sorted = item.prices.sortedBy { if (it.days == 0) Int.MAX_VALUE else it.days }
            Column(
                Modifier.fillMaxWidth().padding(horizontal = rdp(20)),
                verticalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                for (p in sorted) {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(rdp(14)))
                            .background(Color(0xFF1B1B22))
                            .pressable(onClick = { if (!busy) onPick(p) })
                            .padding(horizontal = rdp(16), vertical = rdp(14)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        XaniText(durationLabel(copy, p.days), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                        Spacer(Modifier.weight(1f))
                        XaniText(
                            copy.t(Copy.FramesBuy, "n" to p.coinPrice.toString()),
                            Type.LabelBold,
                            color = Color(0xFFB794F6),
                            fontSizeOverride = 13f,
                        )
                    }
                }
            }
        }
    }
}
