package app.xani.feature.roles

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import app.xani.core.isolate.runFeature
import app.xani.core.net.CommissionOverview
import app.xani.core.net.DownlineRevenueData
import app.xani.core.net.DownlineSummaryRow
import app.xani.core.net.RoleRevenueRow
import app.xani.core.net.MembershipData
import app.xani.core.net.MembershipStatus
import app.xani.core.net.RecruitOptionData
import app.xani.core.net.RoleBrief
import app.xani.core.net.SalaryOverview
import app.xani.core.net.SellerMeData
import app.xani.core.net.WorkspaceMembershipData
import app.xani.core.net.Xani
import app.xani.feature.commission.CommissionGate
import app.xani.feature.salary.SalaryGate
import app.xani.feature.profile.ProfileIco
import app.xani.feature.profile.ProfileTokens
import app.xani.feature.profile.compact
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.stroke

/**
 * The portal for one seat: what this role may manage, how many people sit
 * under it per role, and the controls the server says the holder has. Every
 * tile and every number comes from the workspace + downline summary of the
 * membership that was opened — nothing about roles is listed here by name.
 */

/** One role below this seat with the people in it (server counts, by status). */
@Immutable
internal data class RoleCount(val role: RoleBrief, val active: Int, val total: Int)

/** One tile in the Quick Management grid. */
internal data class QuickItem(
    val key: String,
    val label: String,
    val badge: String,
    val glyph: PortalGlyph,
    val tint: Color,
    val wash: Color,
    val onClick: () -> Unit,
)

/**
 * Folds the per-role / per-status summary into one row per role, then adds the
 * roles this seat may recruit but has nobody in yet — so a fresh seat still
 * sees the roles it can build, and a full one sees its real counts.
 */
internal fun roleCounts(summary: List<DownlineSummaryRow>, recruit: List<RecruitOptionData>): List<RoleCount> {
    val byRole = LinkedHashMap<Int, RoleCount>(summary.size + recruit.size)
    for (row in summary) {
        if (row.role.id == 0) continue
        val cur = byRole[row.role.id]
        byRole[row.role.id] = RoleCount(
            role = cur?.role ?: row.role,
            active = (cur?.active ?: 0) + if (row.status == MembershipStatus.ACTIVE) row.count else 0,
            total = (cur?.total ?: 0) + row.count,
        )
    }
    for (opt in recruit) {
        if (opt.role.id != 0 && !byRole.containsKey(opt.role.id)) byRole[opt.role.id] = RoleCount(opt.role, 0, 0)
    }
    return byRole.values.sortedWith(compareByDescending<RoleCount> { it.total }.thenBy { it.role.title })
}

/**
 * Icons for the portal. Drawn with the same VectorCanvas primitives the rest
 * of the app uses (circles, boxes, lines) — Heroicons-style `a` arcs warp
 * here, which is why Path() strings looked crushed.
 */
internal enum class PortalGlyph {
    People, Agency, Live, Coin, Face, Store, Add, Copy, Swap, Leave, Wallet, Trophy, Diamond,
}

@Composable
private fun PortalGlyph.Draw(tint: Color, size: Dp) {
    when (this) {
        PortalGlyph.People -> ProfileIco.People(tint, size)
        PortalGlyph.Agency -> ProfileIco.Roles(tint, size)
        PortalGlyph.Live -> ProfileIco.Live(tint, size)
        PortalGlyph.Coin -> ProfileIco.Coin(tint, size)
        PortalGlyph.Face -> ProfileIco.Face(tint, size)
        PortalGlyph.Store -> ProfileIco.Store(tint, size)
        PortalGlyph.Copy -> VectorCanvas(
            shapes = listOf(
                VShape.Box(8f, 8f, 12f, 12f, 2f, stroke(tint, 1.6f)),
                VShape.Box(4f, 4f, 12f, 12f, 2f, stroke(tint, 1.6f)),
            ),
            viewport = 24f,
            modifier = Modifier.size(size),
        )
        PortalGlyph.Wallet -> ProfileIco.Wallet(tint, size)
        PortalGlyph.Trophy -> ProfileIco.Trophy(tint, size)
        PortalGlyph.Diamond -> ProfileIco.Diamond(tint, size)
        PortalGlyph.Add -> VectorCanvas(
            shapes = listOf(
                VShape.Circle(9f, 8f, 3.2f, stroke(tint, 1.6f)),
                VShape.D("M3.2 20c0-3.4 2.6-5.6 5.8-5.6S14.8 16.6 14.8 20", stroke(tint, 1.6f)),
                VShape.D("M18 8v8M14 12h8", stroke(tint, 1.7f)),
            ),
            viewport = 24f,
            modifier = Modifier.size(size),
        )
        PortalGlyph.Swap -> VectorCanvas(
            shapes = listOf(
                VShape.D("M7 16V4", stroke(tint, 1.7f)),
                VShape.D("M7 4L3.5 8M7 4l3.5 4", stroke(tint, 1.7f)),
                VShape.D("M17 8v12", stroke(tint, 1.7f)),
                VShape.D("M17 20l3.5-4M17 20l-3.5-4", stroke(tint, 1.7f)),
            ),
            viewport = 24f,
            modifier = Modifier.size(size),
        )
        PortalGlyph.Leave -> VectorCanvas(
            shapes = listOf(
                VShape.Box(3f, 4f, 10f, 16f, 1.8f, stroke(tint, 1.6f)),
                VShape.D("M13 12h8", stroke(tint, 1.7f)),
                VShape.D("M18 8l3 4-3 4", stroke(tint, 1.7f)),
            ),
            viewport = 24f,
            modifier = Modifier.size(size),
        )
    }
}

/**
 * Pick a readable glyph from the live role title/slug the server sent — never
 * a hardcoded role list. Unknown names fall through to a small cycle so two
 * neighbouring roles still look different.
 */
private fun glyphForRole(role: RoleBrief, index: Int): PortalGlyph {
    val s = "${role.slug} ${role.title}".lowercase()
    return when {
        "reseller" in s -> PortalGlyph.Store
        "host" in s || "streamer" in s -> PortalGlyph.Live
        "agency" in s || "agent" in s -> PortalGlyph.Agency
        "seller" in s || "coin" in s -> PortalGlyph.Coin
        else -> RoleGlyphs[index % RoleGlyphs.size]
    }
}

private val RoleGlyphs = listOf(PortalGlyph.People, PortalGlyph.Agency, PortalGlyph.Live, PortalGlyph.Coin, PortalGlyph.Face)

/** Tile accents, picked by position so every role reads as its own card. */
private val PortalPalette = listOf(
    Color(0xFF2563EB) to Color(0xFFEAF1FF),
    Color(0xFF7C3AED) to Color(0xFFF1EAFF),
    Color(0xFF16A34A) to Color(0xFFE8F7EE),
    Color(0xFFD97706) to Color(0xFFFDF2E3),
    Color(0xFFDB2777) to Color(0xFFFCE9F2),
    Color(0xFF0D9488) to Color(0xFFE3F5F3),
)

@Composable
internal fun MembershipPortal(
    copy: Copy,
    wm: WorkspaceMembershipData,
    summary: List<DownlineSummaryRow>?,
    revenue: DownlineRevenueData?,
    upline: List<MembershipData>?,
    onOpenRole: (RoleBrief) -> Unit,
    onOpenTree: () -> Unit,
    onAddMember: () -> Unit,
    onShareCode: () -> Unit,
    onSelfAction: (String) -> Unit,
    onAction: (String) -> Unit,
) {
    val m = wm.membership
    val counts = remember(summary, wm) { roleCounts(summary.orEmpty(), wm.recruit) }
    // Money desks belong to the account, not to one seat: one cheap read says
    // whether this person has a seller float at all. Absent → no tile.
    var seller by remember { mutableStateOf<SellerMeData?>(null) }
    LaunchedEffect(Unit) { seller = runFeature(null as SellerMeData?) { Xani.sellers.me().value } }
    // Commission is cached by its gate; the first paint uses whatever it holds,
    // then the gate's own overview (role-gated server-side) fills the numbers.
    var commission by remember { mutableStateOf(CommissionGate.overview.value) }
    LaunchedEffect(Unit) {
        runFeature(Unit) { CommissionGate.load() }
        commission = CommissionGate.overview.value
    }
    val commissionOn = commission?.programs?.isNotEmpty() == true
    var salary by remember { mutableStateOf(SalaryGate.overview.value) }
    LaunchedEffect(Unit) {
        runFeature(Unit) { SalaryGate.load() }
        salary = SalaryGate.overview.value
    }
    val salaryOn = salary?.programs?.isNotEmpty() == true

    val quick = buildList<QuickItem> {
        counts.forEachIndexed { i, rc ->
            add(
                QuickItem(
                    key = "role-${rc.role.id}",
                    label = rc.role.title,
                    badge = if (rc.total > 0) rc.total.toString() else "",
                    glyph = glyphForRole(rc.role, i),
                    tint = PortalPalette[i % PortalPalette.size].first,
                    wash = PortalPalette[i % PortalPalette.size].second,
                    onClick = { onOpenRole(rc.role) },
                ),
            )
        }
        var next = counts.size
        fun tile(key: String, label: String, glyph: PortalGlyph, onClick: () -> Unit) {
            val (tint, wash) = PortalPalette[next % PortalPalette.size]
            next++
            add(QuickItem(key, label, "", glyph, tint, wash, onClick))
        }
        if (m.isActive && wm.recruit.any { it.canAssign }) {
            tile("add", copy.t(Copy.RolesAddMember), PortalGlyph.Add, onAddMember)
        }
        tile("tree", copy.t(Copy.RolesDownline), PortalGlyph.Agency, onOpenTree)
        if (m.referralCode.isNotBlank()) {
            tile("code", copy.t(Copy.RolesCopyCode), PortalGlyph.Copy, onShareCode)
        }
        if (wm.actions.shiftUpline) {
            tile("shift", copy.t(Copy.RolesShiftUpline), PortalGlyph.Swap) { onSelfAction("shift") }
        }
        if (wm.actions.leaveUpline && upline?.isNotEmpty() == true) {
            tile("leave", copy.t(Copy.RolesLeaveUpline), PortalGlyph.Leave) { onSelfAction("leave") }
        }
        if (seller?.isSeller == true) {
            tile("seller_hub", copy.t(Copy.SellerDrawerHub), PortalGlyph.Wallet) { onAction("seller_hub") }
        }
        if (seller?.sellersEnabled == true) {
            tile("coin_sellers", copy.t(Copy.SellerDrawerList), PortalGlyph.Coin) { onAction("coin_sellers") }
        }
        if (commissionOn) {
            tile("commission", copy.t(Copy.CommissionTitle), PortalGlyph.Trophy) { onAction("commission") }
        }
        if (salaryOn) {
            tile("salary", copy.t(Copy.SalaryTitle), PortalGlyph.Diamond) { onAction("salary") }
        }
    }

    LazyColumn(Modifier.fillMaxSize()) {
        item(key = "hero") { PortalHero(copy, wm, counts) }
        item(key = "quick-title") { SectionTitle(copy.t(Copy.RolesQuickManagement)) }
        item(key = "quick") { QuickGrid(quick) }
        item(key = "overview-title") {
            Row(Modifier.fillMaxWidth().padding(end = rdp(16)), verticalAlignment = Alignment.CenterVertically) {
                SectionTitle(copy.t(Copy.RolesOverview), Modifier.weight(1f))
                SmallButton(copy.t(Copy.RolesViewAll), onOpenTree)
            }
        }
        when {
            summary == null -> item(key = "overview-loading") { Loading() }
            counts.isEmpty() -> item(key = "overview-empty") {
                XaniText(
                    copy.t(Copy.RolesDownlineEmpty),
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 13f,
                    align = TextAlign.Center,
                    modifier = Modifier.fillMaxWidth().padding(rdp(24)),
                )
            }
            else -> item(key = "overview") { OverviewGrid(copy, counts, onOpenRole) }
        }
        // Downline revenue: what everyone below this seat earned this month in
        // gifting and live rewards, per role. Only drawn when there is a team
        // and at least one of them earned something.
        val rev = revenue
        val earners = rev?.items?.filter { it.totalDiamonds > 0 }.orEmpty()
        val comm = commission?.takeIf { commissionOn }
        val sal = salary?.takeIf { salaryOn }
        if (earners.isNotEmpty() || comm != null || sal != null) {
            item(key = "revenue-title") { SectionTitle(copy.t(Copy.RolesRevenueTitle)) }
        }
        if (rev != null && earners.isNotEmpty()) {
            item(key = "revenue-total") { RevenueTotal(copy, rev) }
            items(earners, key = { "rev-${it.role.id}" }) { row -> RevenueRoleRow(copy, row) }
        }
        // Commission the downline generates for this seat — only for roles with
        // a program (the server returns none otherwise), so it never shows to a
        // role that does not earn commission.
        if (comm != null) {
            item(key = "commission") { CommissionLine(copy, comm, onOpenCommission = { onAction("commission") }) }
        }
        if (sal != null) {
            item(key = "salary") { SalaryLine(copy, sal, onOpenSalary = { onAction("salary") }) }
        }
        if (upline?.isNotEmpty() == true) {
            item(key = "upline-title") { SectionTitle(copy.t(Copy.RolesUpline)) }
            item(key = "upline") {
                val near = upline.first()
                PortalPersonRow(copy, near)
            }
        }
        item(key = "tail") { Spacer(Modifier.height(rdp(24))) }
    }
}

@Composable
private fun PortalHero(copy: Copy, wm: WorkspaceMembershipData, counts: List<RoleCount>) {
    val m = wm.membership
    val total = counts.sumOf { it.total }
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16))
            .padding(top = rdp(12))
            .clip(RoundedCornerShape(rdp(16)))
            .background(ProfileTokens.AccentSoft)
            .padding(rdp(16)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
            XaniText(
                copy.t(Copy.RolesPortalTitle, "role" to m.role.title),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 18f,
                maxLines = 2,
                modifier = Modifier.weight(1f),
            )
            StatusPill(memberStatusLabel(copy, m.status), memberStatusColor(m.status))
        }
        if (m.referralCode.isNotBlank()) {
            XaniText(
                "${copy.t(Copy.RolesYourCode)} ${m.referralCode}",
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 12f,
                modifier = Modifier.padding(top = rdp(4)),
            )
        }
        Row(Modifier.fillMaxWidth().padding(top = rdp(12)), horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
            HeroStat(Modifier.weight(1f), total.toString(), copy.t(Copy.RolesTotalMembers))
            HeroStat(Modifier.weight(1f), m.directChildren.toString(), copy.t(Copy.RolesDirect))
            HeroStat(Modifier.weight(1f), counts.size.toString(), copy.t(Copy.RolesTabMine))
        }
    }
}

@Composable
private fun HeroStat(modifier: Modifier, value: String, label: String) {
    Column(
        modifier
            .clip(RoundedCornerShape(rdp(12)))
            .background(Color.White)
            .padding(vertical = rdp(10), horizontal = rdp(8)),
    ) {
        XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 18f, maxLines = 1)
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f, maxLines = 1)
    }
}

@Composable
private fun QuickGrid(items: List<QuickItem>) {
    Column(Modifier.fillMaxWidth().padding(horizontal = rdp(16))) {
        items.chunked(3).forEach { row ->
            Row(Modifier.fillMaxWidth().padding(bottom = rdp(10)), horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
                row.forEach { tile -> QuickTile(Modifier.weight(1f), tile) }
                // Keeps a short last row on the same 3-column rhythm.
                repeat(3 - row.size) { Spacer(Modifier.weight(1f)) }
            }
        }
    }
}

@Composable
private fun QuickTile(modifier: Modifier, item: QuickItem) {
    Column(
        modifier
            .clip(RoundedCornerShape(rdp(14)))
            .background(Color.White)
            .pressable(onClick = item.onClick)
            .padding(vertical = rdp(12), horizontal = rdp(8)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(contentAlignment = Alignment.Center) {
            Box(
                Modifier.size(rdp(42)).clip(RoundedCornerShape(rdp(12))).background(item.wash),
                contentAlignment = Alignment.Center,
            ) {
                item.glyph.Draw(item.tint, rdp(20))
            }
            if (item.badge.isNotEmpty()) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .clip(RoundedCornerShape(rdp(8)))
                        .background(item.tint)
                        .padding(horizontal = rdp(5), vertical = rdp(1)),
                ) {
                    XaniText(item.badge, Type.LabelBold, color = Color.White, fontSizeOverride = 10f, maxLines = 1)
                }
            }
        }
        XaniText(
            item.label,
            Type.Caption,
            color = ProfileTokens.Text,
            fontSizeOverride = 11f,
            maxLines = 2,
            align = TextAlign.Center,
            modifier = Modifier.fillMaxWidth().padding(top = rdp(6)),
        )
    }
}

@Composable
private fun OverviewGrid(copy: Copy, counts: List<RoleCount>, onOpenRole: (RoleBrief) -> Unit) {
    Column(Modifier.fillMaxWidth().padding(horizontal = rdp(16))) {
        counts.chunked(2).forEachIndexed { rowIndex, row ->
            Row(Modifier.fillMaxWidth().padding(bottom = rdp(10)), horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
                row.forEachIndexed { i, rc ->
                    val idx = rowIndex * 2 + i
                    val accent = PortalPalette[idx % PortalPalette.size]
                    StatCard(Modifier.weight(1f), copy, rc, accent, glyphForRole(rc.role, idx)) { onOpenRole(rc.role) }
                }
                if (row.size == 1) Spacer(Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun StatCard(
    modifier: Modifier,
    copy: Copy,
    rc: RoleCount,
    accent: Pair<Color, Color>,
    glyph: PortalGlyph,
    onClick: () -> Unit,
) {
    Row(
        modifier
            .clip(RoundedCornerShape(rdp(14)))
            .background(Color.White)
            .pressable(onClick = onClick)
            .padding(rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(rdp(36)).clip(RoundedCornerShape(rdp(10))).background(accent.second),
            contentAlignment = Alignment.Center,
        ) {
            glyph.Draw(accent.first, rdp(18))
        }
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            XaniText(rc.total.toString(), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 18f, maxLines = 1)
            XaniText(rc.role.title, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f, maxLines = 1)
            if (rc.active != rc.total) {
                XaniText(
                    "${rc.active} ${copy.t(Copy.RolesStatusActive)}",
                    Type.Caption,
                    color = ProfileTokens.Ok,
                    fontSizeOverride = 10f,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun PortalPersonRow(copy: Copy, p: MembershipData) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16))
            .clip(RoundedCornerShape(rdp(14)))
            .background(Color.White)
            .padding(rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        PersonAvatar(p.userId, p.displayName, p.avatarUrl, rdp(38))
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            XaniText(p.displayName, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, maxLines = 1)
            XaniText(
                "${p.role.title} · @${p.username}",
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 12f,
                maxLines = 1,
            )
        }
        StatusPill(memberStatusLabel(copy, p.status), memberStatusColor(p.status))
    }
}

// ─── downline revenue ──────────────────────────────────────────────────────

@Composable
private fun RevenueTotal(copy: Copy, rev: DownlineRevenueData) {
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16))
            .clip(RoundedCornerShape(rdp(14)))
            .background(Color.White)
            .padding(rdp(14)),
    ) {
        XaniText(copy.t(Copy.RolesRevenueThisMonth), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f)
        Row(Modifier.fillMaxWidth().padding(top = rdp(10)), horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
            RevenueMetric(Modifier.weight(1f), compact(rev.totalGiftDiamonds), copy.t(Copy.RolesGifting), Color(0xFFDB2777))
            RevenueMetric(Modifier.weight(1f), compact(rev.totalRewardDiamonds), copy.t(Copy.RolesLiveReward), Color(0xFF16A34A))
            RevenueMetric(Modifier.weight(1f), compact(rev.totalDiamonds), copy.t(Copy.RolesRevenueTotal), ProfileTokens.Accent)
        }
    }
}

@Composable
private fun RevenueMetric(modifier: Modifier, value: String, label: String, tint: Color) {
    Column(modifier) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(3))) {
            ProfileIco.Diamond(tint, rdp(13))
            XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f, maxLines = 1)
        }
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 10f, maxLines = 1)
    }
}

@Composable
private fun RevenueRoleRow(copy: Copy, row: RoleRevenueRow) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16), vertical = rdp(4))
            .clip(RoundedCornerShape(rdp(12)))
            .background(Color.White)
            .padding(horizontal = rdp(12), vertical = rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText(row.role.title, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1, modifier = Modifier.weight(1f))
        RevenuePill(copy.t(Copy.RolesGifting), compact(row.giftDiamonds), Color(0xFFDB2777))
        Spacer(Modifier.width(rdp(8)))
        RevenuePill(copy.t(Copy.RolesLiveReward), compact(row.rewardDiamonds), Color(0xFF16A34A))
    }
}

@Composable
private fun RevenuePill(label: String, value: String, tint: Color) {
    Column(horizontalAlignment = Alignment.End) {
        XaniText(value, Type.LabelBold, color = tint, fontSizeOverride = 13f, maxLines = 1)
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 9f, maxLines = 1)
    }
}

@Composable
private fun CommissionLine(copy: Copy, overview: CommissionOverview, onOpenCommission: () -> Unit) {
    val base = overview.programs.sumOf { it.baseDiamonds }
    val earned = overview.programs.sumOf { it.estimateDiamonds }
    val claimable = overview.programs.sumOf { it.claimableSum }
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16))
            .padding(top = rdp(4))
            .clip(RoundedCornerShape(rdp(14)))
            .background(ProfileTokens.AccentSoft)
            .pressable(onClick = onOpenCommission)
            .padding(rdp(14)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(rdp(36)).clip(RoundedCornerShape(rdp(10))).background(Color.White),
            contentAlignment = Alignment.Center,
        ) {
            ProfileIco.Trophy(ProfileTokens.Accent, rdp(18))
        }
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            XaniText(copy.t(Copy.RolesCommissionDownline), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
            XaniText(
                copy.t(Copy.RolesCommissionBase, "n" to compact(base)),
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 11f,
                maxLines = 1,
            )
        }
        Column(horizontalAlignment = Alignment.End) {
            XaniText(compact(earned), Type.LabelBold, color = ProfileTokens.Accent, fontSizeOverride = 16f, maxLines = 1)
            if (claimable > 0) {
                XaniText(
                    copy.t(Copy.RolesCommissionClaimable, "n" to compact(claimable)),
                    Type.Caption,
                    color = ProfileTokens.Ok,
                    fontSizeOverride = 10f,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun SalaryLine(copy: Copy, overview: SalaryOverview, onOpenSalary: () -> Unit) {
    val amount = overview.programs.sumOf { it.amount }
    val active = overview.programs.sumOf { it.activeCount }
    val claimable = overview.programs.sumOf { it.claimableSum }
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16))
            .padding(top = rdp(4))
            .clip(RoundedCornerShape(rdp(14)))
            .background(ProfileTokens.AccentSoft)
            .pressable(onClick = onOpenSalary)
            .padding(rdp(14)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(rdp(36)).clip(RoundedCornerShape(rdp(10))).background(Color.White),
            contentAlignment = Alignment.Center,
        ) {
            ProfileIco.Diamond(ProfileTokens.Accent, rdp(18))
        }
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            XaniText(copy.t(Copy.RolesSalaryDownline), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
            XaniText(
                copy.t(Copy.RolesSalaryBase, "n" to compact(active.toLong())),
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 11f,
                maxLines = 1,
            )
        }
        Column(horizontalAlignment = Alignment.End) {
            XaniText(compact(amount), Type.LabelBold, color = ProfileTokens.Accent, fontSizeOverride = 16f, maxLines = 1)
            if (claimable > 0) {
                XaniText(
                    copy.t(Copy.RolesSalaryClaimable, "n" to compact(claimable)),
                    Type.Caption,
                    color = ProfileTokens.Ok,
                    fontSizeOverride = 10f,
                    maxLines = 1,
                )
            }
        }
    }
}
