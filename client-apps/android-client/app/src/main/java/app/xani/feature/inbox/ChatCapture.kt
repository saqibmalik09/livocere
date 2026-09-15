package app.xani.feature.inbox

import android.Manifest
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.graphics.SurfaceTexture
import android.hardware.camera2.CameraCharacteristics
import android.hardware.camera2.CameraDevice
import android.hardware.camera2.CameraManager
import android.media.MediaRecorder
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.view.Surface
import android.view.TextureView
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.painter.BitmapPainter
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
import app.xani.core.isolate.runFeature
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

internal fun captureDir(context: Context): File =
    File(context.cacheDir, "captures").apply { mkdirs() }

internal fun newCaptureUri(context: Context, suffix: String = ".jpg"): Uri {
    val file = File.createTempFile("cap_", suffix, captureDir(context))
    return FileProvider.getUriForFile(context, "${context.packageName}.files", file)
}

internal fun newVoiceFile(context: Context): File =
    File(captureDir(context), "voice_${System.nanoTime()}.m4a")

class VoiceCapture(private val context: Context) {
    private var recorder: MediaRecorder? = null
    private var file: File? = null

    fun start(): Boolean = runFeature(false) {
        val out = newVoiceFile(context)
        val rec = if (Build.VERSION.SDK_INT >= 31) {
            MediaRecorder(context)
        } else {
            @Suppress("DEPRECATION")
            MediaRecorder()
        }
        rec.setAudioSource(MediaRecorder.AudioSource.MIC)
        rec.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
        rec.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
        rec.setAudioEncodingBitRate(96_000)
        rec.setAudioSamplingRate(44_100)
        rec.setOutputFile(out.absolutePath)
        rec.prepare()
        rec.start()
        recorder = rec
        file = out
        true
    }

    fun stop(): File? {
        val out = file
        runFeature(Unit) {
            recorder?.apply {
                stop()
                release()
            }
        }
        recorder = null
        file = null
        return out
    }

    fun cancel() {
        stop()?.delete()
    }
}

data class CaptureLaunchers(
    val takePhoto: () -> Unit,
    val pickMedia: () -> Unit,
    val pickDocument: () -> Unit,
    val requestCamera: (onGranted: () -> Unit) -> Unit,
    val requestMic: (onGranted: () -> Unit) -> Unit,
)

@Composable
fun rememberCaptureLaunchers(
    onPhoto: (Uri) -> Unit,
    onMedia: (Uri) -> Unit,
    onDocument: (Uri) -> Unit,
): CaptureLaunchers {
    val context = LocalContext.current
    var pendingPhoto by remember { mutableStateOf<Uri?>(null) }
    var afterCamera by remember { mutableStateOf<(() -> Unit)?>(null) }
    var afterMic by remember { mutableStateOf<(() -> Unit)?>(null) }

    val takePicture = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok ->
        val uri = pendingPhoto
        pendingPhoto = null
        if (ok && uri != null) onPhoto(uri)
    }
    val pickVisual = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) onMedia(uri)
    }
    val openDoc = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) {
            runFeature(Unit) {
                context.contentResolver.takePersistableUriPermission(
                    uri,
                    android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION,
                )
            }
            onDocument(uri)
        }
    }
    val cameraPerm = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        val next = afterCamera
        afterCamera = null
        if (granted) next?.invoke()
    }
    val micPerm = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        val next = afterMic
        afterMic = null
        if (granted) next?.invoke()
    }

    return remember(takePicture, pickVisual, openDoc, cameraPerm, micPerm) {
        CaptureLaunchers(
            takePhoto = {
                val uri = newCaptureUri(context)
                pendingPhoto = uri
                takePicture.launch(uri)
            },
            pickMedia = {
                pickVisual.launch(
                    androidx.activity.result.PickVisualMediaRequest(
                        ActivityResultContracts.PickVisualMedia.ImageAndVideo,
                    ),
                )
            },
            pickDocument = { openDoc.launch(arrayOf("*/*")) },
            requestCamera = { granted ->
                val ok = ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) ==
                    android.content.pm.PackageManager.PERMISSION_GRANTED
                if (ok) granted() else {
                    afterCamera = granted
                    cameraPerm.launch(Manifest.permission.CAMERA)
                }
            },
            requestMic = { granted ->
                val ok = ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) ==
                    android.content.pm.PackageManager.PERMISSION_GRANTED
                if (ok) granted() else {
                    afterMic = granted
                    micPerm.launch(Manifest.permission.RECORD_AUDIO)
                }
            },
        )
    }
}

@Composable
fun LocalThumb(
    uri: String?,
    modifier: Modifier = Modifier,
    fallback: Color = Color(0xFF8B5CF6),
    contentScale: ContentScale = ContentScale.Crop,
) {
    val context = LocalContext.current
    var bitmap by remember(uri) { mutableStateOf<Bitmap?>(null) }
    LaunchedEffect(uri) {
        bitmap = if (uri.isNullOrBlank()) null else withContext(Dispatchers.Default) {
            decodeSampled(context, Uri.parse(uri), 480)
        }
    }
    val bmp = bitmap
    if (bmp != null) {
        Image(
            painter = BitmapPainter(bmp.asImageBitmap()),
            contentDescription = null,
            modifier = modifier,
            contentScale = contentScale,
        )
    } else {
        Box(modifier.background(fallback.copy(alpha = 0.35f)))
    }
}

private fun decodeSampled(context: Context, uri: Uri, maxEdge: Int): Bitmap? = runFeature(null) {
    if (Build.VERSION.SDK_INT >= 28) {
        val source = ImageDecoder.createSource(context.contentResolver, uri)
        ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
            val w = info.size.width.coerceAtLeast(1)
            val h = info.size.height.coerceAtLeast(1)
            val sample = maxOf(1, maxOf(w, h) / maxEdge)
            decoder.setTargetSampleSize(sample)
            decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
        }
    } else {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
        val opts = BitmapFactory.Options().apply {
            inSampleSize = maxOf(1, maxOf(bounds.outWidth, bounds.outHeight) / maxEdge)
            inPreferredConfig = Bitmap.Config.RGB_565
        }
        context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, opts) }
    }
}

/**
 * Camera2 preview for the video-call surface only. Open/close on a dedicated
 * handler thread; a failure paints the fallback color instead of crashing chat.
 */
@Composable
fun CameraPreview(
    modifier: Modifier = Modifier,
    front: Boolean = true,
    enabled: Boolean = true,
    fallback: Color = Color(0xFF1A1A1A),
) {
    val context = LocalContext.current
    val session = remember { Camera2Session() }
    DisposableEffect(enabled, front) {
        onDispose { session.close() }
    }
    if (!enabled) {
        Box(modifier.background(fallback))
        return
    }
    AndroidView(
        modifier = modifier,
        factory = { ctx ->
            TextureView(ctx).apply {
                surfaceTextureListener = object : TextureView.SurfaceTextureListener {
                    override fun onSurfaceTextureAvailable(st: SurfaceTexture, w: Int, h: Int) {
                        session.open(context, st, w, h, front)
                    }
                    override fun onSurfaceTextureSizeChanged(st: SurfaceTexture, w: Int, h: Int) = Unit
                    override fun onSurfaceTextureDestroyed(st: SurfaceTexture): Boolean {
                        session.close()
                        return true
                    }
                    override fun onSurfaceTextureUpdated(st: SurfaceTexture) = Unit
                }
            }
        },
        update = { view ->
            val st = view.surfaceTexture
            if (enabled && st != null && view.isAvailable) session.open(context, st, view.width, view.height, front)
        },
    )
}

private class Camera2Session {
    private var thread: HandlerThread? = null
    private var handler: Handler? = null
    private var device: CameraDevice? = null
    private var capture: android.hardware.camera2.CameraCaptureSession? = null

    fun open(context: Context, texture: SurfaceTexture, width: Int, height: Int, front: Boolean) {
        close()
        val mgr = context.getSystemService(CameraManager::class.java) ?: return
        val id = pick(mgr, front) ?: return
        val ht = HandlerThread("chat-cam").also { it.start() }
        thread = ht
        val h = Handler(ht.looper)
        handler = h
        texture.setDefaultBufferSize(width.coerceAtLeast(1), height.coerceAtLeast(1))
        val surface = Surface(texture)
        runFeature(Unit) {
            mgr.openCamera(id, object : CameraDevice.StateCallback() {
                override fun onOpened(camera: CameraDevice) {
                    device = camera
                    runFeature(Unit) {
                        val req = camera.createCaptureRequest(CameraDevice.TEMPLATE_PREVIEW).apply {
                            addTarget(surface)
                        }
                        camera.createCaptureSession(listOf(surface), object : android.hardware.camera2.CameraCaptureSession.StateCallback() {
                            override fun onConfigured(session: android.hardware.camera2.CameraCaptureSession) {
                                capture = session
                                runFeature(Unit) { session.setRepeatingRequest(req.build(), null, h) }
                            }
                            override fun onConfigureFailed(session: android.hardware.camera2.CameraCaptureSession) = Unit
                        }, h)
                    }
                }
                override fun onDisconnected(camera: CameraDevice) { close() }
                override fun onError(camera: CameraDevice, error: Int) { close() }
            }, h)
        }
    }

    fun close() {
        runFeature(Unit) { capture?.close() }
        runFeature(Unit) { device?.close() }
        capture = null
        device = null
        thread?.quitSafely()
        thread = null
        handler = null
    }

    private fun pick(mgr: CameraManager, front: Boolean): String? = runFeature(null) {
        val want = if (front) CameraCharacteristics.LENS_FACING_FRONT else CameraCharacteristics.LENS_FACING_BACK
        mgr.cameraIdList.firstOrNull { id ->
            mgr.getCameraCharacteristics(id).get(CameraCharacteristics.LENS_FACING) == want
        } ?: mgr.cameraIdList.firstOrNull()
    }
}
