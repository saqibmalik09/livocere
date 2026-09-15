package app.xani.feature.home

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

@Composable
internal fun LiveGrid(
    tiles: List<LiveTile>,
    copy: Copy,
    modifier: Modifier = Modifier,
) {
    val bottom = LocalFeedBottomReserve.current
    LazyVerticalGrid(
        columns = GridCells.Fixed(2),
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(
            start = rdp(3),
            end = rdp(3),
            top = rdp(8),
            bottom = bottom + rdp(8),
        ),
        horizontalArrangement = Arrangement.spacedBy(rdp(3)),
        verticalArrangement = Arrangement.spacedBy(rdp(3)),
    ) {
        items(tiles, key = { it.id }) { tile ->
            LiveCard(tile, copy)
        }
    }
}

@Composable
private fun LiveCard(tile: LiveTile, copy: Copy) {
    val color = Color(tile.color)
    Box(
        modifier = Modifier
            .aspectRatio(9f / 14f)
            .clip(RoundedCornerShape(rdp(10)))
            .drawWithCache {
                val brush = Brush.linearGradient(
                    colors = listOf(color, Color.Black),
                    start = Offset.Zero,
                    end = Offset(size.width, size.height),
                )
                onDrawBehind { drawRect(brush) }
            }
            .pressable(role = Role.Button, onClick = { }),
    ) {
        Box(
            Modifier
                .fillMaxSize()
                .drawWithCache {
                    val brush = Brush.verticalGradient(
                        colors = listOf(Color.Transparent, Color.Black.copy(alpha = 0.75f)),
                        startY = size.height * 0.45f,
                    )
                    onDrawBehind { drawRect(brush) }
                },
        )
        Box(
            modifier = Modifier
                .align(Alignment.TopStart)
                .padding(rdp(8))
                .clip(RoundedCornerShape(rdp(5)))
                .background(Dark.Accent)
                .padding(horizontal = rdp(7), vertical = rdp(2)),
        ) {
            XaniText(copy.t(Copy.LiveBadge), Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
        }
        Box(
            modifier = Modifier
                .align(Alignment.TopEnd)
                .padding(rdp(8))
                .clip(RoundedCornerShape(rdp(10)))
                .background(Color.Black.copy(alpha = 0.55f))
                .padding(horizontal = rdp(7), vertical = rdp(2)),
        ) {
            XaniText(tile.viewers, Type.Caption, color = Color.White, fontSizeOverride = 10f)
        }
        Column(
            modifier = Modifier
                .align(Alignment.BottomStart)
                .fillMaxWidth()
                .padding(rdp(8)),
        ) {
            XaniText(tile.name, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
            XaniText(
                tile.category,
                Type.Caption,
                color = Color.White.copy(alpha = 0.65f),
                fontSizeOverride = 11f,
            )
        }
    }
}
