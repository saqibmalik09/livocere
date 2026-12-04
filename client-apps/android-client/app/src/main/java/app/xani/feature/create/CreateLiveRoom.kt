package app.xani.feature.create

import android.content.Intent
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import app.xani.core.isolate.runFeature
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.lens.Background
import app.xani.core.lens.Lens
import app.xani.core.lens.LensCatalog
import app.xani.core.lens.LensTray
import app.xani.core.lens.snap.SnapAttribution
import app.xani.core.lens.snap.SnapTermsDialog
import app.xani.core.net.LiveChatData
import app.xani.core.net.LivePersonData
import app.xani.core.net.Perm
import app.xani.core.net.StageData
import app.xani.core.net.StageMemberData
import app.xani.core.net.can
import app.xani.feature.call.AudioStage
import app.xani.feature.call.CoHostRail
import app.xani.feature.call.LiveHudRound
import app.xani.feature.call.MinimizeMark
import app.xani.feature.call.PowerMark
import app.xani.feature.call.ViewerFaceStack
import app.xani.feature.call.previewViewerFaces
import app.xani.feature.call.CoHostSheet
import app.xani.feature.call.GiftBoxMark
import app.xani.feature.call.HangUpMark
import app.xani.feature.call.RaiseHandMark
import app.xani.feature.inbox.ChatIco
import app.xani.feature.inbox.InboxController
import app.xani.feature.call.LiveChatLine
import app.xani.feature.call.LiveChatList
import app.xani.feature.call.LiveChatReactOverlay
import app.xani.feature.call.LiveChatTab
import app.xani.feature.call.LiveChatTabs
import app.xani.feature.call.RoomTitleChip
import app.xani.feature.call.forTab
import app.xani.feature.call.LiveHeartsLayer
import app.xani.feature.call.LiveInboxMark
import app.xani.feature.call.LiveMentions
import app.xani.feature.call.LiveModeratorsSheet
import app.xani.feature.call.MentionStrip
import app.xani.feature.call.rememberMentionPeople
import app.xani.feature.call.LivePhase
import app.xani.feature.call.LiveSession
import app.xani.feature.call.LiveUi
import app.xani.feature.call.LiveUserSheet
import app.xani.core.media.PickedImage
import app.xani.feature.call.LivePhotoBackdrop
import app.xani.feature.call.RoyalCrystalBackdrop
import app.xani.feature.call.LiveWash
import app.xani.feature.call.rememberLiveHearts
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke
import app.xani.feature.call.MessageMark
import app.xani.feature.call.ModeratorMark
import app.xani.feature.call.MoreMark
import app.xani.feature.call.PkArena
import app.xani.feature.call.PkIncomingCard
import app.xani.feature.call.PkInviteSheet
import app.xani.feature.call.PkMark
import app.xani.feature.call.SeatLockSheet
import app.xani.feature.call.SeatStickerLayer
import app.xani.feature.call.SeatsSheet
import app.xani.feature.call.rememberSeatStickers
import app.xani.feature.call.StageNotices
import app.xani.feature.call.StagePersonSheet
import app.xani.feature.call.StageRequestCard
import app.xani.feature.call.VideoSurface
import app.xani.feature.home.LivePeopleSheet
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.xani.feature.games.LiveGamesOverlay
import app.xani.feature.games.rememberLiveGamesState
import app.xani.feature.gift.EntranceOverlay
import app.xani.feature.gift.GameWinOverlay
import app.xani.feature.gift.GiftOverlay
import app.xani.feature.gift.GiftingPanel
import app.xani.feature.gift.LiveGiftSheet
import app.xani.feature.gift.LiveStickerSheet
import app.xani.feature.gift.StickerMark
import app.xani.feature.gift.formatCoins
import app.xani.feature.gift.rememberGiftOverlayState
import app.xani.feature.home.LiveShare
import app.xani.feature.inbox.CameraPreview
import app.xani.feature.social.NameBadge
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.brand.LocalBrand
import app.xani.ui.components.KeepScreenOn
import app.xani.ui.components.LiveSheet
import app.xani.R
import app.xani.ui.components.RoyalIcon
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * UpdatedFigma live room. Camera is a stable sibling — timer/viewer ticks never
 * remount the TextureView. Mic/Cam use Create icons (no emoji placeholders).
 */
@Composable
internal fun CreateLiveRoom(
    copy: Copy,
    active: Boolean,
    config: LiveRoomConfig,
    onEnd: () -> Unit,
    onMinimize: () -> Unit,
) {
    // Snap's Terms of Service prompt (see SnapLegal) — a full-window overlay,
    // renders nothing while no prompt is pending.
    SnapTermsDialog(copy)
    var elapsed by remember { mutableIntStateOf(0) }
    // Hosting holds the screen awake: a sleeping phone stops the camera and
    // freezes the broadcast for everyone watching.
    KeepScreenOn()
    // The broadcast itself: the session owns the room, the SFU seat and the
    // camera once it publishes; this screen renders it. Ending here ends it
    // for every viewer, and leaving the screen never leaves a ghost room.
    val live by LiveSession.state.collectAsState()
    val ctx = LocalContext.current
    val brand = LocalBrand.current
    val scope = rememberCoroutineScope()
    DisposableEffect(config.isVideo, config.title) {
        LiveSession.goLive(
            config.isVideo,
            config.title,
            tint = hexOf(config.bannerTint),
            coverUrl = config.coverKey,
            audience = when (config.audience) {
                LiveAudience.Public -> "public"
                LiveAudience.Friends -> "friends"
                LiveAudience.Private -> "private"
            },
            // Only a Private room carries the password; the field may hold text
            // from a setup the host switched back to Public.
            password = if (config.audience == LiveAudience.Private) config.password.trim() else "",
            // Audio: the seats picked on the form, host included. Video: 0.
            seats = if (config.isVideo) 0 else config.seats.coerceIn(2, StageData.AudioSeatMax),
        )
        onDispose {
            LiveSession.leave()
            Lens.live.reset()
        }
    }
    val viewers = live?.viewers?.toInt() ?: 0
    val micOn = live?.muted != true
    val deafened = live?.deafened == true
    val camOn = live?.cameraOff != true
    val over = live?.over == true
    val stage = live?.stage ?: StageData.Empty
    val requests = live?.requests ?: emptyList()
    val requestsOpen = live?.room?.requests ?: true
    val shareHostName = live?.room?.host?.let { it.fullName.ifBlank { it.username } }.orEmpty()
    // The bridge preview runs only until the server has opened the room. From
    // then on the encoder owns the sensor: two clients on one camera evict each
    // other in a loop, and that loop is what froze the host's screen.
    val previewOwnsCamera = live?.let { it.roomId == 0L && !it.over } ?: true
    // The camera track exists only once the room reports Live; re-ask then, or
    // the host stares at a black frame while their viewers see them fine.
    val hostView = remember(live?.roomId, live?.mediaRev, live?.phase, over) { if (over) null else LiveSession.localView(ctx) }
    var draft by remember { mutableStateOf("") }
    // The composer starts as an icon; tapping it opens the field.
    var composing by remember { mutableStateOf(false) }
    var chatTab by remember { mutableStateOf(LiveChatTab.All) }
    val chatFocus = remember { FocusRequester() }
    val keyboard = LocalSoftwareKeyboardController.current
    val focus = LocalFocusManager.current
    var peopleSheet by remember { mutableStateOf(false) }
    var giftSheet by remember { mutableStateOf(false) }
    // The host's own gift record for this live: opens from the 💎 counter.
    var giftRecords by remember { mutableStateOf(false) }
    var stickerSheet by remember { mutableStateOf(false) }
    var coHostSheet by remember { mutableStateOf(false) }
    var seatsSheet by remember { mutableStateOf(false) }
    var pkSheet by remember { mutableStateOf(false) }
    // Overflow menu for the video bar's secondary tools (stickers, games,
    // beauty, PK) so the bar never overflows on narrow phones.
    var toolsMenu by remember { mutableStateOf(false) }
    var musicSheet by remember { mutableStateOf(false) }
    val pickMusic = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        runFeature(Unit) {
            try {
                ctx.contentResolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
            } catch (_: Throwable) {
            }
        }
        LiveSession.setLiveMusic(uri, liveMusicTitle(ctx, uri))
        musicSheet = true
    }
    // Audio only: mid-broadcast room backdrop (gallery photo + tint washes).
    // Video never opens this sheet and cannot upload a picture as the room bg.
    var styleSheet by remember { mutableStateOf(false) }
    var bgUploading by remember { mutableStateOf(false) }
    val pickRoomBg = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri == null || config.isVideo) return@rememberLauncherForActivityResult
        bgUploading = true
        scope.launch {
            val jpeg = withContext(Dispatchers.IO) {
                val bmp = PickedImage.decodeUpright(ctx, uri, 1280) ?: return@withContext null
                val bytes = PickedImage.encodeJpeg(bmp, 82)
                bmp.recycle()
                bytes
            }
            if (jpeg != null) LiveSession.setRoomBg(jpeg)
            bgUploading = false
            if (jpeg != null) styleSheet = false
        }
    }
    LaunchedEffect(config.isVideo) {
        if (config.isVideo) {
            styleSheet = false
            Lens.live.setBackground(Background.None)
        }
    }
    // Audio: the empty seat the host tapped — move there, hold it, or sweep the row. -1 = closed.
    var lockSeat by remember { mutableIntStateOf(-1) }
    var stagePerson by remember { mutableStateOf<StageMemberData?>(null) }
    // Who the gift sheet opens on (a seat tap → gift that person).
    var giftTo by remember { mutableStateOf(0L) }
    var lensOpen by remember { mutableStateOf(false) }
    // Only the mirror flag, which is all this screen reads. Collecting the
    // whole lens state recomposed the entire live room — stage, chat, gifts —
    // on every value a beauty slider emits while the tray is open.
    val mirrorOn by remember {
        Lens.live.state.map { it.mirror }.distinctUntilChanged()
    }.collectAsState(initial = Lens.live.value.mirror)
    // Someone in chat: their card (tap) or the reaction row (hold); the moderators list.
    var chatUser by remember { mutableStateOf<LivePersonData?>(null) }
    var reactLine by remember { mutableStateOf<LiveChatData?>(null) }
    var modsSheet by remember { mutableStateOf(false) }
    // The close button asks before it ends the room.
    var exitSheet by remember { mutableStateOf(false) }
    // Viewers' hearts, floating over the chat as they land.
    val hearts = rememberLiveHearts()
    // A sticker sent "to @someone" also plays on that person's audio seat.
    val seatStickers = rememberSeatStickers()
    val pk = live?.pk
    val pkInvite = live?.pkInvite
    val inPk = pk != null && pk.phase != "ended"
    LaunchedEffect(composing) {
        if (composing) {
            chatFocus.requestFocus()
            keyboard?.show()
        } else {
            // Closing the composer has to put the keyboard away too. A half-typed
            // draft keeps the field composed, so the focus has to go as well or
            // the system brings the keyboard straight back.
            focus.clearFocus(force = true)
            keyboard?.hide()
        }
    }
    val gamesState = rememberLiveGamesState()
    val giftOverlay = rememberGiftOverlayState(live?.roomId ?: 0L)
    val chat = live?.chat ?: emptyList()
    val hostFace = live?.room?.host
    val hostUid = live?.room?.hostId ?: 0L
    val viewerFaces = remember(chat, stage.members, hostUid, hostFace?.avatarUrl, hostFace?.fullName, hostFace?.username) {
        previewViewerFaces(
            chat = chat,
            stage = stage,
            hostId = hostUid,
            hostName = hostFace?.fullName.orEmpty(),
            hostUsername = hostFace?.username.orEmpty(),
            hostAvatar = hostFace?.avatarUrl.orEmpty(),
        )
    }
    // `@` in the draft: who in the room can be named. No network until the
    // first `@`; the strip itself sits just above the composer row.
    val mentionQuery = LiveMentions.query(draft)
    val mentionPeople = rememberMentionPeople(live?.roomId ?: 0L, chat, live?.stage, wanted = mentionQuery != null)
    fun sendDraft() {
        val t = draft.trim()
        if (t.isNotEmpty()) {
            LiveSession.sendChat(t, LiveMentions.firstMentioned(t, mentionPeople))
            draft = ""
        }
        composing = false
    }

    // The clock is the ledger's: verified seconds from the last server ack,
    // advanced on the monotonic clock while the server is counting and frozen
    // by itself once the last ack is older than the allowance. It is the
    // number the end card, My Live and the dashboard all show — never how
    // long this screen has been composed. Ticks land on second boundaries so
    // the digits never skip or stutter.
    var counting by remember { mutableStateOf(true) }
    // The reference room is nine chairs (0–8). A room still on the old
    // default of eight grows once, so the last row is four seats.
    var seatsBumped by remember { mutableStateOf(0L) }
    LaunchedEffect(live?.roomId, stage.seats) {
        val id = live?.roomId ?: 0L
        if (config.isVideo || id == 0L || id == seatsBumped || stage.seats != 8) return@LaunchedEffect
        seatsBumped = id
        LiveSession.setSeats(9)
    }
    LaunchedEffect(live?.timeAtMs, live?.time?.counting, over) {
        if (over) return@LaunchedEffect
        while (true) {
            val ui = live
            val ms = ui?.verifiedMs() ?: 0L
            elapsed = (ms / 1000L).toInt()
            counting = ui?.time == null || ui.timeCounting()
            delay(1000L - (ms % 1000L))
        }
    }
    // Rewards: the server's projection of the next threshold (re-read when a
    // reward lands and every minute), the countdown beside the clock derived
    // from the same verified figure the clock shows, and the landing toast.
    val onAir = !over && (live?.roomId ?: 0L) > 0L
    val rewardEl = rememberRewardEligibility(isVideo = config.isVideo, live = onAir)
    val rewardLine = if (onAir) rewardHudText(copy, rewardEl, elapsed * 1000L) else null
    val rewardToast = rememberRewardToasts(live = onAir)
    val notCountingLabel = when (live?.time?.pauseReason) {
        "mic" -> copy.t(Copy.LiveTimeNotCountingMic)
        "camera" -> copy.t(Copy.LiveTimeNotCountingCamera)
        else -> copy.t(Copy.LiveTimeNotCounting)
    }

    BackHandler(enabled = peopleSheet || giftSheet || stickerSheet || coHostSheet || seatsSheet || pkSheet || toolsMenu || styleSheet || lockSeat >= 0 || exitSheet || stagePerson != null || composing || lensOpen || musicSheet) {
        if (toolsMenu) toolsMenu = false
        else if (musicSheet) musicSheet = false
        else if (lensOpen) lensOpen = false
        else {
            peopleSheet = false; giftSheet = false; stickerSheet = false; coHostSheet = false; seatsSheet = false; pkSheet = false
            stagePerson = null; composing = false; exitSheet = false; styleSheet = false; lockSeat = -1
        }
    }

    // A repaint while live swaps the setup wash for the premium tinted one —
    // the same gradient every viewer sees — and flips the HUD to its dark
    // variants so chat, pills and gift banners keep their contrast. Until the
    // host picks, the default look stays exactly as it always was. A tint
    // that differs from the go-live pick counts as styled too, so a resumed
    // session (minimize, process restart) keeps the look the room already has.
    val roomBg = if (config.isVideo) "" else live?.room?.bgUrl.orEmpty()
    val styledTint = if (config.isVideo) null else live?.let { l ->
        l.room.tint.takeIf { l.styled || roomBg.isNotEmpty() || !it.equals(hexOf(config.bannerTint), ignoreCase = true) }
    }?.let(LiveWash::parse)
    Box(
        Modifier
            .fillMaxSize()
            .then(
                when {
                    config.isVideo -> Modifier.background(Color.Black)
                    roomBg.isNotEmpty() -> Modifier.background(LiveWash.Ink)
                    styledTint != null -> Modifier.drawWithCache {
                        val brush = LiveWash.brush(styledTint, size.width, size.height)
                        onDrawBehind { drawRect(brush) }
                    }
                    else -> Modifier.background(Color.Black)
                },
            ),
    ) {
        if (config.isVideo && camOn && !over && !inPk) {
            if (hostView != null) {
                // The engine owns the camera while publishing; paint its preview.
                // Keyed on the instance: a rejoin hands out a new renderer and the
                // factory-once AndroidView must follow it, not keep the released one.
                VideoSurface(hostView, Modifier.fillMaxSize())
            } else {
                CameraPreview(
                    modifier = Modifier.fillMaxSize(),
                    front = config.frontCamera,
                    enabled = active && previewOwnsCamera,
                    fallback = Color(0xFF0D0D12),
                    lens = Lens.live,
                )
            }
        } else if (!config.isVideo) {
            // Audio: the Royal Live crystal, unless the host picked a photo.
            if (roomBg.isNotEmpty()) LivePhotoBackdrop(roomBg, Modifier.matchParentSize())
            else RoyalCrystalBackdrop(Modifier.matchParentSize())
        } else if (!inPk) {
            Box(Modifier.fillMaxSize().background(Color(0xFF0D0D12)), contentAlignment = Alignment.Center) {
                CreateIco.Cam(Color.White.copy(alpha = 0.4f), rdp(40), off = true)
            }
        }
        if (config.isVideo) {
            // Clear of the bottom action bar and the toolsMenu anchor above
            // it (rdp(68) from the bottom); only drawn once Camera Kit is
            // actually the camera, same as the in-house path's invisibility.
            SnapAttribution(
                Modifier
                    .align(Alignment.BottomEnd)
                    .navigationBarsPadding()
                    .padding(end = rdp(14), bottom = rdp(72)),
            )
        }

        // Crystal wallpaper is the default audio room, so the HUD stays the
        // dark variant (white type on the red gems). A host photo or tint
        // does the same. Video sits on the camera.
        val light = false
        val pill = if (light) Color.White.copy(alpha = 0.72f) else CreateTokens.LivePill
        val pillBorder = if (light) CreateTokens.LiveBorder else Color.White.copy(alpha = 0.14f)
        val ink = if (light) CreateTokens.LiveInk else Color.White
        val sub = if (light) CreateTokens.LiveSub else Color.White.copy(alpha = 0.6f)

        // Typing: a tap anywhere off the composer puts the keyboard away. Sits
        // under the chrome below, so the bar's own buttons still get the tap.
        if (composing) {
            Box(Modifier.fillMaxSize().pressable(pressedScale = 1f) { composing = false })
        }

        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .imePadding(),
        ) {
            // Row 1 — title / host identity left; minimize + end-live right.
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(14), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                Row(
                    Modifier
                        .widthIn(max = rdp(220))
                        .clip(RoundedCornerShape(rdp(24)))
                        .background(pill)
                        .border(1.dp, pillBorder, RoundedCornerShape(rdp(24)))
                        .padding(start = rdp(5), end = rdp(12), top = rdp(5), bottom = rdp(5)),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (hostFace != null && hostFace.id != 0L) {
                        PersonAvatar(
                            hostFace.id,
                            hostFace.fullName.ifBlank { hostFace.username },
                            hostFace.avatarUrl,
                            rdp(34),
                            hostFace.frameUrl,
                            hostFace.frameMime,
                        )
                    } else {
                        Box(
                            Modifier
                                .size(rdp(34))
                                .clip(CircleShape)
                                .background(CreateTokens.LiveCta),
                            contentAlignment = Alignment.Center,
                        ) { CreateIco.Users(Color.White, rdp(16)) }
                    }
                    Spacer(Modifier.width(rdp(8)))
                    Column(Modifier.widthIn(max = rdp(130))) {
                        // Same identity viewers see for the host (full name), not the broadcast title.
                        XaniText(
                            hostFace?.let { it.fullName.ifBlank { it.username } }.orEmpty().ifBlank { config.title },
                            Type.LabelBold,
                            color = ink,
                            fontSizeOverride = 12f,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            // Amber and still while the server is not crediting:
                            // the host sees the exact number the record holds.
                            val face = hostFace
                            val audioId = !config.isVideo && face != null && face.id != 0L
                            if (!counting && !audioId) {
                                Box(Modifier.size(rdp(6)).clip(CircleShape).background(Color(0xFFF59E0B)))
                                Spacer(Modifier.width(rdp(4)))
                            }
                            XaniText(
                                if (face != null && audioId) {
                                    "ID:${shortLiveId(face.id)}"
                                } else {
                                    formatLiveClock(elapsed)
                                },
                                Type.Micro,
                                color = if (counting || audioId) sub else Color(0xFFF59E0B),
                                fontSizeOverride = 10f,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (!counting && !audioId) {
                                Spacer(Modifier.width(rdp(4)))
                                XaniText(
                                    notCountingLabel,
                                    Type.Micro,
                                    color = Color(0xFFF59E0B),
                                    fontSizeOverride = 10f,
                                    maxLines = 1,
                                )
                            }
                        }
                        if (rewardLine != null) {
                            XaniText(
                                rewardLine,
                                Type.Micro,
                                color = if (light) Color(0xFFB45309) else Color(0xFFFBBF24),
                                fontSizeOverride = 10f,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    if (config.isVideo) CreateIco.Chevron(sub, rdp(12))
                }
                Spacer(Modifier.weight(1f))
                LiveHudRound(
                    onClick = onMinimize,
                    background = if (config.isVideo) pill else Color.Transparent,
                    border = if (config.isVideo) pillBorder else Color.Transparent,
                ) { MinimizeMark(ink) }
                LiveHudRound(
                    onClick = {
                        if ((live?.roomId ?: 0L) != 0L) exitSheet = true else LiveSession.endLive()
                    },
                    background = if (config.isVideo) pill else Color.Transparent,
                    border = if (config.isVideo) pillBorder else Color.Transparent,
                ) { PowerMark(ink) }
            }

            // Row 2 — diamonds · likes · (video co-hosts) · viewer faces + count
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(14)).padding(vertical = rdp(4)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                // Diamonds credited to the host after the gift split — never the
                // senders' coin total. Tapping opens the live's gift record.
                Row(
                    Modifier
                        .clip(RoundedCornerShape(rdp(14)))
                        .background(pill)
                        .border(1.dp, pillBorder, RoundedCornerShape(rdp(14)))
                        .pressable(onClick = { if ((live?.roomId ?: 0L) != 0L) giftRecords = true })
                        .padding(horizontal = rdp(11), vertical = rdp(5)),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    XaniText("💎", Type.Label, fontSizeOverride = 11f)
                    Spacer(Modifier.width(rdp(5)))
                    XaniText(
                        formatCoins(live?.roomDiamonds ?: 0L),
                        Type.LabelBold,
                        color = if (config.isVideo) Color(0xFF7C3AED) else Color.White,
                        fontSizeOverride = 11f,
                    )
                }
                Spacer(Modifier.width(rdp(6)))
                if (config.isVideo) {
                    RoomTitleChip(
                        title = config.title,
                        ink = ink,
                        pill = pill,
                        border = pillBorder,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                } else {
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(rdp(14)))
                            .background(Brush.horizontalGradient(listOf(Color(0xFFE8A317), Color(0xFFB45309))))
                            .pressable(onClick = { if ((live?.roomId ?: 0L) != 0L) giftRecords = true })
                            .padding(start = rdp(4), end = rdp(8), top = rdp(2), bottom = rdp(2)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Image(
                            painter = painterResource(R.drawable.royal_chest),
                            contentDescription = null,
                            modifier = Modifier.size(rdp(18)),
                            contentScale = ContentScale.Fit,
                        )
                        Spacer(Modifier.width(rdp(3)))
                        XaniText("ROOM MISSIONS", Type.LabelBold, color = Color(0xFF3A2208), fontSizeOverride = 9f, maxLines = 1)
                    }
                }
                // Hearts the room has tapped so far.
                val likes = live?.likes ?: 0L
                if (likes > 0L) {
                    Spacer(Modifier.width(rdp(6)))
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(rdp(14)))
                            .background(pill)
                            .border(1.dp, pillBorder, RoundedCornerShape(rdp(14)))
                            .padding(horizontal = rdp(10), vertical = rdp(5)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        XaniText("❤️", Type.Label, fontSizeOverride = 10f)
                        Spacer(Modifier.width(rdp(4)))
                        XaniText(formatViewers(likes.toInt()), Type.LabelBold, color = ink, fontSizeOverride = 11f)
                    }
                }
                if (config.isVideo) {
                    Spacer(Modifier.width(rdp(6)))
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(rdp(14)))
                            .background(pill)
                            .border(1.dp, pillBorder, RoundedCornerShape(rdp(14)))
                            .pressable(onClick = { coHostSheet = true })
                            .padding(horizontal = rdp(10), vertical = rdp(5)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        XaniText("${copy.t(Copy.LiveCoHosts)} ${stage.guests.size}", Type.LabelBold, color = ink, fontSizeOverride = 10f)
                    }
                }
                live?.let { ui ->
                    if (ui.musicOn) {
                        LiveMusicChip(
                            live = ui,
                            copy = copy,
                            ink = ink,
                            pill = pill,
                            pillBorder = pillBorder,
                            onClick = { musicSheet = true },
                        )
                    }
                }
                Spacer(Modifier.weight(1f))
                ViewerFaceStack(
                    faces = viewerFaces,
                    countLabel = formatViewers(if ((live?.roomId ?: 0L) != 0L) viewers + 1 else viewers),
                    onClick = { if ((live?.roomId ?: 0L) != 0L) peopleSheet = true },
                )
            }

            if (config.isVideo) {
                pkInvite?.let { inv ->
                    PkIncomingCard(
                        invite = inv,
                        copy = copy,
                        modifier = Modifier.padding(horizontal = rdp(14), vertical = rdp(6)),
                    )
                }
                if (inPk && pk != null) {
                    PkArena(
                        pk = pk,
                        myHostId = live?.room?.hostId ?: 0L,
                        myRoomId = live?.roomId ?: 0L,
                        isHost = true,
                        mediaRev = live?.mediaRev ?: 0,
                        copy = copy,
                        // Leftover height only — chat and the mute/gift/comment
                        // bar keep their size so the circles stay round.
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = rdp(8), vertical = rdp(6))
                            .weight(1f),
                        localHostView = {
                            if (hostView != null) {
                                VideoSurface(hostView, Modifier.fillMaxSize())
                            } else {
                                Box(Modifier.fillMaxSize().background(Color(0xFF15122A)))
                            }
                        },
                    )
                } else {
                    // The host's inbox: one request at a time, top centre.
                    if (requests.isNotEmpty()) {
                        StageRequestCard(
                            requests = requests,
                            copy = copy,
                            modifier = Modifier.padding(horizontal = rdp(14), vertical = rdp(6)),
                            onAccept = { LiveSession.decideStage(it, "accept") },
                            onReject = { LiveSession.decideStage(it, "reject") },
                        )
                    }
                }
            } else {
                // Circular wells: host prominent, guests around. Leftover
                // height is this stage (scrolls). Hearts overlay so they
                // never steal rows from the grid.
                Box(Modifier.fillMaxWidth().weight(1f).clipToBounds()) {
                    AudioStage(
                        stage = if (stage.seats > 0) stage else stage.copy(seats = config.seats.coerceIn(2, StageData.AudioSeatMax)),
                        light = light,
                        speaking = live?.speaking ?: emptySet(),
                        seatBounds = seatStickers.bounds,
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = rdp(10), vertical = rdp(8)),
                        // A taken seat opens that person. An empty one opens the
                        // hold sheet: move here, or lock the row. Chair 01
                        // is a chair the owner can leave and return to.
                        onSeat = { seat, member ->
                            if (member != null) stagePerson = member
                            else lockSeat = seat
                        },
                    )
                    // Stickers aimed at one person, on that person's seat.
                    // Same Box as the grid, so the seat registry and the
                    // drawing share one coordinate space.
                    SeatStickerLayer(seatStickers, Modifier.matchParentSize())
                    if (!composing) {
                        LiveHeartsLayer(hearts, Modifier.matchParentSize())
                    }
                }
            }
            StageNotices(copy, Modifier.align(Alignment.CenterHorizontally).padding(top = rdp(4)))

            if (config.isVideo && !(inPk && pk != null)) Spacer(Modifier.weight(1f))

            // Video: hearts sit in the column under the picture. Audio already
            // paints them over the seat grid so the wells keep their height.
            if (!composing && config.isVideo) LiveHeartsLayer(hearts, Modifier.fillMaxWidth().height(rdp(96)))

            // Co-hosts: 1 2 3 4 down the right edge, the last tile just above
            // the chat, so they sit opposite the comments rather than over my
            // own picture. Below the weighted spacer, so the stack rides the
            // bottom cluster and stays where it is as the room fills.
            if (config.isVideo && !(inPk && pk != null) && stage.guests.isNotEmpty()) {
                CoHostRail(
                    stage = stage,
                    mediaRev = live?.mediaRev ?: 0,
                    modifier = Modifier
                        .align(Alignment.End)
                        .padding(horizontal = rdp(14))
                        .padding(bottom = rdp(6)),
                    onTile = { stagePerson = it },
                    onMore = { coHostSheet = true },
                )
            }

            val shownChat = remember(chat, chatTab) { chat.forTab(chatTab) }
            // Audio + keyboard: drop the comment block so the seat grid keeps
            // its height instead of being squashed into ovals.
            if (config.isVideo || !composing) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(start = rdp(12), end = rdp(8)),
                verticalAlignment = Alignment.Bottom,
            ) {
                Column(Modifier.weight(1f).padding(end = rdp(6))) {
                    LiveChatTabs(
                        tab = chatTab,
                        copy = copy,
                        ink = ink,
                        modifier = Modifier.padding(bottom = rdp(6)),
                        onTab = { chatTab = it },
                    )
                    if (!config.isVideo) {
                        Box(
                            Modifier
                                .padding(bottom = rdp(6))
                                .clip(RoundedCornerShape(rdp(8)))
                                .background(Color.Black.copy(alpha = 0.38f))
                                .padding(horizontal = rdp(8), vertical = rdp(5)),
                        ) {
                            XaniText(
                                "EnjoyLive, Have a good time",
                                Type.Caption,
                                color = Color.White,
                                fontSizeOverride = 13f,
                                maxLines = 1,
                            )
                        }
                    }
                    LiveChatList(
                        chat = shownChat,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(if (lensOpen && config.isVideo) rdp(78) else rdp(142)),
                    ) { m ->
                        LiveChatLine(
                            m,
                            nameTint = hostChatTint(m.user.id),
                            background = CreateTokens.LivePill,
                            corner = rdp(14),
                            badgeSize = rdp(15),
                            nameSize = 12f,
                            onUser = { chatUser = m.user },
                            onHold = { reactLine = m },
                            onReact = { LiveSession.reactChat(m, it) },
                            likeLabel = copy.t(Copy.LiveSentLike),
                            enterLabel = copy.t(Copy.LiveEnteredRoom),
                            leaveLabel = copy.t(Copy.LiveLeftRoom),
                            giftLabel = { gift, to -> copy.t(Copy.LiveGiftSentLine, "gift" to gift, "to" to to) },
                            stickerLabel = { to -> copy.t(Copy.LiveStickerSentLine, "to" to to) },
                        )
                    }
                }
                if (!config.isVideo && !composing) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(rdp(4)),
                    ) {
                        Image(
                            painter = painterResource(R.drawable.royal_chest),
                            contentDescription = null,
                            modifier = Modifier
                                .size(rdp(52))
                                .pressable(onClick = { if ((live?.roomId ?: 0L) != 0L) { giftTo = 0L; giftSheet = true } }),
                            contentScale = ContentScale.Fit,
                        )
                        Image(
                            painter = painterResource(R.drawable.royal_recharge),
                            contentDescription = null,
                            modifier = Modifier
                                .width(rdp(68))
                                .pressable(onClick = { if ((live?.roomId ?: 0L) != 0L) { giftTo = 0L; giftSheet = true } }),
                            contentScale = ContentScale.Fit,
                        )
                        Image(
                            painter = painterResource(R.drawable.royal_icon_game),
                            contentDescription = null,
                            modifier = Modifier
                                .size(rdp(32))
                                .pressable(onClick = { gamesState.showSheet = true }),
                            contentScale = ContentScale.Fit,
                        )
                    }
                }
            }
            }

            if (lensOpen && config.isVideo) {
                // A glass panel behind the tray. The chips, channel labels and
                // percentages drew straight over the camera, and on a bright
                // scene the white text vanished (the setup screen already backs
                // this same tray with a scrim). Dark enough for white text on
                // any scene, same ink family as the rest of the room chrome.
                LensTray(
                    controller = Lens.live,
                    copy = copy,
                    compact = true,
                    initial = LensCatalog.Category.Beauty,
                    beautyOnly = true,
                    modifier = Modifier
                        .padding(horizontal = rdp(8))
                        .padding(bottom = rdp(4))
                        .clip(RoundedCornerShape(rdp(18)))
                        .background(CreateTokens.Viewfinder.copy(alpha = 0.85f))
                        .padding(vertical = rdp(10)),
                )
            }

            if ((composing || draft.isNotBlank()) && mentionQuery != null) {
                MentionStrip(
                    people = mentionPeople,
                    query = mentionQuery,
                    modifier = Modifier.padding(bottom = rdp(4)),
                    onPick = { draft = LiveMentions.apply(draft, it).take(200) },
                )
            }
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(12), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                if (composing || draft.isNotBlank()) {
                    // The field takes the row while a line is being written.
                    Box(
                        Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(rdp(22)))
                            .background(CreateTokens.LivePill)
                            .padding(horizontal = rdp(14), vertical = rdp(10)),
                    ) {
                        BasicTextField(
                            value = draft,
                            onValueChange = { draft = it.take(200) },
                            textStyle = Type.Caption.copy(color = Color.White),
                            cursorBrush = SolidColor(Color.White),
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                            keyboardActions = KeyboardActions(onSend = { sendDraft() }),
                            modifier = Modifier.fillMaxWidth().focusRequester(chatFocus),
                            decorationBox = { inner ->
                                Box {
                                    if (draft.isEmpty()) {
                                        XaniText(
                                            copy.t(Copy.CreateLiveChatHint),
                                            Type.Caption,
                                            color = Color.White.copy(alpha = 0.45f),
                                            fontSizeOverride = 13f,
                                        )
                                    }
                                    inner()
                                }
                            },
                        )
                    }
                    LiveTool(active = true, onClick = { if ((live?.roomId ?: 0L) != 0L) { keyboard?.hide(); stickerSheet = true } }) {
                        StickerMark(size = rdp(20), tint = Color.White)
                    }
                    LiveTool(active = true, onClick = { sendDraft() }) {
                        ChatIco.Send(Color.White, rdp(17))
                    }
                } else if (config.isVideo) {
                    // Resting video bar: a message icon and the tools.
                    LiveTool(active = true, onClick = { composing = true }) {
                        RoyalIcon(R.drawable.royal_icon_chat, rdp(24))
                    }
                    if (can(Perm.Chat)) {
                        LiveTool(active = true, onClick = { InboxController.shared.requestInboxHome() }) {
                            LiveInboxMark(Color.White, rdp(18))
                        }
                    }
                    Spacer(Modifier.weight(1f))
                    run {
                        // Video has more controls than fit the bar, so only the
                        // primaries stay inline — gift, mic, cam — and the rest
                        // (stickers, games, beauty, PK, co-host rules) live behind the "…".
                        LiveTool(active = true, onClick = { if ((live?.roomId ?: 0L) != 0L) { giftTo = 0L; giftSheet = true } }) {
                            RoyalIcon(R.drawable.royal_icon_gift, rdp(26))
                        }
                        LiveTool(active = micOn, onClick = { LiveSession.toggleMute() }) {
                            CreateIco.Mic(
                                if (micOn) Color.White else Color.White.copy(alpha = 0.45f),
                                rdp(18),
                                off = !micOn,
                            )
                        }
                        // Host camera on/off control is hidden on the bar so
                        // a broadcast cannot be parked in camera-off from this UI.
                        // LiveSession.toggleCamera() stays for guests / other paths.
                        // Front/back flip, inline: a host mid-broadcast must not
                        // dig through a menu to turn the camera around.
                        LiveTool(active = camOn, onClick = { if (camOn) LiveSession.switchCamera() }) {
                            CreateIco.FlipCam(if (camOn) Color.White else Color.White.copy(alpha = 0.35f), rdp(18))
                        }
                        LiveTool(active = true, onClick = { gamesState.showSheet = true }) {
                            RoyalIcon(R.drawable.royal_icon_game, rdp(22))
                        }
                        LiveTool(active = toolsMenu, onClick = { toolsMenu = !toolsMenu }) {
                            RoyalIcon(R.drawable.royal_icon_menu, rdp(22))
                        }
                    }
                } else {
                    // Audio bar: a short Chat pill, then the tools with no circles.
                        Box(
                            Modifier
                                .width(rdp(118))
                                .clip(RoundedCornerShape(rdp(18)))
                                .background(Color.Black.copy(alpha = 0.45f))
                                .pressable(onClick = { composing = true })
                                .padding(horizontal = rdp(14), vertical = rdp(8)),
                        ) {
                            XaniText("Chat", Type.Caption, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 14f, maxLines = 1)
                        }
                        if (can(Perm.Chat)) {
                            LiveTool(active = true, circled = false, onClick = { InboxController.shared.requestInboxHome() }) {
                                LiveInboxMark(Color.White, rdp(20))
                            }
                        }
                        Spacer(Modifier.weight(1f))
                        LiveTool(active = true, circled = false, onClick = { if ((live?.roomId ?: 0L) != 0L) { giftTo = 0L; giftSheet = true } }) {
                            RoyalIcon(R.drawable.royal_icon_gift, rdp(28))
                        }
                        LiveTool(active = true, circled = false, onClick = { if ((live?.roomId ?: 0L) != 0L) stickerSheet = true }) {
                            RoyalIcon(R.drawable.royal_icon_chat, rdp(24))
                        }
                        LiveTool(active = micOn, circled = false, onClick = { LiveSession.toggleMute() }) {
                            CreateIco.Mic(
                                if (micOn) Color.White else Color.White.copy(alpha = 0.45f),
                                rdp(18),
                                off = !micOn,
                            )
                        }
                        LiveTool(active = toolsMenu, circled = false, onClick = { toolsMenu = !toolsMenu }) {
                            RoyalIcon(R.drawable.royal_icon_menu, rdp(22))
                        }
                }
            }
        }

        // Gifts landing in the room, over the picture and chrome.
        GiftOverlay(state = giftOverlay, copy = copy, onUser = { chatUser = it })

        // A live-time reward just landed: one toast per ledger row, over the chrome.
        rewardToast?.let { t ->
            RewardToastView(copy, t, Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(top = rdp(62), start = rdp(16), end = rdp(16)))
        }

        // Someone with an entrance effect walking in — same layer as gifts.
        EntranceOverlay(roomId = live?.roomId ?: 0L, copy = copy)

        // A game win somewhere on the platform — a short centered strip.
        GameWinOverlay(roomId = live?.roomId ?: 0L, copy = copy)

        // Half-mode games layer over the broadcast — catalog sheet + game sheet.
        LiveGamesOverlay(state = gamesState, copy = copy)

        if (peopleSheet) {
            val id = live?.roomId ?: 0L
            if (id != 0L) {
                LivePeopleSheet(
                    roomId = id,
                    viewers = live?.viewers ?: 0L,
                    copy = copy,
                    // Their card takes the list's place: the host can gift or
                    // moderate the person they tapped without leaving the room.
                    onUser = { peopleSheet = false; chatUser = it },
                    onClose = { peopleSheet = false },
                )
            }
        }

        if (giftSheet) {
            val id = live?.roomId ?: 0L
            if (id != 0L) {
                // The host gifts guests: the receiver row opens on the seat tapped, else the stage.
                LiveGiftSheet(
                    roomId = id,
                    hostId = live?.room?.hostId ?: 0L,
                    copy = copy,
                    onClose = { giftSheet = false },
                    overlay = giftOverlay,
                    receiverId = giftTo,
                    stage = stage,
                    pk = pk,
                )
            }
        }

        if (coHostSheet) {
            CoHostSheet(
                stage = stage,
                isHost = true,
                copy = copy,
                onPerson = { coHostSheet = false; stagePerson = it },
                onDrop = { LiveSession.decideStage(it, "drop") },
                onClose = { coHostSheet = false },
            )
        }

        // An empty audio seat the host tapped: move onto it, hold it, or
        // lock/unlock the whole row. Moving does not end the room.
        if (lockSeat >= 0) {
            SeatLockSheet(
                seat = lockSeat,
                locked = lockSeat in stage.lockedSeats,
                copy = copy,
                onTake = { val s = lockSeat; LiveSession.takeSeat(s) },
                takeLabel = copy.t(Copy.LiveSeatMove),
                onLock = { LiveSession.setSeatLock(lockSeat, it) },
                onLockAll = { LiveSession.setSeatLock(0, it, all = true) },
                onClose = { lockSeat = -1 },
            )
        }

        if (seatsSheet) {
            SeatsSheet(
                stage = if (stage.seats > 0) stage else stage.copy(seats = config.seats.coerceIn(2, StageData.AudioSeatMax)),
                copy = copy,
                onSeats = { LiveSession.setSeats(it) },
                onClose = { seatsSheet = false },
            )
        }

        // Audio background: the twelve premium washes, each swatch drawn as
        // the gradient it would paint. A pick repaints this room for everyone
        // in it and the Live tab's card follows on the directory frame.
        // Video has no room photo wall — never show the gallery row here.
        if (styleSheet && !config.isVideo) {
            LiveSheet(onClose = { styleSheet = false }, background = SolidColor(Color(0xFF17112B))) { _ ->
                Column(
                    Modifier.fillMaxWidth().padding(horizontal = rdp(20)).padding(bottom = rdp(28)),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    XaniText(copy.t(Copy.CreateBackground), Type.LabelBold, color = Color.White, fontSizeOverride = 16f)
                    val current = live?.room?.tint.orEmpty()
                    val currentBg = live?.room?.bgUrl.orEmpty()
                    Column(Modifier.padding(top = rdp(16)), verticalArrangement = Arrangement.spacedBy(rdp(10))) {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .height(rdp(52))
                                .clip(RoundedCornerShape(rdp(12)))
                                .background(Color.White.copy(alpha = 0.08f))
                                .border(
                                    if (currentBg.isNotEmpty()) rdp(2) else rdp(1),
                                    if (currentBg.isNotEmpty()) Color.White else Color.White.copy(alpha = 0.14f),
                                    RoundedCornerShape(rdp(12)),
                                )
                                .pressable(enabled = !bgUploading, pressedScale = 0.97f) {
                                    pickRoomBg.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
                                }
                                .padding(horizontal = rdp(12)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                        ) {
                            if (currentBg.isNotEmpty()) {
                                LivePhotoBackdrop(
                                    currentBg,
                                    Modifier.size(rdp(36)).clip(RoundedCornerShape(rdp(8))),
                                )
                            } else {
                                CreateIco.Photo(Color.White, rdp(20))
                            }
                            XaniText(
                                if (bgUploading) "…" else copy.t(Copy.CreateBackgroundPhoto),
                                Type.LabelBold,
                                color = Color.White,
                                fontSizeOverride = 13f,
                            )
                        }
                        LiveWash.Palette.chunked(4).forEach { row ->
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
                                row.forEach { argb ->
                                    val hex = hexOf(argb)
                                    val on = currentBg.isEmpty() && current.equals(hex, ignoreCase = true)
                                    Box(
                                        Modifier
                                            .weight(1f)
                                            .height(rdp(52))
                                            .clip(RoundedCornerShape(rdp(12)))
                                            .background(Brush.linearGradient(LiveWash.colors(Color(argb))))
                                            .border(
                                                if (on) rdp(2) else rdp(1),
                                                if (on) Color.White else Color.White.copy(alpha = 0.14f),
                                                RoundedCornerShape(rdp(12)),
                                            )
                                            .pressable(pressedScale = 0.94f) {
                                                LiveSession.setStyle(hex)
                                                styleSheet = false
                                            },
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        if (pkSheet) {
            val id = live?.roomId ?: 0L
            if (id != 0L) {
                PkInviteSheet(roomId = id, copy = copy, onClose = { pkSheet = false })
            }
        }

        stagePerson?.let { m ->
            StagePersonSheet(
                member = m,
                isHost = true,
                copy = copy,
                onGift = { giftTo = it; giftSheet = true },
                onDrop = { LiveSession.decideStage(it, "drop") },
                onClose = { stagePerson = null },
            )
        }

        chatUser?.let { u ->
            LiveUserSheet(
                user = u,
                copy = copy,
                onGift = { giftTo = it; giftSheet = true },
                onClose = { chatUser = null },
            )
        }
        reactLine?.let { line ->
            LiveChatReactOverlay(
                line = line,
                copy = copy,
                onReact = { LiveSession.reactChat(line, it) },
                onUser = { chatUser = line.user },
                onClose = { reactLine = null },
            )
        }
        if (modsSheet) LiveModeratorsSheet(copy = copy, onClose = { modsSheet = false })

        if (exitSheet) {
            LiveHostExitSheet(
                copy = copy,
                keepOpen = live?.keepOpen == true && live?.keepOpenAllowed == true,
                onMinimize = { exitSheet = false; onMinimize() },
                // Park on the server first, then leave Create (dispose leave is a no-op for host).
                onLeaveKeep = { exitSheet = false; LiveSession.parkLeave(); onEnd() },
                onEndLive = { exitSheet = false; LiveSession.endLive() },
                onClose = { exitSheet = false },
            )
        }

        // Audio "…": the same tap-away card as video's, with the audio room's
        // own tools — repaint the background (premium tinted washes), grow the
        // seats, run the moderators and share the broadcast.
        if (toolsMenu && !config.isVideo) {
            Box(
                Modifier
                    .fillMaxSize()
                    .pressable(pressedScale = 1f, onClick = { toolsMenu = false }),
            )
            Column(
                Modifier
                    .align(Alignment.BottomEnd)
                    .navigationBarsPadding()
                    .imePadding()
                    .padding(end = rdp(14), bottom = rdp(68))
                    .width(rdp(224))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0xF017112B))
                    .border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(rdp(16)))
                    .padding(vertical = rdp(6)),
            ) {
                LiveToolMenuItem(label = copy.t(Copy.LiveMusic), onClick = {
                    toolsMenu = false
                    if ((live?.roomId ?: 0L) != 0L) musicSheet = true
                }) { CreateIco.Music(Color.White, rdp(18)) }
                // Local deafen only — next to Music, clearly not the mic mute on the bar.
                LiveToolMenuItem(
                    label = copy.t(if (deafened) Copy.LiveDoubleMuteOn else Copy.LiveDoubleMuteOff),
                    on = deafened,
                    onClick = { LiveSession.toggleDoubleMute() },
                ) { CreateIco.Speaker(Color.White, rdp(18), off = deafened) }
                LiveToolMenuItem(label = copy.t(Copy.LiveClearChat), onClick = {
                    toolsMenu = false
                    LiveSession.clearChat()
                }) { MessageMark(Color.White, rdp(18)) }
                LiveToolMenuItem(label = copy.t(Copy.CreateBackground), onClick = {
                    toolsMenu = false
                    if ((live?.roomId ?: 0L) != 0L) styleSheet = true
                }) { PaletteGlyph(Color.White, rdp(20)) }
                LiveToolMenuItem(label = copy.t(Copy.LiveSeatsTitle), onClick = {
                    toolsMenu = false
                    if ((live?.roomId ?: 0L) != 0L) seatsSheet = true
                }) { CreateIco.Users(Color.White, rdp(18)) }
                LiveToolMenuItem(label = copy.t(Copy.LiveModerators), onClick = {
                    toolsMenu = false
                    if ((live?.roomId ?: 0L) != 0L) modsSheet = true
                }) { ModeratorMark(Color.White, rdp(20)) }
                Box(Modifier.fillMaxWidth().padding(horizontal = rdp(12), vertical = rdp(4)).height(1.dp).background(Color.White.copy(alpha = 0.1f)))
                LiveToolMenuItem(label = copy.t(Copy.LiveShare), onClick = {
                    val id = live?.roomId ?: 0L
                    if (id == 0L) return@LiveToolMenuItem
                    toolsMenu = false
                    LiveShare.share(ctx, scope, copy, brand, id, hostName = shareHostName)
                }) {
                    VectorCanvas(
                        shapes = listOf(
                            VShape.D(
                                "M4 12v8a2 2 0 002 2h12a2 2 0 002-2v-8M16 6l-4-4-4 4M12 2v13",
                                stroke(Color.White, 1.7f),
                            ),
                        ),
                        viewport = 24f,
                        modifier = Modifier.size(rdp(20)),
                    )
                }
                if (live?.keepOpenAllowed == true) {
                    Box(Modifier.fillMaxWidth().padding(horizontal = rdp(12), vertical = rdp(4)).height(1.dp).background(Color.White.copy(alpha = 0.1f)))
                    LiveToolMenuItem(
                        label = copy.t(if (live?.keepOpen == true) Copy.LiveKeepOpenOn else Copy.LiveKeepOpenOff),
                        on = live?.keepOpen == true,
                        onClick = { LiveSession.setKeepOpen(live?.keepOpen != true) },
                    ) { KeepOpenMark(Color.White, rdp(20)) }
                }
            }
        }

        // Overflow for the video bar's secondary tools: a tap-away scrim and a
        // small card anchored above the "…" — not a full sheet, so a quick pick
        // (sticker, game, beauty, PK) is one tap and a tap outside closes it.
        if (toolsMenu && config.isVideo) {
            Box(
                Modifier
                    .fillMaxSize()
                    .pressable(pressedScale = 1f, onClick = { toolsMenu = false }),
            )
            Column(
                Modifier
                    .align(Alignment.BottomEnd)
                    .navigationBarsPadding()
                    .imePadding()
                    .padding(end = rdp(14), bottom = rdp(68))
                    .width(rdp(224))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0xF017112B))
                    .border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(rdp(16)))
                    .padding(vertical = rdp(6)),
            ) {
                LiveToolMenuItem(label = copy.t(Copy.LiveMusic), onClick = {
                    toolsMenu = false
                    if ((live?.roomId ?: 0L) != 0L) musicSheet = true
                }) { CreateIco.Music(Color.White, rdp(18)) }
                // Local deafen only — distinct from the mic LiveTool on the bar.
                LiveToolMenuItem(
                    label = copy.t(if (deafened) Copy.LiveDoubleMuteOn else Copy.LiveDoubleMuteOff),
                    on = deafened,
                    onClick = { LiveSession.toggleDoubleMute() },
                ) { CreateIco.Speaker(Color.White, rdp(18), off = deafened) }
                LiveToolMenuItem(label = copy.t(Copy.LiveClearChat), onClick = {
                    toolsMenu = false
                    LiveSession.clearChat()
                }) { MessageMark(Color.White, rdp(18)) }
                LiveToolMenuItem(label = copy.t(Copy.LiveStickers), onClick = {
                    toolsMenu = false
                    if ((live?.roomId ?: 0L) != 0L) stickerSheet = true
                }) { StickerMark(size = rdp(20), tint = Color.White) }
                LiveToolMenuItem(label = copy.t(Copy.CreateBeauty), active = lensOpen, onClick = {
                    toolsMenu = false
                    lensOpen = !lensOpen
                }) { CreateIco.Beauty(Color.White, rdp(18)) }
                // Stays open so the host sees the new left/right immediately.
                LiveToolMenuItem(
                    label = copy.t(if (mirrorOn) Copy.LiveMirrorOn else Copy.LiveMirrorOff),
                    on = mirrorOn,
                    onClick = { Lens.live.setMirror(!mirrorOn) },
                ) { CreateIco.Mirror(Color.White, rdp(18)) }
                if (!inPk) {
                    LiveToolMenuItem(label = copy.t(Copy.PkTitle), onClick = {
                        toolsMenu = false
                        if ((live?.roomId ?: 0L) != 0L) pkSheet = true
                    }) { PkMark(Color.White, rdp(20)) }
                } else if (pk?.fighting == true) {
                    // The same door out of the fight that the arena's chip is,
                    // in the place the host already looks for PK. Either side
                    // may stop it, so this is on both hosts' menus.
                    LiveToolMenuItem(label = copy.t(Copy.PkEnd), onClick = {
                        toolsMenu = false
                        LiveSession.endPk()
                    }) { PkMark(Color.White, rdp(20)) }
                }
                Box(Modifier.fillMaxWidth().padding(horizontal = rdp(12), vertical = rdp(4)).height(1.dp).background(Color.White.copy(alpha = 0.1f)))
                // Co-host rules: toggles stay open so the host sees the new state.
                // Requests off clears the queue for everyone.
                LiveToolMenuItem(
                    label = copy.t(if (requestsOpen) Copy.LiveRequestsOn else Copy.LiveRequestsOff),
                    on = requestsOpen,
                    onClick = { if ((live?.roomId ?: 0L) != 0L) LiveSession.setStageRequests(!requestsOpen) },
                ) { RaiseHandMark(Color.White, rdp(20)) }
                // Whether co-hosts may turn their camera on; off by default,
                // enforced by the seat token the server mints.
                val guestCam = stage.guestCam
                LiveToolMenuItem(
                    label = copy.t(if (guestCam) Copy.LiveGuestCamOn else Copy.LiveGuestCamOff),
                    on = guestCam,
                    onClick = { if ((live?.roomId ?: 0L) != 0L) LiveSession.setGuestCam(!guestCam) },
                ) { CreateIco.Cam(Color.White, rdp(18), off = !guestCam) }
                // Who helps run the room: alongside the co-host rules rather
                // than on the broadcast's top bar.
                LiveToolMenuItem(label = copy.t(Copy.LiveModerators), onClick = {
                    toolsMenu = false
                    if ((live?.roomId ?: 0L) != 0L) modsSheet = true
                }) { ModeratorMark(Color.White, rdp(20)) }
                Box(Modifier.fillMaxWidth().padding(horizontal = rdp(12), vertical = rdp(4)).height(1.dp).background(Color.White.copy(alpha = 0.1f)))
                LiveToolMenuItem(label = copy.t(Copy.LiveShare), onClick = {
                    val id = live?.roomId ?: 0L
                    if (id == 0L) return@LiveToolMenuItem
                    toolsMenu = false
                    LiveShare.share(ctx, scope, copy, brand, id, hostName = shareHostName)
                }) {
                    VectorCanvas(
                        shapes = listOf(
                            VShape.D(
                                "M4 12v8a2 2 0 002 2h12a2 2 0 002-2v-8M16 6l-4-4-4 4M12 2v13",
                                stroke(Color.White, 1.7f),
                            ),
                        ),
                        viewport = 24f,
                        modifier = Modifier.size(rdp(20)),
                    )
                }
                if (live?.keepOpenAllowed == true) {
                    Box(Modifier.fillMaxWidth().padding(horizontal = rdp(12), vertical = rdp(4)).height(1.dp).background(Color.White.copy(alpha = 0.1f)))
                    LiveToolMenuItem(
                        label = copy.t(if (live?.keepOpen == true) Copy.LiveKeepOpenOn else Copy.LiveKeepOpenOff),
                        on = live?.keepOpen == true,
                        onClick = { LiveSession.setKeepOpen(live?.keepOpen != true) },
                    ) { KeepOpenMark(Color.White, rdp(20)) }
                }
            }
        }

        if (musicSheet) {
            live?.let { ui ->
                LiveMusicSheet(
                    live = ui,
                    copy = copy,
                    onPick = { pickMusic.launch(arrayOf("audio/mpeg", "audio/*")) },
                    onClose = { musicSheet = false },
                )
            }
        }

        // The host's gift record, scoped to this live: who sent, what landed,
        // in diamonds — the same panel a viewer sees on the host card.
        if (giftRecords) {
            val hostId = live?.room?.hostId ?: 0L
            val roomId = live?.roomId ?: 0L
            if (hostId != 0L && roomId != 0L) {
                LiveSheet(onClose = { giftRecords = false }) { _ ->
                    GiftingPanel(
                        userId = hostId,
                        copy = copy,
                        roomId = roomId,
                        modifier = Modifier.padding(top = rdp(16), bottom = rdp(12)),
                    )
                }
            }
        }

        if (stickerSheet) {
            val id = live?.roomId ?: 0L
            if (id != 0L) {
                LiveStickerSheet(
                    roomId = id,
                    hostId = live?.room?.hostId ?: 0L,
                    copy = copy,
                    onClose = { stickerSheet = false },
                )
            }
        }

        // Reconnecting banner: the room is still open for viewers while the
        // server's grace runs; the host sees that, not an ending.
        if (live?.phase == LivePhase.Reconnecting) {
            Box(
                Modifier
                    .align(Alignment.TopCenter)
                    .statusBarsPadding()
                    .padding(top = rdp(64))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0xE6F59E0B))
                    .padding(horizontal = rdp(14), vertical = rdp(6)),
            ) {
                XaniText(
                    if (counting) copy.t(Copy.CallReconnecting) else notCountingLabel,
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 12f,
                )
            }
        }

        // The end card: server clock and counters, whichever side ended it.
        live?.let { ui ->
            if (ui.over && ui.roomId == 0L && ui.endReason == "host_ended") {
                // Cancelled before the server ever opened a room: nothing to summarise.
                LaunchedEffect(Unit) { LiveSession.dismiss(); onEnd() }
            } else if (ui.over) {
                LiveEndCard(
                    copy = copy,
                    isVideo = config.isVideo,
                    ui = ui,
                    onOk = { LiveSession.dismiss(); onEnd() },
                )
            }
        }
    }
}

@Composable
private fun LiveEndCard(copy: Copy, isVideo: Boolean, ui: LiveUi, onOk: () -> Unit) {
    val summary = ui.summary
    val settled = ui.phase == LivePhase.Ended
    val failed = ui.roomId == 0L
    // The headline is the ledger's figure: the server's when it answered,
    // else the last verified number this screen was showing. Wall time
    // (start → end) is secondary and only shown when it differs.
    val verifiedMs = summary?.verifiedMs?.takeIf { it >= 0L } ?: ui.verifiedMs()
    val seconds = verifiedMs / 1000L
    val wallSeconds = summary?.durationSeconds?.toLong() ?: ui.elapsedSeconds()
    val pausedMs = summary?.pausedMs ?: ui.pausedMs
    val todayMs = summary?.todayMs ?: -1L
    BackHandler(enabled = settled, onBack = onOk)
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.66f))
            .pressable(onClick = { }),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            Modifier
                .padding(horizontal = rdp(28))
                .fillMaxWidth()
                .clip(RoundedCornerShape(rdp(24)))
                .background(Color(0xFF17112B))
                .border(1.dp, Color(0x408B5CF6), RoundedCornerShape(rdp(24)))
                .padding(horizontal = rdp(22), vertical = rdp(24)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box(
                Modifier
                    .size(rdp(64))
                    .clip(CircleShape)
                    .background(CreateTokens.LiveCta),
                contentAlignment = Alignment.Center,
            ) {
                if (isVideo) CreateIco.Cam(Color.White, rdp(28)) else CreateIco.SoftMic(Color.White, rdp(28))
            }
            XaniText(
                copy.t(if (failed) Copy.LiveStartFailedTitle else Copy.LiveSummaryTitle),
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 18f,
                modifier = Modifier.padding(top = rdp(14)),
            )
            val note = when {
                // The server's own reason when it gave one (SFU not enabled, already
                // live elsewhere…); the connection line only for a real transport gap.
                failed -> ui.error.ifBlank { copy.t(Copy.LiveSummaryFailed) }
                (summary?.reason ?: ui.endReason) == "lost" || (summary?.reason ?: ui.endReason) == "host_lost" -> copy.t(Copy.LiveSummaryLost)
                (summary?.reason ?: ui.endReason) == "camera_off" -> copy.t(Copy.LiveSummaryCameraOff)
                // A platform role closed it: the reason itself arrives as a
                // notice, so the card only has to say who ended the stream.
                (summary?.reason ?: ui.endReason) in setOf("mod_ended", "admin_ended", "live_restricted") ->
                    copy.t(Copy.LiveEndedByMod)
                else -> ""
            }
            if (note.isNotEmpty()) {
                XaniText(
                    note,
                    Type.Caption,
                    color = Color.White.copy(alpha = 0.6f),
                    fontSizeOverride = 12f,
                    align = androidx.compose.ui.text.style.TextAlign.Center,
                    modifier = Modifier.padding(top = rdp(6)),
                )
            }
            if (!failed) {
                XaniText(
                    formatLiveClock(seconds.toInt()),
                    Type.Wordmark,
                    color = Color.White,
                    fontSizeOverride = 40f,
                    modifier = Modifier.padding(top = rdp(16)),
                )
                XaniText(
                    copy.t(Copy.LiveSummaryVerified),
                    Type.Caption,
                    color = Color.White.copy(alpha = 0.55f),
                    fontSizeOverride = 12f,
                )
                // Why the number may be smaller than the time on air, and the
                // day's running total — the same lines My Live shows.
                val lines = buildList {
                    if (wallSeconds - seconds > 1L) add(copy.t(Copy.LiveSummaryWall, "t" to formatLiveClock(wallSeconds.toInt())))
                    if (pausedMs >= 1000L) add(copy.t(Copy.LiveSummaryPaused, "t" to formatLiveClock((pausedMs / 1000L).toInt())))
                    if (todayMs >= 0L) add(copy.t(Copy.LiveSummaryToday, "t" to formatLiveClock((todayMs / 1000L).toInt())))
                }
                if (lines.isNotEmpty()) {
                    Column(
                        Modifier.padding(top = rdp(10)),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        lines.forEach { line ->
                            XaniText(
                                line,
                                Type.Caption,
                                color = Color.White.copy(alpha = 0.7f),
                                fontSizeOverride = 12f,
                                align = androidx.compose.ui.text.style.TextAlign.Center,
                            )
                        }
                    }
                }
                Row(
                    Modifier
                        .padding(top = rdp(18))
                        .fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                ) {
                    SummaryStat(
                        label = copy.t(Copy.LiveSummaryPeak),
                        value = "${summary?.peakViewers ?: ui.peakViewers}",
                        modifier = Modifier.weight(1f),
                    )
                    SummaryStat(
                        label = copy.t(Copy.LiveSummaryJoins),
                        value = "${summary?.totalJoins ?: 0}",
                        modifier = Modifier.weight(1f),
                    )
                    // What the host was actually credited after the split,
                    // not the senders' coin total.
                    SummaryStat(
                        label = copy.t(Copy.LiveHostDiamonds),
                        value = "💎 " + formatCoins(summary?.giftDiamonds ?: ui.roomDiamonds),
                        modifier = Modifier.weight(1f),
                    )
                }
            }
            Box(
                Modifier
                    .padding(top = rdp(22))
                    .fillMaxWidth()
                    .height(rdp(46))
                    .clip(RoundedCornerShape(rdp(23)))
                    .background(
                        if (settled) androidx.compose.ui.graphics.Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899)))
                        else SolidColor(Color.White.copy(alpha = 0.12f)),
                    )
                    .pressable(enabled = settled, onClick = onOk),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    if (settled) copy.t(Copy.LiveOk) else "…",
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 15f,
                )
            }
        }
    }
}

@Composable
private fun SummaryStat(label: String, value: String, modifier: Modifier = Modifier) {
    Column(
        modifier
            .clip(RoundedCornerShape(rdp(14)))
            .background(Color.White.copy(alpha = 0.06f))
            .border(1.dp, Color.White.copy(alpha = 0.08f), RoundedCornerShape(rdp(14)))
            .padding(vertical = rdp(12)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(value, Type.LabelBold, color = Color.White, fontSizeOverride = 20f)
        XaniText(label, Type.Caption, color = Color.White.copy(alpha = 0.5f), fontSizeOverride = 11f, modifier = Modifier.padding(top = rdp(2)))
    }
}

/** `0xFFRRGGBB` banner pick → `#RRGGBB` for the server; the listing paints the same tint. */
private fun hexOf(argb: Long): String = "#%06X".format(argb and 0xFFFFFFL)

/** Painter's palette, for the audio room's background tool. */
@Composable
private fun PaletteGlyph(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.D(
            "M12 3a9 9 0 100 18h1.8a2.2 2.2 0 001.55-3.76l-.6-.59a1.5 1.5 0 011.06-2.56H19a3 3 0 003-3C22 6.6 17.5 3 12 3z",
            stroke(tint, 1.6f),
        ),
        VShape.Circle(7.6f, 11.5f, 1.2f, fill(tint)),
        VShape.Circle(10f, 7.6f, 1.2f, fill(tint)),
        VShape.Circle(14.4f, 7f, 1.2f, fill(tint)),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

@Composable
private fun LiveTool(
    active: Boolean,
    onClick: () -> Unit,
    circled: Boolean = true,
    icon: @Composable () -> Unit,
) {
    Box(
        Modifier
            .requiredSize(rdp(if (circled) 42 else 36))
            .then(
                if (circled) {
                    Modifier
                        .clip(CircleShape)
                        .background(if (active) CreateTokens.LivePill else Color.Black.copy(alpha = 0.35f))
                        .border(1.dp, Color.White.copy(alpha = 0.18f), CircleShape)
                } else {
                    Modifier
                },
            )
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { icon() }
}

/** Six digits, the length of the room ids on the reference header. */
private fun shortLiveId(id: Long): String {
    val n = kotlin.math.abs(id % 1_000_000L)
    return n.toString().padStart(6, '0')
}

/** One row in the video bar's overflow card: icon · label, full-width tap. */
@Composable
private fun LiveToolMenuItem(
    label: String,
    active: Boolean = false,
    /** A toggle row: green dot on, red off. Null: a plain action. */
    on: Boolean? = null,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(10)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(12)),
    ) {
        Box(Modifier.size(rdp(22)), contentAlignment = Alignment.Center) { icon() }
        XaniText(
            label,
            Type.LabelBold,
            color = if (active) Color(0xFFB794F6) else Color.White,
            fontSizeOverride = 13f,
            maxLines = 1,
            modifier = Modifier.weight(1f),
        )
        if (on != null) {
            Box(
                Modifier
                    .size(rdp(8))
                    .clip(CircleShape)
                    .background(if (on) Color(0xFF34D399) else Color(0xFFEF4444)),
            )
        }
    }
}

/**
 * What the close button opens. Ending a live is irreversible — the room shuts
 * for every viewer and the clock stops — so one misplaced tap must not do it.
 * Minimize is the real alternative, not a softener: the foreground service
 * owns capture, so the broadcast carries on while the host uses the phone.
 */
@Composable
private fun KeepOpenMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.D(
            "M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4M10 17l5-5-5-5M15 12H3",
            stroke(tint, 1.8f),
        ),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

@Composable
private fun LiveHostExitSheet(
    copy: Copy,
    keepOpen: Boolean,
    onMinimize: () -> Unit,
    onLeaveKeep: () -> Unit,
    onEndLive: () -> Unit,
    onClose: () -> Unit,
) {
    LiveSheet(onClose = onClose, background = SolidColor(Color(0xFF17112B))) { close ->
        Column(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(18))
                .padding(top = rdp(6), bottom = rdp(28)),
        ) {
            XaniText(
                copy.t(Copy.LiveHostExitTitle),
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 17f,
                modifier = Modifier
                    .align(Alignment.CenterHorizontally)
                    .padding(bottom = rdp(16)),
            )
            HostExitOption(
                title = copy.t(Copy.LiveMinimize),
                sub = copy.t(Copy.LiveHostMinimizeSub),
                tint = Color(0xFFB794F6),
                // Straight to the handler, not through the slide-out: the task
                // leaves the foreground on this tap and a half-run animation
                // would still be on screen when the host comes back.
                onClick = onMinimize,
            ) {
                VectorCanvas(
                    shapes = listOf(
                        VShape.D(
                            "M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3",
                            stroke(Color(0xFFB794F6), 1.9f),
                        ),
                    ),
                    viewport = 24f,
                    modifier = Modifier.size(rdp(20)),
                )
            }
            if (keepOpen) {
                Spacer(Modifier.height(rdp(10)))
                HostExitOption(
                    title = copy.t(Copy.LiveLeaveOpen),
                    sub = copy.t(Copy.LiveLeaveOpenSub),
                    tint = Color(0xFF34D399),
                    onClick = onLeaveKeep,
                ) {
                    KeepOpenMark(Color(0xFF34D399), rdp(20))
                }
            }
            Spacer(Modifier.height(rdp(10)))
            HostExitOption(
                title = copy.t(Copy.LiveHostEnd),
                sub = copy.t(Copy.LiveHostEndSub),
                tint = Color(0xFFEF4444),
                onClick = onEndLive,
            ) {
                VectorCanvas(
                    shapes = listOf(
                        VShape.Line(18f, 6f, 6f, 18f, stroke(Color(0xFFEF4444), 2f)),
                        VShape.Line(6f, 6f, 18f, 18f, stroke(Color(0xFFEF4444), 2f)),
                    ),
                    viewport = 24f,
                    modifier = Modifier.size(rdp(20)),
                )
            }
            XaniText(
                copy.t(Copy.LiveHostStay),
                Type.LabelBold,
                color = Color.White.copy(alpha = 0.6f),
                fontSizeOverride = 14f,
                modifier = Modifier
                    .align(Alignment.CenterHorizontally)
                    .padding(top = rdp(14))
                    .pressable(onClick = { close() })
                    .padding(rdp(8)),
            )
        }
    }
}

@Composable
private fun HostExitOption(
    title: String,
    sub: String,
    tint: Color,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16)))
            .background(tint.copy(alpha = 0.1f))
            .border(1.dp, tint.copy(alpha = 0.22f), RoundedCornerShape(rdp(16)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(16), vertical = rdp(14)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(14)),
    ) {
        Box(Modifier.size(rdp(28)), contentAlignment = Alignment.Center) { icon() }
        Column(Modifier.weight(1f)) {
            XaniText(title, Type.LabelBold, color = tint, fontSizeOverride = 15f)
            XaniText(
                sub,
                Type.Caption,
                color = Color.White.copy(alpha = 0.55f),
                fontSizeOverride = 12f,
                modifier = Modifier.padding(top = rdp(2)),
            )
        }
    }
}

private fun formatViewers(n: Int): String =
    if (n >= 1000) "%.1fK".format(n / 1000f) else "$n"

private fun formatLiveClock(sec: Int): String {
    val h = sec / 3600
    val m = (sec % 3600) / 60
    val s = sec % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%02d:%02d".format(m, s)
}

private fun hostChatTint(userId: Long): Color {
    val palette = listOf(
        Color(0xFFA78BFA), Color(0xFFF472B6), Color(0xFF34D399),
        Color(0xFF60A5FA), Color(0xFFFBBF24), Color(0xFFF87171),
    )
    val i = ((userId % palette.size) + palette.size) % palette.size
    return palette[i.toInt()]
}
