package app.xani.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Light
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.theme.responsive

@Composable
fun LightField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    modifier: Modifier = Modifier,
    keyboardType: KeyboardType = KeyboardType.Text,
    imeAction: ImeAction = ImeAction.Next,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    maxChars: Int = 120,
    trailing: (@Composable () -> Unit)? = null,
) {
    val interaction = remember { MutableInteractionSource() }
    val focused by interaction.collectIsFocusedAsState()
    val borderColor by animateColorAsState(
        targetValue = if (focused) Dark.Primary else Light.BorderStrong,
        label = "fieldBorder",
    )
    val shape = RoundedCornerShape(rdp(6))

    BasicTextField(
        value = value,
        onValueChange = { if (it.length <= maxChars) onValueChange(it) },
        modifier = modifier.fillMaxWidth(),
        textStyle = Type.Body.responsive().copy(color = Light.Text),
        singleLine = true,
        cursorBrush = SolidColor(Dark.Primary),
        keyboardOptions = KeyboardOptions(keyboardType = keyboardType, imeAction = imeAction),
        visualTransformation = visualTransformation,
        interactionSource = interaction,
        decorationBox = { field ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(rdp(52))
                    .clip(shape)
                    .background(Light.Input)
                    .border(rdp(1.5f), borderColor, shape)
                    .padding(horizontal = rdp(16)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(Modifier.weight(1f)) {
                    if (value.isEmpty()) {
                        XaniText(
                            text = placeholder,
                            style = Type.Body,
                            color = Light.Muted,
                            maxLines = 1,
                        )
                    }
                    field()
                }
                trailing?.let {
                    Box(Modifier.padding(start = rdp(8))) { it() }
                }
            }
        },
    )
}

@Composable
fun PasswordField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    revealed: Boolean,
    onToggleReveal: () -> Unit,
    modifier: Modifier = Modifier,
    imeAction: ImeAction = ImeAction.Next,
    showStrength: Boolean = false,
) {
    Column(modifier) {
        LightField(
            value = value,
            onValueChange = onValueChange,
            placeholder = placeholder,
            keyboardType = KeyboardType.Password,
            imeAction = imeAction,
            maxChars = 72,
            visualTransformation = if (revealed) {
                VisualTransformation.None
            } else {
                PasswordVisualTransformation()
            },
            trailing = {
                Box(
                    Modifier
                        .size(rdp(28))
                        .pressable(onClick = onToggleReveal),
                    contentAlignment = Alignment.Center,
                ) {
                    if (revealed) {
                        EyeOffIcon(size = rdp(20), tint = Light.Muted)
                    } else {
                        EyeIcon(size = rdp(20), tint = Light.Muted)
                    }
                }
            },
        )

        if (showStrength && value.isNotEmpty()) {
            val strength = passwordStrength(value)
            val color = StrengthColors[strength]
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(6)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(4)),
            ) {
                repeat(3) { index ->
                    Box(
                        Modifier
                            .weight(1f)
                            .height(rdp(3))
                            .clip(RoundedCornerShape(rdp(2)))
                            .background(if (index <= strength) color else Light.Border),
                    )
                }
                XaniText(
                    text = StrengthLabels[strength],
                    style = Type.Micro.copy(fontWeight = Type.LabelBold.fontWeight),
                    color = color,
                    modifier = Modifier.padding(start = rdp(4)),
                )
            }
        }
    }
}

private val StrengthColors = listOf(Dark.Accent, Dark.Warning, Dark.Success)
private val StrengthLabels = listOf("Weak", "Fair", "Strong")

fun passwordStrength(value: String): Int = when {
    value.length < 4 -> 0
    value.length < 8 -> 1
    else -> 2
}

/**
 * One real text field behind six painted cells. A single field means the whole code
 * can be pasted or filled by the SMS suggestion strip, and there is no cross-field
 * focus juggling to get wrong.
 */
@Composable
fun OtpInput(
    code: String,
    onCodeChange: (String) -> Unit,
    length: Int,
    verified: Boolean,
    modifier: Modifier = Modifier,
) {
    BasicTextField(
        value = code,
        onValueChange = { raw -> onCodeChange(raw.filter(Char::isDigit).take(length)) },
        modifier = modifier,
        textStyle = Type.Otp.responsive().copy(color = Color.Transparent),
        singleLine = true,
        cursorBrush = SolidColor(Color.Transparent),
        keyboardOptions = KeyboardOptions(
            keyboardType = KeyboardType.NumberPassword,
            imeAction = ImeAction.Done,
        ),
        decorationBox = { innerTextField ->
            Box {
                // The real field stays composed (transparent) so focus, IME, paste and
                // SMS autofill keep working; the painted cells render on top of it.
                innerTextField()
                Row(horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
                    repeat(length) { index ->
                        OtpCell(
                            digit = code.getOrNull(index)?.toString().orEmpty(),
                            verified = verified,
                        )
                    }
                }
            }
        },
    )
}

@Composable
private fun OtpCell(digit: String, verified: Boolean) {
    val filled = digit.isNotEmpty()
    val shape = RoundedCornerShape(rdp(14))
    val border = when {
        verified -> Dark.Success
        filled -> Dark.Primary.copy(alpha = 0.7f)
        else -> Dark.Primary.copy(alpha = 0.18f)
    }

    Box(
        modifier = Modifier
            .width(rdp(46))
            .height(rdp(58))
            .clip(shape)
            .background(
                if (filled) Dark.Primary.copy(alpha = 0.14f) else Color.White.copy(alpha = 0.04f),
            )
            .border(rdp(1.5f), border, shape),
        contentAlignment = Alignment.Center,
    ) {
        if (filled) {
            XaniText(text = digit, style = Type.Otp, color = Dark.Foreground)
        }
    }
}
