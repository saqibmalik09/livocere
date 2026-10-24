package app.xani.feature.profile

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
import app.xani.core.net.ExchangeData
import app.xani.core.net.ExchangeMeData
import app.xani.core.net.ExchangePairData
import app.xani.core.net.Xani
import app.xani.i18n.Copy
import app.xani.ui.components.LightField
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch
import java.util.UUID

/**
 * Currency exchange with the system: pick a pair the console enabled (e.g.
 * beans → coins), see the rate, fee and what lands before committing, convert
 * instantly (idempotent per attempt), and read my own history with totals.
 * Separate feature from transfers — no second user involved.
 */
@Composable
internal fun ExchangeScreen(copy: Copy, onBack: () -> Unit) {
    var tab by rememberSaveable { mutableStateOf(0) }
    var me by remember { mutableStateOf<ExchangeMeData?>(null) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var meKey by remember { mutableStateOf(0) }

    LaunchedEffect(meKey) {
        val r = Xani.exchange.me()
        r.value?.let { me = it; error = "" } ?: run { error = r.message }
        loading = false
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
                XaniText(
                    copy.t(Copy.ExchangeTitle), Type.H2, color = ProfileTokens.Text,
                    fontSizeOverride = 18f, modifier = Modifier.weight(1f),
                )
                if (loading) Spinner(rdp(18), ProfileTokens.Accent)
            }

            val m = me
            if (error.isNotEmpty() && m == null) SellerBanner(error, danger = true)
            if (m != null && (!m.enabled || !m.canUse)) {
                SellerBanner(copy.t(Copy.ExchangeDisabled), danger = true)
            } else if (m != null) {
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())
                        .padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
                    horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                ) {
                    listOf(copy.t(Copy.ExchangeTabConvert), copy.t(Copy.ExchangeTabHistory)).forEachIndexed { i, label ->
                        ExchangeTab(label, tab == i) { tab = i }
                    }
                }
                when (tab) {
                    0 -> ExchangeConvertTab(copy, m, onDone = { meKey++ })
                    else -> ExchangeHistoryTab(copy, m)
                }
            }
        }
    }
}

@Composable
private fun ExchangeTab(label: String, active: Boolean, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(rdp(12))).background(if (active) ProfileTokens.Text else ProfileTokens.Bg2)
            .pressable(onClick = onClick).padding(horizontal = rdp(14), vertical = rdp(9)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (active) Color.White else ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
    }
}

// ─── convert ─────────────────────────────────────────────────────────────────

@Composable
private fun ExchangeConvertTab(copy: Copy, m: ExchangeMeData, onDone: () -> Unit) {
    val scope = rememberCoroutineScope()
    var pairIdx by rememberSaveable { mutableStateOf(0) }
    var amount by rememberSaveable { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    var okMsg by remember { mutableStateOf("") }
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }

    val pair: ExchangePairData? = m.pairs.getOrNull(pairIdx)

    fun convert() {
        val p = pair ?: return
        val n = amount.toLongOrNull() ?: 0L
        if (n <= 0L || busy) return
        busy = true
        error = ""
        okMsg = ""
        scope.launch {
            val r = Xani.exchange.convert(p.fromCurrency, p.toCurrency, n, clientId)
            busy = false
            if (r.value != null) {
                okMsg = copy.t(Copy.ExchangeDone)
                amount = ""
                clientId = UUID.randomUUID().toString()
                onDone()
            } else {
                error = r.message
            }
        }
    }

    val amountN = amount.toLongOrNull() ?: 0L
    val canConvert = pair != null && amountN > 0L && !busy

    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(32))) {
        if (okMsg.isNotEmpty()) SellerBanner(okMsg, onClick = { okMsg = "" })

        // What I hold in the selected pair's source currency, plus everything.
        Column(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(16)),
        ) {
            XaniText(copy.t(Copy.ProfileBalance), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
            Spacer(Modifier.height(rdp(4)))
            XaniText(
                pair?.let { "${m.balanceOf(it.fromCurrency)} ${it.fromCurrency}" } ?: "—",
                Type.H2, color = ProfileTokens.Text, fontSizeOverride = 24f,
            )
            Spacer(Modifier.height(rdp(4)))
            XaniText(
                "🪙 ${m.coins} · 💎 ${m.diamonds} · 🫘 ${m.beans}",
                Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f,
            )
        }

        Spacer(Modifier.height(rdp(14)))
        XaniText(copy.t(Copy.ExchangePair), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
        Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
        ) {
            m.pairs.forEachIndexed { i, p ->
                ExchangeTab("${p.fromCurrency} → ${p.toCurrency}", pairIdx == i) {
                    pairIdx = i
                    error = ""
                }
            }
        }

        val p = pair
        if (p != null) {
            if (p.policy.isNotEmpty()) {
                Spacer(Modifier.height(rdp(10)))
                Box(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12)))
                        .background(ProfileTokens.Accent.copy(alpha = 0.08f)).padding(rdp(12)),
                ) { XaniText(p.policy, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f) }
            }
            if (p.windowMax > 0) {
                Spacer(Modifier.height(rdp(6)))
                XaniText(
                    copy.t(
                        Copy.ExchangeWindowLine,
                        "used" to p.windowUsed.toString(), "max" to p.windowMax.toString(), "d" to p.windowDays.toString(),
                    ),
                    Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                    modifier = Modifier.padding(start = rdp(4)),
                )
            }

            Spacer(Modifier.height(rdp(14)))
            XaniText(copy.t(Copy.ExchangeAmount), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
            LightField(
                value = amount, onValueChange = { v -> amount = v.filter { it.isDigit() }.take(9) },
                placeholder = copy.t(Copy.ExchangeAmountHint), modifier = Modifier.fillMaxWidth(),
                keyboardType = KeyboardType.Number, maxChars = 9,
            )
            XaniText(
                copy.t(Copy.ExchangeLimits, "min" to p.minAmount.toString(), "max" to if (p.maxAmount > 0) p.maxAmount.toString() else "∞"),
                Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
            )
            if (amountN > 0L) {
                val rate = p.rateBps.toDouble() / 10_000.0
                val rateText = if (rate == rate.toLong().toDouble()) rate.toLong().toString() else rate.toString()
                XaniText(
                    copy.t(Copy.ExchangeRateLine, "r" to rateText),
                    Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                    modifier = Modifier.padding(start = rdp(4), top = rdp(2)),
                )
                if (p.feeBps > 0) {
                    XaniText(
                        copy.t(
                            Copy.ExchangeFeeLine,
                            "n" to p.fee(amountN).toString(),
                            "p" to (p.feeBps.toDouble() / 100.0).let { if (it == it.toLong().toDouble()) it.toLong().toString() else it.toString() },
                        ),
                        Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                        modifier = Modifier.padding(start = rdp(4), top = rdp(2)),
                    )
                }
                XaniText(
                    copy.t(Copy.ExchangeYouGet, "n" to p.received(amountN).toString(), "cur" to p.toCurrency),
                    Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 12f,
                    modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
                )
            }
        }

        if (error.isNotEmpty()) {
            Spacer(Modifier.height(rdp(10)))
            Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.DangerSoft).padding(rdp(12))) {
                XaniText(error, Type.Caption, color = ProfileTokens.Danger, fontSizeOverride = 12f)
            }
        }

        Spacer(Modifier.height(rdp(20)))
        Box(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(14)))
                .background(if (canConvert) ProfileTokens.Accent else ProfileTokens.Bg3)
                .pressable(enabled = canConvert, onClick = ::convert).padding(vertical = rdp(15)),
            contentAlignment = Alignment.Center,
        ) {
            if (busy) Spinner(rdp(18), Color.White)
            else XaniText(
                copy.t(Copy.ExchangeBtn) + if (amountN > 0 && pair != null) " · $amountN ${pair.fromCurrency}" else "",
                Type.LabelBold, color = if (canConvert) Color.White else ProfileTokens.Muted, fontSizeOverride = 15f,
            )
        }
    }
}

// ─── history ─────────────────────────────────────────────────────────────────

@Composable
private fun ExchangeHistoryTab(copy: Copy, m: ExchangeMeData) {
    var items by remember { mutableStateOf<List<ExchangeData>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        val r = Xani.exchange.history()
        r.value?.let { items = it.items; error = "" } ?: run { error = r.message }
        loading = false
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        item {
            Column(
                Modifier.padding(horizontal = rdp(16)).padding(bottom = rdp(10)).fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
            ) {
                ExchangeStatRow(copy.t(Copy.SellerSentToday), m.totals.today.toString())
                ExchangeStatRow(copy.t(Copy.SellerSentWeek), m.totals.week.toString())
                ExchangeStatRow(copy.t(Copy.SellerSentMonth), m.totals.month.toString())
                ExchangeStatRow(copy.t(Copy.ExchangeTotal), m.totals.total.toString())
                ExchangeStatRow(copy.t(Copy.ExchangeFeesPaid), m.totals.fees.toString())
            }
        }
        if (error.isNotEmpty()) item { SellerBanner(error, danger = true) }
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(rdp(32)), contentAlignment = Alignment.Center) { Spinner(rdp(22), ProfileTokens.Accent) } }
        } else if (items.isEmpty()) {
            item { XaniText(copy.t(Copy.ExchangeNoHistory), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 13f, modifier = Modifier.padding(rdp(24))) }
        }
        items(items, key = { it.id }) { x ->
            Row(
                Modifier.padding(horizontal = rdp(16), vertical = rdp(4)).fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2).padding(rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(Modifier.weight(1f)) {
                    XaniText(
                        "${x.fromCurrency} → ${x.toCurrency}", Type.LabelBold,
                        color = ProfileTokens.Text, fontSizeOverride = 13f,
                    )
                    XaniText(sellerWhen(x.createdAtMs), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
                }
                Spacer(Modifier.width(rdp(8)))
                Column(horizontalAlignment = Alignment.End) {
                    XaniText("+${x.received} ${x.toCurrency}", Type.LabelBold, color = ProfileTokens.Ok, fontSizeOverride = 13f)
                    XaniText(
                        "-${x.amount} ${x.fromCurrency}" + if (x.feeAmount > 0) " · ${x.feeAmount}" else "",
                        Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                    )
                }
            }
        }
    }
}

@Composable
private fun ExchangeStatRow(label: String, value: String) {
    Row(Modifier.fillMaxWidth().padding(vertical = rdp(4)), verticalAlignment = Alignment.CenterVertically) {
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.weight(1f))
        XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
    }
}
