package app.xani.feature.profile

import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.xani.core.isolate.runFeature
import app.xani.core.net.FaceStatusData
import app.xani.core.net.Xani
import app.xani.feature.roles.FaceVerifyScreen
import app.xani.i18n.Copy
import app.xani.ui.components.PrimaryCta
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Account-level face verification, reached from Profile → Settings (gear): the
 * account's current status (none / pending / verified / review / duplicate /
 * rejected), what it means, and — when the status allows — the same capture
 * flow a gated role application opens. Nothing here is tied to a role: the
 * server stores one face status per account and every role gate, reward rule
 * and profile badge reads that same status.
 */
@Composable
internal fun FaceStatusScreen(copy: Copy, onBack: () -> Unit) {
    BackHandler(onBack = onBack)
    var status by remember { mutableStateOf<FaceStatusData?>(null) }
    var failed by remember { mutableStateOf(false) }
    var reloadKey by remember { mutableIntStateOf(0) }
    var showVerify by remember { mutableStateOf(false) }

    LaunchedEffect(reloadKey) {
        failed = false
        val s = runFeature(null as FaceStatusData?) { Xani.face.status().value }
        if (s == null) failed = true else status = s
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(ProfileTokens.Bg2)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(Color.White)
                .padding(horizontal = rdp(20), vertical = rdp(16)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.size(rdp(40)).pressable(onClick = onBack), contentAlignment = Alignment.Center) {
                ProfileIco.Back(ProfileTokens.Text)
            }
            XaniText(copy.t(Copy.FaceTitle), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 17f)
        }
        Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))

        val s = status
        when {
            s == null && !failed -> Box(Modifier.fillMaxWidth().padding(vertical = rdp(40)), contentAlignment = Alignment.Center) {
                Spinner(rdp(22), ProfileTokens.Muted)
            }
            s == null -> Column(Modifier.fillMaxWidth().padding(rdp(20)), horizontalAlignment = Alignment.CenterHorizontally) {
                XaniText(copy.t(Copy.FaceErrorMsg), Type.Caption, color = ProfileTokens.Sub, align = TextAlign.Center)
                Spacer(Modifier.height(rdp(14)))
                PrimaryCta(text = copy.t(Copy.FaceRetry), enabled = true, onClick = { reloadKey++ })
            }
            else -> FaceStatusBody(
                copy = copy,
                s = s,
                onVerify = { showVerify = true },
                onDone = onBack,
            )
        }
    }

    if (showVerify) {
        // Same full-screen capture the role gate uses; the server owns the
        // verdict. Re-read the status afterwards and refresh the profile so
        // the verified badge appears without a restart.
        Dialog(
            onDismissRequest = { showVerify = false },
            properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false),
        ) {
            FaceVerifyScreen(copy) { verified ->
                showVerify = false
                if (verified) {
                    // Refresh status + profile badge immediately so the screen
                    // leaves the "Verify face" state and shows Verified.
                    reloadKey++
                    ProfileStore.refresh()
                } else {
                    reloadKey++
                }
            }
        }
    }
}

@Composable
private fun FaceStatusBody(
    copy: Copy,
    s: FaceStatusData,
    onVerify: () -> Unit,
    onDone: () -> Unit,
) {
    val verified = s.faceVerified || s.status == "verified"
    val (label, tint) = faceStatusLabel(copy, s)
    // Duplicate verdicts come with the live numbers (limit/used/remaining,
    // limit > 0 marks them present). A retry is offered only when a slot is
    // actually free — the verdict is a snapshot of the cap at submission
    // time, so after an admin raises the cap the re-check can succeed; at a
    // full cap the button would only reproduce the same verdict and confuse.
    val dupNumbers = s.status == "duplicate" && s.accountsLimit > 0
    val dupRetry = s.status == "duplicate" && (!dupNumbers || s.accountsRemaining > 0)
    val hint = when {
        verified -> copy.t(Copy.FaceVerifiedHint)
        !s.enabled -> copy.t(Copy.FaceOffHint)
        s.status == "pending" -> copy.t(Copy.FacePendingMsg)
        s.status == "review" -> copy.t(Copy.FaceReviewMsg)
        dupNumbers -> copy.t(
            if (s.accountsRemaining > 0) Copy.FaceDuplicateLimitHint else Copy.FaceDuplicateFullHint,
            "limit" to "${s.accountsLimit}",
            "used" to "${s.accountsUsed}",
            "remaining" to "${s.accountsRemaining}",
        )
        // Older server without the numbers: the generic limit explanation.
        s.status == "duplicate" -> copy.t(Copy.FaceDuplicateRetryHint)
        s.status == "rejected" -> copy.t(Copy.FaceRejectedHint)
        else -> copy.t(Copy.FaceStandaloneIntro)
    }
    // A capture can be (re)submitted whenever the engine is on, the account
    // is not verified and no decision is mid-flight.
    val canVerify = s.enabled && !verified &&
        (s.status == "none" || s.status == "rejected" || dupRetry || s.status.isEmpty())
    val shape = RoundedCornerShape(rdp(14))
    Column(
        Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(rdp(16)),
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .clip(shape)
                .background(Color.White)
                .border(rdp(1), if (verified) ProfileTokens.Ok else ProfileTokens.Hairline, shape)
                .padding(rdp(18)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box(
                Modifier
                    .size(rdp(64))
                    .clip(CircleShape)
                    .background(if (verified) ProfileTokens.Ok.copy(alpha = 0.12f) else ProfileTokens.AccentWash),
                contentAlignment = Alignment.Center,
            ) {
                if (verified) {
                    ProfileIco.Verified(rdp(34))
                } else {
                    ProfileIco.Face(tint, rdp(30))
                }
            }
            Spacer(Modifier.height(rdp(12)))
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(6))) {
                XaniText(label, Type.LabelBold, color = tint, fontSizeOverride = 16f)
                if (verified) ProfileIco.Verified(rdp(16))
            }
            Spacer(Modifier.height(rdp(8)))
            XaniText(
                hint,
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 13f,
                align = TextAlign.Center,
            )
            if (canVerify) {
                Spacer(Modifier.height(rdp(18)))
                PrimaryCta(
                    text = copy.t(
                        when (s.status) {
                            "duplicate" -> Copy.FaceRecheckCta // "Verify again" — re-checks the limit
                            "rejected" -> Copy.FaceRetry
                            else -> Copy.FaceVerifyCta
                        },
                    ),
                    enabled = true,
                    onClick = onVerify,
                )
            } else if (verified) {
                // Already verified: still open this screen from Me; Continue
                // closes it so nothing feels blocked.
                Spacer(Modifier.height(rdp(18)))
                PrimaryCta(
                    text = copy.t(Copy.FaceContinue),
                    enabled = true,
                    onClick = onDone,
                )
            }
        }
    }
}

/** Status → short label and its colour, shared by the screen and the drawer row. */
internal fun faceStatusLabel(copy: Copy, s: FaceStatusData): Pair<String, Color> = when {
    s.faceVerified || s.status == "verified" -> copy.t(Copy.FaceOkVerified) to ProfileTokens.Ok
    s.status == "pending" -> copy.t(Copy.FaceStatusPending) to ProfileTokens.Accent
    s.status == "review" -> copy.t(Copy.FaceStatusReview) to ProfileTokens.Accent
    // A duplicate verdict with a free slot (the cap was raised since) must
    // not shout "limit reached" — it invites the user to verify instead.
    s.status == "duplicate" && s.accountsLimit > 0 && s.accountsRemaining > 0 ->
        copy.t(Copy.FaceStatusCanRetry) to ProfileTokens.Accent
    s.status == "duplicate" -> copy.t(Copy.FaceStatusDuplicate) to ProfileTokens.Danger
    s.status == "rejected" -> copy.t(Copy.FaceStatusRejected) to ProfileTokens.Danger
    !s.enabled -> copy.t(Copy.FaceStatusOff) to ProfileTokens.Sub
    else -> copy.t(Copy.FaceStatusNone) to ProfileTokens.Sub
}
