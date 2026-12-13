package app.xani.feature.create

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import app.xani.i18n.Copy
import app.xani.ui.brand.LocalBrand
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

private val CardBg = Color(0xFFFFFBEB)
private val RuleWash = Color(0xFFFFF3C4)
private val Ink = Color(0xFF1A1A1A)
private val Sub = Color(0xFF6B6278)
private val Gold = Color(0xFFF5C44D)
private val MarkRed = Color(0xFFE11D48)
private val CtaOn = listOf(Color(0xFFF472B6), Color(0xFFC026D3), Color(0xFFA855F7))
private val CtaOff = listOf(Color(0xFFE9D5FF), Color(0xFFD8B4FE))

@Composable
internal fun LiveRulesModal(
    copy: Copy,
    onAgree: () -> Unit,
    onClose: () -> Unit,
) {
    val brand = LocalBrand.current.name.trim().ifBlank { "LIVE" }.uppercase()
    var checked by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxSize()) {
        Box(
            Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.48f))
                .pressable(pressedScale = 1f, onClick = {}),
        )
        Column(
            Modifier
                .align(Alignment.Center)
                .padding(horizontal = rdp(18))
                .fillMaxWidth()
                .fillMaxHeight(0.78f)
                .clip(RoundedCornerShape(rdp(22)))
                .background(CardBg)
                .padding(horizontal = rdp(16), vertical = rdp(18)),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    Modifier
                        .size(rdp(36))
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(Brush.linearGradient(listOf(Color(0xFFE9A4FF), Color(0xFFA855F7)))),
                    contentAlignment = Alignment.Center,
                ) {
                    CrownMark(rdp(20))
                }
                Spacer(Modifier.width(rdp(10)))
                XaniText(brand, Type.LabelBold, color = Ink, fontSizeOverride = 16f, maxLines = 1)
            }
            XaniText(
                copy.t(Copy.LiveRulesTitle),
                Type.LabelBold,
                color = Ink,
                fontSizeOverride = 17f,
                align = TextAlign.Center,
                modifier = Modifier.fillMaxWidth().padding(top = rdp(14), bottom = rdp(12)),
            )
            Column(
                Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState()),
            ) {
                RuleCard(1, copy.t(Copy.LiveRules1Title), copy.t(Copy.LiveRules1Body)) { AgeMark("18+") }
                Spacer(Modifier.height(rdp(10)))
                RuleCard(2, copy.t(Copy.LiveRules2Title), copy.t(Copy.LiveRules2Body)) { AgeMark("18") }
                Spacer(Modifier.height(rdp(10)))
                RuleCard(3, copy.t(Copy.LiveRules3Title), copy.t(Copy.LiveRules3Body)) { PrivacyMark() }
                Spacer(Modifier.height(rdp(10)))
                RuleCard(4, copy.t(Copy.LiveRules4Title), copy.t(Copy.LiveRules4Body)) { AlertMark() }
                Spacer(Modifier.height(rdp(10)))
                RuleCard(5, copy.t(Copy.LiveRules5Title), copy.t(Copy.LiveRules5Body)) { BanMark() }
                Spacer(Modifier.height(rdp(16)))
                Row(
                    Modifier.pressable { checked = !checked },
                    verticalAlignment = Alignment.Top,
                ) {
                    Box(
                        Modifier
                            .size(rdp(20))
                            .clip(CircleShape)
                            .background(if (checked) Color(0xFFA855F7) else Color.Transparent)
                            .border(
                                rdp(1.5f),
                                if (checked) Color(0xFFA855F7) else Color(0xFFC4B5D6),
                                CircleShape,
                            ),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (checked) {
                            VectorCanvas(
                                listOf(VShape.D("M3.2 8.4l3.2 3.4 6.6-7", stroke(Color.White, 1.8f))),
                                16f,
                                Modifier.size(rdp(12)),
                            )
                        }
                    }
                    XaniText(
                        copy.t(Copy.LiveRulesCheck),
                        Type.Caption,
                        color = Ink,
                        fontSizeOverride = 12f,
                        modifier = Modifier.padding(start = rdp(8)),
                    )
                }
                Spacer(Modifier.height(rdp(10)))
            }
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(48))
                    .clip(RoundedCornerShape(rdp(24)))
                    .background(Brush.horizontalGradient(if (checked) CtaOn else CtaOff))
                    .pressable(enabled = checked, onClick = onAgree),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    copy.t(Copy.LiveRulesBtn),
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 15f,
                )
            }
        }
        Box(
            Modifier
                .align(Alignment.TopEnd)
                .statusBarsPadding()
                .padding(top = rdp(10), end = rdp(16))
                .size(rdp(36))
                .pressable(onClick = onClose),
            contentAlignment = Alignment.Center,
        ) {
            CreateIco.Close(Color.White, rdp(18))
        }
    }
}

@Composable
private fun RuleCard(
    n: Int,
    title: String,
    body: String,
    mark: @Composable () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16)))
            .background(RuleWash)
            .padding(horizontal = rdp(12), vertical = rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(22))
                .clip(CircleShape)
                .background(Gold),
            contentAlignment = Alignment.Center,
        ) {
            XaniText(n.toString(), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
        }
        Column(
            Modifier
                .weight(1f)
                .padding(horizontal = rdp(10)),
        ) {
            XaniText(title, Type.LabelBold, color = Ink, fontSizeOverride = 13f)
            XaniText(body, Type.Caption, color = Sub, fontSizeOverride = 11f, modifier = Modifier.padding(top = rdp(4)))
        }
        Box(Modifier.size(rdp(36)), contentAlignment = Alignment.Center) { mark() }
    }
}

@Composable
private fun CrownMark(size: Dp) = VectorCanvas(
    listOf(
        VShape.D("M4 16.4h16L18.2 8.6l-3.6 2.4L12 5.2 9.4 11 5.8 8.6z", fill(Color(0xFFFFE082))),
        VShape.Box(5.2f, 16.4f, 13.6f, 2.2f, 0.8f, fill(Color(0xFFFFE082))),
    ),
    24f,
    Modifier.size(size),
)

@Composable
private fun AgeMark(label: String) {
    Box(
        Modifier
            .size(rdp(34))
            .clip(CircleShape)
            .border(rdp(1.6f), MarkRed, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = MarkRed, fontSizeOverride = if (label.length > 2) 10f else 12f, maxLines = 1)
    }
}

@Composable
private fun PrivacyMark() {
    Box(
        Modifier
            .size(rdp(34))
            .clip(CircleShape)
            .border(rdp(1.8f), MarkRed, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        VectorCanvas(
            listOf(VShape.D("M5.5 12.5l4 4 9-10", stroke(MarkRed, 2.2f))),
            24f,
            Modifier.size(rdp(18)),
        )
    }
}

@Composable
private fun AlertMark() {
    Box(
        Modifier
            .size(rdp(34))
            .clip(CircleShape)
            .border(rdp(1.8f), MarkRed, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        VectorCanvas(
            listOf(
                VShape.D("M12 6.4v9", stroke(MarkRed, 2.2f)),
                VShape.Circle(12f, 18.4f, 1.3f, fill(MarkRed)),
            ),
            24f,
            Modifier.size(rdp(18)),
        )
    }
}

@Composable
private fun BanMark() {
    VectorCanvas(
        listOf(
            VShape.Circle(12f, 12f, 9.2f, stroke(MarkRed, 2f)),
            VShape.D("M5.8 5.8l12.4 12.4", stroke(MarkRed, 2f)),
        ),
        24f,
        Modifier.size(rdp(34)),
    )
}
