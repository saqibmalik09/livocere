package app.xani.feature.roles

import android.Manifest
import android.content.pm.PackageManager
import android.graphics.Bitmap
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.core.content.ContextCompat
import app.xani.core.isolate.runFeature
import app.xani.core.media.PickedImage
import app.xani.core.net.FaceChallengeData
import app.xani.core.net.Xani
import app.xani.feature.inbox.CameraPreview
import app.xani.feature.inbox.TextureHolder
import app.xani.feature.profile.ProfileTokens
import app.xani.i18n.Copy
import app.xani.ui.components.PrimaryCta
import app.xani.ui.components.Spinner
import app.xani.ui.components.pressable
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.stroke
import com.google.mlkit.vision.common.InputImage
import com.google.mlkit.vision.face.Face
import com.google.mlkit.vision.face.FaceDetection
import com.google.mlkit.vision.face.FaceDetector
import com.google.mlkit.vision.face.FaceDetectorOptions
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext

// Live-gate tuning. All checks run on a ~320px copy of the viewfinder, off the
// main thread, at ~5 fps — cheap enough for the weakest devices we ship to.
private const val SampleMs = 220L
private const val GreenHoldMs = 600L
private const val MinWidthRatio = 0.30f
private const val MaxWidthRatio = 0.78f
private const val MaxCenterOffX = 0.14f
private const val MaxCenterOffY = 0.16f
private const val MinLuma = 55f
private const val MaxLuma = 238f
private const val MaxFrontalYaw = 12f
private const val TurnYaw = 20f
private const val NeutralYaw = 8f
private const val MaxJitter = 0.035f
private const val FinalMaxSide = 720
private const val FrameMaxSide = 480

private enum class FacePhase { Permission, Capture, Challenge, Submitting, Done }

/**
 * Face verification capture: live hints until light / distance / position are
 * right, a green oval plus a 600ms hold then auto-capture (manual shutter
 * stays available), the server's head-turn challenge, then one compressed
 * multipart upload. The server owns every verdict — this screen only renders
 * the outcome it is told.
 */
@Composable
fun FaceVerifyScreen(copy: Copy, onClose: (verified: Boolean) -> Unit) {
    val context = LocalContext.current
    var hasCamera by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED,
        )
    }
    var phase by remember { mutableStateOf(if (hasCamera) FacePhase.Capture else FacePhase.Permission) }
    var hint by remember { mutableStateOf("") }
    var framePass by remember { mutableStateOf(false) }
    var faceSeen by remember { mutableStateOf(false) }
    var resultMsg by remember { mutableStateOf("") }
    var resultOk by remember { mutableStateOf(false) }
    // Back on a successful Done must keep the verified result — otherwise the
    // gate stays locked after the user already saw "Face verified".
    BackHandler {
        if (phase == FacePhase.Done) onClose(resultOk) else onClose(false)
    }
    val holder = remember { TextureHolder() }
    val detector = remember { newFaceDetector() }
    DisposableEffect(Unit) { onDispose { runFeature(Unit) { detector.close() } } }

    // Captures live outside Compose state: bitmaps are heavy and nothing
    // recomposes on them.
    val shots = remember { FaceShots() }
    var challenge by remember { mutableStateOf<FaceChallengeData?>(null) }
    val idem = remember { UUID.randomUUID().toString() }
    // Preview-only selfie flip (Compose graphicsLayer). Snapshots stay on the
    // TextureView path — true-view frames for ML / upload. Default ON so the
    // viewfinder matches every other front-camera surface and left/right cues
    // can XOR against it.
    var mirrorPreview by remember { mutableStateOf(true) }

    // Denied once (or "don't ask again"): stay on the permission screen and
    // explain, instead of vanishing. The settings path covers permanent denial.
    var permDenied by remember { mutableStateOf(false) }
    val perm = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        hasCamera = granted
        if (granted) phase = FacePhase.Capture else permDenied = true
    }
    val cameraGranted = {
        ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED
    }
    LaunchedEffect(Unit) { if (!hasCamera) perm.launch(Manifest.permission.CAMERA) }

    // Challenge must be known before the turn hint / L-R icons render —
    // previously it was only fetched at upload time, so the UI always said left.
    LaunchedEffect(phase) {
        if (phase != FacePhase.Challenge || challenge != null) return@LaunchedEffect
        challenge = runFeature(null) { Xani.face.challenge().value }
    }

    // The sampling loop: viewfinder grab → small copy → ML Kit gates. One
    // in-flight analysis at a time; the loop is the backpressure.
    LaunchedEffect(phase) {
        if (phase != FacePhase.Capture && phase != FacePhase.Challenge) return@LaunchedEffect
        var passSince = 0L
        var lastCx = -1f
        var lastCy = -1f
        while (true) {
            delay(SampleMs)
            val frame = holder.snapshot() ?: continue
            val read = withContext(Dispatchers.Default) { analyze(detector, frame) }
            if (read == null) {
                faceSeen = false
                framePass = false
                hint = copy.t(Copy.FaceHintCenter)
                continue
            }
            if (phase == FacePhase.Capture) {
                faceSeen = read.faces == 1
                val jitter = if (lastCx < 0) 0f else maxOf(kotlin.math.abs(read.cx - lastCx), kotlin.math.abs(read.cy - lastCy))
                lastCx = read.cx
                lastCy = read.cy
                val fail = captureHint(copy, read, jitter)
                if (fail == null) {
                    framePass = true
                    hint = copy.t(Copy.FaceHintStill)
                    val now = System.currentTimeMillis()
                    if (passSince == 0L) passSince = now
                    if (now - passSince >= GreenHoldMs) {
                        shots.finalShot = frame
                        phase = FacePhase.Challenge
                    }
                } else {
                    framePass = false
                    passSince = 0L
                    hint = fail
                }
            } else {
                // Challenge: keep one neutral keyframe and one turned keyframe.
                // The server re-validates the motion; we only pick good frames.
                val yaw = kotlin.math.abs(read.yaw)
                if (shots.neutral == null && read.faces == 1 && yaw <= NeutralYaw) shots.neutral = frame
                if (shots.turned == null && read.faces == 1 && yaw >= TurnYaw) shots.turned = frame
                if (shots.neutral != null && shots.turned != null) phase = FacePhase.Submitting
            }
        }
    }

    // One compressed multipart upload, then an answer within ~2.5s under
    // normal load or a short poll while the service works through a burst.
    LaunchedEffect(phase) {
        if (phase != FacePhase.Submitting) return@LaunchedEffect
        val ch = challenge ?: runFeature(null) { Xani.face.challenge().value }?.also { challenge = it }
        val final = shots.finalShot
        if (ch == null || final == null) {
            resultMsg = copy.t(Copy.FaceErrorMsg)
            resultOk = false
            phase = FacePhase.Done
            return@LaunchedEffect
        }
        val body = withContext(Dispatchers.Default) {
            val fin = PickedImage.encodeJpeg(shrink(final, FinalMaxSide), 82)
            val frames = listOfNotNull(shots.neutral, shots.turned)
                .mapNotNull { PickedImage.encodeJpeg(shrink(it, FrameMaxSide), 70) }
            fin?.let { it to frames }
        }
        if (body == null) {
            resultMsg = copy.t(Copy.FaceErrorMsg)
            resultOk = false
            phase = FacePhase.Done
            return@LaunchedEffect
        }
        val sent = Xani.face.verify(ch.id, idem, body.first, body.second)
        var outcome: String
        var status: String
        if (sent.ok && sent.data != null) {
            outcome = sent.data.outcome
            status = sent.data.status
            var attemptId = sent.data.attemptId
            var tries = 0
            // 202 path: the burst queue answered "working on it" — poll gently.
            while (!sent.data.done && outcome.isEmpty() && tries < 20 && attemptId.isNotEmpty()) {
                delay(1500)
                tries += 1
                val a = runFeature(null) { Xani.face.attempt(attemptId).value } ?: continue
                if (a.outcome.isNotEmpty()) {
                    outcome = a.outcome
                    status = a.status
                    break
                }
            }
            if (outcome.isEmpty()) outcome = "pending"
        } else {
            outcome = when (sent.code) {
                "challenge_invalid" -> "challenge_failed"
                else -> "error"
            }
            status = ""
        }
        val ok = outcome == "ok" || status == "verified"
        resultOk = ok
        resultMsg = copy.t(outcomeCopy(outcome))
        if (ok) {
            // Close before flipping phase. A Done transition would cancel this
            // effect at the next delay and leave the role form stuck on
            // "verified" without unlocking Apply.
            onClose(true)
            return@LaunchedEffect
        }
        phase = FacePhase.Done
    }

    val turnLeft = challengeTurnLeft(challenge)
    // Screen side the face should move toward: selfie mirror flips motion.
    val cueOnLeft = turnLeft xor mirrorPreview

    Box(Modifier.fillMaxSize().background(Color.Black)) {
        if (hasCamera && phase != FacePhase.Done) {
            // lens stays null so this never starts the live beauty pipeline.
            // TextureView stays true-view for snapshots; Compose may selfie-flip.
            CameraPreview(
                Modifier
                    .fillMaxSize()
                    .graphicsLayer { scaleX = if (mirrorPreview) -1f else 1f },
                front = true,
                holder = holder,
            )
        }
        // Scrim with an oval window; the stroke turns green when every gate holds.
        if (phase == FacePhase.Capture || phase == FacePhase.Challenge) {
            FaceOvalOverlay(pass = framePass || phase == FacePhase.Challenge)
        }
        if (phase == FacePhase.Challenge) {
            FaceTurnCues(
                copy = copy,
                turnLeft = turnLeft,
                cueOnLeft = cueOnLeft,
                modifier = Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding(),
            )
        }
        Column(
            Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().padding(rdp(20)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box(Modifier.fillMaxWidth()) {
                XaniText(
                    copy.t(Copy.FaceTitle),
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 17f,
                    modifier = Modifier.align(Alignment.Center),
                )
                if (hasCamera && phase != FacePhase.Done && phase != FacePhase.Permission) {
                    FaceMirrorToggle(
                        copy = copy,
                        mirrorOn = mirrorPreview,
                        onToggle = { mirrorPreview = !mirrorPreview },
                        modifier = Modifier.align(Alignment.CenterEnd),
                    )
                }
            }
            Spacer(Modifier.height(rdp(6)))
            when (phase) {
                FacePhase.Permission -> XaniText(
                    copy.t(if (permDenied) Copy.FacePermMsg else Copy.FaceIntro),
                    Type.Caption,
                    color = Color(0xFFD5D5D5),
                    fontSizeOverride = 13f,
                    align = TextAlign.Center,
                )
                FacePhase.Capture -> XaniText(hint.ifEmpty { copy.t(Copy.FaceIntro) }, Type.Caption, color = if (framePass) Color(0xFF34D399) else Color(0xFFD5D5D5), fontSizeOverride = 13f, align = TextAlign.Center)
                FacePhase.Challenge -> XaniText(challengeHint(copy, challenge), Type.Caption, color = Color(0xFF93C5FD), fontSizeOverride = 14f, align = TextAlign.Center)
                FacePhase.Submitting -> XaniText(copy.t(Copy.FaceChecking), Type.Caption, color = Color(0xFFD5D5D5), fontSizeOverride = 13f, align = TextAlign.Center)
                FacePhase.Done -> Unit
            }
            Spacer(Modifier.weight(1f))
            when (phase) {
                FacePhase.Permission -> Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                    PrimaryCta(
                        text = copy.t(Copy.FacePermGrant),
                        enabled = true,
                        onClick = {
                            // Re-check first: granted in app settings means no
                            // system dialog will appear — just continue.
                            if (cameraGranted()) {
                                hasCamera = true
                                phase = FacePhase.Capture
                            } else {
                                perm.launch(Manifest.permission.CAMERA)
                            }
                        },
                    )
                    if (permDenied) {
                        Spacer(Modifier.height(rdp(10)))
                        PrimaryCta(text = copy.t(Copy.FacePermSettings), enabled = true, onClick = {
                            runFeature(Unit) {
                                context.startActivity(
                                    android.content.Intent(
                                        android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                                        android.net.Uri.fromParts("package", context.packageName, null),
                                    ),
                                )
                            }
                        })
                        Spacer(Modifier.height(rdp(10)))
                        PrimaryCta(text = copy.t(Copy.FaceClose), enabled = true, onClick = { onClose(false) })
                    }
                }
                FacePhase.Capture -> PrimaryCta(
                    text = copy.t(Copy.FaceCapture),
                    enabled = faceSeen,
                    onClick = {
                        val frame = holder.snapshot() ?: return@PrimaryCta
                        shots.finalShot = frame
                        phase = FacePhase.Challenge
                    },
                )
                FacePhase.Submitting -> Spinner(rdp(28))
                FacePhase.Done -> Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                    XaniText(
                        resultMsg,
                        Type.LabelBold,
                        color = if (resultOk) Color(0xFF34D399) else ProfileTokens.Danger,
                        fontSizeOverride = 15f,
                        align = TextAlign.Center,
                    )
                    Spacer(Modifier.height(rdp(14)))
                    if (!resultOk) {
                        PrimaryCta(text = copy.t(Copy.FaceRetry), enabled = true, onClick = {
                            shots.reset()
                            challenge = null
                            resultMsg = ""
                            framePass = false
                            phase = FacePhase.Capture
                        })
                        Spacer(Modifier.height(rdp(10)))
                        PrimaryCta(text = copy.t(Copy.FaceClose), enabled = true, onClick = { onClose(false) })
                    } else {
                        // Explicit continue — auto-close also fires; this covers
                        // taps before the delay or if the delay was interrupted.
                        PrimaryCta(text = copy.t(Copy.FaceContinue), enabled = true, onClick = { onClose(true) })
                    }
                }
                else -> Unit
            }
        }
    }
}


/** The capture bitmaps; deliberately not Compose state (heavy, no UI reads). */
private class FaceShots {
    var finalShot: Bitmap? = null
    var neutral: Bitmap? = null
    var turned: Bitmap? = null

    fun reset() {
        finalShot = null
        neutral = null
        turned = null
    }
}

/** One analyzed viewfinder sample: everything the gates need, nothing more. */
private class FaceRead(
    val faces: Int,
    val widthRatio: Float,
    val cx: Float,
    val cy: Float,
    val yaw: Float,
    val luma: Float,
)

/** First failing gate as user copy, or null when the frame is good. */
private fun captureHint(copy: Copy, r: FaceRead, jitter: Float): String? = when {
    r.faces == 0 -> copy.t(Copy.FaceHintCenter)
    r.faces > 1 -> copy.t(Copy.FaceHintOne)
    r.luma < MinLuma || r.luma > MaxLuma -> copy.t(Copy.FaceHintLight)
    r.widthRatio < MinWidthRatio -> copy.t(Copy.FaceHintCloser)
    r.widthRatio > MaxWidthRatio -> copy.t(Copy.FaceHintBack)
    kotlin.math.abs(r.cx - 0.5f) > MaxCenterOffX || kotlin.math.abs(r.cy - 0.45f) > MaxCenterOffY ->
        copy.t(Copy.FaceHintCenter)
    kotlin.math.abs(r.yaw) > MaxFrontalYaw -> copy.t(Copy.FaceHintFront)
    jitter > MaxJitter -> copy.t(Copy.FaceHintStill)
    else -> null
}

private fun challengeTurnLeft(ch: FaceChallengeData?): Boolean {
    val step = ch?.sequence?.firstOrNull() ?: ""
    return step != "turn_right"
}

private fun challengeHint(copy: Copy, ch: FaceChallengeData?): String =
    if (challengeTurnLeft(ch)) copy.t(Copy.FaceTurnLeft) else copy.t(Copy.FaceTurnRight)

/**
 * Large Left/Right affordance during the head-turn challenge. [cueOnLeft] is
 * the screen side the face should move toward (already XOR'd with mirror);
 * the label stays the body's left/right from the challenge text.
 */
@Composable
private fun FaceTurnCues(
    copy: Copy,
    turnLeft: Boolean,
    cueOnLeft: Boolean,
    modifier: Modifier = Modifier,
) {
    val pulse = rememberInfiniteTransition(label = "faceTurnCue")
    val alpha by pulse.animateFloat(
        initialValue = 0.55f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(700), RepeatMode.Reverse),
        label = "faceTurnCueAlpha",
    )
    val label = copy.t(if (turnLeft) Copy.FaceDirLeft else Copy.FaceDirRight)
    Row(
        modifier
            .padding(horizontal = rdp(12))
            .padding(top = rdp(120)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        FaceTurnCueSide(
            active = cueOnLeft,
            pointLeft = true,
            label = label,
            alpha = alpha,
        )
        Spacer(Modifier.weight(1f))
        FaceTurnCueSide(
            active = !cueOnLeft,
            pointLeft = false,
            label = label,
            alpha = alpha,
        )
    }
}

@Composable
private fun FaceTurnCueSide(
    active: Boolean,
    pointLeft: Boolean,
    label: String,
    alpha: Float,
) {
    val color = if (active) Color(0xFF93C5FD).copy(alpha = alpha) else Color.White.copy(alpha = 0.18f)
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier
            .width(rdp(64))
            .semantics { contentDescription = if (active) label else "" },
    ) {
        FaceTurnArrow(pointLeft = pointLeft, color = color, size = rdp(44))
        if (active) {
            Spacer(Modifier.height(rdp(6)))
            XaniText(label, Type.LabelBold, color = color, fontSizeOverride = 13f, align = TextAlign.Center)
        }
    }
}

@Composable
private fun FaceTurnArrow(pointLeft: Boolean, color: Color, size: androidx.compose.ui.unit.Dp) {
    Canvas(
        Modifier
            .size(size)
            .graphicsLayer { scaleX = if (pointLeft) 1f else -1f },
    ) {
        val stroke = Stroke(width = 3.2f * density, cap = StrokeCap.Round, join = StrokeJoin.Round)
        val w = this.size.width
        val h = this.size.height
        val path = Path().apply {
            moveTo(w * 0.72f, h * 0.22f)
            lineTo(w * 0.28f, h * 0.5f)
            lineTo(w * 0.72f, h * 0.78f)
        }
        drawPath(path, color, style = stroke)
        drawLine(
            color = color,
            start = Offset(w * 0.28f, h * 0.5f),
            end = Offset(w * 0.82f, h * 0.5f),
            strokeWidth = 3.2f * density,
            cap = StrokeCap.Round,
        )
    }
}

@Composable
private fun FaceMirrorToggle(
    copy: Copy,
    mirrorOn: Boolean,
    onToggle: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val label = copy.t(if (mirrorOn) Copy.FaceMirrorOn else Copy.FaceMirrorOff)
    Box(
        modifier
            .size(rdp(36))
            .clip(CircleShape)
            .background(Color.White.copy(alpha = if (mirrorOn) 0.22f else 0.12f))
            .semantics { contentDescription = label }
            .pressable(onClick = onToggle),
        contentAlignment = Alignment.Center,
    ) {
        VectorCanvas(
            listOf(
                VShape.D("M12 3v18", stroke(Color.White, 1.6f)),
                VShape.D("M8 8L4 12l4 4", stroke(Color.White, 1.7f)),
                VShape.D("M16 8l4 4-4 4", stroke(Color.White, 1.7f)),
            ),
            24f,
            Modifier.size(rdp(18)),
        )
    }
}

private fun outcomeCopy(outcome: String): String = when (outcome) {
    "ok" -> Copy.FaceOkVerified
    "pending" -> Copy.FacePendingMsg
    "review" -> Copy.FaceReviewMsg
    "duplicate" -> Copy.FaceDuplicateMsg
    "mismatch" -> Copy.FaceMismatchMsg
    "spoof" -> Copy.FaceSpoofMsg
    "challenge_failed" -> Copy.FaceChallengeFailMsg
    "no_face", "multi_face", "low_quality", "too_dark", "too_bright", "too_far", "too_close" -> Copy.FaceQualityMsg
    else -> Copy.FaceErrorMsg
}

private fun newFaceDetector(): FaceDetector = FaceDetection.getClient(
    FaceDetectorOptions.Builder()
        .setPerformanceMode(FaceDetectorOptions.PERFORMANCE_MODE_FAST)
        .setLandmarkMode(FaceDetectorOptions.LANDMARK_MODE_NONE)
        .setContourMode(FaceDetectorOptions.CONTOUR_MODE_NONE)
        .setClassificationMode(FaceDetectorOptions.CLASSIFICATION_MODE_NONE)
        .build(),
)

/** Downscale + detect + brightness, all on the caller's worker dispatcher. */
private suspend fun analyze(detector: FaceDetector, frame: Bitmap): FaceRead? = runFeature(null) {
    val small = shrink(frame, 320)
    val faces = detect(detector, small) ?: return@runFeature null
    val luma = averageLuma(small)
    val f: Face? = faces.firstOrNull()
    if (f == null) {
        FaceRead(0, 0f, 0f, 0f, 0f, luma)
    } else {
        val b = f.boundingBox
        FaceRead(
            faces = faces.size,
            widthRatio = b.width().toFloat() / small.width,
            cx = b.exactCenterX() / small.width,
            cy = b.exactCenterY() / small.height,
            yaw = f.headEulerAngleY,
            luma = luma,
        )
    }
}

private suspend fun detect(detector: FaceDetector, bitmap: Bitmap): List<Face>? =
    suspendCancellableCoroutine { cont ->
        val image = runFeature(null) { InputImage.fromBitmap(bitmap, 0) }
        if (image == null) {
            cont.resumeWith(Result.success(null))
            return@suspendCancellableCoroutine
        }
        detector.process(image)
            .addOnSuccessListener { list -> if (cont.isActive) cont.resumeWith(Result.success(list)) }
            .addOnFailureListener { if (cont.isActive) cont.resumeWith(Result.success(null)) }
    }

private fun shrink(src: Bitmap, maxSide: Int): Bitmap {
    val side = maxOf(src.width, src.height)
    if (side <= maxSide) return src
    val scale = maxSide.toFloat() / side
    return Bitmap.createScaledBitmap(src, (src.width * scale).toInt().coerceAtLeast(1), (src.height * scale).toInt().coerceAtLeast(1), true)
}

/** Mean luma over a 32Ã—32 copy: a stable, cheap exposure estimate. */
private fun averageLuma(src: Bitmap): Float {
    val tiny = Bitmap.createScaledBitmap(src, 32, 32, false)
    val px = IntArray(32 * 32)
    tiny.getPixels(px, 0, 32, 0, 0, 32, 32)
    var sum = 0L
    for (c in px) {
        val r = (c shr 16) and 0xFF
        val g = (c shr 8) and 0xFF
        val b = c and 0xFF
        sum += (r * 299 + g * 587 + b * 114) / 1000
    }
    return sum.toFloat() / px.size
}

/** Dark scrim with an oval cut-out; the ring is green once every gate holds. */
@Composable
private fun FaceOvalOverlay(pass: Boolean) {
    Canvas(Modifier.fillMaxSize()) {
        val w = size.width
        val h = size.height
        val ovalW = w * 0.72f
        val ovalH = ovalW * 1.3f
        val left = (w - ovalW) / 2f
        val top = h * 0.42f - ovalH / 2f
        val window = Path().apply { addOval(androidx.compose.ui.geometry.Rect(Offset(left, top), Size(ovalW, ovalH))) }
        clipPath(window, clipOp = androidx.compose.ui.graphics.ClipOp.Difference) {
            drawRect(Color.Black.copy(alpha = 0.55f))
        }
        drawOval(
            color = if (pass) Color(0xFF34D399) else Color.White.copy(alpha = 0.8f),
            topLeft = Offset(left, top),
            size = Size(ovalW, ovalH),
            style = Stroke(width = 3.5f * density),
        )
    }
}
