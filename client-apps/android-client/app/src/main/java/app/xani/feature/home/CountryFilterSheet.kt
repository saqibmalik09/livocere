package app.xani.feature.home

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.style.TextAlign
import app.xani.feature.auth.help.DialCountries
import app.xani.feature.auth.help.DialCountry
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import java.util.Locale
import kotlinx.coroutines.launch

private val SheetInk = Color(0xFF2A2A32)
private val SheetMute = Color(0xFF9A9AAA)
private val SheetPlace = Color(0xFFB0B0BE)
private val SheetPill = Color(0xFFF3F0F7)
private val SheetAccent = Color(0xFFB44CFF)
private val SheetRail = Color(0xFFC4C4CE)

private val HotGroups = listOf(
    listOf("IN", "BD", "NP", "PK"),
    listOf("US", "PH", "GB"),
    listOf("NG", "GH", "DE", "FR"),
    listOf("EC", "AR", "VE", "BR"),
    listOf("EG", "BH", "AE", "SY"),
    listOf("TW", "MY", "VN"),
    listOf("LA", "TH"),
    listOf("OM", "AM", "KZ"),
)

private val HotNamed = listOf("BR", "SA", "US", "PH", "NG", "EG", "PK", "IN")

private val Az = ('A'..'Z').toList()

internal fun isoFlag(iso: String): String {
    val c = iso.trim().uppercase(Locale.US)
    if (c.length != 2) return "🌍"
    val a = c[0]
    val b = c[1]
    if (a !in 'A'..'Z' || b !in 'A'..'Z') return "🌍"
    return String(intArrayOf(0x1F1E6 + (a - 'A'), 0x1F1E6 + (b - 'A')), 0, 2)
}

private sealed class SheetBlock {
    abstract val jump: Char
    data object HotHead : SheetBlock() {
        override val jump = '#'
    }
    data object HotGroups : SheetBlock() {
        override val jump = '#'
    }
    data object HotNamed : SheetBlock() {
        override val jump = '#'
    }
    data class Head(val ch: Char) : SheetBlock() {
        override val jump = ch
    }
    data class Body(val ch: Char, val countries: List<DialCountry>) : SheetBlock() {
        override val jump = ch
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun CountryFilterSheet(
    copy: Copy,
    selected: String,
    onSelect: (String) -> Unit,
    onClose: () -> Unit,
) {
    BackHandler(onBack = onClose)
    var query by remember { mutableStateOf("") }
    val byIso = remember { DialCountries.all.associateBy { it.iso.uppercase(Locale.US) } }
    val hotNamed = remember(byIso) { HotNamed.mapNotNull { byIso[it] } }
    val sections = remember(query) { DialCountries.grouped(query) }
    val searching = query.isNotBlank()
    val blocks = remember(sections, searching) {
        buildList {
            if (!searching) {
                add(SheetBlock.HotHead)
                add(SheetBlock.HotGroups)
                add(SheetBlock.HotNamed)
            }
            sections.forEach { sec ->
                add(SheetBlock.Head(sec.letter))
                add(SheetBlock.Body(sec.letter, sec.countries))
            }
        }
    }
    val jumpAt = remember(blocks) {
        buildMap {
            blocks.forEachIndexed { i, b -> if (b.jump !in this) put(b.jump, i) }
        }
    }
    val listState = rememberLazyListState()
    val scope = rememberCoroutineScope()
    val activeLetter = blocks.getOrNull(listState.firstVisibleItemIndex)?.jump ?: '#'
    val selectedCodes = remember(selected) {
        if (selected == "ALL") emptySet()
        else selected.split(',').map { it.trim().uppercase(Locale.US) }.filter { it.length == 2 }.toSet()
    }

    fun pick(code: String) = onSelect(code)

    Box(Modifier.fillMaxSize()) {
        Box(
            Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.28f))
                .pressable(pressedScale = 1f, onClick = onClose),
        )
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .fillMaxHeight()
                .statusBarsPadding()
                .padding(top = rdp(48))
                .clip(RoundedCornerShape(topStart = rdp(22), topEnd = rdp(22)))
                .background(Color.White)
                .navigationBarsPadding()
                .imePadding(),
        ) {
            Box(
                Modifier
                    .padding(top = rdp(10), bottom = rdp(8))
                    .align(Alignment.CenterHorizontally)
                    .width(rdp(36))
                    .height(rdp(4))
                    .clip(RoundedCornerShape(rdp(2)))
                    .background(Color(0xFFD8D8E0)),
            )
            Row(
                Modifier
                    .padding(horizontal = rdp(16), vertical = rdp(4))
                    .fillMaxWidth()
                    .height(rdp(44))
                    .clip(RoundedCornerShape(rdp(22)))
                    .background(SheetPill)
                    .padding(horizontal = rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                SearchGlyph(SheetPlace, rdp(16))
                Spacer(Modifier.width(rdp(8)))
                BasicTextField(
                    value = query,
                    onValueChange = { query = it.take(40) },
                    textStyle = Type.Caption.copy(color = SheetInk),
                    cursorBrush = SolidColor(SheetAccent),
                    singleLine = true,
                    modifier = Modifier.weight(1f),
                    decorationBox = { inner ->
                        Box {
                            if (query.isEmpty()) {
                                XaniText(
                                    copy.t(Copy.LiveSearchCountry),
                                    Type.Caption,
                                    color = SheetPlace,
                                    fontSizeOverride = 14f,
                                )
                            }
                            inner()
                        }
                    },
                )
            }
            Box(
                Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .padding(top = rdp(8)),
            ) {
                if (blocks.isEmpty()) {
                    XaniText(
                        copy.t(Copy.LiveNoCountries),
                        Type.Caption,
                        color = SheetMute,
                        fontSizeOverride = 13f,
                        modifier = Modifier
                            .align(Alignment.Center)
                            .padding(rdp(24)),
                        align = TextAlign.Center,
                    )
                } else {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(
                            start = rdp(16),
                            end = rdp(28),
                            bottom = rdp(24),
                        ),
                        verticalArrangement = Arrangement.spacedBy(rdp(10)),
                    ) {
                        itemsIndexed(blocks, key = { i, b ->
                            when (b) {
                                SheetBlock.HotHead -> "hot-h"
                                SheetBlock.HotGroups -> "hot-g"
                                SheetBlock.HotNamed -> "hot-n"
                                is SheetBlock.Head -> "h-${b.ch}"
                                is SheetBlock.Body -> "b-${b.ch}-$i"
                            }
                        }) { _, block ->
                            when (block) {
                                SheetBlock.HotHead -> {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                                    ) {
                                        XaniText("🔥", Type.Label, fontSizeOverride = 14f)
                                        XaniText(
                                            copy.t(Copy.LiveCountryHot),
                                            Type.LabelBold,
                                            color = Color(0xFF5C5C6A),
                                            fontSizeOverride = 14f,
                                        )
                                    }
                                }
                                SheetBlock.HotGroups -> {
                                    FlowRow(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                                        verticalArrangement = Arrangement.spacedBy(rdp(8)),
                                    ) {
                                        HotGroups.forEach { group ->
                                            val codes = group.joinToString(",")
                                            val on = selectedCodes == group.map { it.uppercase(Locale.US) }.toSet()
                                            FlagCluster(
                                                flags = group.map(::isoFlag),
                                                on = on,
                                                onClick = { pick(codes) },
                                            )
                                        }
                                    }
                                }
                                SheetBlock.HotNamed -> {
                                    FlowRow(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                                        verticalArrangement = Arrangement.spacedBy(rdp(8)),
                                    ) {
                                        hotNamed.forEach { c ->
                                            NamedCountryChip(
                                                flag = isoFlag(c.iso),
                                                name = c.name,
                                                on = selectedCodes.size == 1 && selectedCodes.contains(c.iso.uppercase(Locale.US)),
                                                onClick = { pick(c.iso) },
                                            )
                                        }
                                    }
                                }
                                is SheetBlock.Head -> {
                                    XaniText(
                                        block.ch.toString(),
                                        Type.LabelBold,
                                        color = SheetMute,
                                        fontSizeOverride = 14f,
                                        modifier = Modifier.padding(top = rdp(6)),
                                    )
                                }
                                is SheetBlock.Body -> {
                                    FlowRow(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                                        verticalArrangement = Arrangement.spacedBy(rdp(8)),
                                    ) {
                                        block.countries.forEach { c ->
                                            NamedCountryChip(
                                                flag = isoFlag(c.iso),
                                                name = c.name,
                                                on = selectedCodes.size == 1 && selectedCodes.contains(c.iso.uppercase(Locale.US)),
                                                onClick = { pick(c.iso) },
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                Column(
                    Modifier
                        .align(Alignment.TopEnd)
                        .padding(end = rdp(4), top = rdp(6)),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    val letters = listOf('#') + Az
                    letters.forEach { ch ->
                        val on = activeLetter == ch
                        val enabled = jumpAt.containsKey(ch)
                        Box(
                            Modifier
                                .size(rdp(16))
                                .clip(CircleShape)
                                .background(if (on) SheetAccent.copy(alpha = 0.12f) else Color.Transparent)
                                .pressable(enabled = enabled, onClick = {
                                    jumpAt[ch]?.let { i -> scope.launch { listState.animateScrollToItem(i) } }
                                }),
                            contentAlignment = Alignment.Center,
                        ) {
                            XaniText(
                                ch.toString(),
                                Type.Micro,
                                color = when {
                                    on -> SheetAccent
                                    enabled -> SheetRail
                                    else -> SheetRail.copy(alpha = 0.35f)
                                },
                                fontSizeOverride = 10f,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun FlagCluster(flags: List<String>, on: Boolean, onClick: () -> Unit) {
    val shape = RoundedCornerShape(rdp(20))
    Row(
        Modifier
            .clip(shape)
            .background(SheetPill)
            .then(if (on) Modifier.border(rdp(1), SheetAccent, shape) else Modifier)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(10), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
    ) {
        flags.forEach { flag ->
            XaniText(flag, Type.Label, fontSizeOverride = 16f)
        }
    }
}

@Composable
private fun NamedCountryChip(flag: String, name: String, on: Boolean, onClick: () -> Unit) {
    val shape = RoundedCornerShape(rdp(20))
    Row(
        Modifier
            .clip(shape)
            .background(if (on) Color(0xFFF3E8FF) else SheetPill)
            .then(if (on) Modifier.border(rdp(1), SheetAccent, shape) else Modifier)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
    ) {
        XaniText(flag, Type.Label, fontSizeOverride = 15f)
        XaniText(
            name,
            Type.Caption,
            color = if (on) SheetAccent else SheetInk,
            fontSizeOverride = 13f,
        )
    }
}
