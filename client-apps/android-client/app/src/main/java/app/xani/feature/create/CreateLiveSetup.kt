package app.xani.feature.create

import android.Manifest
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.foundation.Image
import androidx.compose.foundation.combinedClickable
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.painter.BitmapPainter
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.xani.core.lens.Lens
import app.xani.core.lens.LensCatalog
import app.xani.core.lens.LensTray
import app.xani.core.lens.lensTrayScrim
import app.xani.core.net.RewardEligibility
import app.xani.core.net.StageData
import app.xani.core.net.Xani
import app.xani.feature.call.LiveHostService
import app.xani.feature.call.LiveRole
import app.xani.feature.call.LiveSession
import app.xani.feature.call.LiveWash
import app.xani.feature.call.RoyalCrystalBackdrop
import app.xani.feature.call.rememberCallPermissions
import app.xani.feature.home.RoomPassword
import app.xani.feature.inbox.CameraPreview
import app.xani.feature.profile.ProfileStore
import app.xani.feature.home.LiveShare
import app.xani.i18n.Copy
import app.xani.ui.brand.LocalBrand
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * Home Recent / My: owner taps an ended history entry → Create Live setup
 * (fresh go-live), not the viewer "closed" dialog. Bumped once per request;
 * CreateScreen + CreateLiveFlow each advance past the last handled gen.
 */
internal enum class CreateGoLiveKind { Video, Party }

internal object CreateLiveEntry {
    private val _freshGen = MutableStateFlow(0)
    val freshGen: StateFlow<Int> = _freshGen.asStateFlow()
    @Volatile
    var kind: CreateGoLiveKind = CreateGoLiveKind.Video
        private set

    fun requestFreshSetup() = request(CreateGoLiveKind.Video)

    fun request(kind: CreateGoLiveKind) {
        this.kind = kind
        _freshGen.value = _freshGen.value + 1
    }
}

internal enum class LiveBroadcast { Video, Audio }

internal enum class LiveAudience { Public, Friends, Private }

internal data class LiveRoomConfig(
    val isVideo: Boolean,
    val title: String,
    val audience: LiveAudience,
    val password: String,
    val seats: Int,
    val hostSeat: Int,
    val bannerTint: Long,
    /** Storage key of the gallery cover (PUT /v1/live/cover); empty → tinted card. */
    val coverKey: String = "",
    val frontCamera: Boolean = true,
)

/** [CreateLiveFlow]'s banner index for "my picture" rather than a tint. */
private const val BannerCover = BannerCoverMarker

private val TitleSuggestions = listOf(
    "Vibing with good music",
    "Late night talk sesh",
    "Let's chat & chill",
    "Gaming with the squad",
    "Q&A — ask me anything",
    "Study with me",
    "Just hanging out",
    "Fan appreciation stream",
)

// One palette with the in-room background sheet: the colour picked here is
// the same swatch the host can move to mid-broadcast, and the first six are
// the original set so nothing a host knows disappears.
private val BannerTints: List<Long> = LiveWash.Palette

/**
 * UpdatedFigma Live setup: lavender light form → seat arrange (audio) → live room.
 * Slide transitions match Figma; no dark leftover Go-Live form.
 *
 * Navigation contract: closing the setup returns to the Post camera (onPost)
 * when Post is available. When Post is hidden, onPost dismisses Create onto
 * Home (or the shell fallback). Ending a live returns to the setup.
 */
@Composable
internal fun CreateLiveFlow(
    copy: Copy,
    active: Boolean,
    onPost: () -> Unit,
    onMinimize: () -> Unit,
) {
    val context = LocalContext.current
    LiveListingPrefs.install(context)
    LiveRulesConsent.install(context)
    val userId = ProfileStore.currentUserId.takeIf { it != 0L }
        ?: runCatching { Xani.session.currentUserId }.getOrDefault(0L)
    var rulesOpen by rememberSaveable(userId) {
        mutableStateOf(!LiveRulesConsent.agreed(userId))
    }
    val saved = remember(userId) { LiveListingPrefs.load(userId) }
    val savedBanner = when {
        saved.banner == BannerCover -> BannerCover
        saved.banner in BannerTints.indices -> saved.banner
        else -> -1
    }
    // Sticky / already-hosting: Recent + minimized return here via Create tab.
    // Open the room surface (step 2), not a fresh setup form. Re-peek sticky
    // when hosting flips so End Live (prefs cleared) is not forced back to room.
    val liveUi by LiveSession.state.collectAsState()
    val hosting = liveUi.let { it != null && it.role == LiveRole.Host && !it.over }
    val sticky = remember(hosting) { LiveHostService.peekSticky(context) }
    val resumeRoom = hosting || sticky.present
    var step by rememberSaveable { mutableStateOf(if (resumeRoom) 2 else 0) } // 0 setup, 1 seats, 2 room
    var broadcast by rememberSaveable {
        mutableStateOf(
            when {
                sticky.present && (sticky.kind == "audio" || !sticky.video) -> LiveBroadcast.Audio
                CreateLiveEntry.kind == CreateGoLiveKind.Party -> LiveBroadcast.Audio
                else -> LiveBroadcast.Video
            },
        )
    }
    // Prefill from the last go-live so the host does not retype title / re-pick
    // banner every time Create remounts the Live lane.
    val brandName = LocalBrand.current.name.trim()
    var title by rememberSaveable(userId) {
        mutableStateOf(sticky.title.ifBlank { saved.title })
    }
    LaunchedEffect(userId, brandName) {
        if (title.isBlank() && brandName.isNotEmpty()) title = brandName.take(30)
    }
    var audience by rememberSaveable {
        mutableStateOf(
            when (sticky.audience) {
                "friends" -> LiveAudience.Friends
                "private" -> LiveAudience.Private
                else -> LiveAudience.Public
            },
        )
    }
    var password by rememberSaveable { mutableStateOf(sticky.password) }
    var seats by rememberSaveable {
        mutableStateOf<Int?>(sticky.seats.takeIf { sticky.present && it > 0 } ?: 9)
    }
    var customSeats by rememberSaveable { mutableStateOf("") }
    var banner by rememberSaveable(userId) { mutableStateOf(savedBanner) }
    var hostSeat by rememberSaveable { mutableIntStateOf(0) }
    var frontCam by rememberSaveable { mutableStateOf(true) }
    val suggestions = remember { TitleSuggestions.shuffled().take(5) }
    val cover by LiveCoverStore.state.collectAsState()
    // Mic (and camera for video) are granted before the room opens. Publishing
    // without RECORD_AUDIO does not throw: the capture silently fails and the
    // host broadcasts dead air — every "viewers cannot hear me" report.
    val permissions = rememberCallPermissions()

    LaunchedEffect(resumeRoom) {
        if (resumeRoom && step != 2) step = 2
    }
    // Ended-history owner tap: drop any leftover end card and show setup.
    val freshGen by CreateLiveEntry.freshGen.collectAsState()
    var handledFreshGen by rememberSaveable { mutableIntStateOf(0) }
    LaunchedEffect(freshGen) {
        if (freshGen == 0 || freshGen == handledFreshGen) return@LaunchedEffect
        handledFreshGen = freshGen
        if (resumeRoom) return@LaunchedEffect
        if (liveUi?.over == true) LiveSession.dismiss()
        step = 0
        if (!resumeRoom) {
            broadcast = if (CreateLiveEntry.kind == CreateGoLiveKind.Party) LiveBroadcast.Audio else LiveBroadcast.Video
        }
    }

    LaunchedEffect(userId, saved.coverKey) {
        if (saved.coverKey.isNotEmpty()) LiveCoverStore.restore(context, saved.coverKey)
    }

    val resolvedSeats = when {
        seats == -1 -> customSeats.toIntOrNull()?.coerceIn(1, StageData.AudioSeatMax) ?: 0
        seats != null -> seats!!
        else -> 9
    }
    val audioReady = broadcast == LiveBroadcast.Audio && resolvedSeats > 0
    // The server refuses a private room unless the password is exactly 5 characters; gate it here.
    val passwordOk = audience != LiveAudience.Private || RoomPassword.isValid(password)
    val canGoVideo = broadcast == LiveBroadcast.Video && passwordOk
    val canNextAudio = audioReady && passwordOk
    // "Will this live earn rewards?" — asked per broadcast type, shown under the button.
    val rewards = rememberRewardEligibility(isVideo = broadcast == LiveBroadcast.Video, live = false)

    fun commitListingPrefs() {
        LiveListingPrefs.save(
            userId = userId,
            title = title.trim(),
            banner = banner,
            coverKey = cover.key,
        )
    }

    fun buildConfig(isVideo: Boolean) = LiveRoomConfig(
        isVideo = isVideo,
        title = title.ifBlank { copy.t(Copy.CreateLiveHint) },
        audience = audience,
        password = password,
        seats = if (isVideo) 0 else resolvedSeats,
        hostSeat = hostSeat,
        bannerTint = BannerTints.getOrElse(banner) { BannerTints[0] },
        // Audio listing card only. Video broadcasts do not carry a gallery
        // cover — leftover audio picks must not become the video poster.
        coverKey = if (isVideo) "" else if (banner == BannerCover) cover.key.ifEmpty { saved.coverKey } else "",
        frontCamera = frontCam,
    )

    // Room/seats back → setup. Setup close → Post, or dismiss when Post is hidden.
    BackHandler(enabled = step > 0) { step = 0 }
    BackHandler(enabled = step == 0) { onPost() }

    fun gateRules(then: () -> Unit) {
        if (!LiveRulesConsent.agreed(userId)) {
            rulesOpen = true
            return
        }
        then()
    }

    Box(Modifier.fillMaxSize()) {
    AnimatedContent(
        targetState = step,
        transitionSpec = {
            if (targetState > initialState) {
                (slideInHorizontally(tween(380, easing = FastOutSlowInEasing)) { it } + fadeIn(tween(280))) togetherWith
                    (slideOutHorizontally(tween(380, easing = FastOutSlowInEasing)) { -it / 4 } + fadeOut(tween(220)))
            } else {
                (slideInHorizontally(tween(380, easing = FastOutSlowInEasing)) { -it / 4 } + fadeIn(tween(280))) togetherWith
                    (slideOutHorizontally(tween(380, easing = FastOutSlowInEasing)) { it } + fadeOut(tween(220)))
            }
        },
        label = "live-flow",
    ) { page ->
        when (page) {
            // Audio rooms open straight from the form: seats are laid out live
            // (host in the middle, guests around) and can grow while on air.
            2 -> CreateLiveRoom(
                copy = copy,
                active = active,
                config = buildConfig(broadcast == LiveBroadcast.Video),
                onEnd = { step = 0 },
                onMinimize = onMinimize,
            )
            else -> LiveSetupForm(
                copy = copy,
                broadcast = broadcast,
                onBroadcast = { broadcast = it },
                title = title,
                onTitle = { title = it },
                suggestions = suggestions,
                audience = audience,
                onAudience = { audience = it },
                password = password,
                onPassword = { password = it },
                seats = seats,
                onSeats = { seats = it },
                customSeats = customSeats,
                onCustomSeats = { customSeats = it.filter(Char::isDigit).take(2) },
                banner = banner,
                onBanner = { banner = it },
                cover = cover,
                onPickCover = { uri ->
                    LiveCoverStore.pick(context, uri)
                    banner = BannerCover
                },
                canGoVideo = canGoVideo,
                canNextAudio = canNextAudio,
                rewards = rewards,
                front = frontCam,
                // Off the moment the room page takes over: the broadcast bridge
                // preview is about to open the same sensor, and two clients on
                // one camera evict each other in a loop.
                previewOn = active && step == 0,
                onClose = onPost,
                onFlipCam = { frontCam = !frontCam },
                onGoLive = {
                    gateRules {
                        permissions(true) {
                            commitListingPrefs()
                            step = 2
                        }
                    }
                },
                onNextSeats = {
                    gateRules {
                        permissions(false) {
                            commitListingPrefs()
                            step = 2
                        }
                    }
                },
            )
        }
    }
        if (step == 0 && rulesOpen) {
            LiveRulesModal(
                copy = copy,
                onAgree = {
                    LiveRulesConsent.markAgreed(userId)
                    rulesOpen = false
                },
                onClose = onPost,
            )
        }
    }
}

@Composable
private fun LiveSetupForm(
    copy: Copy,
    broadcast: LiveBroadcast,
    onBroadcast: (LiveBroadcast) -> Unit,
    title: String,
    onTitle: (String) -> Unit,
    suggestions: List<String>,
    audience: LiveAudience,
    onAudience: (LiveAudience) -> Unit,
    password: String,
    onPassword: (String) -> Unit,
    seats: Int?,
    onSeats: (Int?) -> Unit,
    customSeats: String,
    onCustomSeats: (String) -> Unit,
    banner: Int,
    onBanner: (Int) -> Unit,
    cover: LiveCoverStore.State,
    onPickCover: (Uri) -> Unit,
    canGoVideo: Boolean,
    canNextAudio: Boolean,
    rewards: RewardEligibility?,
    front: Boolean,
    previewOn: Boolean,
    onClose: () -> Unit,
    onFlipCam: () -> Unit,
    onGoLive: () -> Unit,
    onNextSeats: () -> Unit,
) {
    val isVideo = broadcast == LiveBroadcast.Video
    val me by ProfileStore.state.collectAsState()
    val letter = me.displayName.ifBlank { me.username }.trim().take(1).uppercase().ifBlank { "R" }
    var announcement by rememberSaveable { mutableStateOf("") }
    var beauty by remember { mutableStateOf(false) }
    var moreOpen by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val brand = LocalBrand.current
    val scope = rememberCoroutineScope()
    var camOk by remember {
        mutableStateOf(
            context.checkSelfPermission(Manifest.permission.CAMERA) ==
                android.content.pm.PackageManager.PERMISSION_GRANTED,
        )
    }
    val askCam = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { camOk = it }
    LaunchedEffect(isVideo, previewOn) {
        if (isVideo && previewOn && !camOk) askCam.launch(Manifest.permission.CAMERA)
    }
    val gallery = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) onPickCover(uri)
    }
    val gold = Color(0xFFF6C445)
    val goldSoft = Color(0xFFF8E7B0)
    val goldInk = Color(0xFFC9841A)
    val liveCta = listOf(Color(0xFFF472B6), Color(0xFFC026D3), Color(0xFFA855F7))
    val shownTitle = title.ifBlank { brand.name }.take(30)

    Box(Modifier.fillMaxSize().background(Color.Black)) {
        if (!isVideo) {
            RoyalCrystalBackdrop(Modifier.fillMaxSize())
        } else if (camOk) {
            CameraPreview(
                modifier = Modifier.fillMaxSize(),
                front = front,
                enabled = previewOn,
                fallback = Color.Black,
                lens = Lens.live,
            )
        }
        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(14), vertical = rdp(8)),
                horizontalArrangement = Arrangement.End,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (isVideo) {
                    RoundTool(onClick = onFlipCam) { CreateIco.Flip(Color.White, rdp(18)) }
                    Spacer(Modifier.width(rdp(8)))
                }
                RoundTool(onClick = { moreOpen = !moreOpen }) { CreateIco.Dots(Color.White, rdp(16)) }
                Spacer(Modifier.width(rdp(8)))
                RoundTool(onClick = onClose) { CreateIco.Close(Color.White, rdp(14)) }
            }

            if (isVideo) {
                CoverTitleCard(
                    copy = copy,
                    title = shownTitle,
                    onTitle = { onTitle(it.take(30)) },
                    cover = cover,
                    onPickCover = { gallery.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) },
                )
                Spacer(Modifier.weight(1f))
                if (beauty) {
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(topStart = rdp(16), topEnd = rdp(16)))
                            .background(Color.Black.copy(alpha = 0.46f))
                            .padding(vertical = rdp(8)),
                    ) {
                        LensTray(
                            controller = Lens.live,
                            copy = copy,
                            compact = true,
                            initial = LensCatalog.Category.Beauty,
                            beautyOnly = false,
                        )
                    }
                }
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(bottom = rdp(18)),
                    horizontalArrangement = Arrangement.spacedBy(rdp(44), Alignment.CenterHorizontally),
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        modifier = Modifier.pressable {
                            LiveShare.share(context, scope, copy, brand, 0L)
                        },
                    ) {
                        CreateIco.NodesShare(Color.White, rdp(26))
                        Spacer(Modifier.height(rdp(6)))
                        XaniText(copy.t(Copy.LiveShare), Type.Caption, color = Color.White, fontSizeOverride = 12f)
                    }
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        CreateIco.Heart(Color.White, rdp(26))
                        Spacer(Modifier.height(rdp(6)))
                        XaniText(copy.t(Copy.CreateFansClub), Type.Caption, color = Color.White, fontSizeOverride = 12f)
                    }
                }
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(horizontal = rdp(28)),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(
                        Modifier
                            .weight(1f)
                            .height(rdp(50))
                            .clip(RoundedCornerShape(rdp(25)))
                            .background(Brush.horizontalGradient(liveCta))
                            .pressable(enabled = canGoVideo, onClick = onGoLive),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(copy.t(Copy.CreateGoLive), Type.LabelBold, color = Color.White, fontSizeOverride = 17f)
                    }
                    Spacer(Modifier.width(rdp(12)))
                    Box(
                        Modifier
                            .size(rdp(48))
                            .clip(CircleShape)
                            .background(
                                if (beauty) Brush.linearGradient(liveCta)
                                else Brush.linearGradient(listOf(Color(0xFFC084FC), Color(0xFFA855F7))),
                            )
                            .pressable { beauty = !beauty },
                        contentAlignment = Alignment.Center,
                    ) {
                        CreateIco.Wand(Color.White, rdp(22))
                    }
                }
            } else {
                Column(
                    Modifier
                        .weight(1f)
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = rdp(22)),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Spacer(Modifier.height(rdp(24)))
                    RoomCover(
                        letter = letter,
                        cover = cover,
                        onPick = { gallery.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) },
                    )
                    Spacer(Modifier.height(rdp(28)))
                    FieldLabel("Enter room name")
                    DarkField(title, { onTitle(it.take(80)) }, "Enter room name", gold)
                    Spacer(Modifier.height(rdp(18)))
                    FieldLabel("Please enter the room announcement")
                    AnnounceField(announcement, { announcement = it.take(120) })
                    Spacer(Modifier.height(rdp(28)))
                }
                Box(
                    Modifier
                        .padding(horizontal = rdp(28), vertical = rdp(12))
                        .fillMaxWidth()
                        .height(rdp(50))
                        .clip(RoundedCornerShape(rdp(25)))
                        .background(Brush.horizontalGradient(liveCta))
                        .pressable(enabled = canNextAudio, onClick = onNextSeats),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(copy.t(Copy.PartyStart), Type.LabelBold, color = Color.White, fontSizeOverride = 16f)
                }
            }

            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(10), bottom = rdp(6)),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                GoLiveTab(copy.t(Copy.TabPartyNav), on = !isVideo) {
                    beauty = false
                    onBroadcast(LiveBroadcast.Audio)
                }
                Spacer(Modifier.width(rdp(28)))
                GoLiveTab(copy.t(Copy.TabLive), on = isVideo) {
                    onBroadcast(LiveBroadcast.Video)
                }
            }
        }
        if (moreOpen) {
            Box(
                Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = 0.35f))
                    .pressable(pressedScale = 1f) { moreOpen = false },
            )
            Column(
                Modifier
                    .align(Alignment.TopEnd)
                    .statusBarsPadding()
                    .padding(top = rdp(52), end = rdp(14))
                    .width(rdp(168))
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(Color(0xF21A1A1A))
                    .padding(vertical = rdp(6)),
            ) {
                listOf(
                    LiveAudience.Public to copy.t(Copy.CreateAudiencePublic),
                    LiveAudience.Friends to copy.t(Copy.CreateAudienceFriends),
                ).forEach { (kind, label) ->
                    XaniText(
                        label,
                        if (audience == kind) Type.LabelBold else Type.Label,
                        color = Color.White,
                        fontSizeOverride = 14f,
                        modifier = Modifier
                            .fillMaxWidth()
                            .pressable {
                                onAudience(kind)
                                moreOpen = false
                            }
                            .padding(horizontal = rdp(14), vertical = rdp(10)),
                    )
                }
            }
        }
    }
}

@Composable
private fun RoundTool(onClick: () -> Unit, content: @Composable () -> Unit) {
    Box(
        Modifier
            .size(rdp(36))
            .clip(CircleShape)
            .background(Color.White.copy(alpha = 0.22f))
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { content() }
}

@Composable
private fun GoLiveTab(label: String, on: Boolean, onClick: () -> Unit) {
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier.pressable(onClick = onClick).padding(horizontal = rdp(8), vertical = rdp(4)),
    ) {
        XaniText(
            label,
            if (on) Type.LabelBold else Type.Label,
            color = if (on) Color.White else Color.White.copy(alpha = 0.55f),
            fontSizeOverride = 15f,
        )
        Spacer(Modifier.height(rdp(4)))
        Box(
            Modifier
                .width(rdp(18))
                .height(rdp(3))
                .clip(RoundedCornerShape(rdp(2)))
                .background(if (on) Color(0xFFF472B6) else Color.Transparent),
        )
    }
}

@Composable
private fun CoverTitleCard(
    copy: Copy,
    title: String,
    onTitle: (String) -> Unit,
    cover: LiveCoverStore.State,
    onPickCover: () -> Unit,
) {
    Row(
        Modifier
            .padding(horizontal = rdp(16))
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16)))
            .background(Color.White.copy(alpha = 0.22f))
            .padding(rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(56))
                .clip(RoundedCornerShape(rdp(12)))
                .background(Brush.linearGradient(listOf(Color(0xFFC084FC), Color(0xFF7C3AED))))
                .pressable(onClick = onPickCover),
            contentAlignment = Alignment.Center,
        ) {
            val preview = cover.preview
            if (preview != null) {
                Image(
                    painter = BitmapPainter(preview.asImageBitmap()),
                    contentDescription = null,
                    modifier = Modifier.fillMaxSize(),
                    contentScale = ContentScale.Crop,
                )
            } else {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    CreateIco.CoverGlyph(Color.White, rdp(20))
                    XaniText(copy.t(Copy.CreateCoverChip), Type.Micro, color = Color.White, fontSizeOverride = 10f)
                }
            }
        }
        Spacer(Modifier.width(rdp(12)))
        Box(
            Modifier
                .weight(1f)
                .height(rdp(56)),
        ) {
            BasicTextField(
                value = title,
                onValueChange = onTitle,
                textStyle = Type.LabelBold.copy(color = Color.White),
                cursorBrush = SolidColor(Color.White),
                singleLine = true,
                modifier = Modifier
                    .fillMaxWidth()
                    .align(Alignment.CenterStart)
                    .padding(end = rdp(40)),
            )
            XaniText(
                "${title.length}/30",
                Type.Micro,
                color = Color.White.copy(alpha = 0.55f),
                fontSizeOverride = 11f,
                modifier = Modifier.align(Alignment.BottomEnd),
            )
        }
    }
}

@Composable
private fun ModeChip(label: String, on: Boolean, gold: Color, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(18)))
            .background(if (on) gold else Color.Transparent)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(16), vertical = rdp(7)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, if (on) Type.LabelBold else Type.Label, color = if (on) Color(0xFF3A2A10) else gold, fontSizeOverride = 13f)
    }
}

@Composable
private fun FieldLabel(text: String) {
    XaniText(
        text,
        Type.LabelBold,
        color = Color.White,
        fontSizeOverride = 15f,
        modifier = Modifier.fillMaxWidth().padding(bottom = rdp(8)),
    )
}

@Composable
private fun DarkField(value: String, onValue: (String) -> Unit, hint: String, gold: Color) {
    Box(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(12)))
            .border(1.dp, Color.White.copy(alpha = 0.85f), RoundedCornerShape(rdp(12)))
            .padding(horizontal = rdp(14), vertical = rdp(14)),
    ) {
        BasicTextField(
            value = value,
            onValueChange = onValue,
            textStyle = Type.Label.copy(color = Color.White),
            cursorBrush = SolidColor(gold),
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
            decorationBox = { inner ->
                Box {
                    if (value.isEmpty()) XaniText(hint, Type.Label, color = Color.White.copy(alpha = 0.45f), fontSizeOverride = 14f)
                    inner()
                }
            },
        )
    }
}

@Composable
private fun AnnounceField(value: String, onValue: (String) -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(12)))
            .border(1.dp, Color.White.copy(alpha = 0.85f), RoundedCornerShape(rdp(12)))
            .padding(horizontal = rdp(12), vertical = rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText("None", Type.Caption, color = Color.White.copy(alpha = 0.8f), fontSizeOverride = 12f)
        Spacer(Modifier.width(rdp(10)))
        BasicTextField(
            value = value,
            onValueChange = onValue,
            textStyle = Type.Label.copy(color = Color.White),
            cursorBrush = SolidColor(Color.White),
            singleLine = true,
            modifier = Modifier.weight(1f),
            decorationBox = { inner ->
                Box {
                    if (value.isEmpty()) {
                        XaniText(
                            "Please enter the room announcement",
                            Type.Label,
                            color = Color.White.copy(alpha = 0.45f),
                            fontSizeOverride = 13f,
                        )
                    }
                    inner()
                }
            },
        )
    }
}

@Composable
private fun RoomCover(letter: String, cover: LiveCoverStore.State, onPick: () -> Unit) {
    Box(
        Modifier
            .size(rdp(132))
            .clip(RoundedCornerShape(rdp(18)))
            .background(Color(0xFFF97316))
            .pressable(onClick = onPick),
    ) {
        val preview = cover.preview
        if (preview != null) {
            Image(
                painter = BitmapPainter(preview.asImageBitmap()),
                contentDescription = null,
                modifier = Modifier.fillMaxSize(),
                contentScale = ContentScale.Crop,
            )
        } else {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                XaniText(letter, Type.H1, color = Color.White, fontSizeOverride = 48f)
            }
        }
        Box(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .background(Color(0xCC9A3412))
                .padding(vertical = rdp(6)),
            contentAlignment = Alignment.Center,
        ) {
            XaniText("Set room cover", Type.Micro, color = Color.White, fontSizeOverride = 11f)
        }
    }
}

/**
 * The viewfinder before Go Live: a rounded card with the camera through
 * [Lens.live] and the full effect tray riding the picture's lower edge,
 * Beauty category first. Auto is the [LensState] default (Off stays one tap
 * away). Camera permission is asked here (it was previously asked at Go LIVE;
 * answering now means the room opens without a dialog in the way).
 */
@Composable
private fun LiveSetupPreview(copy: Copy, front: Boolean, enabled: Boolean) {
    val context = LocalContext.current
    var camOk by remember {
        mutableStateOf(
            context.checkSelfPermission(Manifest.permission.CAMERA) ==
                android.content.pm.PackageManager.PERMISSION_GRANTED,
        )
    }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { camOk = it }
    LaunchedEffect(enabled) {
        if (enabled && !camOk) ask.launch(Manifest.permission.CAMERA)
    }
    Box(
        Modifier
            .fillMaxWidth()
            .height(rdp(340))
            .clip(RoundedCornerShape(rdp(18)))
            .border(rdp(1.5f), CreateTokens.LiveAccent.copy(alpha = 0.15f), RoundedCornerShape(rdp(18)))
            .background(Color(0xFF0B0818)),
    ) {
        if (camOk) {
            CameraPreview(
                modifier = Modifier.fillMaxSize(),
                front = front,
                enabled = enabled,
                fallback = Color(0xFF0B0818),
                lens = Lens.live,
            )
        } else {
            Column(
                Modifier
                    .fillMaxSize()
                    .pressable { ask.launch(Manifest.permission.CAMERA) },
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                XaniText("📷", Type.Label, fontSizeOverride = 30f)
                XaniText(
                    copy.t(Copy.CreateLiveCamAsk),
                    Type.Caption,
                    color = Color.White.copy(alpha = 0.7f),
                    fontSizeOverride = 13f,
                    modifier = Modifier.padding(top = rdp(8)),
                )
            }
        }
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .background(lensTrayScrim())
                .padding(top = rdp(14), bottom = rdp(10)),
        ) {
            LensTray(
                controller = Lens.live,
                copy = copy,
                compact = true,
                initial = LensCatalog.Category.Beauty,
                beautyOnly = true,
            )
        }
    }
}

/**
 * First chip of the banner row: "add a photo" until one is picked, then the
 * cut thumbnail (tap selects it, long-press picks another). A failed upload
 * shows the picture with a warning ring so the host knows the card will fall
 * back to a tint.
 */
@Composable
private fun CoverChip(
    cover: LiveCoverStore.State,
    selected: Boolean,
    label: String,
    onClick: () -> Unit,
    onReplace: () -> Unit,
) {
    val preview = cover.preview
    val ring = when {
        cover.error.isNotEmpty() -> Color(0xFFEF4444)
        selected -> CreateTokens.LiveAccent
        else -> CreateTokens.LiveAccent.copy(alpha = 0.12f)
    }
    Box(
        Modifier
            .size(rdp(88), rdp(54))
            .clip(RoundedCornerShape(rdp(12)))
            .border(if (selected) rdp(2) else rdp(1), ring, RoundedCornerShape(rdp(12)))
            .background(Color.White)
            .combinedClickable(onClick = onClick, onLongClick = onReplace),
        contentAlignment = Alignment.Center,
    ) {
        if (preview != null) {
            Image(
                painter = BitmapPainter(preview.asImageBitmap()),
                contentDescription = null,
                modifier = Modifier.fillMaxSize(),
                contentScale = ContentScale.Crop,
            )
            if (cover.uploading) {
                // Uploading: a dimmed picture with a small pulsing dot; no spinner library.
                val pulse = rememberInfiniteTransition(label = "cover-up")
                val a by pulse.animateFloat(
                    0.35f, 1f,
                    infiniteRepeatable(tween(600), RepeatMode.Reverse),
                    label = "cover-dot",
                )
                Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.35f)), contentAlignment = Alignment.Center) {
                    Box(Modifier.size(rdp(10)).clip(CircleShape).background(Color.White.copy(alpha = a)))
                }
            }
        } else {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                XaniText("+", Type.LabelBold, color = CreateTokens.LiveAccent, fontSizeOverride = 18f)
                XaniText(label, Type.Micro, color = CreateTokens.LiveSub, fontSizeOverride = 10f)
            }
        }
    }
}

@Composable
private fun SectionLabel(text: String) {
    XaniText(
        text.uppercase(),
        Type.Micro,
        color = CreateTokens.LiveAccent.copy(alpha = 0.55f),
        fontSizeOverride = 11f,
    )
}

@Composable
private fun BroadcastChip(label: String, on: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(if (on) CreateTokens.LiveAccent else Color.Transparent)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(18), vertical = rdp(8)),
    ) {
        XaniText(label, Type.LabelBold, color = if (on) Color.White else CreateTokens.LiveSub, fontSizeOverride = 13f)
    }
}

@Composable
private fun SoftHit(onClick: () -> Unit, icon: @Composable () -> Unit) {
    Box(
        Modifier
            .size(rdp(40))
            .clip(CircleShape)
            .background(CreateTokens.LiveSoft)
            .border(1.dp, CreateTokens.LiveAccent.copy(alpha = 0.15f), CircleShape)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { icon() }
}
