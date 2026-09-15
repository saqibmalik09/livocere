package app.xani.feature.profile

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.xani.core.device.DeviceClass
import app.xani.core.isolate.LocalFeatureHost
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.i18n.Copy
import app.xani.ui.brand.LocalBrand
import app.xani.ui.components.SearchIcon
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Colors
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.theme.responsive
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

enum class ProfileFilter { Posts, Private, Saved, Liked }
enum class ProfileSort { Latest, Popular }

@Composable
fun ProfileScreen(
    copy: Copy,
    device: DeviceClass,
) {
    val host = LocalFeatureHost.current
    val brand = LocalBrand.current
    val envelope = host.run(app.xani.core.result.Envelope.fail<ProfileSnapshot>("unavailable", "profile")) {
        ProfileStore.load()
    }
    val snapshot = envelope.data
    val bottom = LocalFeedBottomReserve.current
    val handle = copy.t(Copy.YouHandle, "wordmark" to brand.wordmark)

    var filter by rememberSaveable { mutableStateOf(ProfileFilter.Posts) }
    var sort by rememberSaveable { mutableStateOf(ProfileSort.Latest) }
    var showSearch by rememberSaveable { mutableStateOf(false) }
    var query by rememberSaveable { mutableStateOf("") }
    var status by rememberSaveable { mutableStateOf(copy.t(Copy.ProfileStatus)) }
    var editingStatus by rememberSaveable { mutableStateOf(false) }
    var draft by rememberSaveable { mutableStateOf(status) }

    val posts = remember(snapshot, sort, query) {
        val raw = snapshot?.posts.orEmpty()
        val sorted = if (sort == ProfileSort.Popular) raw.sortedByDescending { it.rank } else raw
        if (query.isBlank()) sorted
        else sorted.filter { it.views.contains(query, ignoreCase = true) }
    }

    LazyVerticalGrid(
        columns = GridCells.Fixed(3),
        modifier = Modifier
            .fillMaxSize()
            .background(Colors.Background)
            .statusBarsPadding(),
        contentPadding = PaddingValues(bottom = bottom + rdp(8)),
        horizontalArrangement = Arrangement.spacedBy(rdp(2)),
        verticalArrangement = Arrangement.spacedBy(rdp(2)),
    ) {
        item(span = { GridItemSpan(3) }, key = "header") {
            Header(
                copy = copy,
                handle = handle,
                snapshot = snapshot,
                showSearch = showSearch,
                query = query,
                onSearchToggle = {
                    showSearch = !showSearch
                    if (!showSearch) query = ""
                },
                onQuery = { query = it },
                status = status,
                editingStatus = editingStatus,
                draft = draft,
                onEditStatus = {
                    draft = status
                    editingStatus = true
                },
                onDraft = { if (it.length <= 40) draft = it },
                onSaveStatus = {
                    status = draft
                    editingStatus = false
                },
                filter = filter,
                onFilter = { filter = it },
                sort = sort,
                onSort = { sort = it },
            )
        }
        items(posts, key = { it.id }) { post ->
            PostCell(post, device)
        }
    }
}

@Composable
private fun Header(
    copy: Copy,
    handle: String,
    snapshot: ProfileSnapshot?,
    showSearch: Boolean,
    query: String,
    onSearchToggle: () -> Unit,
    onQuery: (String) -> Unit,
    status: String,
    editingStatus: Boolean,
    draft: String,
    onEditStatus: () -> Unit,
    onDraft: (String) -> Unit,
    onSaveStatus: () -> Unit,
    filter: ProfileFilter,
    onFilter: (ProfileFilter) -> Unit,
    sort: ProfileSort,
    onSort: (ProfileSort) -> Unit,
) {
    val context = LocalContext.current
    Column(Modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = rdp(20), end = rdp(20), top = rdp(14)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Hit(onClick = { }) { Hamburger() }
            Spacer(Modifier.weight(1f))
            XaniText(handle, Type.LabelBold, color = Colors.Text, fontSizeOverride = 16f)
            Spacer(Modifier.weight(1f))
            Box(
                modifier = Modifier
                    .size(rdp(34))
                    .clip(CircleShape)
                    .background(if (showSearch) Dark.Primary.copy(alpha = 0.1f) else Colors.Surface)
                    .border(rdp(1), Colors.Border, CircleShape)
                    .pressable(onClick = onSearchToggle),
                contentAlignment = Alignment.Center,
            ) {
                SearchIcon(rdp(16), if (showSearch) Dark.Primary else Colors.Muted)
            }
            Spacer(Modifier.width(rdp(8)))
            Hit(onClick = { }) { MoreDots() }
        }

        if (showSearch) {
            Row(
                modifier = Modifier
                    .padding(start = rdp(20), end = rdp(20), top = rdp(10))
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(Colors.Surface)
                    .border(rdp(1), Colors.BorderStrong, RoundedCornerShape(rdp(12)))
                    .padding(horizontal = rdp(14), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                SearchIcon(rdp(14), Dark.Primary)
                BasicTextField(
                    value = query,
                    onValueChange = onQuery,
                    singleLine = true,
                    textStyle = Type.Label.responsive().copy(color = Colors.Text),
                    cursorBrush = SolidColor(Dark.Primary),
                    modifier = Modifier.weight(1f),
                    decorationBox = { inner ->
                        if (query.isEmpty()) {
                            XaniText(copy.t(Copy.ProfileSearch), Type.Label, color = Colors.Hint)
                        }
                        inner()
                    },
                )
            }
        }

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = rdp(24), end = rdp(24), top = rdp(18)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box {
                Box(
                    modifier = Modifier
                        .size(rdp(90))
                        .clip(CircleShape)
                        .background(Brush.linearGradient(listOf(Dark.Primary, Dark.Accent)))
                        .padding(rdp(3)),
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        Modifier
                            .fillMaxSize()
                            .clip(CircleShape)
                            .background(Color(0xFFF0EEFF))
                            .border(rdp(3), Color.White, CircleShape),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniMark(rdp(44))
                    }
                }
                Box(
                    Modifier
                        .align(Alignment.BottomEnd)
                        .padding(end = rdp(4), bottom = rdp(4))
                        .size(rdp(14))
                        .clip(CircleShape)
                        .background(Color(0xFF10B981))
                        .border(rdp(2.5f), Color.White, CircleShape),
                )
            }

            Row(
                modifier = Modifier.padding(top = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                XaniText(copy.t(Copy.ProfileName), Type.LabelBold, color = Colors.Text, fontSizeOverride = 20f)
                Row(
                    modifier = Modifier
                        .clip(RoundedCornerShape(rdp(20)))
                        .background(Dark.Primary.copy(alpha = 0.1f))
                        .border(rdp(1), Dark.Primary.copy(alpha = 0.25f), RoundedCornerShape(rdp(20)))
                        .padding(horizontal = rdp(8), vertical = rdp(2)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(3)),
                ) {
                    VerifiedTiny()
                    XaniText(copy.t(Copy.ProfileVerified), Type.LabelBold, color = Color(0xFF7C3AED), fontSizeOverride = 10f)
                }
            }

            Row(
                modifier = Modifier.padding(top = rdp(4)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                XaniText(handle, Type.Caption, color = Colors.Sub)
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(Dark.Primary.copy(alpha = 0.08f))
                        .pressable(onClick = {
                            val cm = context.getSystemService(ClipboardManager::class.java)
                            cm?.setPrimaryClip(ClipData.newPlainText("handle", handle))
                        })
                        .padding(horizontal = rdp(8), vertical = rdp(2)),
                ) {
                    XaniText(copy.t(Copy.ProfileCopy), Type.LabelBold, color = Color(0xFF7C3AED), fontSizeOverride = 11f)
                }
            }

            if (editingStatus) {
                Row(
                    modifier = Modifier.padding(top = rdp(6)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                ) {
                    BasicTextField(
                        value = draft,
                        onValueChange = onDraft,
                        singleLine = true,
                        textStyle = Type.Caption.responsive().copy(color = Colors.Text, textAlign = TextAlign.Center),
                        cursorBrush = SolidColor(Dark.Primary),
                        modifier = Modifier
                            .width(rdp(180))
                            .clip(RoundedCornerShape(rdp(20)))
                            .background(Colors.Surface)
                            .border(rdp(1), Colors.BorderStrong, RoundedCornerShape(rdp(20)))
                            .padding(horizontal = rdp(10), vertical = rdp(4)),
                    )
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(rdp(10)))
                            .background(Brush.linearGradient(listOf(Dark.Primary, Dark.Accent)))
                            .pressable(onClick = onSaveStatus)
                            .padding(horizontal = rdp(10), vertical = rdp(4)),
                    ) {
                        XaniText(copy.t(Copy.ProfileSave), Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
                    }
                }
            } else {
                Box(
                    modifier = Modifier
                        .padding(top = rdp(6))
                        .clip(RoundedCornerShape(rdp(20)))
                        .background(Colors.Surface)
                        .border(rdp(1), Colors.BorderStrong, RoundedCornerShape(rdp(20)))
                        .pressable(onClick = onEditStatus)
                        .padding(horizontal = rdp(12), vertical = rdp(4)),
                ) {
                    XaniText(status, Type.Caption, color = Colors.Sub)
                }
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(12))
                    .border(width = rdp(1), color = Colors.Border, shape = RoundedCornerShape(0)),
            ) {
                Stat(snapshot?.following.orEmpty(), copy.t(Copy.ProfileFollowing), true)
                Stat(snapshot?.followers.orEmpty(), copy.t(Copy.ProfileFollowers), true)
                Stat(snapshot?.likes.orEmpty(), copy.t(Copy.ProfileLikes), false)
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(10)),
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Wallet(snapshot?.coins.orEmpty(), copy.t(Copy.ProfileCoins), Color(0xFFF59E0B))
                Wallet(snapshot?.diamonds.orEmpty(), copy.t(Copy.ProfileDiamonds), Color(0xFF22D3EE))
            }

            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(10))
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(Colors.Surface)
                    .border(rdp(1), Colors.Border, RoundedCornerShape(rdp(12)))
                    .padding(horizontal = rdp(14), vertical = rdp(10)),
            ) {
                XaniText(copy.t(Copy.ProfileBio), Type.Caption, color = Colors.Sub)
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(10), bottom = rdp(4)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                Pill(copy.t(Copy.ProfileEdit), Modifier.weight(1f), onClick = { })
                Pill(copy.t(Copy.ProfileShare), Modifier.weight(1f), onClick = { }, leading = { ShareMini() })
                Box(
                    modifier = Modifier
                        .size(rdp(38))
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(Colors.Surface)
                        .border(rdp(1), Colors.BorderStrong, RoundedCornerShape(rdp(10)))
                        .pressable(onClick = { }),
                    contentAlignment = Alignment.Center,
                ) {
                    GridMini()
                }
            }
        }

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = rdp(14))
                .border(width = rdp(1), color = Colors.Border, shape = RoundedCornerShape(0)),
        ) {
            FilterTab(filter == ProfileFilter.Posts, { onFilter(ProfileFilter.Posts) }) { GridTabIcon(it) }
            FilterTab(filter == ProfileFilter.Private, { onFilter(ProfileFilter.Private) }) { LockTabIcon(it) }
            FilterTab(filter == ProfileFilter.Saved, { onFilter(ProfileFilter.Saved) }) { SaveTabIcon(it) }
            FilterTab(filter == ProfileFilter.Liked, { onFilter(ProfileFilter.Liked) }) { HeartTabIcon(it) }
        }

        if (filter == ProfileFilter.Posts) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                SortChip(copy.t(Copy.ProfileLatest), sort == ProfileSort.Latest) { onSort(ProfileSort.Latest) }
                SortChip(copy.t(Copy.ProfilePopular), sort == ProfileSort.Popular) { onSort(ProfileSort.Popular) }
            }
        }
    }
}

@Composable
private fun PostCell(post: ProfilePost, device: DeviceClass) {
    val color = Color(post.color)
    Box(
        modifier = Modifier
            .aspectRatio(9f / 14f)
            .drawWithCache {
                if (device == DeviceClass.Low) {
                    onDrawBehind { drawRect(color) }
                } else {
                    val brush = Brush.linearGradient(
                        listOf(color, color.copy(alpha = 0.55f)),
                        start = Offset.Zero,
                        end = Offset(size.width, size.height),
                    )
                    onDrawBehind { drawRect(brush) }
                }
            }
            .pressable(onClick = { }),
    ) {
        Row(
            modifier = Modifier
                .align(Alignment.BottomStart)
                .padding(rdp(4)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(3)),
        ) {
            VectorCanvas(
                shapes = listOf(VShape.D("M2 1L9 5 2 9z", fill(Color.White))),
                viewport = 10f,
                modifier = Modifier.size(rdp(10)),
            )
            XaniText(post.views, Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
        }
    }
}

@Composable
private fun RowScope.Stat(
    value: String,
    label: String,
    @Suppress("UNUSED_PARAMETER") divider: Boolean,
) {
    Column(
        modifier = Modifier
            .weight(1f)
            .padding(vertical = rdp(10)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(value, Type.LabelBold, color = Colors.Text, fontSizeOverride = 18f)
        XaniText(label, Type.Caption, color = Colors.Sub, fontSizeOverride = 11f)
        if (divider) {
            // divider drawn by parent borders; kept as a slot so the three cells stay even
        }
    }
}

@Composable
private fun RowScope.Wallet(value: String, label: String, accent: Color) {
    Column(
        modifier = Modifier
            .weight(1f)
            .clip(RoundedCornerShape(rdp(12)))
            .background(Colors.Surface)
            .border(rdp(1), Colors.Border, RoundedCornerShape(rdp(12)))
            .padding(vertical = rdp(10)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier
                .size(rdp(10))
                .clip(CircleShape)
                .background(accent),
        )
        XaniText(value, Type.LabelBold, color = Colors.Text, fontSizeOverride = 14f)
        XaniText(label, Type.Caption, color = Colors.Sub, fontSizeOverride = 10f)
    }
}

@Composable
private fun Pill(label: String, modifier: Modifier, onClick: () -> Unit, leading: (@Composable () -> Unit)? = null) {
    Row(
        modifier = modifier
            .height(rdp(38))
            .clip(RoundedCornerShape(rdp(10)))
            .background(Colors.Surface)
            .border(rdp(1), Colors.BorderStrong, RoundedCornerShape(rdp(10)))
            .pressable(onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (leading != null) {
            leading()
            Spacer(Modifier.width(rdp(5)))
        }
        XaniText(label, Type.LabelBold, color = Colors.Text, fontSizeOverride = 13f)
    }
}

@Composable
private fun RowScope.FilterTab(
    selected: Boolean,
    onClick: () -> Unit,
    icon: @Composable (Color) -> Unit,
) {
    val tint = if (selected) Dark.Primary else Colors.Muted
    Box(
        modifier = Modifier
            .weight(1f)
            .height(rdp(40))
            .pressable(role = Role.Tab, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            icon(tint)
            Box(
                Modifier
                    .padding(top = rdp(6))
                    .height(rdp(2))
                    .fillMaxWidth()
                    .background(if (selected) Dark.Primary else Color.Transparent),
            )
        }
    }
}

@Composable
private fun SortChip(label: String, selected: Boolean, onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(if (selected) Dark.Primary.copy(alpha = 0.08f) else Color.Transparent)
            .border(
                rdp(1),
                if (selected) Dark.Primary else Colors.BorderStrong,
                RoundedCornerShape(rdp(20)),
            )
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(4)),
    ) {
        XaniText(
            label,
            Type.LabelBold,
            color = if (selected) Color(0xFF7C3AED) else Colors.Sub,
            fontSizeOverride = 12f,
        )
    }
}

@Composable
private fun Hit(onClick: () -> Unit, content: @Composable () -> Unit) {
    Box(
        Modifier
            .sizeIn(minWidth = 44.dp, minHeight = 44.dp)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { content() }
}

@Composable
private fun Hamburger() {
    VectorCanvas(
        shapes = listOf(
            VShape.Box(2f, 5f, 18f, 2f, 1f, fill(Colors.Text)),
            VShape.Box(2f, 10f, 18f, 2f, 1f, fill(Colors.Text)),
            VShape.Box(2f, 15f, 18f, 2f, 1f, fill(Colors.Text)),
        ),
        viewport = 22f,
        modifier = Modifier.size(rdp(22)),
    )
}

@Composable
private fun MoreDots() {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(7f, 11f, 1.5f, fill(Colors.Text)),
            VShape.Circle(11f, 11f, 1.5f, fill(Colors.Text)),
            VShape.Circle(15f, 11f, 1.5f, fill(Colors.Text)),
        ),
        viewport = 22f,
        modifier = Modifier.size(rdp(22)),
    )
}

@Composable
private fun VerifiedTiny() {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(5.5f, 5.5f, 5.5f, fill(Dark.Primary)),
            VShape.D("M3 5.5l1.8 1.8 3.2-3.6", stroke(Color.White, 1.5f)),
        ),
        viewport = 11f,
        modifier = Modifier.size(rdp(11)),
    )
}

@Composable
private fun ShareMini() {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(10f, 2f, 2f, stroke(Colors.Text, 1.3f)),
            VShape.Circle(2f, 7f, 2f, stroke(Colors.Text, 1.3f)),
            VShape.Circle(10f, 12f, 2f, stroke(Colors.Text, 1.3f)),
            VShape.D("M4 6l4-3M4 8l4 3", stroke(Colors.Text, 1.3f)),
        ),
        viewport = 14f,
        modifier = Modifier.size(rdp(14)),
    )
}

@Composable
private fun GridMini() {
    VectorCanvas(
        shapes = listOf(
            VShape.Box(1f, 1f, 5f, 5f, 1f, stroke(Colors.Text, 1.3f)),
            VShape.Box(1f, 10f, 5f, 5f, 1f, stroke(Colors.Text, 1.3f)),
            VShape.Box(10f, 1f, 5f, 5f, 1f, stroke(Colors.Text, 1.3f)),
            VShape.Box(10f, 10f, 5f, 5f, 1f, stroke(Colors.Text, 1.3f)),
        ),
        viewport = 16f,
        modifier = Modifier.size(rdp(16)),
    )
}

@Composable
private fun GridTabIcon(tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.Box(2f, 2f, 6f, 6f, 1f, stroke(tint, 1.4f)),
            VShape.Box(10f, 2f, 6f, 6f, 1f, stroke(tint, 1.4f)),
            VShape.Box(2f, 10f, 6f, 6f, 1f, stroke(tint, 1.4f)),
            VShape.Box(10f, 10f, 6f, 6f, 1f, stroke(tint, 1.4f)),
        ),
        viewport = 18f,
        modifier = Modifier.size(rdp(18)),
    )
}

@Composable
private fun LockTabIcon(tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.Box(5f, 8f, 8f, 8f, 2f, stroke(tint, 1.4f)),
            VShape.D("M7 8V6a2 2 0 014 0v2", stroke(tint, 1.4f)),
        ),
        viewport = 18f,
        modifier = Modifier.size(rdp(18)),
    )
}

@Composable
private fun SaveTabIcon(tint: Color) {
    VectorCanvas(
        shapes = listOf(VShape.D("M2 2h12v14l-6-4-6 4V2z", stroke(tint, 1.4f))),
        viewport = 16f,
        modifier = Modifier.size(rdp(16), rdp(18)),
    )
}

@Composable
private fun HeartTabIcon(tint: Color) {
    VectorCanvas(
        shapes = listOf(VShape.D("M9 15s-7-4.5-7-9A4 4 0 019 4.6 4 4 0 0116 6c0 4.5-7 9-7 9z", stroke(tint, 1.4f))),
        viewport = 18f,
        modifier = Modifier.size(rdp(18)),
    )
}
