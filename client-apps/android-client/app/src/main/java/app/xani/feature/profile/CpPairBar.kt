package app.xani.feature.profile

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.sp
import app.xani.core.net.CpPairData
import app.xani.core.net.CpUserData
import app.xani.core.net.Xani
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch
import java.util.UUID

/**
 * Invite-by-id and the caller's CP status. Shown only on the CP store
 * category. The item itself is not drawn here; this is the pairing action.
 */
@Composable
internal fun CpPairBar(copy: Copy, onToast: (String) -> Unit) {
    val scope = rememberCoroutineScope()
    var pair by remember { mutableStateOf<CpPairData?>(null) }
    var loaded by remember { mutableStateOf(false) }
    var idText by remember { mutableStateOf("") }
    var found by remember { mutableStateOf<CpUserData?>(null) }
    var busy by remember { mutableStateOf(false) }

    suspend fun reload() {
        val r = Xani.cp.me()
        if (r.ok) pair = r.value
        loaded = true
    }

    LaunchedEffect(Unit) { reload() }

    val current = pair
    val open = current != null && (current.status == "pending" || current.status == "active")
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16), vertical = rdp(8))
            .background(Color.White.copy(alpha = 0.06f), RoundedCornerShape(rdp(12)))
            .padding(rdp(12)),
        verticalArrangement = Arrangement.spacedBy(rdp(8)),
    ) {
        if (current != null && current.status == "active") {
            XaniText(
                copy.t(Copy.CpActive, "name" to current.partnerName),
                Type.LabelStrong,
                color = Color.White,
                fontSizeOverride = 14f,
            )
        } else if (current != null && current.status == "pending" && current.role == "buyer") {
            XaniText(
                copy.t(Copy.CpPendingOut, "name" to current.partnerName),
                Type.LabelStrong,
                color = Color.White,
                fontSizeOverride = 14f,
            )
            CpBarButton(copy.t(Copy.CpCancel), enabled = !busy) {
                if (busy) return@CpBarButton
                busy = true
                scope.launch {
                    val r = Xani.cp.cancel(current.id)
                    busy = false
                    if (r.ok) reload() else onToast(cpErr(copy, r.code))
                }
            }
        } else if (current != null && current.status == "pending") {
            XaniText(
                copy.t(Copy.CpPendingIn, "name" to current.partnerName),
                Type.LabelStrong,
                color = Color.White,
                fontSizeOverride = 14f,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
                CpBarButton(copy.t(Copy.CpAccept), enabled = !busy) {
                    if (busy) return@CpBarButton
                    busy = true
                    scope.launch {
                        val r = Xani.cp.accept(current.id)
                        busy = false
                        if (r.ok) reload() else onToast(cpErr(copy, r.code))
                    }
                }
                CpBarButton(copy.t(Copy.CpDecline), enabled = !busy) {
                    if (busy) return@CpBarButton
                    busy = true
                    scope.launch {
                        val r = Xani.cp.decline(current.id)
                        busy = false
                        if (r.ok) reload() else onToast(cpErr(copy, r.code))
                    }
                }
            }
        } else if (loaded && current != null && current.status == "expired") {
            XaniText(copy.t(Copy.CpExpired), Type.LabelStrong, color = Color(0xFFE8B84A), fontSizeOverride = 14f)
        }

        if (loaded && !open) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
                BasicTextField(
                    value = idText,
                    onValueChange = { raw ->
                        idText = raw.filter { it.isDigit() }.take(20)
                        found = null
                    },
                    textStyle = TextStyle(color = Color.White, fontSize = 14.sp),
                    cursorBrush = SolidColor(Color.White),
                    singleLine = true,
                    modifier = Modifier
                        .weight(1f)
                        .background(Color.White.copy(alpha = 0.08f), RoundedCornerShape(rdp(8)))
                        .padding(horizontal = rdp(10), vertical = rdp(8)),
                    decorationBox = { inner ->
                        Box {
                            if (idText.isEmpty()) {
                                XaniText(copy.t(Copy.CpSearchHint), Type.Caption, color = Color.White.copy(alpha = 0.45f))
                            }
                            inner()
                        }
                    },
                )
                CpBarButton(copy.t(Copy.CpInvite), enabled = !busy && idText.isNotEmpty()) {
                    val id = idText.toLongOrNull() ?: return@CpBarButton
                    if (busy) return@CpBarButton
                    busy = true
                    val key = UUID.randomUUID().toString()
                    scope.launch {
                        val looked = Xani.cp.lookup(id)
                        if (!looked.ok || looked.value == null) {
                            busy = false
                            found = null
                            onToast(cpErr(copy, looked.code))
                            return@launch
                        }
                        found = looked.value
                        val sent = Xani.cp.invite(id, key)
                        busy = false
                        if (sent.ok) {
                            onToast(copy.t(Copy.CpInviteSent))
                            reload()
                        } else {
                            onToast(cpErr(copy, sent.code))
                        }
                    }
                }
            }
            val who = found
            if (who != null) {
                XaniText(who.name, Type.Caption, color = Color.White.copy(alpha = 0.8f), align = TextAlign.Start)
            }
        }
    }
}

@Composable
private fun CpBarButton(label: String, enabled: Boolean, onClick: () -> Unit) {
    XaniText(
        label,
        Type.LabelBold,
        color = if (enabled) Color(0xFF3A1218) else Color.White.copy(alpha = 0.4f),
        fontSizeOverride = 12f,
        modifier = Modifier
            .background(
                if (enabled) Color(0xFFE8B84A) else Color.White.copy(alpha = 0.08f),
                RoundedCornerShape(rdp(16)),
            )
            .pressable(enabled = enabled, onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(6)),
    )
}

private fun cpErr(copy: Copy, code: String): String = when (code) {
    "cp_need_item" -> copy.t(Copy.CpNeedItem)
    "cp_self" -> copy.t(Copy.CpSelf)
    "cp_taken" -> copy.t(Copy.CpAlready)
    "cp_partner_taken" -> copy.t(Copy.CpPartnerTaken)
    "cp_incoming" -> copy.t(Copy.CpIncoming)
    "cp_expired" -> copy.t(Copy.CpExpired)
    "cp_not_pending" -> copy.t(Copy.CpClosed)
    "user_not_found" -> copy.t(Copy.CpNotFound)
    "network", "timeout" -> copy.t(Copy.RolesLoadFailed)
    else -> copy.t(Copy.CpClosed)
}
