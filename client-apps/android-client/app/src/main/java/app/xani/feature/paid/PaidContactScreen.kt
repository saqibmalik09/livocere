package app.xani.feature.paid

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.net.LiveFeed
import app.xani.core.net.PaidCharge
import app.xani.core.net.PaidOverview
import app.xani.core.net.PaidPeerDay
import app.xani.core.net.PaidRates
import app.xani.core.net.PaidRule
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileIco
import app.xani.feature.profile.ProfileTokens
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.LightField
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch
import java.text.DateFormat
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Date
import java.util.UUID

/**
 * Paid chat & calls, for the user: the policy that applies to them (what they
 * pay, what they earn, whether their role is exempt, the promo left), their
 * own price card when the console allows it, the earnings record by day and
 * by chat ("received from @x on <date>"), what is claimable and the claim.
 *
 * Everything shown is the server's; a `paid_charge` frame refreshes the card
 * so a message paid while this screen is open moves the totals at once.
 */
@Composable
internal fun PaidContactScreen(copy: Copy, onBack: () -> Unit) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    var me by remember { mutableStateOf<PaidOverview?>(PaidContactGate.overview.value) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var meKey by remember { mutableIntStateOf(0) }
    var detail by remember { mutableStateOf<PaidPeerDay?>(null) }

    LaunchedEffect(meKey) {
        loading = true
        val got = PaidContactGate.load(force = true)
        if (got != null) { me = got; error = "" } else if (me == null) error = copy.t(Copy.PaidLoadFailed)
        loading = false
    }
    // Live: any charge on my chats moves the totals here without a pull.
    LaunchedEffect(Unit) { LiveFeed.paid.collect { meKey++ } }

    val open = detail
    if (open != null) {
        PaidPeerDayDetail(copy, open, me?.creditCurrency.orEmpty(), onBack = { detail = null })
        return
    }
    BackHandler(onBack = onBack)

    Box(Modifier.fillMaxSize().background(ProfileTokens.Bg)) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(20), vertical = rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(rdp(32)).clip(CircleShape).background(ProfileTokens.Bg2).pressable(onClick = onBack),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(ProfileTokens.Text, rdp(18)) }
                Spacer(Modifier.width(rdp(12)))
                XaniText(copy.t(Copy.PaidTitle), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 18f, modifier = Modifier.weight(1f))
                if (loading) Spinner(rdp(18), ProfileTokens.Accent)
            }

            val m = me
            if (error.isNotEmpty() && m == null) PaidBanner(error, danger = true)
            if (m != null) {
                val tabs = buildList {
                    add(copy.t(Copy.PaidTabOverview))
                    if (m.canSetOwn) add(copy.t(Copy.PaidTabMyRates))
                    add(copy.t(Copy.PaidTabHistory))
                }
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
                    horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                ) {
                    tabs.forEachIndexed { i, label -> PaidTab(label, tab == i) { tab = i } }
                }
                val historyTab = if (m.canSetOwn) 2 else 1
                when {
                    tab == 0 -> PaidOverviewTab(copy, m, onClaimed = { meKey++ }, onOpen = { detail = it })
                    m.canSetOwn && tab == 1 -> PaidMyRatesTab(copy, m, onSaved = { meKey++ })
                    tab == historyTab -> PaidHistoryTab(copy, m)
                    else -> PaidOverviewTab(copy, m, onClaimed = { meKey++ }, onOpen = { detail = it })
                }
            }
        }
    }
}

@Composable
private fun PaidTab(label: String, active: Boolean, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(rdp(12))).background(if (active) ProfileTokens.Text else ProfileTokens.Bg2)
            .pressable(onClick = onClick).padding(horizontal = rdp(14), vertical = rdp(9)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (active) Color.White else ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
    }
}

@Composable
private fun PaidBanner(text: String, danger: Boolean = false, onClick: (() -> Unit)? = null) {
    var mod = Modifier.fillMaxWidth().padding(horizontal = rdp(16)).padding(bottom = rdp(8))
        .clip(RoundedCornerShape(rdp(12)))
        .background(if (danger) ProfileTokens.DangerSoft else ProfileTokens.Ok.copy(alpha = 0.10f))
    if (onClick != null) mod = mod.pressable(onClick = onClick)
    Box(mod.padding(rdp(12))) {
        XaniText(text, Type.Caption, color = if (danger) ProfileTokens.Danger else ProfileTokens.Ok, fontSizeOverride = 12f)
    }
}

@Composable
private fun PaidCard(content: @Composable () -> Unit) {
    Column(
        Modifier.padding(horizontal = rdp(16)).fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
    ) { content() }
}

@Composable
private fun StatRow(label: String, value: String, tint: Color = ProfileTokens.Text) {
    Row(Modifier.fillMaxWidth().padding(vertical = rdp(4)), verticalAlignment = Alignment.CenterVertically) {
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.weight(1f))
        XaniText(value, Type.LabelBold, color = tint, fontSizeOverride = 13f)
    }
}

private val Ranges = listOf("today" to Copy.PaidRangeToday, "week" to Copy.PaidRangeWeek, "month" to Copy.PaidRangeMonth, "all" to Copy.PaidRangeAll)

private fun unitLabel(copy: Copy, unit: String) = copy.t(
    when (unit) {
        "conversation" -> Copy.PaidUnitConversation
        "call" -> Copy.PaidUnitCall
        "minute" -> Copy.PaidUnitMinute
        else -> Copy.PaidUnitMessage
    },
)

/** "💬 5 coins/message · 📞 3 coins/min" for a card; "" when every channel is free. */
private fun ratesText(copy: Copy, r: PaidRates, currency: String): String {
    val out = ArrayList<String>(3)
    if (r.messagePrice > 0L) out += "💬 ${r.messagePrice} $currency/${unitLabel(copy, r.messageUnit)}"
    if (r.audioPrice > 0L) out += "📞 ${r.audioPrice} $currency/${unitLabel(copy, r.audioUnit)}"
    if (r.videoPrice > 0L) out += "📹 ${r.videoPrice} $currency/${unitLabel(copy, r.videoUnit)}"
    return out.joinToString(" · ")
}

private fun whenText(ms: Long): String =
    if (ms <= 0L) "" else DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT).format(Date(ms))

private fun dayText(day: String): String =
    runCatching { LocalDate.parse(day).format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM)) }.getOrDefault(day)

// ─── overview ────────────────────────────────────────────────────────────────

@Composable
private fun PaidOverviewTab(copy: Copy, m: PaidOverview, onClaimed: () -> Unit, onOpen: (PaidPeerDay) -> Unit) {
    val scope = rememberCoroutineScope()
    var range by rememberSaveable { mutableStateOf("today") }
    var groups by remember { mutableStateOf<List<PaidPeerDay>>(emptyList()) }
    var groupsLoading by remember { mutableStateOf(false) }
    var claiming by remember { mutableStateOf(false) }
    var claimMsg by remember { mutableStateOf("") }
    var claimErr by remember { mutableStateOf("") }
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }

    LaunchedEffect(range, m.summary) {
        groupsLoading = true
        Xani.paid.byPeer(range).value?.let { groups = it }
        groupsLoading = false
    }

    fun claim() {
        if (claiming) return
        claiming = true
        claimErr = ""
        scope.launch {
            val r = Xani.paid.claim(clientId)
            claiming = false
            val got = r.value
            if (got != null) {
                clientId = UUID.randomUUID().toString()
                claimMsg = copy.t(
                    Copy.PaidClaimed,
                    "n" to "${got.amount} ${got.currency}",
                    "before" to got.balanceBefore.toString(),
                    "after" to got.balanceAfter.toString(),
                )
                onClaimed()
            } else {
                claimErr = r.message
            }
        }
    }

    val s = m.summary
    val earned = when (range) {
        "today" -> s.earnedToday
        "week" -> s.earnedWeek
        "month" -> s.earnedMonth
        else -> s.earnedAll
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (!m.enabled) {
            item { PaidBanner(copy.t(Copy.PaidOff), danger = true) }
        }
        if (m.isFreeRole) {
            item { PaidBanner(copy.t(Copy.PaidFreeRole)) }
        }
        if (claimMsg.isNotEmpty()) item { PaidBanner(claimMsg, onClick = { claimMsg = "" }) }
        if (claimErr.isNotEmpty()) item { PaidBanner(claimErr, danger = true, onClick = { claimErr = "" }) }

        // Claimable: the money waiting, one tap to add it to the wallet.
        if (m.claimRequired && (s.claimableSum > 0L || s.claimableCount > 0L)) {
            item {
                Column(
                    Modifier.padding(horizontal = rdp(16)).fillMaxWidth()
                        .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Accent.copy(alpha = 0.10f)).padding(rdp(16)),
                ) {
                    XaniText(copy.t(Copy.PaidClaimable), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                    Spacer(Modifier.height(rdp(4)))
                    XaniText("${s.claimableSum} ${m.creditCurrency}", Type.H2, color = ProfileTokens.Text, fontSizeOverride = 26f)
                    XaniText(copy.t(Copy.PaidClaimableCount, "n" to s.claimableCount.toString()), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                    if (m.claimExpiryDays > 0) {
                        XaniText(copy.t(Copy.PaidClaimExpiry, "n" to m.claimExpiryDays.toString()), Type.Micro, color = ProfileTokens.Danger, fontSizeOverride = 10f)
                    }
                    Spacer(Modifier.height(rdp(12)))
                    Box(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Accent)
                            .pressable(enabled = !claiming, onClick = ::claim).padding(vertical = rdp(13)),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (claiming) Spinner(rdp(18), Color.White)
                        else XaniText(copy.t(Copy.PaidClaimBtn), Type.LabelBold, color = Color.White, fontSizeOverride = 15f)
                    }
                }
                Spacer(Modifier.height(rdp(12)))
            }
        }

        // Earnings by range.
        item {
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                Ranges.forEach { (key, label) -> PaidTab(copy.t(label), range == key) { range = key } }
            }
            PaidCard {
                XaniText(copy.t(Copy.PaidEarned), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                Spacer(Modifier.height(rdp(4)))
                XaniText("$earned ${m.creditCurrency}", Type.H2, color = ProfileTokens.Ok, fontSizeOverride = 26f)
                Spacer(Modifier.height(rdp(8)))
                StatRow(copy.t(Copy.PaidClaimedTotal), "${s.claimedTotal} ${m.creditCurrency}")
                StatRow(copy.t(Copy.PaidDirectTotal), "${s.paidTotal} ${m.creditCurrency}")
                if (s.expiredTotal > 0L) StatRow(copy.t(Copy.PaidExpiredTotal), "${s.expiredTotal} ${m.creditCurrency}", ProfileTokens.Danger)
                StatRow(copy.t(Copy.PaidSpentToday), "${s.spentToday} ${m.debitCurrency}")
                StatRow(copy.t(Copy.PaidSpentAll), "${s.spentAll} ${m.debitCurrency}")
                if (s.promoUnitsAll > 0L) StatRow(copy.t(Copy.PaidPromoUsed), s.promoUnitsAll.toString())
            }
            Spacer(Modifier.height(rdp(12)))
        }

        // Policy: promo left, my own card, the rules that touch me, fee, payout.
        item {
            PaidCard {
                XaniText(copy.t(Copy.PaidPolicy), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                Spacer(Modifier.height(rdp(6)))
                m.promo?.let { p ->
                    val period = copy.t(
                        when (p.period) {
                            "week" -> Copy.PaidPromoWeek
                            "month" -> Copy.PaidPromoMonth
                            else -> Copy.PaidPromoDay
                        },
                    )
                    PolicyLine("🎁", copy.t(Copy.PaidPromoLeft, "m" to p.messagesLeft.toString(), "n" to p.minutesLeft.toString(), "period" to period), ProfileTokens.Ok)
                }
                m.ownRates?.let { r ->
                    val t = ratesText(copy, r, m.debitCurrency)
                    if (t.isNotEmpty()) PolicyLine("⭐", copy.t(Copy.PaidOwnRatesLine, "rates" to t), ProfileTokens.Accent)
                }
                m.rules.forEach { rule -> RuleLine(copy, rule, m.debitCurrency) }
                if (m.rules.isEmpty() && m.ownRates == null && !m.isFreeRole) {
                    PolicyLine("ℹ️", copy.t(Copy.PaidNoRules), ProfileTokens.Sub)
                }
                if (m.feeText.isNotEmpty()) PolicyLine("✂️", copy.t(Copy.PaidFeeLine, "fee" to m.feeText), ProfileTokens.Sub)
                PolicyLine(
                    "💰",
                    copy.t(if (m.claimRequired) Copy.PaidPayoutClaim else Copy.PaidPayoutDirect, "cur" to m.creditCurrency),
                    ProfileTokens.Sub,
                )
            }
            Spacer(Modifier.height(rdp(16)))
        }

        // "Received from @x on <date>" for the range.
        item {
            Row(Modifier.fillMaxWidth().padding(horizontal = rdp(20)), verticalAlignment = Alignment.CenterVertically) {
                XaniText(copy.t(Copy.PaidReceivedFrom), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.weight(1f))
                if (groupsLoading) Spinner(rdp(14), ProfileTokens.Accent)
            }
            Spacer(Modifier.height(rdp(8)))
        }
        if (groups.isEmpty()) {
            item {
                if (!groupsLoading) {
                    XaniText(copy.t(Copy.PaidEmpty), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.padding(horizontal = rdp(20)))
                }
            }
        } else {
            items(groups, key = { "${it.conversationId}-${it.day}" }) { g -> PeerDayRow(copy, g, m.creditCurrency) { onOpen(g) } }
        }
    }
}

@Composable
private fun PolicyLine(emoji: String, text: String, tint: Color) {
    Row(Modifier.fillMaxWidth().padding(vertical = rdp(3)), verticalAlignment = Alignment.Top) {
        XaniText(emoji, Type.Caption, fontSizeOverride = 12f)
        Spacer(Modifier.width(rdp(8)))
        XaniText(text, Type.Caption, color = tint, fontSizeOverride = 12f, modifier = Modifier.weight(1f))
    }
}

@Composable
private fun RuleLine(copy: Copy, rule: PaidRule, currency: String) {
    val t = ratesText(copy, rule.rates, currency)
    if (t.isEmpty()) return
    val who = when (rule.direction) {
        "pay" -> copy.t(Copy.PaidRulePay, "to" to rule.toRoles.joinToString(", ") { it.title }.ifEmpty { copy.t(Copy.PaidAnyone) })
        "earn" -> copy.t(Copy.PaidRuleEarn, "from" to rule.fromRoles.joinToString(", ") { it.title }.ifEmpty { copy.t(Copy.PaidAnyone) })
        else -> copy.t(Copy.PaidRuleBoth)
    }
    PolicyLine(if (rule.direction == "earn") "📥" else "📤", "${rule.label.ifEmpty { who }}: $who · $t", ProfileTokens.Text)
}

@Composable
private fun PeerDayRow(copy: Copy, g: PaidPeerDay, currency: String, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().pressable(onClick = onClick).padding(horizontal = rdp(16), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        PersonAvatar(g.peerId, g.peerFullName.ifEmpty { g.peerUsername }, g.peerAvatarUrl, rdp(40))
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            XaniText(copy.t(Copy.PaidFromOn, "name" to "@${g.peerUsername}", "date" to dayText(g.day)), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val bits = ArrayList<String>(3)
            bits += copy.t(Copy.PaidUnits, "n" to g.count.toString())
            if (g.claimable > 0L) bits += copy.t(Copy.PaidClaimableShort, "n" to g.claimable.toString())
            XaniText(bits.joinToString(" · "), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        XaniText("+${g.net} $currency", Type.LabelBold, color = ProfileTokens.Ok, fontSizeOverride = 13f)
    }
}

// ─── one chat, one day ───────────────────────────────────────────────────────

@Composable
private fun PaidPeerDayDetail(copy: Copy, g: PaidPeerDay, currency: String, onBack: () -> Unit) {
    val rows = remember { mutableStateListOf<PaidCharge>() }
    var loading by remember { mutableStateOf(true) }
    LaunchedEffect(g.conversationId, g.day) {
        loading = true
        val got = Xani.paid.history(side = "earned", range = "all", conversationId = g.conversationId, limit = 100).value.orEmpty()
        rows.clear()
        // The group was built in the phone's zone, so the same local day matches.
        rows.addAll(got.filter { localDay(it.createdAtMs) == g.day })
        if (rows.isEmpty()) rows.addAll(got)
        loading = false
    }
    BackHandler(onBack = onBack)
    Box(Modifier.fillMaxSize().background(ProfileTokens.Bg)) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            Row(Modifier.fillMaxWidth().padding(horizontal = rdp(20), vertical = rdp(14)), verticalAlignment = Alignment.CenterVertically) {
                Box(
                    Modifier.size(rdp(32)).clip(CircleShape).background(ProfileTokens.Bg2).pressable(onClick = onBack),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(ProfileTokens.Text, rdp(18)) }
                Spacer(Modifier.width(rdp(12)))
                Column(Modifier.weight(1f)) {
                    XaniText(copy.t(Copy.PaidFromOn, "name" to "@${g.peerUsername}", "date" to dayText(g.day)), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 16f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    XaniText("+${g.net} $currency · ${copy.t(Copy.PaidUnits, "n" to g.count.toString())}", Type.Caption, color = ProfileTokens.Ok, fontSizeOverride = 12f)
                }
                if (loading) Spinner(rdp(18), ProfileTokens.Accent)
            }
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
                items(rows, key = { it.id }) { c -> ChargeRow(copy, c, earned = true) }
                if (rows.isEmpty() && !loading) {
                    item { XaniText(copy.t(Copy.PaidEmpty), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.padding(rdp(20))) }
                }
            }
        }
    }
}

private fun localDay(ms: Long): String =
    if (ms <= 0L) "" else java.time.Instant.ofEpochMilli(ms).atZone(java.time.ZoneId.systemDefault()).toLocalDate().toString()

@Composable
private fun ChargeRow(copy: Copy, c: PaidCharge, earned: Boolean) {
    val what = when (c.channel) {
        "audio" -> if (c.unit == "minute") copy.t(Copy.PaidChargeAudioMin, "n" to c.minute.toString()) else copy.t(Copy.PaidChargeAudio)
        "video" -> if (c.unit == "minute") copy.t(Copy.PaidChargeVideoMin, "n" to c.minute.toString()) else copy.t(Copy.PaidChargeVideo)
        else -> if (c.unit == "conversation") copy.t(Copy.PaidChargeUnlock) else copy.t(Copy.PaidChargeMessage)
    }
    val amount = if (earned) "+${c.net} ${c.creditCurrency}" else "-${c.amount} ${c.debitCurrency}"
    val statusKey = when (c.status) {
        "claimable" -> Copy.PaidStatusClaimable
        "claimed" -> Copy.PaidStatusClaimed
        "expired" -> Copy.PaidStatusExpired
        else -> Copy.PaidStatusPaid
    }
    Row(Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(8)), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            XaniText(
                if (c.promo) "$what · ${copy.t(Copy.PaidPromoTag)}" else what,
                Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            val peer = if (c.peerUsername.isNotEmpty()) "@${c.peerUsername} · " else ""
            XaniText("$peer${whenText(c.createdAtMs)} · ${copy.t(statusKey)}", Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val before = c.balanceBefore
            val after = c.balanceAfter
            if (earned && before != null && after != null) {
                XaniText(copy.t(Copy.PaidBeforeAfter, "before" to before.toString(), "after" to after.toString()), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
            }
        }
        XaniText(
            if (c.promo && !earned) copy.t(Copy.PaidFree) else amount,
            Type.LabelBold, color = if (earned) ProfileTokens.Ok else ProfileTokens.Danger, fontSizeOverride = 13f,
        )
    }
}

// ─── my rates ────────────────────────────────────────────────────────────────

@Composable
private fun PaidMyRatesTab(copy: Copy, m: PaidOverview, onSaved: () -> Unit) {
    val scope = rememberCoroutineScope()
    val own = m.ownRates ?: PaidRates.Empty
    var msgPrice by rememberSaveable { mutableStateOf(own.messagePrice.takeIf { it > 0 }?.toString().orEmpty()) }
    var msgUnit by rememberSaveable { mutableStateOf(own.messageUnit) }
    var audioPrice by rememberSaveable { mutableStateOf(own.audioPrice.takeIf { it > 0 }?.toString().orEmpty()) }
    var audioUnit by rememberSaveable { mutableStateOf(own.audioUnit) }
    var videoPrice by rememberSaveable { mutableStateOf(own.videoPrice.takeIf { it > 0 }?.toString().orEmpty()) }
    var videoUnit by rememberSaveable { mutableStateOf(own.videoUnit) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    var okMsg by remember { mutableStateOf("") }

    fun save() {
        if (busy) return
        busy = true
        error = ""
        okMsg = ""
        scope.launch {
            val r = Xani.paid.setRates(
                PaidRates(
                    messagePrice = msgPrice.toLongOrNull() ?: 0L, messageUnit = msgUnit,
                    audioPrice = audioPrice.toLongOrNull() ?: 0L, audioUnit = audioUnit,
                    videoPrice = videoPrice.toLongOrNull() ?: 0L, videoUnit = videoUnit,
                ),
            )
            busy = false
            if (r.ok) { okMsg = copy.t(Copy.PaidRatesSaved); onSaved() } else error = r.message
        }
    }

    fun clear() {
        if (busy) return
        busy = true
        error = ""
        scope.launch {
            val r = Xani.paid.clearRates()
            busy = false
            if (r.ok) {
                msgPrice = ""; audioPrice = ""; videoPrice = ""
                okMsg = copy.t(Copy.PaidRatesCleared)
                onSaved()
            } else error = r.message
        }
    }

    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(32))) {
        XaniText(copy.t(Copy.PaidMyRatesHint, "cur" to m.debitCurrency), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(10)))
        if (m.userRateMax > 0L) {
            XaniText(copy.t(Copy.PaidRateMax, "n" to m.userRateMax.toString()), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(10)))
        }
        if (okMsg.isNotEmpty()) PaidBanner(okMsg, onClick = { okMsg = "" })

        RateField(copy, "💬 " + copy.t(Copy.PaidChannelMessage), msgPrice, { msgPrice = it }, msgUnit, listOf("message" to Copy.PaidUnitMessage, "conversation" to Copy.PaidUnitConversation)) { msgUnit = it }
        RateField(copy, "📞 " + copy.t(Copy.PaidChannelAudio), audioPrice, { audioPrice = it }, audioUnit, listOf("minute" to Copy.PaidUnitMinute, "call" to Copy.PaidUnitCall)) { audioUnit = it }
        RateField(copy, "📹 " + copy.t(Copy.PaidChannelVideo), videoPrice, { videoPrice = it }, videoUnit, listOf("minute" to Copy.PaidUnitMinute, "call" to Copy.PaidUnitCall)) { videoUnit = it }

        if (error.isNotEmpty()) {
            Spacer(Modifier.height(rdp(10)))
            Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.DangerSoft).padding(rdp(12))) {
                XaniText(error, Type.Caption, color = ProfileTokens.Danger, fontSizeOverride = 12f)
            }
        }
        Spacer(Modifier.height(rdp(20)))
        Box(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(14))).background(if (busy) ProfileTokens.Bg3 else ProfileTokens.Accent)
                .pressable(enabled = !busy, onClick = ::save).padding(vertical = rdp(15)),
            contentAlignment = Alignment.Center,
        ) {
            if (busy) Spinner(rdp(18), Color.White)
            else XaniText(copy.t(Copy.PaidRatesSave), Type.LabelBold, color = Color.White, fontSizeOverride = 15f)
        }
        if (m.ownRates != null) {
            Spacer(Modifier.height(rdp(10)))
            Box(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(14))).background(ProfileTokens.Bg2)
                    .pressable(enabled = !busy, onClick = ::clear).padding(vertical = rdp(13)),
                contentAlignment = Alignment.Center,
            ) { XaniText(copy.t(Copy.PaidRatesClear), Type.LabelBold, color = ProfileTokens.Danger, fontSizeOverride = 14f) }
        }
    }
}

@Composable
private fun RateField(
    copy: Copy,
    label: String,
    price: String,
    onPrice: (String) -> Unit,
    unit: String,
    units: List<Pair<String, String>>,
    onUnit: (String) -> Unit,
) {
    XaniText(label, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), top = rdp(6), bottom = rdp(6)))
    Row(verticalAlignment = Alignment.CenterVertically) {
        LightField(
            value = price, onValueChange = { v -> onPrice(v.filter { it.isDigit() }.take(9)) },
            placeholder = copy.t(Copy.PaidFree), modifier = Modifier.weight(1f),
            keyboardType = KeyboardType.Number, maxChars = 9,
        )
        Spacer(Modifier.width(rdp(8)))
        units.forEach { (key, labelKey) ->
            Box(
                Modifier.clip(RoundedCornerShape(rdp(10))).background(if (unit == key) ProfileTokens.Text else ProfileTokens.Bg2)
                    .pressable(onClick = { onUnit(key) }).padding(horizontal = rdp(10), vertical = rdp(10)),
            ) {
                XaniText("/" + copy.t(labelKey), Type.LabelBold, color = if (unit == key) Color.White else ProfileTokens.Text, fontSizeOverride = 12f, maxLines = 1)
            }
            Spacer(Modifier.width(rdp(6)))
        }
    }
    Spacer(Modifier.height(rdp(8)))
}

// ─── history ─────────────────────────────────────────────────────────────────

@Composable
private fun PaidHistoryTab(copy: Copy, m: PaidOverview) {
    var side by rememberSaveable { mutableStateOf("earned") }
    var range by rememberSaveable { mutableStateOf("month") }
    val rows = remember { mutableStateListOf<PaidCharge>() }
    var loading by remember { mutableStateOf(true) }
    var more by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    suspend fun load(beforeId: Long) {
        loading = true
        val got = Xani.paid.history(side = side, range = range, beforeId = beforeId, limit = 50).value
        if (got != null) {
            if (beforeId == 0L) rows.clear()
            rows.addAll(got)
            more = got.size == 50
        }
        loading = false
    }
    LaunchedEffect(side, range, m.summary) { load(0L) }

    Column(Modifier.fillMaxSize()) {
        Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(8)),
            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
        ) {
            PaidTab(copy.t(Copy.PaidSideEarned), side == "earned") { side = "earned" }
            PaidTab(copy.t(Copy.PaidSidePaid), side == "paid") { side = "paid" }
            Spacer(Modifier.width(rdp(6)))
            Ranges.forEach { (key, label) -> PaidTab(copy.t(label), range == key) { range = key } }
        }
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
            items(rows, key = { it.id }) { c -> ChargeRow(copy, c, earned = side == "earned") }
            if (rows.isEmpty() && !loading) {
                item { XaniText(copy.t(Copy.PaidEmpty), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.padding(rdp(20))) }
            }
            if (more) {
                item {
                    Box(
                        Modifier.fillMaxWidth().padding(rdp(16)).clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                            .pressable(enabled = !loading, onClick = { scope.launch { load(rows.last().id) } }).padding(vertical = rdp(12)),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (loading) Spinner(rdp(16), ProfileTokens.Accent)
                        else XaniText(copy.t(Copy.PaidLoadMore), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                    }
                }
            }
        }
    }
}
