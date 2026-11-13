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
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.net.TransferData
import app.xani.core.net.TransferDisputeData
import app.xani.core.net.TransferDisputeDetailData
import app.xani.core.net.TransferLookupData
import app.xani.core.net.TransferMeData
import app.xani.core.net.Xani
import app.xani.feature.social.PersonAvatar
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
 * User → user transfer: the send form (lookup → preview with the receiver's
 * limit → amount with the fee spelled out → send, idempotent per attempt),
 * my sent/received history with totals, and disputes with their chat threads.
 * Separate feature from Exchange ([ExchangeScreen]) — different rules,
 * mechanism and history.
 */
@Composable
internal fun TransferScreen(copy: Copy, onBack: () -> Unit) {
    var tab by rememberSaveable { mutableStateOf(0) }
    var me by remember { mutableStateOf<TransferMeData?>(null) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var meKey by remember { mutableStateOf(0) }
    var disputeId by rememberSaveable { mutableStateOf(0L) }

    LaunchedEffect(meKey) {
        val r = Xani.transfers.me()
        r.value?.let { me = it; error = "" } ?: run { error = r.message }
        loading = false
    }

    if (disputeId > 0L) {
        TransferDisputeThread(copy, disputeId, onBack = { disputeId = 0L })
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
                XaniText(
                    copy.t(Copy.TransferTitle), Type.H2, color = ProfileTokens.Text,
                    fontSizeOverride = 18f, modifier = Modifier.weight(1f),
                )
                if (loading) Spinner(rdp(18), ProfileTokens.Accent)
            }

            val m = me
            if (error.isNotEmpty() && m == null) {
                SellerBanner(error, danger = true)
            }
            if (m != null && (!m.enabled || !m.canSend)) {
                SellerBanner(copy.t(Copy.TransferDisabled), danger = true)
            }
            if (m != null && m.enabled && m.canSend) {
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())
                        .padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
                    horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                ) {
                    listOf(
                        copy.t(Copy.TransferTabSend), copy.t(Copy.TransferTabHistory), copy.t(Copy.TransferTabDisputes),
                    ).forEachIndexed { i, label ->
                        TransferTab(label, tab == i) { tab = i }
                    }
                }
                when (tab) {
                    0 -> TransferSendTab(copy, m, onSent = { meKey++ })
                    1 -> TransferHistoryTab(copy, onDispute = { disputeId = it })
                    else -> TransferDisputesTab(copy, onOpen = { disputeId = it })
                }
            }
        }
    }
}

@Composable
private fun TransferTab(label: String, active: Boolean, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(rdp(12))).background(if (active) ProfileTokens.Text else ProfileTokens.Bg2)
            .pressable(onClick = onClick).padding(horizontal = rdp(14), vertical = rdp(9)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (active) Color.White else ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
    }
}

// ─── send ────────────────────────────────────────────────────────────────────

@Composable
private fun TransferSendTab(copy: Copy, m: TransferMeData, onSent: () -> Unit) {
    val scope = rememberCoroutineScope()
    var query by rememberSaveable { mutableStateOf("") }
    var target by remember { mutableStateOf<TransferLookupData?>(null) }
    var searching by remember { mutableStateOf(false) }
    var amount by rememberSaveable { mutableStateOf("") }
    var note by rememberSaveable { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    var okMsg by remember { mutableStateOf("") }
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }

    fun find() {
        if (query.isBlank() || searching) return
        searching = true
        error = ""
        scope.launch {
            val r = Xani.transfers.lookup(query.trim())
            searching = false
            r.value?.let { target = it } ?: run {
                target = null
                error = r.message
            }
        }
    }

    fun send() {
        val t = target ?: return
        val n = amount.toLongOrNull() ?: 0L
        if (n <= 0L || busy) return
        busy = true
        error = ""
        okMsg = ""
        scope.launch {
            val r = Xani.transfers.send(t.userId.toString(), n, note.trim(), clientId)
            busy = false
            if (r.value != null) {
                okMsg = copy.t(Copy.TransferSentOk)
                amount = ""
                note = ""
                target = null
                query = ""
                clientId = UUID.randomUUID().toString()
                onSent()
            } else {
                error = r.message
            }
        }
    }

    val amountN = amount.toLongOrNull() ?: 0L
    val fee = amountN * m.feeBps / 10_000L
    val canSend = target?.canReceive == true && amountN > 0L && !busy

    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(32))) {
        if (okMsg.isNotEmpty()) SellerBanner(okMsg, onClick = { okMsg = "" })

        // Balance in the currency my rule debits.
        Column(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(16)),
        ) {
            XaniText(copy.t(Copy.SellerBalance), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
            Spacer(Modifier.height(rdp(4)))
            XaniText("${m.sendable} ${m.debitCurrency}", Type.H2, color = ProfileTokens.Text, fontSizeOverride = 24f)
            if (m.windowMax > 0) {
                Spacer(Modifier.height(rdp(4)))
                XaniText(
                    copy.t(
                        Copy.TransferWindowLine,
                        "used" to m.windowUsed.toString(), "max" to m.windowMax.toString(), "d" to m.windowDays.toString(),
                    ),
                    Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f,
                )
            }
        }
        if (m.policy.isNotEmpty()) {
            Spacer(Modifier.height(rdp(10)))
            Box(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12)))
                    .background(ProfileTokens.Accent.copy(alpha = 0.08f)).padding(rdp(12)),
            ) { XaniText(m.policy, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f) }
        }
        Spacer(Modifier.height(rdp(14)))

        XaniText(copy.t(Copy.TransferFindUser), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
        Row(verticalAlignment = Alignment.CenterVertically) {
            LightField(
                value = query, onValueChange = { query = it.take(64) }, placeholder = copy.t(Copy.TransferFindHint),
                modifier = Modifier.weight(1f), imeAction = ImeAction.Search, maxChars = 64,
            )
            Spacer(Modifier.width(rdp(8)))
            Box(
                Modifier.clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                    .pressable(enabled = !searching, onClick = ::find).padding(horizontal = rdp(14), vertical = rdp(12)),
            ) {
                if (searching) Spinner(rdp(16), ProfileTokens.Accent)
                else ProfileIco.Path("M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z", ProfileTokens.Text)
            }
        }

        val t = target
        if (t != null) {
            Spacer(Modifier.height(rdp(12)))
            Column(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(14))).background(ProfileTokens.Bg2).padding(rdp(12)),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    PersonAvatar(t.userId, t.fullName.ifEmpty { t.username }, t.avatarUrl, rdp(44))
                    Spacer(Modifier.width(rdp(10)))
                    Column(Modifier.weight(1f)) {
                        XaniText(t.fullName.ifEmpty { "@${t.username}" }, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        XaniText("@${t.username} · #${t.userId}", Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                    }
                }
                if (!t.canReceive) {
                    Spacer(Modifier.height(rdp(8)))
                    XaniText(copy.t(Copy.TransferCantReceive), Type.Caption, color = ProfileTokens.Danger, fontSizeOverride = 12f)
                } else if (t.recvLimit > 0) {
                    Spacer(Modifier.height(rdp(8)))
                    XaniText(
                        copy.t(Copy.TransferRecvRemaining, "n" to t.recvRemaining.toString(), "cur" to t.creditCurrency),
                        Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f,
                    )
                }
            }
            if (t.canReceive) {
                Spacer(Modifier.height(rdp(14)))
                XaniText(copy.t(Copy.TransferAmount), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
                LightField(
                    value = amount, onValueChange = { v -> amount = v.filter { it.isDigit() }.take(9) },
                    placeholder = copy.t(Copy.TransferAmountHint), modifier = Modifier.fillMaxWidth(),
                    keyboardType = KeyboardType.Number, maxChars = 9,
                )
                XaniText(
                    copy.t(Copy.TransferLimits, "min" to m.minAmount.toString(), "max" to if (m.maxAmount > 0) m.maxAmount.toString() else "∞"),
                    Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                    modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
                )
                if (amountN > 0L) {
                    if (fee > 0L) {
                        XaniText(
                            copy.t(Copy.TransferFeeLine, "n" to "$fee ${m.debitCurrency}"),
                            Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f,
                            modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
                        )
                    }
                    XaniText(
                        copy.t(
                            Copy.TransferTheyGet,
                            "name" to t.username, "n" to (amountN - fee).toString(), "cur" to m.creditCurrency,
                        ),
                        Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 12f,
                        modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
                    )
                }
                Spacer(Modifier.height(rdp(12)))
                XaniText(copy.t(Copy.TransferNote), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
                LightField(
                    value = note, onValueChange = { note = it.take(300) }, placeholder = copy.t(Copy.TransferNote),
                    modifier = Modifier.fillMaxWidth(), imeAction = ImeAction.Done,
                    capitalization = KeyboardCapitalization.Sentences, maxChars = 300,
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
                .background(if (canSend) ProfileTokens.Accent else ProfileTokens.Bg3)
                .pressable(enabled = canSend, onClick = ::send).padding(vertical = rdp(15)),
            contentAlignment = Alignment.Center,
        ) {
            if (busy) Spinner(rdp(18), Color.White)
            else XaniText(
                copy.t(Copy.TransferSendBtn, "n" to if (amountN > 0) "$amountN ${m.debitCurrency}" else ""),
                Type.LabelBold, color = if (canSend) Color.White else ProfileTokens.Muted, fontSizeOverride = 15f,
            )
        }
    }
}

// ─── history ─────────────────────────────────────────────────────────────────

@Composable
private fun TransferHistoryTab(copy: Copy, onDispute: (Long) -> Unit) {
    val scope = rememberCoroutineScope()
    var direction by rememberSaveable { mutableStateOf("") }
    var items by remember { mutableStateOf<List<TransferData>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var expandedId by remember { mutableStateOf(0L) }
    var reason by rememberSaveable { mutableStateOf("") }
    var filing by remember { mutableStateOf(false) }
    val myId = Xani.session.currentUserId

    LaunchedEffect(direction) {
        loading = true
        val r = Xani.transfers.history(direction)
        r.value?.let { items = it.items; error = "" } ?: run { error = r.message }
        loading = false
    }

    fun fileDispute(t: TransferData) {
        if (reason.isBlank() || filing) return
        filing = true
        scope.launch {
            val r = Xani.transfers.openDispute(t.id, reason.trim())
            filing = false
            val got = r.value
            if (got != null) {
                expandedId = 0L
                reason = ""
                onDispute(got.id)
            } else {
                error = r.message
            }
        }
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        item {
            Row(
                Modifier.padding(horizontal = rdp(16)).padding(bottom = rdp(8)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                listOf(
                    "" to copy.t(Copy.PaidRangeAll), "sent" to copy.t(Copy.TransferDirSent),
                    "received" to copy.t(Copy.TransferDirReceived),
                ).forEach { (key, label) ->
                    TransferTab(label, direction == key) { direction = key }
                }
            }
        }
        if (error.isNotEmpty()) item { SellerBanner(error, danger = true) }
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(rdp(32)), contentAlignment = Alignment.Center) { Spinner(rdp(22), ProfileTokens.Accent) } }
        } else if (items.isEmpty()) {
            item { XaniText(copy.t(Copy.TransferNoHistory), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 13f, modifier = Modifier.padding(rdp(24))) }
        }
        items(items, key = { it.id }) { t ->
            val outgoing = t.senderId == myId
            val otherName = if (outgoing) t.receiverName.ifEmpty { "@${t.receiverUsername}" } else t.senderName.ifEmpty { "@${t.senderUsername}" }
            val otherUser = if (outgoing) t.receiverUsername else t.senderUsername
            val otherId = if (outgoing) t.receiverId else t.senderId
            val otherAvatar = if (outgoing) t.receiverAvatar else t.senderAvatar
            Column(
                Modifier.padding(horizontal = rdp(16), vertical = rdp(4)).fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                    .pressable(onClick = { expandedId = if (expandedId == t.id) 0L else t.id; reason = "" })
                    .padding(rdp(12)),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    PersonAvatar(otherId, otherName, otherAvatar, rdp(38))
                    Spacer(Modifier.width(rdp(10)))
                    Column(Modifier.weight(1f)) {
                        XaniText(otherName, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        XaniText("@$otherUser · ${sellerWhen(t.createdAtMs)}", Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
                    }
                    Spacer(Modifier.width(rdp(8)))
                    Column(horizontalAlignment = Alignment.End) {
                        XaniText(
                            if (outgoing) "-${t.amount} ${t.debitCurrency}" else "+${t.received} ${t.creditCurrency}",
                            Type.LabelBold,
                            color = if (outgoing) ProfileTokens.Text else ProfileTokens.Ok,
                            fontSizeOverride = 13f,
                        )
                        SellerStatusChip(copy, t.status)
                    }
                }
                if (expandedId == t.id && t.status != "disputed") {
                    Spacer(Modifier.height(rdp(10)))
                    XaniText(copy.t(Copy.TransferDisputeBtn), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 12f)
                    Spacer(Modifier.height(rdp(6)))
                    LightField(
                        value = reason, onValueChange = { reason = it.take(500) },
                        placeholder = copy.t(Copy.TransferDisputeReason),
                        modifier = Modifier.fillMaxWidth(), maxChars = 500,
                        capitalization = KeyboardCapitalization.Sentences,
                    )
                    Spacer(Modifier.height(rdp(8)))
                    Box(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(10)))
                            .background(if (reason.isNotBlank()) ProfileTokens.Danger else ProfileTokens.Bg3)
                            .pressable(enabled = reason.isNotBlank() && !filing, onClick = { fileDispute(t) })
                            .padding(vertical = rdp(10)),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (filing) Spinner(rdp(14), Color.White)
                        else XaniText(copy.t(Copy.TransferDisputeBtn), Type.LabelBold, color = if (reason.isNotBlank()) Color.White else ProfileTokens.Muted, fontSizeOverride = 12f)
                    }
                }
            }
        }
    }
}

// ─── disputes ────────────────────────────────────────────────────────────────

@Composable
private fun TransferDisputesTab(copy: Copy, onOpen: (Long) -> Unit) {
    var items by remember { mutableStateOf<List<TransferDisputeData>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }

    LaunchedEffect(Unit) {
        Xani.transfers.myDisputes().value?.let { items = it.items }
        loading = false
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(rdp(32)), contentAlignment = Alignment.Center) { Spinner(rdp(22), ProfileTokens.Accent) } }
        } else if (items.isEmpty()) {
            item { XaniText(copy.t(Copy.TransferNoDisputes), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 13f, modifier = Modifier.padding(rdp(24))) }
        }
        items(items, key = { it.id }) { d ->
            Row(
                Modifier.padding(horizontal = rdp(16), vertical = rdp(4)).fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                    .pressable(onClick = { onOpen(d.id) }).padding(rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(Modifier.weight(1f)) {
                    XaniText("#${d.transferId} · ${sellerWhen(d.createdAtMs)}", Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
                    XaniText(d.reason, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
                Spacer(Modifier.width(rdp(8)))
                SellerStatusChip(copy, d.status)
            }
        }
    }
}

// ─── dispute thread ──────────────────────────────────────────────────────────

/** One transfer dispute's chat: header, the disputed transfer, the thread. */
@Composable
private fun TransferDisputeThread(copy: Copy, disputeId: Long, onBack: () -> Unit) {
    val scope = rememberCoroutineScope()
    var detail by remember { mutableStateOf<TransferDisputeDetailData?>(null) }
    var error by remember { mutableStateOf("") }
    var key by remember { mutableStateOf(0) }
    var reply by rememberSaveable { mutableStateOf("") }
    var sending by remember { mutableStateOf(false) }

    LaunchedEffect(key) {
        val r = Xani.transfers.dispute(disputeId)
        r.value?.let { detail = it; error = "" } ?: run { error = r.message }
    }
    BackHandler(onBack = onBack)

    fun send() {
        if (reply.isBlank() || sending) return
        sending = true
        scope.launch {
            val r = Xani.transfers.reply(disputeId, reply.trim())
            sending = false
            if (r.ok) {
                reply = ""
                key++
            } else {
                error = r.message
            }
        }
    }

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
                Column(Modifier.weight(1f)) {
                    XaniText(copy.t(Copy.TransferDisputeTitle), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 17f)
                    detail?.dispute?.let { d ->
                        XaniText("#${d.transferId}", Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                    }
                }
                detail?.dispute?.let { SellerStatusChip(copy, it.status) }
            }

            if (error.isNotEmpty()) SellerBanner(error, danger = true, onClick = { key++ })

            val d = detail
            if (d == null) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { Spinner(rdp(22), ProfileTokens.Accent) }
            } else {
                LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(bottom = rdp(12))) {
                    d.transfer?.let { t ->
                        item {
                            Box(
                                Modifier.padding(horizontal = rdp(16)).padding(bottom = rdp(8)).fillMaxWidth()
                                    .clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2).padding(rdp(12)),
                            ) {
                                Column {
                                    XaniText(
                                        "@${t.senderUsername} → @${t.receiverUsername} · ${t.amount} ${t.debitCurrency} → ${t.received} ${t.creditCurrency}",
                                        Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f,
                                    )
                                    XaniText(sellerWhen(t.createdAtMs), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
                                }
                            }
                        }
                    }
                    items(d.messages, key = { it.id }) { msg ->
                        val mine = msg.senderId != 0L && msg.senderId == Xani.session.currentUserId
                        Column(
                            Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(4)),
                            horizontalAlignment = if (mine) Alignment.End else Alignment.Start,
                        ) {
                            XaniText(
                                if (msg.system) copy.t(Copy.SellerDisputeSystem) else "@${msg.sender}",
                                Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                            )
                            Box(
                                Modifier.clip(RoundedCornerShape(rdp(12)))
                                    .background(
                                        when {
                                            msg.system -> ProfileTokens.Accent.copy(alpha = 0.08f)
                                            mine -> ProfileTokens.Accent.copy(alpha = 0.14f)
                                            else -> ProfileTokens.Bg2
                                        },
                                    )
                                    .padding(horizontal = rdp(12), vertical = rdp(8)),
                            ) { XaniText(msg.body, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 13f) }
                        }
                    }
                }
                if (d.dispute.status == "open") {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(8)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        LightField(
                            value = reply, onValueChange = { reply = it.take(1000) },
                            placeholder = copy.t(Copy.SellerDisputeReply),
                            modifier = Modifier.weight(1f), imeAction = ImeAction.Send,
                            capitalization = KeyboardCapitalization.Sentences, maxChars = 1000,
                        )
                        Spacer(Modifier.width(rdp(8)))
                        Box(
                            Modifier.clip(RoundedCornerShape(rdp(12)))
                                .background(if (reply.isNotBlank()) ProfileTokens.Accent else ProfileTokens.Bg3)
                                .pressable(enabled = reply.isNotBlank() && !sending, onClick = ::send)
                                .padding(horizontal = rdp(14), vertical = rdp(12)),
                        ) {
                            if (sending) Spinner(rdp(16), Color.White)
                            else ProfileIco.Path("M12 19l9 2-9-18-9 18 9-2zm0 0v-8", if (reply.isNotBlank()) Color.White else ProfileTokens.Muted)
                        }
                    }
                } else {
                    XaniText(
                        copy.t(Copy.SellerDisputeClosed), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f,
                        modifier = Modifier.padding(rdp(16)),
                    )
                }
            }
        }
    }
}
