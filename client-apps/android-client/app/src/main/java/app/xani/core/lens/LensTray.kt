package app.xani.core.lens

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.LayoutDirection
import app.xani.BuildConfig
import app.xani.core.media.RemoteImage
import app.xani.core.lens.snap.SnapBeauty
import app.xani.core.lens.snap.SnapState
import app.xani.core.lens.te.TeBeauty
import app.xani.core.lens.te.TeBeautyPanel
import app.xani.core.lens.te.TeState
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlin.math.roundToInt

/**
 * Snapchat-style category rail + circular carousel. Writes [LensController]
 * only — the GPU reads the latest state on the next camera frame, so picking
 * a look never remounts the TextureView or the live comment overlay.
 *
 * One tray for every camera surface (post, live setup preview, live room):
 * Beauty / Looks / Background / Masks, same chips everywhere. Beauty is
 * Off, Auto and one circle per [BeautyChannel]; tapping a channel circle
 * opens a 0–100 slider above the carousel while every other category keeps
 * its one-tap toggle. [compact] is the live strip: shorter chips so chat
 * stays on screen.
 *
 * Two third-party engines can take this surface over instead, and when either
 * does it owns it completely rather than sharing it: Snap Camera Kit shows its
 * own lens carousel, and the stopgap beauty engine shows its own panel. Both
 * fall back to everything below by themselves, with no state to migrate.
 */
@Composable
fun LensTray(
    controller: LensController,
    copy: Copy,
    modifier: Modifier = Modifier,
    compact: Boolean = false,
    initial: LensCatalog.Category = LensCatalog.Category.Looks,
    /**
     * Beauty only: the Looks / Background / Masks lanes are hidden, not
     * removed. The catalogues, the shaders and every piece of state they
     * write are untouched — a surface that passes false (or nothing) gets
     * the full tray back exactly as before.
     */
    beautyOnly: Boolean = false,
) {
    val state by controller.state.collectAsState()
    var cat by remember { mutableStateOf(if (beautyOnly) LensCatalog.Category.Beauty else initial) }
    var channel by remember { mutableStateOf<BeautyChannel?>(null) }
    val pickBg = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null && !beautyOnly) controller.setBackground(Background.Image(uri))
    }
    val chip = if (compact) rdp(56) else rdp(68)
    // Post gets a single Beauty toggle (no separate Auto chip, no dev tools);
    // live keeps Off/Auto plus the dev-only verdict/pipeline chips exactly as
    // before. Reference check on the shared singletons below, not a new flag.
    val isPost = controller === Lens.post
    // Snap Camera Kit owning the camera: the tray is Snap's controls only —
    // Beauty Off/Auto drive the Snap lens; Looks / Background / Masks and the
    // per-channel circles drive the in-house shaders, which are not in the
    // path while Snap runs. They are kept in code as the automatic fallback
    // and come back by themselves the moment the state leaves Snap.
    val snapState by SnapBeauty.state.collectAsState()
    val snapBeauty = when (snapState) {
        SnapState.SNAP_INITIALIZING, SnapState.SNAP_FIRST_FRAME_RECEIVED, SnapState.SNAP_ACTIVE -> true
        else -> false
    }
    // Stopgap third-party beauty (only ever live while Snap is unavailable).
    // That engine ships its own panel and this tray stands aside for it
    // completely: the categories, the slider and the circles below are hidden,
    // because the shaders they drive are not in the path — LensEngine forces
    // Beauty.Off for as long as a stage exists, so dragging them would do
    // nothing at all — and because no in-house value is mapped onto the engine.
    // Everything here is kept in code as the automatic fallback and comes back by
    // itself the moment the engine is unavailable.
    //
    // LICENSED counts, not just ACTIVE. A camera surface is torn down and rebuilt
    // whenever it resizes, flips or changes mode, and each rebuild constructs a
    // new engine that takes about a second to reach its first frame — so ACTIVE
    // drops to LICENSED several times a minute on a camera nobody is even
    // touching, and gating on ACTIVE alone made the tray flicker between the two
    // panels during every one of those gaps.
    val teState by TeBeauty.state.collectAsState()
    val teBeauty = teState == TeState.ACTIVE || teState == TeState.LICENSED
    // Brand has Camera Kit: its lens groups as one Snapchat-style row, always.
    // The in-house tray below (Beauty Off/Auto, slider, Looks, Background,
    // Masks) is hidden, not removed — it serves brands without Camera Kit.
    if (SnapBeauty.configured) {
        SnapLensCarousel(copy, chip, modifier)
        return
    }
    // Third-party beauty engine in the path: its own panel is the tray. Nothing
    // of this app's is drawn over it or beside it, so there is no second place
    // to change the same face and no in-house control that silently does
    // nothing. The debug verdict chip below still shows on every surface where
    // the engine is *not* running, which is where it is useful.
    if (teBeauty) {
        TeBeautyPanel(modifier)
        return
    }
    if ((snapBeauty || beautyOnly) && cat != LensCatalog.Category.Beauty) {
        cat = LensCatalog.Category.Beauty
    }
    Column(modifier.fillMaxWidth()) {
        Row(
            Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = rdp(12)),
            horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CatChip(copy.t(Copy.CreateBeauty), cat == LensCatalog.Category.Beauty) {
                cat = LensCatalog.Category.Beauty
            }
            if (!snapBeauty && !beautyOnly) {
                CatChip(copy.t(Copy.CreateLooks), cat == LensCatalog.Category.Looks) { cat = LensCatalog.Category.Looks }
                if (controller.caps.background) {
                    CatChip(copy.t(Copy.CreateBackground), cat == LensCatalog.Category.Background) {
                        cat = LensCatalog.Category.Background
                    }
                }
                if (controller.caps.masks) {
                    CatChip(copy.t(Copy.CreateMasks), cat == LensCatalog.Category.Masks) { cat = LensCatalog.Category.Masks }
                }
            }
        }
        Spacer(Modifier.height(rdp(8)))
        if (cat == LensCatalog.Category.Beauty) {
            // Fixed-height row so the carousel does not jump when a channel
            // is picked; empty until the host taps a circle (in-house) — the
            // Snap slider is always present once a lens is applying.
            val ch = channel
            val snapIntensity by SnapBeauty.intensity.collectAsState()
            Box(Modifier.fillMaxWidth().height(rdp(30)).padding(horizontal = rdp(16))) {
                if (snapBeauty) {
                    BeautyChannelSlider(
                        label = copy.t(Copy.CreateBeauty),
                        pct = (snapIntensity * 100f).roundToInt().coerceIn(0, 100),
                        compact = compact,
                        onChangeNow = { SnapBeauty.setIntensity(it / 100f) },
                    )
                } else if (ch != null) {
                    BeautyChannelSlider(
                        label = beautyChannelLabel(ch, copy),
                        pct = pctOf(state.beauty.channel(ch)),
                        compact = compact,
                        onChangeNow = { controller.setBeautyChannel(ch, it / 100f) },
                    )
                } else if (state.beauty.active) {
                    // Overall Auto strength, shown the moment beauty is on:
                    // one slider drives the whole mix (50 = the authored Auto,
                    // 30 = the create default). Tapping a circle swaps this
                    // for that channel's own slider; tapping it again returns.
                    BeautyChannelSlider(
                        label = copy.t(Copy.CreateBeautyAuto),
                        pct = (state.beauty.smooth * 100f).roundToInt().coerceIn(0, 100),
                        compact = compact,
                        onChangeNow = { controller.setBeauty(Beauty.autoAt(it)) },
                    )
                }
            }
            Spacer(Modifier.height(rdp(8)))
        }
        LazyRow(
            contentPadding = PaddingValues(horizontal = rdp(12)),
            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            when (cat) {
                LensCatalog.Category.Beauty -> {
                    // Separate Off and Auto chips on both post and live.
                    // Camera Kit still owns the camera in both states when it
                    // is the active path; Off only skips the lens.
                    item(key = "b.off") {
                        LensChip(copy.t(Copy.CreateLensOff), "○", BeautyOff, !state.beauty.active, chip) {
                            // Both engines together: the Snap lens clears and the
                            // in-house state goes Off, so whichever path is live
                            // shows the raw camera.
                            channel = null
                            controller.setBeauty(Beauty.Off)
                            SnapBeauty.setEnabled(false)
                            TeBeauty.setEnabled(false)
                        }
                    }
                    item(key = "b.auto") {
                        LensChip(copy.t(Copy.CreateBeautyAuto), "🪄", BeautyInk, state.beauty.active, chip) {
                            // Post comes back at its gentle default (30); live
                            // at the full Auto mix. The strength slider above
                            // the chips takes it anywhere from there.
                            channel = null
                            controller.setBeauty(if (isPost) Beauty.AutoSoft else Beauty.Auto)
                            SnapBeauty.setEnabled(true)
                            TeBeauty.setEnabled(true)
                        }
                    }
                    if (BuildConfig.DEBUG && SnapBeauty.configured) {
                        // Dev-only: the Snap verdict at a glance, and a tap
                        // forces the in-house path on the next camera open so
                        // the fallback can be exercised on a device where
                        // Snap works. English literals never ship in release.
                        item(key = "b.snap") {
                            var forced by remember { mutableStateOf(SnapBeauty.debugForceInHouse) }
                            val label = snapState.name.removePrefix("SNAP_").lowercase()
                            LensChip(if (forced) "in-house!" else label, "👻", Color(0xFFFFFC00), snapBeauty, chip) {
                                forced = !forced
                                SnapBeauty.debugForceInHouse = forced
                            }
                        }
                    }
                    if (BuildConfig.DEBUG) {
                        // Dev-only: why the stopgap beauty engine is *not* the
                        // camera, on the device, without adb — when it is, its
                        // own panel has replaced this tray and nothing here is
                        // drawn, so the chip is never shown selected. Not gated
                        // on TeBeauty.configured: "no licence" is the single most
                        // likely answer and the one worth being able to read.
                        // A tap forces the in-house path so the fallback can be
                        // exercised. English literals never ship in release.
                        item(key = "b.te") {
                            var forced by remember { mutableStateOf(TeBeauty.debugForceInHouse) }
                            val label = TeBeauty.verdict.ifEmpty { teState.name.lowercase() }
                            LensChip(if (forced) "in-house!" else label, "✨", Color(0xFF4DD0E1), false, chip) {
                                forced = !forced
                                TeBeauty.debugForceInHouse = forced
                            }
                        }
                    }
                    if (!snapBeauty) {
                        items(BeautyChannel.entries, key = { it.name }) { c ->
                            val pct = pctOf(state.beauty.channel(c))
                            // The circle's ink deepens with the amount, so a glance
                            // at the rail shows which channels are doing work.
                            val ink = BeautyInk.copy(alpha = 0.30f + 0.70f * (pct / 100f))
                            // Tap again to put the overall strength slider back.
                            LensChip(beautyChannelLabel(c, copy), "$pct", ink, channel == c, chip) {
                                channel = if (channel == c) null else c
                            }
                        }
                    }
                }
                LensCatalog.Category.Looks -> items(LensCatalog.looks, key = { it.id }) { look ->
                    val on = state.lookId == look.id
                    LensChip(look.name, null, argb(look.swatch), on, chip, swatch = argb(look.swatch)) {
                        controller.setLook(look.id)
                    }
                }
                LensCatalog.Category.Background -> {
                    items(LensCatalog.backgrounds, key = { LensCatalog.backgroundId(it) }) { bg ->
                        val on = sameBg(state.background, bg)
                        val (label, color) = bgLabel(bg, copy)
                        LensChip(label, glyphOf(bg), color, on, chip, swatch = color) { controller.setBackground(bg) }
                    }
                    item(key = "bg.photo") {
                        LensChip(copy.t(Copy.CreateBannerPhoto), "🖼", Color(0xFF6366F1), state.background is Background.Image, chip) {
                            pickBg.launch(
                                androidx.activity.result.PickVisualMediaRequest(
                                    ActivityResultContracts.PickVisualMedia.ImageOnly,
                                ),
                            )
                        }
                    }
                }
                LensCatalog.Category.Masks -> items(LensCatalog.masks, key = { it.id }) { mask ->
                    val on = mask.id in state.masks
                    LensChip(mask.name, mask.glyph, Color(0xFFA855F7), on, chip) { controller.toggleMask(mask.id) }
                }
            }
        }
    }
}

private val BeautyInk = Color(0xFFEC4899)
private val BeautyOff = Color(0xFF374151)

private fun pctOf(value01: Float): Int = (value01 * 100f + 0.5f).toInt().coerceIn(0, 100)

/**
 * `Label ──────●──── 42%`. Drawn with plain boxes — no material dependency,
 * no per-frame allocation. Tap or drag anywhere on the track; writes go to
 * the controller at touch rate and the GPU picks up the latest on the next
 * frame, so the preview follows the thumb live.
 */
@Composable
private fun BeautyChannelSlider(
    label: String,
    pct: Int,
    compact: Boolean,
    onChangeNow: (Int) -> Unit,
) {
    val rtl = LocalLayoutDirection.current == LayoutDirection.Rtl
    // The gesture coroutines below outlive a channel switch (their key is only
    // the layout direction), so they must read the current callback, not the
    // one captured when the slider first appeared — otherwise picking
    // Lightening after Brightness kept writing to Brightness.
    val onChange by rememberUpdatedState(onChangeNow)
    Row(Modifier.fillMaxWidth().height(rdp(30)), verticalAlignment = Alignment.CenterVertically) {
        XaniText(
            label,
            Type.LabelBold,
            color = Color.White,
            fontSizeOverride = if (compact) 11f else 12f,
            maxLines = 1,
            modifier = Modifier.width(rdp(if (compact) 72 else 84)),
        )
        val thumb = rdp(18)
        var trackPx by remember { mutableIntStateOf(0) }
        Box(
            Modifier
                .weight(1f)
                .height(rdp(30))
                .onSizeChanged { trackPx = it.width }
                .pointerInput(rtl) {
                    detectTapGestures { onChange(pctAtX(it.x, size.width, rtl)) }
                }
                .pointerInput(rtl) {
                    detectHorizontalDragGestures(
                        onDragStart = { onChange(pctAtX(it.x, size.width, rtl)) },
                    ) { change, _ ->
                        change.consume()
                        onChange(pctAtX(change.position.x, size.width, rtl))
                    }
                },
            contentAlignment = Alignment.CenterStart,
        ) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(3))
                    .clip(CircleShape)
                    .background(Color.White.copy(alpha = 0.28f)),
            )
            Box(
                Modifier
                    .fillMaxWidth(pct / 100f)
                    .height(rdp(3))
                    .clip(CircleShape)
                    .background(Color.White),
            )
            Box(
                Modifier
                    .offset {
                        val travel = (trackPx - thumb.roundToPx()).coerceAtLeast(0)
                        IntOffset((travel * pct / 100f).roundToInt(), 0)
                    }
                    .size(thumb)
                    .clip(CircleShape)
                    .background(Color.White)
                    .border(rdp(1), Color.Black.copy(alpha = 0.18f), CircleShape),
            )
        }
        XaniText(
            "$pct%",
            Type.LabelBold,
            color = Color(0xFFFDE68A),
            fontSizeOverride = 12f,
            align = TextAlign.End,
            maxLines = 1,
            modifier = Modifier.width(rdp(42)),
        )
    }
}

private fun pctAtX(x: Float, widthPx: Int, rtl: Boolean): Int {
    if (widthPx <= 0) return 0
    val f = (x / widthPx).coerceIn(0f, 1f)
    return ((if (rtl) 1f - f else f) * 100f).roundToInt()
}

private fun beautyChannelLabel(ch: BeautyChannel, copy: Copy): String = when (ch) {
    BeautyChannel.Glam -> copy.t(Copy.CreateBeautyGlam)
    BeautyChannel.Brightness -> copy.t(Copy.CreateBeautyBrightness)
    BeautyChannel.Lightening -> copy.t(Copy.CreateBeautyLightening)
    BeautyChannel.FaceSmooth -> copy.t(Copy.CreateBeautyFaceSmooth)
    BeautyChannel.Redness -> copy.t(Copy.CreateBeautyRedness)
    BeautyChannel.Clarity -> copy.t(Copy.CreateBeautyClarity)
    BeautyChannel.Pinkness -> copy.t(Copy.CreateBeautyPinkness)
    BeautyChannel.Contrast -> copy.t(Copy.CreateBeautyContrast)
    BeautyChannel.LipPink -> copy.t(Copy.CreateBeautyLipPink)
}

@Composable
private fun CatChip(label: String, on: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(16)))
            .background(if (on) Color.White else Color.White.copy(alpha = 0.16f))
            .pressable(role = Role.Button, onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(6)),
    ) {
        XaniText(label, Type.LabelBold, color = if (on) Color(0xFF111111) else Color.White, fontSizeOverride = 12f)
    }
}

/**
 * "No lens" circle, then every lens of the brand's Camera Kit group with
 * Snap's own icon and name. A pick applies on every open camera (post, live
 * setup, live room); tapping the selected lens again takes it off, as in
 * Snapchat. Until the group resolves only the "no lens" circle shows.
 */
@Composable
private fun SnapLensCarousel(copy: Copy, chip: Dp, modifier: Modifier) {
    val lenses by SnapBeauty.lenses.collectAsState()
    val selected by SnapBeauty.selectedLensId.collectAsState()
    LazyRow(
        contentPadding = PaddingValues(horizontal = rdp(12)),
        horizontalArrangement = Arrangement.spacedBy(rdp(10)),
        modifier = modifier.fillMaxWidth(),
    ) {
        item(key = "snap.none") {
            LensChip(copy.t(Copy.CreateLensOff), "○", BeautyOff, selected == null, chip) {
                SnapBeauty.selectLens(null)
            }
        }
        items(lenses, key = { "snap." + it.id }) { l ->
            val on = l.id == selected
            SnapLensChip(l, on, chip) { SnapBeauty.selectLens(if (on) null else l.id) }
        }
    }
}

@Composable
private fun SnapLensChip(lens: SnapBeauty.SnapLens, on: Boolean, size: Dp, onClick: () -> Unit) {
    Column(Modifier.width(size + rdp(8)), horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            Modifier
                .size(size)
                .clip(CircleShape)
                .then(
                    if (on) Modifier.border(rdp(2.5f), Color.White, CircleShape)
                    else Modifier.border(rdp(1f), Color.White.copy(alpha = 0.25f), CircleShape),
                )
                .background(Color.White.copy(alpha = 0.12f))
                .pressable(role = Role.Button, pressedScale = 0.92f, onClick = onClick),
        ) {
            RemoteImage(
                url = lens.iconUrl,
                modifier = Modifier.matchParentSize().padding(rdp(4)).clip(CircleShape),
                maxEdge = 192,
                fallback = Color.Transparent,
            )
        }
        Spacer(Modifier.height(rdp(4)))
        XaniText(
            lens.name,
            Type.Micro,
            color = if (on) Color.White else Color.White.copy(alpha = 0.7f),
            fontSizeOverride = 10f,
            maxLines = 1,
        )
    }
}

@Composable
private fun LensChip(
    label: String,
    glyph: String?,
    fallback: Color,
    on: Boolean,
    size: androidx.compose.ui.unit.Dp,
    swatch: Color? = null,
    onClick: () -> Unit,
) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            Modifier
                .size(size)
                .clip(CircleShape)
                .then(
                    if (on) Modifier.border(rdp(2.5f), Color.White, CircleShape)
                    else Modifier.border(rdp(1f), Color.White.copy(alpha = 0.25f), CircleShape),
                )
                .background(swatch ?: fallback)
                .pressable(role = Role.Button, pressedScale = 0.92f, onClick = onClick),
            contentAlignment = Alignment.Center,
        ) {
            if (glyph != null) {
                XaniText(glyph, Type.Label, color = Color.White, fontSizeOverride = if (size > rdp(60)) 22f else 18f)
            }
        }
        Spacer(Modifier.height(rdp(4)))
        XaniText(
            label,
            Type.Micro,
            color = if (on) Color.White else Color.White.copy(alpha = 0.7f),
            fontSizeOverride = 10f,
            maxLines = 1,
        )
    }
}

private fun sameBg(a: Background, b: Background): Boolean = when {
    a is Background.None && b is Background.None -> true
    a is Background.Blur && b is Background.Blur -> true
    a is Background.Gradient && b is Background.Gradient -> a.id == b.id
    else -> false
}

private fun glyphOf(bg: Background): String = when (bg) {
    Background.None -> "🚫"
    Background.Blur -> "🌫"
    is Background.Gradient -> "🎨"
    is Background.Image -> "🖼"
}

private fun bgLabel(bg: Background, copy: Copy): Pair<String, Color> = when (bg) {
    Background.None -> copy.t(Copy.CreateLensOff) to Color(0xFF374151)
    Background.Blur -> copy.t(Copy.CreateBgBlur) to Color(0xFF64748B)
    is Background.Gradient -> bg.id.removePrefix("bg.").replaceFirstChar { it.uppercase() } to argb(bg.top)
    is Background.Image -> copy.t(Copy.CreateBannerPhoto) to Color(0xFF6366F1)
}

/** Live-room effects button: opens the tray without covering comments. */
@Composable
fun LensLiveButton(on: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Box(
        modifier
            .size(rdp(40))
            .clip(CircleShape)
            .background(if (on) Color.White else Color.Black.copy(alpha = 0.45f))
            .border(rdp(1), Color.White.copy(alpha = 0.2f), CircleShape)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        XaniText("✦", Type.LabelBold, color = if (on) Color(0xFF111111) else Color.White, fontSizeOverride = 16f)
    }
}

/** Scrim under the post carousel so the rings read on a bright scene. */
fun lensTrayScrim(): Brush = Brush.verticalGradient(
    listOf(Color.Transparent, Color.Black.copy(alpha = 0.55f)),
)

private fun argb(c: Int): Color = Color(
    red = ((c shr 16) and 0xFF) / 255f,
    green = ((c shr 8) and 0xFF) / 255f,
    blue = (c and 0xFF) / 255f,
    alpha = ((c ushr 24) and 0xFF) / 255f,
)
