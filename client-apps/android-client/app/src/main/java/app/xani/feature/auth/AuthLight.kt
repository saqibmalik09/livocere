package app.xani.feature.auth

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import app.xani.i18n.AppLang
import app.xani.i18n.Copy
import app.xani.ui.components.CheckIcon
import app.xani.ui.components.GlobeIcon
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.components.rememberPressScale
import app.xani.ui.theme.LightColors
import app.xani.ui.theme.Type
import app.xani.ui.theme.XaniColors
import app.xani.ui.theme.rdp
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

internal object AuthLight {
    val Page = Color(0xFFFFFFFF)
    val SkyTop = Color(0xFFB7DFFF)
    val SkyMid = Color(0xFFEAF6FF)
    val Teal = Color(0xFF2EC4B6)
    val Purple = Color(0xFFB794F6)
    val Ink = Color(0xFF1C1C1C)
    val Sub = Color(0xFF8A8A8A)
    val Mute = Color(0xFFB0B0B0)
    val Field = Color(0xFFF3F4F6)
    val Chip = Color(0xFFF4F5F7)
    val Line = Color(0xFFE6E8EC)
    val Agree = Color(0xFF22C55E)
    val Warn = Color(0xFFE8A317)
    val Sky: Brush = Brush.verticalGradient(
        0f to SkyTop,
        0.34f to SkyMid,
        0.62f to Page,
    )
    val SheetColors: XaniColors = LightColors.copy(
        Background = Page,
        Surface = Chip,
        Input = Field,
    )
}

@Composable
internal fun AuthFireworks(modifier: Modifier = Modifier) {
    val bursts = remember {
        listOf(
            Burst(0.16f, 0.34f, 1f, Color(0xFFFFD54A)),
            Burst(0.84f, 0.26f, 0.88f, Color(0xFFFFB7D5)),
            Burst(0.50f, 0.14f, 0.72f, Color(0xFFFFF3C4)),
            Burst(0.32f, 0.10f, 0.48f, Color(0xFFB3E5FC)),
            Burst(0.70f, 0.42f, 0.52f, Color(0xFFFFCC80)),
        )
    }
    Canvas(modifier.fillMaxWidth().height(rdp(168))) {
        bursts.forEach { burst ->
            val cx = size.width * burst.nx
            val cy = size.height * burst.ny
            val radius = size.minDimension * 0.13f * burst.scale
            drawCircle(burst.color.copy(alpha = 0.20f), radius = radius, center = Offset(cx, cy))
            drawCircle(Color.White.copy(alpha = 0.62f), radius = radius * 0.10f, center = Offset(cx, cy))
            val rays = 12
            for (i in 0 until rays) {
                val angle = (i / rays.toFloat()) * 2f * PI.toFloat()
                val inner = radius * 0.16f
                val outer = radius * 0.88f
                drawLine(
                    color = burst.color.copy(alpha = 0.58f),
                    start = Offset(cx + cos(angle) * inner, cy + sin(angle) * inner),
                    end = Offset(cx + cos(angle) * outer, cy + sin(angle) * outer),
                    strokeWidth = 2.1f * burst.scale,
                    cap = StrokeCap.Round,
                )
            }
        }
    }
}

@Composable
internal fun AuthFillCta(
    text: String,
    fill: Color,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    loading: Boolean = false,
    leading: (@Composable () -> Unit)? = null,
) {
    val interaction = remember { MutableInteractionSource() }
    val active = enabled && !loading
    val scale = rememberPressScale(interaction, active)
    val shape = RoundedCornerShape(rdp(28))
    val wash = if (enabled) fill else fill.copy(alpha = 0.38f)
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(rdp(52))
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .then(
                if (enabled) {
                    Modifier.shadow(
                        elevation = rdp(10),
                        shape = shape,
                        spotColor = fill.copy(alpha = 0.42f),
                        ambientColor = fill.copy(alpha = 0.22f),
                    )
                } else {
                    Modifier
                },
            )
            .clip(shape)
            .background(wash)
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = active,
                role = Role.Button,
                onClick = onClick,
            ),
        contentAlignment = Alignment.Center,
    ) {
        if (loading) {
            Spinner(size = rdp(20))
        } else {
            XaniText(
                text = text,
                style = Type.LabelStrong,
                color = Color.White,
            )
            if (leading != null) {
                Box(
                    modifier = Modifier
                        .align(Alignment.CenterStart)
                        .padding(start = rdp(18)),
                ) {
                    leading()
                }
            }
        }
    }
}

@Composable
internal fun AuthRoundAction(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    loading: Boolean = false,
    content: @Composable () -> Unit,
) {
    Box(
        modifier = modifier
            .size(rdp(56))
            .clip(CircleShape)
            .background(AuthLight.Chip)
            .border(rdp(1f), AuthLight.Line, CircleShape)
            .pressable(onClick = onClick)
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) {
        if (loading) Spinner(size = rdp(20), tint = AuthLight.Ink) else content()
    }
}

@Composable
internal fun AuthFieldLabel(text: String) {
    XaniText(
        text = text,
        style = Type.LabelStrong,
        color = AuthLight.Ink,
        fontSizeOverride = 15f,
    )
}

@Composable
internal fun AuthAgreeRow(
    copy: Copy,
    agreed: Boolean,
    highlight: Boolean,
    onToggle: () -> Unit,
    onOpenUserPolicy: () -> Unit,
    onOpenPrivacy: () -> Unit,
) {
    val boxFill = if (agreed) AuthLight.Agree else Color.Transparent
    val boxLine = when {
        highlight -> AuthLight.Warn
        agreed -> AuthLight.Agree
        else -> AuthLight.Line
    }
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        Box(
            modifier = Modifier
                .size(rdp(20))
                .clip(CircleShape)
                .background(boxFill)
                .border(rdp(1.6f), boxLine, CircleShape)
                .pressable(onClick = { if (!agreed) onToggle() }),
            contentAlignment = Alignment.Center,
        ) {
            if (agreed) CheckIcon(size = rdp(11), tint = Color.White)
        }
        Row(
            modifier = Modifier.padding(start = rdp(8)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            XaniText(
                text = copy.t(Copy.AuthAgree) + " ",
                style = Type.Caption,
                color = AuthLight.Ink,
                maxLines = 1,
                modifier = Modifier.pressable(onClick = { if (!agreed) onToggle() }),
            )
            XaniText(
                text = "《${copy.t(Copy.AuthUserPolicy)}》",
                style = Type.Caption.copy(fontWeight = FontWeight.SemiBold),
                color = AuthLight.Ink,
                maxLines = 1,
                modifier = Modifier.pressable(role = Role.Button, onClick = onOpenUserPolicy),
            )
            XaniText(
                text = " ${copy.t(Copy.AuthAnd)} ",
                style = Type.Caption,
                color = AuthLight.Ink,
                maxLines = 1,
            )
            XaniText(
                text = "《${copy.t(Copy.AuthPrivacyPolicy)}》",
                style = Type.Caption.copy(fontWeight = FontWeight.SemiBold),
                color = AuthLight.Ink,
                maxLines = 1,
                modifier = Modifier.pressable(role = Role.Button, onClick = onOpenPrivacy),
            )
        }
    }
}

@Composable
internal fun AuthLangChip() {
    val lang by AppLang.current.collectAsState()
    var open by remember { mutableStateOf(false) }
    val shape = RoundedCornerShape(rdp(20))
    Box {
        Row(
            modifier = Modifier
                .clip(shape)
                .background(Color.White.copy(alpha = 0.78f))
                .border(rdp(1f), Color.White, shape)
                .pressable(onClick = { open = !open })
                .padding(horizontal = rdp(12), vertical = rdp(7)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(6)),
        ) {
            GlobeIcon(size = rdp(14), tint = AuthLight.Ink)
            XaniText(
                text = AppLang.label(lang),
                style = Type.Caption,
                color = AuthLight.Ink,
                maxLines = 1,
            )
        }
        if (open) {
            val menu = RoundedCornerShape(rdp(14))
            Column(
                modifier = Modifier
                    .padding(top = rdp(36))
                    .shadow(rdp(10), menu)
                    .clip(menu)
                    .background(Color.White)
                    .border(rdp(1f), AuthLight.Line, menu),
            ) {
                AppLang.choices().forEach { code ->
                    XaniText(
                        text = AppLang.label(code),
                        style = if (code == lang) Type.LabelStrong else Type.Caption,
                        color = AuthLight.Ink,
                        modifier = Modifier
                            .pressable(onClick = {
                                AppLang.select(code)
                                open = false
                            })
                            .padding(horizontal = rdp(18), vertical = rdp(11)),
                    )
                }
            }
        }
    }
}

@Composable
internal fun AuthSwitchRow(
    prompt: String,
    action: String,
    onClick: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        XaniText(text = prompt, style = Type.Caption, color = AuthLight.Sub)
        XaniText(
            text = " $action",
            style = Type.Caption.copy(fontWeight = FontWeight.SemiBold),
            color = AuthLight.Purple,
            modifier = Modifier.pressable(role = Role.Button, onClick = onClick),
        )
    }
}

private data class Burst(val nx: Float, val ny: Float, val scale: Float, val color: Color)
