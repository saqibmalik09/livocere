package app.xani.feature.gamerank

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.net.GameRankOverview
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileIco
import app.xani.feature.profile.ProfileTokens
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch
import java.text.NumberFormat
import java.util.UUID

/**
 * The player's game winning level on their own profile: the level they hold,
 * a bar showing how far they are along it, and how much more they must win
 * for the next one. Every number is the server's.
 *
 * It draws nothing at all until an operator configures a ladder, so a console
 * with no levels adds no pixels and no layout shift here. The read is the
 * shared [GameRankGate] cache, so opening the profile twice costs one request
 * a minute, and that same read is what grades the player's level server-side.
 *
 * [onOpen], when given, makes the card open the full ladder and reward
 * history (the game tab of My Rewards); without it the card is not tappable.
 */
@Composable
fun GameRankPane(copy: Copy, modifier: Modifier = Modifier, onOpen: (() -> Unit)? = null) {
    val scope = rememberCoroutineScope()
    var rank by remember { mutableStateOf(GameRankGate.overview.value) }
    var claiming by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }

    LaunchedEffect(Xani.session.currentUserId) {
        GameRankGate.load()?.let { rank = it }
    }

    val me = rank
    if (me == null || !me.visible) return

    fun claim() {
        if (claiming) return
        claiming = true
        scope.launch {
            val r = GameRankGate.claim(clientId)
            claiming = false
            val got = r.value
            if (got == null) {
                message = r.message
                return@launch
            }
            // A new key for the next claim; the old one stays spent, so a
            // double tap on a slow network cannot pay twice. The gate has
            // already refreshed, so this reads the new standing for free.
            clientId = UUID.randomUUID().toString()
            message = copy.t(Copy.GameRankClaimed, "n" to fmtWinnings(got.amount))
            GameRankGate.overview.value?.let { rank = it }
        }
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16)))
            .background(ProfileTokens.Bg2)
            .then(if (onOpen != null) Modifier.pressable(onClick = onOpen) else Modifier)
            .padding(rdp(14)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            XaniText(
                copy.t(Copy.GameRankTitle),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 14f,
                modifier = Modifier.weight(1f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (me.levels.isNotEmpty()) {
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(ProfileTokens.AccentSoft)
                        .padding(horizontal = rdp(10), vertical = rdp(4)),
                ) {
                    XaniText(
                        levelLabel(copy, me),
                        Type.LabelBold,
                        color = ProfileTokens.AccentDeep,
                        fontSizeOverride = 12f,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (onOpen != null) {
                Spacer(Modifier.width(rdp(4)))
                ProfileIco.Chevron(ProfileTokens.Muted, rdp(16))
            }
        }

        // Winnings and ranking earnings sit on their own full-width lines under
        // the title row so a long level chip never clips the amounts mid-digit.
        Spacer(Modifier.height(rdp(4)))
        XaniText(
            copy.t(Copy.GameRankWinnings, "n" to fmtWinnings(me.winnings)),
            Type.Caption,
            color = ProfileTokens.Sub,
            fontSizeOverride = 11f,
        )

        // The bar only means something against a ladder. With no levels
        // configured this pane exists purely to claim a reward an operator
        // granted by hand, so there is nothing to climb and nothing to draw.
        if (me.levels.isNotEmpty()) {
            Spacer(Modifier.height(rdp(10)))
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(6))
                    .clip(RoundedCornerShape(rdp(4)))
                    .background(ProfileTokens.Border),
            ) {
                Box(
                    Modifier
                        .fillMaxWidth(me.progress)
                        .height(rdp(6))
                        .clip(RoundedCornerShape(rdp(4)))
                        .background(ProfileTokens.Accent),
                )
            }
            Spacer(Modifier.height(rdp(6)))
            XaniText(
                remainingLabel(copy, me),
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 11f,
                maxLines = 2,
            )
        }

        if (me.rewardsTotal > 0L) {
            Spacer(Modifier.height(rdp(4)))
            XaniText(
                copy.t(Copy.GameRankEarned, "n" to fmtWinnings(me.rewardsTotal)),
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 11f,
            )
        }

        if (me.claimableTotal > 0L) {
            Spacer(Modifier.height(rdp(10)))
            Box(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(ProfileTokens.Accent)
                    .pressable(enabled = !claiming, onClick = { claim() })
                    .padding(vertical = rdp(10)),
                contentAlignment = Alignment.Center,
            ) {
                if (claiming) {
                    Spinner(rdp(16), Color.White)
                } else {
                    XaniText(
                        copy.t(Copy.GameRankClaimBtn, "n" to fmtWinnings(me.claimableTotal)),
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 13f,
                    )
                }
            }
        }

        if (message.isNotEmpty()) {
            Spacer(Modifier.height(rdp(8)))
            Box(Modifier.fillMaxWidth().pressable(onClick = { message = "" })) {
                XaniText(message, Type.Caption, color = ProfileTokens.AccentDeep, fontSizeOverride = 11f, maxLines = 2)
            }
        }
    }
}

/** "Level 3 · Gold", or the not-yet-ranked line. */
private fun levelLabel(copy: Copy, me: GameRankOverview): String = when {
    me.level <= 0 -> copy.t(Copy.GameRankUnranked)
    me.title.isNotBlank() -> copy.t(Copy.GameRankLevelNamed, "l" to me.level.toString(), "t" to me.title)
    else -> copy.t(Copy.GameRankLevelPlain, "l" to me.level.toString())
}

/** How much more to win for the next level, or "top level" at the end. */
private fun remainingLabel(copy: Copy, me: GameRankOverview): String = when {
    me.nextMin <= 0L && me.level > 0 -> copy.t(Copy.GameRankTopLevel)
    me.nextTitle.isNotBlank() -> copy.t(
        Copy.GameRankRemainingNamed,
        "n" to fmtWinnings(me.remaining),
        "t" to me.nextTitle,
    )
    else -> copy.t(
        Copy.GameRankRemaining,
        "n" to fmtWinnings(me.remaining),
        "l" to me.nextLevel.toString(),
    )
}

private val winningsFmt: NumberFormat = NumberFormat.getIntegerInstance()

internal fun fmtWinnings(n: Long): String = winningsFmt.format(n)
