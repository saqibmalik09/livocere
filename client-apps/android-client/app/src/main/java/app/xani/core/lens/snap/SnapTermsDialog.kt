package app.xani.core.lens.snap

import android.text.Html
import android.text.method.LinkMovementMethod
import android.widget.TextView
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Snap's Terms of Service prompt, surfaced through [SnapLegal] instead of
 * Camera Kit's own Activity-based default (unreliable from the Application
 * context every Camera Kit session here is built with). The text and id come
 * from Snap — only placement/timing is ours. Call once from each screen that
 * can own the camera (Create, the live room); it renders nothing while
 * [SnapBeauty.legalPrompt] is null and is otherwise a full-window overlay via
 * [Dialog], so call-site position inside the composable tree does not matter.
 */
@Composable
fun SnapTermsDialog(copy: Copy) {
    val prompt by SnapBeauty.legalPrompt.collectAsState()
    val p = prompt ?: return
    Dialog(
        onDismissRequest = { SnapBeauty.answerLegalPrompt(false) },
        properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false),
    ) {
        Box(
            Modifier
                .background(Color.Black.copy(alpha = 0.55f))
                .padding(rdp(24)),
            contentAlignment = Alignment.Center,
        ) {
            Column(
                Modifier
                    .width(rdp(320))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0xFF17171C))
                    .padding(rdp(20)),
            ) {
                XaniText(copy.t(Copy.SnapTermsTitle), Type.LabelBold, color = Color.White)
                Spacer(Modifier.height(rdp(12)))
                AndroidView(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = rdp(260))
                        .verticalScroll(rememberScrollState()),
                    factory = { ctx ->
                        TextView(ctx).apply {
                            movementMethod = LinkMovementMethod.getInstance()
                            setTextColor(android.graphics.Color.WHITE)
                            textSize = 13f
                        }
                    },
                    update = { tv -> tv.text = Html.fromHtml(p.html, Html.FROM_HTML_MODE_LEGACY) },
                )
                Spacer(Modifier.height(rdp(18)))
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(8)))
                            .pressable(onClick = { SnapBeauty.answerLegalPrompt(false) })
                            .padding(horizontal = rdp(14), vertical = rdp(10)),
                    ) {
                        XaniText(copy.t(Copy.SnapTermsDecline), Type.Label, color = Color.White.copy(alpha = 0.7f))
                    }
                    Spacer(Modifier.width(rdp(8)))
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(8)))
                            .background(Color.White)
                            .pressable(onClick = { SnapBeauty.answerLegalPrompt(true) })
                            .padding(horizontal = rdp(14), vertical = rdp(10)),
                    ) {
                        XaniText(copy.t(Copy.SnapTermsAccept), Type.LabelBold, color = Color.Black)
                    }
                }
            }
        }
    }
}
