package app.xani.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.snapping.rememberSnapFlingBehavior
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.text.style.TextAlign
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Light
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.map

private val MonthLabels = arrayOf(
    "Jan", "Feb", "Mar", "Apr", "May", "Jun",
    "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
)

private val ConsumeLeftoverVertical = object : NestedScrollConnection {
    override fun onPostScroll(
        consumed: Offset,
        available: Offset,
        source: NestedScrollSource,
    ): Offset = Offset(0f, available.y)
}

/**
 * TikTok-style drum picker: month / day / year. Wheels snap, leftover vertical
 * motion is consumed so the parent auth scroller does not steal the gesture, and
 * there is no text-mask OffsetMapping that can crash while typing.
 */
@Composable
fun BirthdayPicker(
    month: Int,
    day: Int,
    year: Int,
    minYear: Int,
    maxYear: Int,
    onMonthChange: (Int) -> Unit,
    onDayChange: (Int) -> Unit,
    onYearChange: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val days = remember(month, year) { daysInMonth(month, year) }
    val years = remember(minYear, maxYear) { (minYear..maxYear).toList() }
    val shape = RoundedCornerShape(rdp(6))

    Box(
        modifier
            .fillMaxWidth()
            .clip(shape)
            .background(Light.Input)
            .border(rdp(1.5f), Light.BorderStrong, shape)
            .nestedScroll(ConsumeLeftoverVertical),
    ) {
        Box(
            Modifier
                .align(Alignment.Center)
                .fillMaxWidth()
                .height(rdp(36))
                .background(Dark.Primary.copy(alpha = 0.06f)),
        )
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(rdp(180)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            WheelColumn(
                items = MonthLabels,
                selectedIndex = (month - 1).coerceIn(0, 11),
                onSelectedIndex = { onMonthChange(it + 1) },
                modifier = Modifier.weight(1.15f),
            )
            WheelColumn(
                items = remember(days) { Array(days) { i -> (i + 1).toString() } },
                selectedIndex = (day - 1).coerceIn(0, days - 1),
                onSelectedIndex = { onDayChange(it + 1) },
                modifier = Modifier.weight(0.85f),
            )
            WheelColumn(
                items = remember(years) { years.map { it.toString() }.toTypedArray() },
                selectedIndex = (year - minYear).coerceIn(0, years.lastIndex),
                onSelectedIndex = { onYearChange(minYear + it) },
                modifier = Modifier.weight(1.15f),
            )
        }
    }
}

@Composable
private fun WheelColumn(
    items: Array<String>,
    selectedIndex: Int,
    onSelectedIndex: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val itemHeight = rdp(36)
    val visible = 5
    val pad = itemHeight * 2
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = selectedIndex)
    val fling = rememberSnapFlingBehavior(lazyListState = listState)

    LaunchedEffect(selectedIndex, items.size) {
        val clamped = selectedIndex.coerceIn(0, items.lastIndex.coerceAtLeast(0))
        if (listState.firstVisibleItemIndex != clamped) {
            listState.scrollToItem(clamped)
        }
    }

    LaunchedEffect(listState, items.size) {
        snapshotFlow { listState.isScrollInProgress to listState.firstVisibleItemIndex }
            .filter { (moving, _) -> !moving }
            .map { (_, index) -> index.coerceIn(0, items.lastIndex.coerceAtLeast(0)) }
            .distinctUntilChanged()
            .collect { index ->
                if (index != selectedIndex) onSelectedIndex(index)
            }
    }

    val fade = remember {
        Brush.verticalGradient(listOf(Light.Input, Color.Transparent))
    }
    val fadeBottom = remember {
        Brush.verticalGradient(listOf(Color.Transparent, Light.Input))
    }

    Box(modifier.fillMaxHeight()) {
        LazyColumn(
            state = listState,
            flingBehavior = fling,
            contentPadding = PaddingValues(vertical = pad),
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier.fillMaxSize(),
        ) {
            items(items.size, key = { it }) { index ->
                val active = index == listState.firstVisibleItemIndex
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(itemHeight),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(
                        text = items[index],
                        style = if (active) Type.LabelBold else Type.Caption,
                        color = if (active) Light.Text else Light.Hint,
                        align = TextAlign.Center,
                        maxLines = 1,
                    )
                }
            }
        }

        Box(
            Modifier
                .align(Alignment.TopCenter)
                .fillMaxWidth()
                .height(pad)
                .background(fade),
        )
        Box(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .height(pad)
                .background(fadeBottom),
        )
    }
}

fun daysInMonth(month: Int, year: Int): Int = when (month) {
    1, 3, 5, 7, 8, 10, 12 -> 31
    4, 6, 9, 11 -> 30
    2 -> if (isLeapYear(year)) 29 else 28
    else -> 31
}

private fun isLeapYear(year: Int): Boolean =
    (year % 4 == 0 && year % 100 != 0) || year % 400 == 0
