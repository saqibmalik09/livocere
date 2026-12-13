package app.xani.feature.profile

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.xani.R
import app.xani.core.net.FaceStatusData
import app.xani.core.net.LevelData
import app.xani.core.net.ShelfCategoryData
import app.xani.core.net.StoreShelfData
import app.xani.core.net.Xani
import app.xani.core.net.rememberAccess
import app.xani.feature.social.FrameStore
import app.xani.feature.social.NameBadge
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Own-profile jewel chrome. Kept off [ProfileTokens] so other people's profiles
 * stay the light surface they already are.
 */
internal object MeProfile {
    val Canvas = Color(0xFFFFFFFF)
    val Ink = Color(0xFF1A1A1A)
    val Mute = Color(0xFF8A8A9A)
    val Dim = Color(0xFFB0B0BE)
    val Line = Color(0xFFEDEDF3)
    val Card = Color(0xFFFFFFFF)
    val Gold = Color(0xFFE8C36A)
    val GoldDeep = Color(0xFFC9A227)
    val Cream = Color(0xFFF3E2C5)
    val Ruby = Color(0xFFE23D5C)
    val PinkWash = Color(0xFFFFEAF4)
}

@Composable
internal fun ProfileHeader(
    copy: Copy,
    handle: String,
    snapshot: ProfileSnapshot,
    countryIso: String,
    onVisits: () -> Unit,
    onPickPhoto: () -> Unit,
    onHoldPhoto: () -> Unit,
    onSettings: () -> Unit,
    onEdit: () -> Unit,
    shelf: StoreShelfData,
    onStore: (StoreScope, Boolean) -> Unit,
    onNobel: () -> Unit,
    onCopied: () -> Unit,
    onStats: (ProfileStatsKind) -> Unit,
    onBalance: () -> Unit,
    onIncome: () -> Unit,
    onLive: () -> Unit,
    onRewards: () -> Unit,
    onRoles: () -> Unit,
    onInvite: () -> Unit = {},
    /** Opens account face verification (the old dead "Verified" list row). */
    onFace: () -> Unit = {},
    /** Bumped when returning from the face screen so the Me row re-reads status. */
    faceEpoch: Int = 0,
    onRecharge: () -> Unit = {},
    onWithdraw: () -> Unit = {},
    onHelp: () -> Unit = {},
    onFindFriends: () -> Unit = {},
) {
    val flag = remember(countryIso) { isoFlag(countryIso) }
    // Face status for the Me list row — label flips to "Face verified" once
    // approved; the row always opens the face screen (gear Settings also has it).
    var face by remember { mutableStateOf<FaceStatusData?>(null) }
    LaunchedEffect(faceEpoch) { face = Xani.face.status().value }
    val faceOk = face?.faceVerified == true || face?.status == "verified"
    // Me list: "Face verified" when done; otherwise "Face verification" with
    // the live status (Not verified / Under review / …) as the trailing value.
    val faceTitle = if (faceOk) copy.t(Copy.FaceOkVerified) else copy.t(Copy.FaceTitle)
    // Durable org seats from the live session (access event keeps them fresh).
    val access = rememberAccess()
    val roleTitles = remember(access) {
        access.memberships.map { it.roleTitle }.filter { it.isNotBlank() }.distinct()
    }
    val wornBadges by FrameStore.badges.collectAsState()
    val nobel = nobelCategory(shelf)
    val nobelTitle = nobel?.title?.trim()?.takeIf { it.isNotEmpty() } ?: copy.t(Copy.StoreKindVip)
    Column(
        Modifier
            .fillMaxWidth()
            .background(
                Brush.verticalGradient(
                    0f to MeProfile.PinkWash,
                    0.28f to Color(0xFFFFF6FB),
                    1f to Color.White,
                ),
            )
            .statusBarsPadding(),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(start = rdp(16), end = rdp(12), top = rdp(10))
                .pressable(onClick = onEdit),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            MyAvatar(size = rdp(64), onPick = onPickPhoto, onHold = onHoldPhoto)
            Spacer(Modifier.width(rdp(12)))
            Column(Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                ) {
                    XaniText(
                        snapshot.displayName.ifBlank { handle },
                        Type.LabelBold.copy(lineHeight = 22.sp),
                        color = MeProfile.Ink,
                        fontSizeOverride = 18f,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                }
                Row(
                    modifier = Modifier.padding(top = rdp(4)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                ) {
                    if (flag.isNotEmpty()) XaniText(flag, Type.Label, fontSizeOverride = 14f)
                    GenderChip(snapshot.gender)
                    if (snapshot.verified) ProfileIco.Verified(rdp(14))
                    wornBadges[ProfileStore.currentUserId]?.takeIf { it.url.isNotEmpty() }?.let { b ->
                        NameBadge(b.url, b.mime, rdp(16))
                    }
                }
                CopyableUserId(
                    copy = copy,
                    userId = ProfileStore.currentUserId,
                    compact = true,
                    onCopied = onCopied,
                    modifier = Modifier.padding(top = rdp(4)),
                )
                if (roleTitles.isNotEmpty()) {
                    ProfileRoleChips(
                        titles = roleTitles,
                        onDark = false,
                        onClick = onRoles,
                    )
                }
            }
            ProfileIco.Chevron(MeProfile.Dim, rdp(16))
        }

        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(8), vertical = rdp(14)),
        ) {
            JewelStat(snapshot.friends, copy.t(Copy.ProfileFriends))
            JewelStat(snapshot.following, copy.t(Copy.ProfileFollow)) {
                onStats(ProfileStatsKind.Following)
            }
            JewelStat(snapshot.followers, copy.t(Copy.ProfileFollowers)) {
                onStats(ProfileStatsKind.Followers)
            }
            JewelStat(snapshot.profileViews, copy.t(Copy.ProfileVisitors), onVisits)
        }

        Column(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(14)),
            verticalArrangement = Arrangement.spacedBy(rdp(12)),
        ) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .shadow(rdp(8), RoundedCornerShape(rdp(16)), ambientColor = Color.Black.copy(alpha = 0.08f), spotColor = Color.Black.copy(alpha = 0.12f))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Brush.horizontalGradient(listOf(Color(0xFF5C3D16), Color(0xFF8A5A1A), Color(0xFFC9A227))))
                    .pressable(onClick = { onStore(svipScope(shelf, copy), false) })
                    .padding(horizontal = rdp(14), vertical = rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .size(rdp(36))
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(Color(0x33FFFFFF)),
                    contentAlignment = Alignment.Center,
                ) {
                    ProfileIco.Diamond(MeProfile.Gold, rdp(20))
                }
                Spacer(Modifier.width(rdp(10)))
                Column(Modifier.weight(1f)) {
                    XaniText(nobelTitle, Type.LabelBold, color = Color.White, fontSizeOverride = 15f, maxLines = 1)
                    XaniText(
                        copy.t(Copy.ProfileVipSub),
                        Type.Caption,
                        color = Color.White.copy(alpha = 0.78f),
                        fontSizeOverride = 11f,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(16)))
                        .background(Brush.horizontalGradient(listOf(Color(0xFFF6C453), Color(0xFFE08A14))))
                        .pressable(onClick = { onStore(svipScope(shelf, copy), false) })
                        .padding(horizontal = rdp(14), vertical = rdp(7)),
                ) {
                    XaniText(copy.t(Copy.ProfileActivate), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                }
            }

            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                WalletActionCard(
                    modifier = Modifier.weight(1f),
                    amount = snapshot.coins,
                    action = copy.t(Copy.ProfileRecharge),
                    wash = listOf(Color(0xFFFFF6E0), Color(0xFFFFE7B8)),
                    actionBrush = listOf(Color(0xFFFBBF24), Color(0xFFF59E0B)),
                    onClick = onRecharge,
                ) { ProfileIco.ProfileCoin(rdp(28)) }
                WalletActionCard(
                    modifier = Modifier.weight(1f),
                    amount = snapshot.diamonds,
                    action = copy.t(Copy.BalanceWithdraw),
                    wash = listOf(Color(0xFFF3E8FF), Color(0xFFE9D5FF)),
                    actionBrush = listOf(Color(0xFFC084FC), Color(0xFF7C3AED)),
                    onClick = onWithdraw,
                ) { ProfileIco.ReceiveDiamond(rdp(28)) }
            }

            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(72))
                    .shadow(rdp(6), RoundedCornerShape(rdp(14)), ambientColor = Color.Black.copy(alpha = 0.08f), spotColor = Color.Black.copy(alpha = 0.12f))
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(Brush.horizontalGradient(listOf(Color(0xFF1A1208), Color(0xFF3D2A12), Color(0xFF1A1208))))
                    .pressable(onClick = onInvite),
                contentAlignment = Alignment.Center,
            ) {
                Row(
                    Modifier
                        .align(Alignment.CenterStart)
                        .padding(start = rdp(10)),
                    horizontalArrangement = Arrangement.spacedBy((-6).dp),
                ) {
                    ProfileIco.ProfileCoin(rdp(22))
                    ProfileIco.ProfileCoin(rdp(18))
                }
                Row(
                    Modifier
                        .align(Alignment.CenterEnd)
                        .padding(end = rdp(10)),
                    horizontalArrangement = Arrangement.spacedBy((-6).dp),
                ) {
                    ProfileIco.ProfileCoin(rdp(18))
                    ProfileIco.ProfileCoin(rdp(22))
                }
                XaniText(
                    copy.t(Copy.ProfileInviteBanner),
                    Type.LabelBold,
                    color = MeProfile.Gold,
                    fontSizeOverride = 16f,
                    align = androidx.compose.ui.text.style.TextAlign.Center,
                    modifier = Modifier.padding(horizontal = rdp(56)),
                )
            }

            MeGridCard {
                Row(Modifier.fillMaxWidth()) {
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.RewardsTitle), Brush.verticalGradient(listOf(Color(0xFFFFC44D), Color(0xFFFF9A1F))), onRewards) {
                        ProfileIco.MeCalendar()
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileUserLevel), Brush.verticalGradient(listOf(Color(0xFFFF7EB8), Color(0xFFFF4F9C))), onIncome) {
                        ProfileIco.MeGem()
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileFans), Brush.verticalGradient(listOf(Color(0xFFFF8EC4), Color(0xFFFF5AAA))), onFindFriends) {
                        ProfileIco.MeHeart()
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.StoreMall), Brush.verticalGradient(listOf(Color(0xFF6CB0FF), Color(0xFF3B7CFF))), { onStore(StoreScope.All, false) }) {
                        ProfileIco.MePad()
                    }
                }
                Row(Modifier.fillMaxWidth()) {
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.StoreMyProps), Brush.verticalGradient(listOf(Color(0xFFD4A4FF), Color(0xFFA855F7))), { onStore(StoreScope.All, true) }) {
                        ProfileIco.MePack()
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileShare), Brush.verticalGradient(listOf(Color(0xFF5EEAF6), Color(0xFF22C3E8))), onInvite) {
                        ProfileIco.MeShop()
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileLiveCenter), Brush.verticalGradient(listOf(Color(0xFFE9A4FF), Color(0xFFC084FC))), onLive) {
                        ProfileIco.MeHost()
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.RolesTitle), Brush.verticalGradient(listOf(Color(0xFFFF8EC4), Color(0xFFFF5AAA))), onRoles) {
                        ProfileIco.MeFlag()
                    }
                }
            }

            MeGridCard {
                val pale = Color(0xFFF6E6F0)
                val ink = Color(0xFF5A4E68)
                Row(Modifier.fillMaxWidth()) {
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.StoreKindVip), Brush.linearGradient(listOf(pale, pale)), { onStore(svipScope(shelf, copy), false) }) {
                        ProfileIco.MeMedal(ink)
                    }
                    MeGridIcon(Modifier.weight(1f), nobelTitle, Brush.linearGradient(listOf(pale, pale)), onNobel) {
                        ProfileIco.MeShield(ink)
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.RolesTitle), Brush.linearGradient(listOf(pale, pale)), onRoles) {
                        ProfileIco.MeJoin(ink)
                    }
                    MeGridIcon(Modifier.weight(1f), faceTitle, Brush.linearGradient(listOf(pale, pale)), onFace) {
                        ProfileIco.MeSmile(ink)
                    }
                }
                Row(Modifier.fillMaxWidth()) {
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileHelpCentre), Brush.linearGradient(listOf(pale, pale)), onHelp) {
                        ProfileIco.MeHelp(ink)
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileIncome), Brush.linearGradient(listOf(pale, pale)), onRewards) {
                        ProfileIco.MeHeadset(ink)
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileMedal), Brush.linearGradient(listOf(pale, pale)), { onStore(mallScope(shelf, "badge", copy), false) }) {
                        ProfileIco.MeHex(ink)
                    }
                    MeGridIcon(Modifier.weight(1f), copy.t(Copy.ProfileDrawerSettings), Brush.linearGradient(listOf(pale, pale)), onSettings) {
                        ProfileIco.MeDevice(ink)
                    }
                }
            }
        }
        Spacer(Modifier.height(rdp(16)))
    }
}

@Composable
private fun GenderChip(gender: ProfileGender) {
    val mark = genderMark(gender) ?: return
    val tint = if (mark == "♂") Color(0xFF2563EB) else Color(0xFFEC4899)
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(10)))
            .background(tint.copy(alpha = 0.12f))
            .padding(horizontal = rdp(6), vertical = rdp(2)),
    ) {
        XaniText(mark, Type.LabelBold, color = tint, fontSizeOverride = 11f)
    }
}

@Composable
private fun WalletActionCard(
    modifier: Modifier,
    amount: String,
    action: String,
    wash: List<Color>,
    actionBrush: List<Color>,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Column(
        modifier
            .height(rdp(92))
            .shadow(rdp(8), RoundedCornerShape(rdp(16)), ambientColor = Color.Black.copy(alpha = 0.06f), spotColor = Color.Black.copy(alpha = 0.1f))
            .clip(RoundedCornerShape(rdp(16)))
            .background(Brush.linearGradient(wash))
            .pressable(onClick = onClick)
            .padding(rdp(12)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            icon()
            Spacer(Modifier.weight(1f))
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(Brush.horizontalGradient(actionBrush))
                    .padding(horizontal = rdp(10), vertical = rdp(5)),
            ) {
                XaniText(action, Type.LabelBold, color = Color.White, fontSizeOverride = 11f, maxLines = 1)
            }
        }
        Spacer(Modifier.weight(1f))
        XaniText(amount, Type.LabelBold, color = MeProfile.Ink, fontSizeOverride = 18f)
    }
}

@Composable
private fun MeGridCard(content: @Composable ColumnScope.() -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .shadow(rdp(8), RoundedCornerShape(rdp(18)), ambientColor = Color.Black.copy(alpha = 0.06f), spotColor = Color.Black.copy(alpha = 0.1f))
            .clip(RoundedCornerShape(rdp(18)))
            .background(Color.White)
            .padding(horizontal = rdp(4), vertical = rdp(6)),
        content = content,
    )
}

@Composable
private fun MeGridIcon(
    modifier: Modifier,
    label: String,
    brush: Brush,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Column(
        modifier
            .pressable(onClick = onClick)
            .padding(vertical = rdp(10)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier
                .size(rdp(52))
                .clip(RoundedCornerShape(rdp(16)))
                .background(brush),
            contentAlignment = Alignment.Center,
        ) { icon() }
        XaniText(
            label,
            Type.Caption,
            color = Color(0xFF6B6278),
            fontSizeOverride = 11f,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = rdp(6), start = rdp(2), end = rdp(2)),
        )
    }
}

@Composable
private fun JewelBand(content: @Composable ColumnScope.() -> Unit) {
    val crystal = painterResource(R.drawable.profile_header_crystal)
    val scrim = remember {
        Brush.verticalGradient(
            0f to Color.Black.copy(alpha = 0.20f),
            0.55f to Color.Black.copy(alpha = 0.14f),
            1f to Color.Black.copy(alpha = 0.36f),
        )
    }
    Box(Modifier.fillMaxWidth()) {
        Image(
            painter = crystal,
            contentDescription = null,
            modifier = Modifier.matchParentSize(),
            alignment = Alignment.TopCenter,
            contentScale = ContentScale.Crop,
        )
        Box(
            Modifier
                .matchParentSize()
                .background(scrim),
        )
        Column(
            Modifier
                .fillMaxWidth()
                .statusBarsPadding()
                .padding(top = rdp(32)),
            content = content,
        )
    }
}

@Composable
private fun ActionBannerRow(content: @Composable RowScope.() -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(rdp(10)),
        content = content,
    )
}

@Composable
private fun ActionTile(
    title: String,
    hint: String,
    brush: Brush,
    modifier: Modifier,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        modifier
            .heightIn(min = rdp(86))
            .clip(RoundedCornerShape(rdp(18)))
            .background(brush)
            .pressable(pressedScale = 0.97f, onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(14)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            // Ellipsis, not a hard cut: "Wallet / Coins" is the longest title
            // here and a 360dp phone splits this row in two.
            XaniText(
                title,
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 16f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            XaniText(
                hint,
                Type.Caption,
                color = Color.White.copy(alpha = 0.82f),
                fontSizeOverride = 11f,
                modifier = Modifier.padding(top = rdp(4)),
            )
        }
        icon()
    }
}

@Composable
private fun LinkRow(
    title: String,
    value: String = "",
    chevron: Boolean = true,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .then(if (chevron) Modifier.pressable(onClick = onClick) else Modifier)
            .padding(horizontal = rdp(14), vertical = rdp(13)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(34))
                .clip(RoundedCornerShape(rdp(10)))
                .background(Color.White.copy(alpha = 0.06f)),
            contentAlignment = Alignment.Center,
        ) { icon() }
        Spacer(Modifier.width(rdp(12)))
        XaniText(title, Type.LabelBold, color = MeProfile.Ink, fontSizeOverride = 14f, modifier = Modifier.weight(1f))
        if (value.isNotEmpty()) {
            XaniText(value, Type.LabelBold, color = MeProfile.Mute, fontSizeOverride = 13f)
            Spacer(Modifier.width(rdp(6)))
        }
        if (chevron) ProfileIco.Chevron(MeProfile.Dim, rdp(14))
    }
}

/**
 * One Gifting row: a single gift icon (same well as Medal / Verified), both
 * rung names in the subtitle, tap opens the gifting record.
 */
@Composable
private fun GiftingRow(
    copy: Copy,
    sender: LevelData?,
    receiver: LevelData?,
    onClick: () -> Unit,
) {
    val senderLabel = rungLabel(copy, sender)
    val receiverLabel = rungLabel(copy, receiver)
    val detail = when {
        senderLabel.isEmpty() && receiverLabel.isEmpty() -> copy.t(Copy.GiftRecordNoLevel)
        senderLabel.isEmpty() -> receiverLabel
        receiverLabel.isEmpty() -> senderLabel
        else -> "$senderLabel · $receiverLabel"
    }
    Row(
        Modifier
            .fillMaxWidth()
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(13)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(34))
                .clip(RoundedCornerShape(rdp(10)))
                .background(Color.White.copy(alpha = 0.06f)),
            contentAlignment = Alignment.Center,
        ) {
            // Same gift-box path the profile quick shelf uses for Gifting.
            ProfileIco.Path(
                "M20 12v10H4V12M2 7h20v5H2zM12 22V7m0 0H7.5a2.5 2.5 0 010-5C11 2 12 7 12 7zm0 0h4.5a2.5 2.5 0 000-5C13 2 12 7 12 7z",
                MeProfile.Gold,
                rdp(16),
            )
        }
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            XaniText(
                copy.t(Copy.GiftingTabGifting),
                Type.LabelBold,
                color = MeProfile.Ink,
                fontSizeOverride = 14f,
                maxLines = 1,
            )
            XaniText(
                detail,
                Type.Caption,
                color = MeProfile.Gold,
                fontSizeOverride = 12f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        ProfileIco.Chevron(MeProfile.Dim, rdp(14))
    }
}

private fun rungLabel(copy: Copy, level: LevelData?): String {
    if (level == null) return ""
    return copy.t(Copy.GiftRecordLevelN, "n" to level.slug.ifBlank { level.level.toString() })
}

@Composable
private fun Hairline() {
    Box(Modifier.fillMaxWidth().padding(horizontal = rdp(14)).height(rdp(1)).background(MeProfile.Line))
}

@Composable
private fun RowScope.JewelStat(value: String, label: String, onClick: (() -> Unit)? = null) {
    Column(
        modifier = Modifier
            .weight(1f)
            .then(if (onClick != null) Modifier.pressable(onClick = onClick) else Modifier)
            .padding(vertical = rdp(4)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(value, Type.LabelBold, color = Color(0xFF5C5C6A), fontSizeOverride = 20f, maxLines = 1)
        XaniText(label, Type.Caption, color = MeProfile.Mute, fontSizeOverride = 11f, maxLines = 1)
    }
}

@Composable
private fun BalanceChip(value: String, onClick: () -> Unit, icon: @Composable () -> Unit) {
    Row(
        modifier = Modifier
            .clip(RoundedCornerShape(rdp(16)))
            .background(Color.Black.copy(alpha = 0.28f))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(8), vertical = rdp(4)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(4)),
    ) {
        icon()
        XaniText(value, Type.LabelBold, color = MeProfile.Ink, fontSizeOverride = 12f)
    }
}

@Composable
private fun Hit(modifier: Modifier = Modifier, onClick: () -> Unit, content: @Composable () -> Unit) {
    Box(
        modifier
            .sizeIn(minWidth = 44.dp, minHeight = 44.dp)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { content() }
}

/**
 * The SVIP box on its own: the store opens on the shelf's VIP / SVIP / crown
 * category and stays inside it. The category is matched by the kind the admin
 * set first ([ShelfCategoryData.kind] — the stable identifier), then by the
 * icon or the title ([isVipLabel], the same test the worn-slot code uses),
 * so re-creating the category in the console keeps this working.
 *
 * A shelf with no such category must still keep the user inside an SVIP
 * context: it returns a confined-but-empty SVIP area, never [StoreScope.All].
 * SVIP must never open the whole mall — that is the Mall tile's job.
 */
internal fun svipScope(shelf: StoreShelfData, copy: Copy): StoreScope {
    val cat = shelf.categories.firstOrNull {
        isVipLabel(it.kind) || isVipLabel(it.icon) || isVipLabel(it.title)
    } ?: return StoreScope.confinedArea(copy.t(Copy.StoreKindVip), "vip")
    val title = shelfTitle(copy, cat.kind.ifEmpty { cat.icon }, cat.title)
    return StoreScope(
        categoryId = cat.id,
        title = title.ifBlank { copy.t(Copy.StoreKindVip) },
        icon = cat.icon.ifEmpty { cat.kind.ifEmpty { "vip" } },
        confined = true,
    )
}

internal fun mallScope(shelf: StoreShelfData, kind: String, copy: Copy): StoreScope {
    val want = kind.trim().lowercase().trimEnd('s')
    if (want == "nobel" || want == "noble") {
        val cat = nobelCategory(shelf) ?: return StoreScope.All
        val title = cat.title.trim().ifEmpty { shelfTitle(copy, cat.kind.ifEmpty { cat.icon }, cat.title) }
        return StoreScope(cat.id, title, cat.icon.ifEmpty { cat.kind.ifEmpty { "nobel" } })
    }
    val cat = shelf.categories.firstOrNull { c ->
        val k = c.kind.trim().lowercase().trimEnd('s')
        val ic = c.icon.trim().lowercase().trimEnd('s')
        val t = c.title.trim().lowercase().trimEnd('s')
        k == want || ic == want || t == want ||
            (want == "vip" && (k == "crown" || ic == "crown" || t == "crown")) ||
            (want == "frame" && t.contains("frame")) ||
            (want == "badge" && t.contains("badge"))
    } ?: return StoreScope.All
    val title = shelfTitle(copy, cat.kind.ifEmpty { cat.icon }, cat.title)
    return StoreScope(cat.id, title, cat.icon.ifEmpty { kind })
}

/**
 * The mall category whose title, icon, or kind is Nobel or Noble.
 * Exact "nobel" wins over "noble" when both are on the shelf. There is no
 * slug column — the shelf title is the key the store already stores.
 */
private fun nobelCategory(shelf: StoreShelfData): ShelfCategoryData? {
    var best: ShelfCategoryData? = null
    var bestRank = 3
    for (c in shelf.categories) {
        val rank = nobelRank(c)
        if (rank < bestRank) {
            best = c
            bestRank = rank
            if (rank == 0) break
        }
    }
    return best
}

private fun nobelRank(c: ShelfCategoryData): Int = when {
    nobelToken(c.title) == "nobel" || nobelToken(c.icon) == "nobel" || nobelToken(c.kind) == "nobel" -> 0
    nobelToken(c.title) == "noble" || nobelToken(c.icon) == "noble" || nobelToken(c.kind) == "noble" -> 1
    isNobelName(c.title) || isNobelName(c.icon) || isNobelName(c.kind) -> 2
    else -> 3
}

/** Whole field, or one word of it, is nobel/noble. "nobility" does not match. */
private fun isNobelName(raw: String): Boolean {
    if (nobelToken(raw).let { it == "nobel" || it == "noble" }) return true
    return raw.trim().lowercase().split(Regex("[^a-z0-9]+")).any { part ->
        val w = part.trimEnd('s')
        w == "nobel" || w == "noble"
    }
}

private fun nobelToken(raw: String): String = raw.trim().lowercase().trimEnd('s')

/** ISO-3166 alpha-2 → regional-indicator flag. Empty when the account has none. */
internal fun isoFlag(iso: String): String {
    val code = iso.trim().uppercase()
    if (code.length != 2) return ""
    val a = code[0]
    val b = code[1]
    if (a !in 'A'..'Z' || b !in 'A'..'Z') return ""
    return String(intArrayOf(0x1F1E6 + (a - 'A'), 0x1F1E6 + (b - 'A')), 0, 2)
}

/** Compact gender glyph beside a name. Prefer-not / unset draw nothing. */
internal fun genderMark(gender: ProfileGender): String? = when (gender) {
    ProfileGender.Male -> "♂"
    ProfileGender.Female -> "♀"
    ProfileGender.PreferNot -> null
}

/** Wire gender string → glyph. Unknown / prefer_not → null. */
internal fun genderMark(wire: String): String? = when (wire.trim().lowercase()) {
    "male", "m", "1", "man", "boy" -> "♂"
    "female", "f", "2", "woman", "girl" -> "♀"
    else -> null
}

/**
 * Readable gender badge (tinted disc + glyph). Plain ♂/♀ text was easy to
 * miss on light and dark profile chrome.
 */
@Composable
internal fun GenderBadge(
    gender: String,
    modifier: Modifier = Modifier,
    size: Dp = rdp(22),
    solid: Boolean = false,
) {
    val mark = genderMark(gender) ?: return
    val tint = when (mark) {
        "♂" -> Color(0xFF2563EB)
        else -> Color(0xFFEC4899)
    }
    Box(
        modifier
            .size(size)
            .clip(CircleShape)
            .background(if (solid) tint else tint.copy(alpha = 0.22f))
            .then(
                if (solid) Modifier else Modifier.border(1.dp, tint.copy(alpha = 0.55f), CircleShape),
            ),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(
            mark,
            Type.LabelBold,
            color = if (solid) Color.White else tint,
            fontSizeOverride = (size.value * 0.78f).coerceAtLeast(16f),
        )
    }
}

@Composable
internal fun GenderBadge(
    gender: ProfileGender,
    modifier: Modifier = Modifier,
    size: Dp = rdp(22),
    solid: Boolean = false,
) {
    when (gender) {
        ProfileGender.Male -> GenderBadge("male", modifier, size, solid)
        ProfileGender.Female -> GenderBadge("female", modifier, size, solid)
        ProfileGender.PreferNot -> Unit
    }
}
