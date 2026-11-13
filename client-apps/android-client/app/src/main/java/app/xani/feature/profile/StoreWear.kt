package app.xani.feature.profile

import app.xani.core.net.FrameCatalogData
import app.xani.core.net.FrameItemData
import app.xani.core.net.OwnedFrameData
import app.xani.feature.social.FrameStore

/** Kind or category label that means an entrance effect (an entry), not an avatar frame. */
internal fun isEntranceLabel(raw: String): Boolean {
    val k = raw.trim().lowercase()
    if (k.isEmpty()) return false
    if (k == "entrance" || k == "entry" || k == "entrances" || k == "entries") return true
    return k.startsWith("entrance") || k.startsWith("entry")
}

/** VIP shop: kind vip, or a category titled / iconed VIP or crown. Same words the shelf uses. */
internal fun isVipLabel(raw: String): Boolean {
    val k = raw.trim().lowercase()
    if (k.isEmpty()) return false
    if (k == "vip" || k == "svip" || k == "crown") return true
    return k.split(Regex("[^a-z0-9]+")).any { part ->
        val w = part.trimEnd('s')
        w == "vip" || w == "svip" || w == "crown"
    }
}

/** Badge shop: the medal worn next to the name. */
private fun isBadgeLabel(raw: String): Boolean {
    val k = raw.trim().lowercase()
    if (k.isEmpty()) return false
    if (k == "badge" || k == "badges" || k == "medal" || k == "medals") return true
    return k.split(Regex("[^a-z0-9]+")).any { part ->
        val w = part.trimEnd('s')
        w == "badge" || w == "medal"
    }
}

private enum class CatSlot { NONE, ENTRANCE, VIP, BADGE }

/**
 * Nearest labeled category wins. A VIP shelf nested under Entry stays VIP.
 * An Entry shelf nested under VIP stays an entry.
 */
private fun categorySlot(categoryId: Long, catalog: FrameCatalogData): CatSlot {
    if (categoryId == 0L) return CatSlot.NONE
    val byId = catalog.categories.associateBy { it.id }
    var id = categoryId
    var depth = 0
    while (id != 0L && depth++ < 8) {
        val cat = byId[id] ?: return CatSlot.NONE
        when {
            isEntranceLabel(cat.icon) || isEntranceLabel(cat.title) -> return CatSlot.ENTRANCE
            isBadgeLabel(cat.icon) || isBadgeLabel(cat.title) -> return CatSlot.BADGE
            isVipLabel(cat.icon) || isVipLabel(cat.title) -> return CatSlot.VIP
        }
        id = cat.parentId
    }
    return CatSlot.NONE
}

private fun ownedCategoryId(row: OwnedFrameData, catalog: FrameCatalogData): Long {
    if (row.categoryId != 0L) return row.categoryId
    return catalog.items.firstOrNull { it.id == row.itemId }?.categoryId ?: 0L
}

/** Kind is entrance, or the item sits in the Mall Entry category (or under it). A VIP shelf is not an entry. */
internal fun isEntrancePurchase(item: FrameItemData, catalog: FrameCatalogData): Boolean {
    if (item.kind.equals("cp", true)) return false
    if (isEntranceLabel(item.kind)) return true
    if (item.kind == "badge" || item.kind == "bubble") return false
    val slot = categorySlot(item.categoryId, catalog)
    if (slot == CatSlot.ENTRANCE) return true
    if (isVipLabel(item.kind) || slot == CatSlot.VIP || slot == CatSlot.BADGE) return false
    return false
}

/**
 * An owned row is an entry when its kind says so, or it sits in the Entry
 * category (including a kind left as "frame"). A frame or badge on a VIP
 * shelf is not an entry, even if an earlier read remembered the asset as one.
 * Kind vip sitting in the Entry shelf stays an entry.
 */
internal fun isOwnedEntrance(row: OwnedFrameData, catalog: FrameCatalogData): Boolean {
    if (row.kind.equals("cp", true)) return false
    if (isEntranceLabel(row.kind)) return true
    if (row.kind == "badge" || row.kind == "bubble") return false
    val slot = categorySlot(ownedCategoryId(row, catalog), catalog)
    if (slot == CatSlot.ENTRANCE) return true
    if (isVipLabel(row.kind) || slot == CatSlot.VIP || slot == CatSlot.BADGE) return false
    val item = catalog.items.firstOrNull { it.id == row.itemId }
    if (item != null && isEntrancePurchase(item, catalog)) return true
    return row.assetKey.isNotEmpty() && FrameStore.isEntranceAsset(row.assetKey)
}

/** Badge next to the name: kind badge, or a VIP item whose shelf or title is a badge. */
private fun isProfileBadge(row: OwnedFrameData, catalog: FrameCatalogData): Boolean {
    if (row.kind.equals("cp", true)) return false
    if (row.expired || isEntranceLabel(row.kind)) return false
    if (row.kind == "badge") return true
    if (!isVipLabel(row.kind)) return false
    val slot = categorySlot(ownedCategoryId(row, catalog), catalog)
    return slot == CatSlot.BADGE || isBadgeLabel(row.title)
}

/**
 * Ring around the avatar. Kind frame, unless that row is an entry. Kind vip
 * is the same ring when it is not a badge. Maxlive wears kind frame; a VIP
 * item stored as kind vip was skipped here.
 */
private fun isProfileFrame(row: OwnedFrameData, catalog: FrameCatalogData): Boolean {
    if (row.kind.equals("cp", true)) return false
    if (row.expired || row.assetKey.isEmpty() || isProfileBadge(row, catalog)) return false
    if (isOwnedEntrance(row, catalog)) return false
    return row.kind == "frame" || isVipLabel(row.kind)
}

/** What the profile should draw for a shop row: frame, badge, entrance, or the raw kind. */
internal fun shopWearSlot(item: FrameItemData, catalog: FrameCatalogData): String {
    if (item.kind.equals("cp", true)) return "cp"
    if (isEntrancePurchase(item, catalog)) return "entrance"
    if (item.kind == "badge") return "badge"
    if (item.kind == "frame") return "frame"
    if (isVipLabel(item.kind)) {
        val slot = categorySlot(item.categoryId, catalog)
        if (slot == CatSlot.BADGE || isBadgeLabel(item.title)) return "badge"
        return "frame"
    }
    return item.kind
}

/** What the profile should draw for an owned row. */
internal fun ownedWearSlot(row: OwnedFrameData, catalog: FrameCatalogData): String = when {
    isProfileBadge(row, catalog) -> "badge"
    isProfileFrame(row, catalog) -> "frame"
    isOwnedEntrance(row, catalog) -> "entrance"
    else -> row.kind
}

/**
 * The profile ring and the live entry are different slots.
 *
 * Buying an entry used to mark it active with kind "frame" (the shop default
 * when kind is blank, and any Entry-category item whose kind was left as
 * frame). [FramesScreen] then wrote that asset into [FrameStore], so the
 * profile avatar wore the entry. This teaches the frame slot from a real
 * frame only, and remembers the active entry for the live entrance player.
 *
 * An activated VIP frame uses that same frame slot, and an activated VIP
 * badge uses the badge slot. Maxlive reads those two slots onto the profile.
 */
internal fun teachWornCosmetics(userId: Long, owned: List<OwnedFrameData>, catalog: FrameCatalogData) {
    if (userId == 0L) return
    FrameStore.noteEntrances(
        owned.asSequence().filter { isOwnedEntrance(it, catalog) }.map { it.assetKey }.asIterable(),
    )
    FrameStore.noteEntrances(
        catalog.items.asSequence().filter { isEntrancePurchase(it, catalog) }.map { it.assetKey }.asIterable(),
    )
    val wearable = ArrayList<String>(8)
    for (row in owned) {
        if (row.assetKey.isEmpty()) continue
        if (isProfileFrame(row, catalog) || isProfileBadge(row, catalog)) wearable.add(row.assetKey)
    }
    for (item in catalog.items) {
        val slot = shopWearSlot(item, catalog)
        if ((slot == "frame" || slot == "badge") && item.assetKey.isNotEmpty()) wearable.add(item.assetKey)
    }
    FrameStore.releaseEntrances(wearable)

    val badge = owned.firstOrNull { it.active && !it.expired && it.kind == "badge" && isProfileBadge(it, catalog) }
        ?: owned.firstOrNull { it.active && !it.expired && isProfileBadge(it, catalog) }
    FrameStore.learnBadge(userId, badge?.assetKey.orEmpty(), badge?.assetMime.orEmpty())

    val entries = owned.filter { it.active && !it.expired && isOwnedEntrance(it, catalog) }
    val activeEntry = entries.firstOrNull { it.kind.equals("entrance", ignoreCase = true) } ?: entries.firstOrNull()
    if (activeEntry == null || activeEntry.assetKey.isEmpty()) {
        FrameStore.setEntranceWear(null)
    } else {
        val item = catalog.items.firstOrNull { it.id == activeEntry.itemId }
        FrameStore.setEntranceWear(
            FrameStore.EntranceWear(
                url = activeEntry.assetKey,
                mime = activeEntry.assetMime.ifEmpty { item?.assetMime.orEmpty() },
                durationMs = item?.durationMs ?: 0,
                soundKey = item?.soundKey.orEmpty(),
                // The room announces kind "entrance" itself. Anything else plays
                // on this device through the same entrance overlay.
                serverAnnounced = activeEntry.kind.equals("entrance", ignoreCase = true),
            ),
        )
    }

    // Kind frame wins when one is active, matching maxlive. Kind vip fills the
    // same ring when that is the activated frame.
    val activeFrame = owned.firstOrNull { it.active && !it.expired && it.kind == "frame" && isProfileFrame(it, catalog) }
        ?: owned.firstOrNull { it.active && !it.expired && isProfileFrame(it, catalog) }
    if (activeFrame != null) {
        FrameStore.learn(userId, activeFrame.assetKey, activeFrame.assetMime)
        return
    }
    val currentUrl = FrameStore.frames.value[userId]?.url.orEmpty()
    val real = owned.filter { isProfileFrame(it, catalog) }
    val currentIsReal = currentUrl.isNotEmpty() && real.any { it.assetKey == currentUrl }
    // The buy parked the real frame because the entry's kind was "frame" too.
    // An entry whose own kind is "entrance" does not take that slot.
    val entryTookFrameSlot = owned.any {
        it.active && !it.expired && it.kind == "frame" && isOwnedEntrance(it, catalog)
    }
    if (entryTookFrameSlot && currentIsReal) return
    if (entryTookFrameSlot && real.size == 1) {
        FrameStore.learn(userId, real[0].assetKey, real[0].assetMime)
        return
    }
    if (currentUrl.isNotEmpty() && FrameStore.isEntranceAsset(currentUrl)) {
        FrameStore.learn(userId, "", "")
        return
    }
    if (!entryTookFrameSlot) FrameStore.learn(userId, "", "")
}
