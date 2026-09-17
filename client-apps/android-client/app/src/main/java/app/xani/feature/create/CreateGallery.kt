package app.xani.feature.create

import android.content.ContentUris
import android.content.Context
import android.net.Uri
import android.provider.MediaStore
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import app.xani.core.isolate.runFeature
import app.xani.feature.inbox.ChatIco
import app.xani.feature.inbox.LocalThumb
import app.xani.feature.inbox.hasMediaRead
import app.xani.feature.inbox.mediaReadPerms
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

@Composable
internal fun DeviceGallery(
    copy: Copy,
    onPick: (Uri) -> Unit,
    onClose: () -> Unit,
) {
    val context = LocalContext.current
    var allowed by remember { mutableStateOf(hasMediaRead(context)) }
    var items by remember { mutableStateOf<List<Uri>>(emptyList()) }
    val perm = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { granted ->
        allowed = granted.values.any { it }
    }
    BackHandler(onBack = onClose)
    LaunchedEffect(Unit) {
        if (!allowed) perm.launch(mediaReadPerms())
    }
    LaunchedEffect(allowed) {
        if (allowed) items = withContext(Dispatchers.IO) { loadDeviceMedia(context) }
    }
    Column(
        Modifier
            .fillMaxSize()
            .background(Color(0xFF0C0C0E))
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = rdp(12), vertical = rdp(10)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier.size(rdp(36)).pressable(onClick = onClose),
                contentAlignment = Alignment.Center,
            ) { ChatIco.Close(Color.White, rdp(18)) }
            Spacer(Modifier.weight(1f))
            XaniText(copy.t(Copy.InboxGallery), Type.LabelStrong, color = Color.White, fontSizeOverride = 16f)
            Spacer(Modifier.weight(1f))
            Box(Modifier.size(rdp(36)))
        }
        if (!allowed) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                XaniText(copy.t(Copy.InboxAllowPhotos), Type.Caption, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 14f)
            }
        } else {
            LazyVerticalGrid(
                columns = GridCells.Fixed(4),
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(rdp(6)),
                horizontalArrangement = Arrangement.spacedBy(rdp(3)),
                verticalArrangement = Arrangement.spacedBy(rdp(3)),
            ) {
                items(items, key = { it.toString() }, contentType = { "media" }) { uri ->
                    LocalThumb(
                        uri = uri.toString(),
                        modifier = Modifier
                            .aspectRatio(1f)
                            .clip(RoundedCornerShape(rdp(4)))
                            .pressable { onPick(uri) },
                        fallback = Color(0xFF2A2A2E),
                        maxEdge = 220,
                    )
                }
            }
        }
    }
}

private fun loadDeviceMedia(context: Context, limit: Int = 160): List<Uri> = runFeature(emptyList()) {
    val uri = MediaStore.Files.getContentUri("external")
    context.contentResolver.query(
        uri,
        arrayOf(MediaStore.Files.FileColumns._ID),
        "${MediaStore.Files.FileColumns.MEDIA_TYPE}=? OR ${MediaStore.Files.FileColumns.MEDIA_TYPE}=?",
        arrayOf(
            MediaStore.Files.FileColumns.MEDIA_TYPE_IMAGE.toString(),
            MediaStore.Files.FileColumns.MEDIA_TYPE_VIDEO.toString(),
        ),
        "${MediaStore.Files.FileColumns.DATE_ADDED} DESC",
    )?.use { c ->
        val out = ArrayList<Uri>(limit)
        var n = 0
        while (c.moveToNext() && n < limit) {
            out.add(ContentUris.withAppendedId(uri, c.getLong(0)))
            n += 1
        }
        out
    } ?: emptyList()
}
