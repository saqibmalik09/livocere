package app.xani.feature.profile

import android.graphics.Bitmap
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.media.PickedImage
import app.xani.core.net.PublicSellerData
import app.xani.core.net.SellerListData
import app.xani.core.net.SellerPayrollData
import app.xani.core.net.SellerPayrollDetailData
import app.xani.core.net.Xani
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.LightField
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.UUID

private val channels = listOf("bank", "binance", "other")

@Composable
internal fun SellerPayrollForm(
    copy: Copy,
    seller: PublicSellerData,
    list: SellerListData,
    onBack: () -> Unit,
    onDone: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var amount by rememberSaveable { mutableStateOf("") }
    var channel by rememberSaveable { mutableStateOf("bank") }
    var methodName by rememberSaveable { mutableStateOf("") }
    var accountNo by rememberSaveable { mutableStateOf("") }
    var note by rememberSaveable { mutableStateOf("") }
    var preview by remember { mutableStateOf<Bitmap?>(null) }
    var bytes by remember { mutableStateOf<ByteArray?>(null) }
    var preparing by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    val clientId = remember(seller.userId) { UUID.randomUUID().toString() }

    BackHandler(onBack = onBack)

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        preparing = true
        error = ""
        scope.launch {
            val out = withContext(Dispatchers.IO) {
                val bmp = PickedImage.decodeUpright(context, uri, 1600) ?: return@withContext null
                val enc = PickedImage.encodeJpeg(bmp, 85) ?: return@withContext null
                bmp to enc
            }
            preparing = false
            if (out == null) {
                error = copy.t(Copy.RechargeNeedProof)
                return@launch
            }
            preview = out.first
            bytes = out.second
        }
    }

    val amountN = amount.toLongOrNull() ?: 0L
    val windowOk = list.payrollOpen
    val canSubmit = amountN > 0L && methodName.isNotBlank() && accountNo.isNotBlank() &&
        windowOk && !busy && !preparing

    fun submit() {
        if (!canSubmit) return
        when {
            methodName.isBlank() -> {
                error = copy.t(Copy.SellerPayrollNeedMethod)
                return
            }
            accountNo.isBlank() -> {
                error = copy.t(Copy.SellerPayrollNeedAccount)
                return
            }
        }
        busy = true
        error = ""
        scope.launch {
            var key = ""
            val proof = bytes
            if (proof != null) {
                val up = Xani.sellers.uploadProof(proof, "image/jpeg", "jpg")
                key = up.value.orEmpty()
                if (key.isEmpty()) {
                    busy = false
                    error = up.message
                    return@launch
                }
            }
            val r = Xani.sellers.createPayroll(
                seller.userId, amountN, channel, methodName.trim(), accountNo.trim(),
                note.trim(), key, clientId,
            )
            busy = false
            if (r.ok) onDone() else error = r.message
        }
    }

    Box(Modifier.fillMaxSize().background(ProfileTokens.Bg)) {
        Column(
            Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()
                .verticalScroll(rememberScrollState()).padding(bottom = rdp(32)),
        ) {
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
                    copy.t(Copy.SellerPayrollTitle, "name" to seller.username), Type.H2,
                    color = ProfileTokens.Text, fontSizeOverride = 17f, maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
            }

            Column(Modifier.padding(horizontal = rdp(16))) {
                if (!windowOk) {
                    SellerBanner(list.payrollClosedMessage.ifEmpty { copy.t(Copy.SellerPayrollWindowClosed) }, danger = true)
                    Spacer(Modifier.height(rdp(8)))
                }

                XaniText(copy.t(Copy.SellerAmount), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
                LightField(
                    value = amount, onValueChange = { v -> amount = v.filter { it.isDigit() }.take(9) },
                    placeholder = copy.t(Copy.SellerAmountHint), modifier = Modifier.fillMaxWidth(),
                    keyboardType = KeyboardType.Number, maxChars = 9,
                )
                if (list.payrollMin > 0L || list.payrollMax > 0L) {
                    XaniText(
                        copy.t(
                            Copy.SellerPayrollLimits,
                            "min" to list.payrollMin.toString(),
                            "max" to if (list.payrollMax > 0) list.payrollMax.toString() else "∞",
                        ),
                        Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                        modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
                    )
                }

                Spacer(Modifier.height(rdp(14)))
                XaniText(copy.t(Copy.SellerPayrollChannel), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(8)))
                Row(horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
                    channels.forEach { key ->
                        val label = when (key) {
                            "binance" -> copy.t(Copy.SellerPayrollBinance)
                            "other" -> copy.t(Copy.SellerPayrollOther)
                            else -> copy.t(Copy.SellerPayrollBank)
                        }
                        val on = channel == key
                        Box(
                            Modifier.weight(1f).clip(RoundedCornerShape(rdp(10)))
                                .background(if (on) ProfileTokens.Text else ProfileTokens.Bg2)
                                .pressable(onClick = { channel = key }).padding(vertical = rdp(10)),
                            contentAlignment = Alignment.Center,
                        ) {
                            XaniText(label, Type.LabelBold, color = if (on) Color.White else ProfileTokens.Text, fontSizeOverride = 12f)
                        }
                    }
                }

                Spacer(Modifier.height(rdp(14)))
                XaniText(copy.t(Copy.SellerPayrollMethodName), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
                LightField(
                    value = methodName, onValueChange = { methodName = it.take(120) },
                    placeholder = copy.t(Copy.SellerPayrollMethodHint), modifier = Modifier.fillMaxWidth(),
                    capitalization = KeyboardCapitalization.Words, maxChars = 120,
                )

                Spacer(Modifier.height(rdp(14)))
                XaniText(copy.t(Copy.SellerPayrollAccountNo), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
                LightField(
                    value = accountNo, onValueChange = { accountNo = it.take(120) },
                    placeholder = copy.t(Copy.SellerPayrollAccountHint), modifier = Modifier.fillMaxWidth(),
                    maxChars = 120,
                )

                Spacer(Modifier.height(rdp(14)))
                XaniText(copy.t(Copy.SellerProofOptional), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(8)))
                val shot = preview
                Box(
                    Modifier.fillMaxWidth().height(if (shot != null) rdp(220) else rdp(110))
                        .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2)
                        .border(rdp(1), if (shot != null) ProfileTokens.Accent.copy(alpha = 0.4f) else ProfileTokens.Border, RoundedCornerShape(rdp(16)))
                        .pressable(enabled = !preparing && !busy, onClick = {
                            picker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
                        }),
                    contentAlignment = Alignment.Center,
                ) {
                    when {
                        preparing -> Spinner(rdp(20), ProfileTokens.Accent)
                        shot != null -> {
                            Image(shot.asImageBitmap(), contentDescription = null, modifier = Modifier.fillMaxSize(), contentScale = ContentScale.Fit)
                            Box(
                                Modifier.align(Alignment.BottomEnd).padding(rdp(10)).clip(RoundedCornerShape(rdp(10)))
                                    .background(Color.Black.copy(alpha = 0.6f)).padding(horizontal = rdp(10), vertical = rdp(6)),
                            ) { XaniText(copy.t(Copy.RechargeChange), Type.Micro, color = Color.White, fontSizeOverride = 11f) }
                        }
                        else -> XaniText(copy.t(Copy.RechargeAttach), Type.LabelBold, color = ProfileTokens.Accent, fontSizeOverride = 13f)
                    }
                }

                Spacer(Modifier.height(rdp(14)))
                XaniText(copy.t(Copy.SellerNote), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.padding(start = rdp(4), bottom = rdp(6)))
                LightField(
                    value = note, onValueChange = { note = it.take(300) }, placeholder = copy.t(Copy.RechargeNoteHint),
                    modifier = Modifier.fillMaxWidth(), imeAction = ImeAction.Done,
                    capitalization = KeyboardCapitalization.Sentences, maxChars = 300,
                )

                if (error.isNotEmpty()) {
                    Spacer(Modifier.height(rdp(10)))
                    Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.DangerSoft).padding(rdp(12))) {
                        XaniText(error, Type.Caption, color = ProfileTokens.Danger, fontSizeOverride = 12f)
                    }
                }

                Spacer(Modifier.height(rdp(20)))
                Box(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(14)))
                        .background(if (canSubmit) ProfileTokens.Accent else ProfileTokens.Bg3)
                        .pressable(enabled = canSubmit, onClick = ::submit).padding(vertical = rdp(15)),
                    contentAlignment = Alignment.Center,
                ) {
                    if (busy) Spinner(rdp(18), Color.White)
                    else XaniText(copy.t(Copy.SellerPayrollBtn), Type.LabelBold, color = if (canSubmit) Color.White else ProfileTokens.Muted, fontSizeOverride = 15f)
                }
            }
        }
    }
}

@Composable
internal fun MySellerPayrollTab(copy: Copy, onOpen: (Long) -> Unit) {
    var items by remember { mutableStateOf<List<SellerPayrollData>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }

    LaunchedEffect(Unit) {
        Xani.sellers.myPayroll().value?.let { items = it.items }
        loading = false
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(rdp(32)), contentAlignment = Alignment.Center) { Spinner(rdp(22), ProfileTokens.Accent) } }
        } else if (items.isEmpty()) {
            item { XaniText(copy.t(Copy.SellerPayrollEmpty), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 13f, modifier = Modifier.padding(rdp(24))) }
        }
        items(items, key = { it.id }) { req ->
            PayrollRowCard(copy, req, showUser = false, onOpen = { onOpen(req.id) })
        }
    }
}

@Composable
internal fun SellerPayrollInboxTab(copy: Copy, onOpen: (Long) -> Unit) {
    var items by remember { mutableStateOf<List<SellerPayrollData>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var key by remember { mutableStateOf(0) }

    LaunchedEffect(key) {
        loading = true
        val r = Xani.sellers.sellerPayroll()
        r.value?.let { items = it.items; error = "" } ?: run { error = r.message }
        loading = false
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (error.isNotEmpty()) item { SellerBanner(error, danger = true, onClick = { key++ }) }
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(rdp(32)), contentAlignment = Alignment.Center) { Spinner(rdp(22), ProfileTokens.Accent) } }
        } else if (items.isEmpty()) {
            item { XaniText(copy.t(Copy.SellerPayrollEmpty), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 13f, modifier = Modifier.padding(rdp(24))) }
        }
        items(items, key = { it.id }) { req ->
            PayrollRowCard(copy, req, showUser = true, onOpen = { onOpen(req.id) })
        }
    }
}

@Composable
private fun PayrollRowCard(copy: Copy, req: SellerPayrollData, showUser: Boolean, onOpen: () -> Unit) {
    val name = if (showUser) req.fullName.ifEmpty { "@${req.username}" } else "@${req.sellerUsername}"
    val handle = if (showUser) "@${req.username}" else "@${req.sellerUsername}"
    val channel = when (req.channel) {
        "binance" -> copy.t(Copy.SellerPayrollBinance)
        "other" -> copy.t(Copy.SellerPayrollOther)
        else -> copy.t(Copy.SellerPayrollBank)
    }
    Column(
        Modifier.padding(horizontal = rdp(16), vertical = rdp(5)).fillMaxWidth()
            .clip(RoundedCornerShape(rdp(14))).background(ProfileTokens.Bg2)
            .pressable(onClick = onOpen).padding(rdp(12)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (showUser) {
                PersonAvatar(req.userId, req.fullName.ifEmpty { req.username }, req.avatarUrl, rdp(40))
                Spacer(Modifier.width(rdp(10)))
            }
            Column(Modifier.weight(1f)) {
                XaniText(name, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                XaniText("$handle · ${sellerWhen(req.createdAtMs)}", Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
            }
            Spacer(Modifier.width(rdp(8)))
            Column(horizontalAlignment = Alignment.End) {
                XaniText(req.diamonds.toString(), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 15f)
                SellerStatusChip(copy, req.status)
            }
        }
        Spacer(Modifier.height(rdp(6)))
        XaniText(
            "$channel · ${req.extraMethodName} · ${req.extraAccountNo}",
            Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, maxLines = 2, overflow = TextOverflow.Ellipsis,
        )
        Spacer(Modifier.height(rdp(6)))
        XaniText(copy.t(Copy.SellerPayrollOpen), Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 12f)
    }
}

@Composable
internal fun SellerPayrollThread(copy: Copy, requestId: Long, asSeller: Boolean, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val uriHandler = LocalUriHandler.current
    var detail by remember { mutableStateOf<SellerPayrollDetailData?>(null) }
    var error by remember { mutableStateOf("") }
    var key by remember { mutableStateOf(0) }
    var reply by rememberSaveable { mutableStateOf("") }
    var sending by remember { mutableStateOf(false) }
    var decideNote by rememberSaveable { mutableStateOf("") }
    var payPreview by remember { mutableStateOf<Bitmap?>(null) }
    var payBytes by remember { mutableStateOf<ByteArray?>(null) }
    var preparing by remember { mutableStateOf(false) }
    var deciding by remember { mutableStateOf(false) }

    LaunchedEffect(key) {
        val r = Xani.sellers.payroll(requestId)
        r.value?.let { detail = it; error = "" } ?: run { error = r.message }
    }
    BackHandler(onBack = onBack)

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        preparing = true
        error = ""
        scope.launch {
            val out = withContext(Dispatchers.IO) {
                val bmp = PickedImage.decodeUpright(context, uri, 1600) ?: return@withContext null
                val enc = PickedImage.encodeJpeg(bmp, 85) ?: return@withContext null
                bmp to enc
            }
            preparing = false
            if (out == null) {
                error = copy.t(Copy.SellerPayrollNeedShot)
                return@launch
            }
            payPreview = out.first
            payBytes = out.second
        }
    }

    fun send() {
        if (reply.isBlank() || sending) return
        sending = true
        scope.launch {
            val r = Xani.sellers.replyPayroll(requestId, reply.trim())
            sending = false
            if (r.ok) {
                reply = ""
                key++
            } else {
                error = r.message
            }
        }
    }

    fun decide(approve: Boolean) {
        if (deciding) return
        if (approve && payBytes == null) {
            error = copy.t(Copy.SellerPayrollNeedShot)
            return
        }
        deciding = true
        error = ""
        scope.launch {
            var shot = ""
            if (approve) {
                val up = Xani.sellers.uploadProof(payBytes!!, "image/jpeg", "jpg")
                shot = up.value.orEmpty()
                if (shot.isEmpty()) {
                    deciding = false
                    error = up.message
                    return@launch
                }
            }
            val r = Xani.sellers.decidePayroll(requestId, approve, decideNote.trim(), shot)
            deciding = false
            if (r.ok) key++ else error = r.message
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
                    XaniText(copy.t(Copy.SellerPayrollTab), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 17f)
                    detail?.request?.let { q ->
                        XaniText(
                            if (asSeller) "@${q.username}" else "@${q.sellerUsername}",
                            Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f,
                        )
                    }
                }
                detail?.request?.let { SellerStatusChip(copy, it.status) }
            }

            if (error.isNotEmpty()) SellerBanner(error, danger = true, onClick = { key++ })

            val d = detail
            if (d == null) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { Spinner(rdp(22), ProfileTokens.Accent) }
            } else {
                val q = d.request
                val channel = when (q.channel) {
                    "binance" -> copy.t(Copy.SellerPayrollBinance)
                    "other" -> copy.t(Copy.SellerPayrollOther)
                    else -> copy.t(Copy.SellerPayrollBank)
                }
                LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(bottom = rdp(12))) {
                    item {
                        Column(
                            Modifier.padding(horizontal = rdp(16)).padding(bottom = rdp(8)).fillMaxWidth()
                                .clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2).padding(rdp(12)),
                        ) {
                            XaniText("${q.diamonds} · $channel · ${q.extraMethodName}", Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                            Spacer(Modifier.height(rdp(4)))
                            XaniText("${copy.t(Copy.SellerPayrollAccountNo)}: ${q.extraAccountNo}", Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 13f)
                            if (q.note.isNotEmpty()) {
                                Spacer(Modifier.height(rdp(4)))
                                XaniText(q.note, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                            }
                            if (q.screenshotUrl.isNotEmpty()) {
                                Spacer(Modifier.height(rdp(6)))
                                XaniText(
                                    copy.t(Copy.SellerViewProof), Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 12f,
                                    modifier = Modifier.pressable(onClick = { uriHandler.openUri(q.screenshotUrl) }),
                                )
                            }
                            if (q.paymentScreenshotUrl.isNotEmpty()) {
                                Spacer(Modifier.height(rdp(4)))
                                XaniText(
                                    copy.t(Copy.SellerPayrollPayProof), Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 12f,
                                    modifier = Modifier.pressable(onClick = { uriHandler.openUri(q.paymentScreenshotUrl) }),
                                )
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
                            ) {
                                Column {
                                    if (msg.body.isNotEmpty()) {
                                        XaniText(msg.body, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 13f)
                                    }
                                    if (msg.screenshotUrl.isNotEmpty()) {
                                        XaniText(
                                            copy.t(Copy.SellerViewProof), Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 12f,
                                            modifier = Modifier.pressable(onClick = { uriHandler.openUri(msg.screenshotUrl) }),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                if (asSeller && q.status == "pending") {
                    Column(Modifier.padding(horizontal = rdp(16), vertical = rdp(6))) {
                        XaniText(copy.t(Copy.SellerPayrollPayProof), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                        Spacer(Modifier.height(rdp(6)))
                        Box(
                            Modifier.fillMaxWidth().height(if (payPreview != null) rdp(140) else rdp(72))
                                .clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                                .pressable(enabled = !preparing && !deciding, onClick = {
                                    picker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
                                }),
                            contentAlignment = Alignment.Center,
                        ) {
                            when {
                                preparing -> Spinner(rdp(16), ProfileTokens.Accent)
                                payPreview != null -> Image(payPreview!!.asImageBitmap(), contentDescription = null, modifier = Modifier.fillMaxSize(), contentScale = ContentScale.Fit)
                                else -> XaniText(copy.t(Copy.RechargeAttach), Type.LabelBold, color = ProfileTokens.Accent, fontSizeOverride = 12f)
                            }
                        }
                        Spacer(Modifier.height(rdp(8)))
                        LightField(
                            value = decideNote, onValueChange = { decideNote = it.take(300) },
                            placeholder = copy.t(Copy.SellerNote), modifier = Modifier.fillMaxWidth(),
                            capitalization = KeyboardCapitalization.Sentences, maxChars = 300,
                        )
                        Spacer(Modifier.height(rdp(8)))
                        Row(horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
                            Box(
                                Modifier.weight(1f).clip(RoundedCornerShape(rdp(10))).background(ProfileTokens.Accent)
                                    .pressable(enabled = !deciding, onClick = { decide(true) }).padding(vertical = rdp(10)),
                                contentAlignment = Alignment.Center,
                            ) {
                                if (deciding) Spinner(rdp(14), Color.White)
                                else XaniText(copy.t(Copy.SellerPayrollApprove), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                            }
                            Box(
                                Modifier.weight(1f).clip(RoundedCornerShape(rdp(10))).background(ProfileTokens.DangerSoft)
                                    .pressable(enabled = !deciding, onClick = { decide(false) }).padding(vertical = rdp(10)),
                                contentAlignment = Alignment.Center,
                            ) { XaniText(copy.t(Copy.SellerReject), Type.LabelBold, color = ProfileTokens.Danger, fontSizeOverride = 12f) }
                        }
                    }
                }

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
            }
        }
    }
}
