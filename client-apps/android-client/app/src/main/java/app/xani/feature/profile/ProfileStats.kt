package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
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
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

@Composable
internal fun ProfileStatsScreen(
    copy: Copy,
    kind: ProfileStatsKind,
    snapshot: ProfileSnapshot,
    onBack: () -> Unit,
) {
    BackHandler(onBack = onBack)
    var period by remember { mutableStateOf(ReceivingPeriod.Daily) }
    val title = when (kind) {
        ProfileStatsKind.Following -> copy.t(Copy.ProfileFollowing)
        ProfileStatsKind.Followers -> copy.t(Copy.ProfileFollowers)
        ProfileStatsKind.Receiving -> copy.t(Copy.ProfileReceiving)
    }
    Column(
        Modifier
            .fillMaxSize()
            .background(ProfileTokens.Bg)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(20), vertical = rdp(14)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier
                    .size(rdp(32))
                    .clip(CircleShape)
                    .background(ProfileTokens.Bg2)
                    .pressable(onClick = onBack),
                contentAlignment = Alignment.Center,
            ) { ProfileIco.Back(ProfileTokens.Text, rdp(18)) }
            Spacer(Modifier.width(rdp(12)))
            XaniText(title, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 17f)
        }
        Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Border))

        if (kind == ProfileStatsKind.Receiving) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(20), vertical = rdp(14)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                PeriodChip(Modifier.weight(1f), copy.t(Copy.ProfileDaily), period == ReceivingPeriod.Daily) { period = ReceivingPeriod.Daily }
                PeriodChip(Modifier.weight(1f), copy.t(Copy.ProfileWeekly), period == ReceivingPeriod.Weekly) { period = ReceivingPeriod.Weekly }
                PeriodChip(Modifier.weight(1f), copy.t(Copy.ProfileMonthly), period == ReceivingPeriod.Monthly) { period = ReceivingPeriod.Monthly }
            }
            Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Border))
        }

        Column(
            Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState()),
        ) {
            if (kind == ProfileStatsKind.Receiving) {
                val summary = when (period) {
                    ReceivingPeriod.Daily -> snapshot.receivingDaily
                    ReceivingPeriod.Weekly -> snapshot.receivingWeekly
                    ReceivingPeriod.Monthly -> snapshot.receivingMonthly
                }
                Row(
                    Modifier
                        .padding(rdp(20))
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(rdp(16)))
                        .border(rdp(1), Color(0x266D28D9), RoundedCornerShape(rdp(16)))
                        .background(ProfileTokens.ReceivingWash)
                        .padding(rdp(16)),
                ) {
                    SummaryCell("💎", summary.diamonds, copy.t(Copy.ProfileDiamonds))
                    SummaryCell("🪙", summary.coins, copy.t(Copy.ProfileCoins))
                    SummaryCell("🎁", summary.gifts, copy.t(Copy.ProfileGifts))
                }
                XaniText(
                    copy.t(Copy.ProfileTopSenders),
                    Type.LabelBold,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 13f,
                    modifier = Modifier.padding(horizontal = rdp(20)).padding(bottom = rdp(10)),
                )
                snapshot.people.take(5).forEachIndexed { i, person ->
                    SenderRow(person, i + 1, diamondOverride(period, person.diamonds))
                    if (i < 4) Box(Modifier.fillMaxWidth().padding(horizontal = rdp(20)).height(rdp(1)).background(ProfileTokens.Border))
                }
            } else {
                Column(Modifier.padding(horizontal = rdp(20), vertical = rdp(16))) {
                    snapshot.people.forEachIndexed { i, person ->
                        PeopleRow(copy, kind, person)
                        if (i < snapshot.people.lastIndex) {
                            Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Border))
                        }
                    }
                }
            }
            Spacer(Modifier.height(rdp(24)))
        }
    }
}

@Composable
private fun RowScope.SummaryCell(icon: String, value: String, label: String) {
    Column(
        Modifier.weight(1f),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(icon, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 20f)
        XaniText(value, Type.LabelBold, color = ProfileTokens.AccentDeep, fontSizeOverride = 16f)
        XaniText(label, Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
    }
}

@Composable
private fun PeriodChip(modifier: Modifier, label: String, on: Boolean, onClick: () -> Unit) {
    Box(
        modifier
            .height(rdp(32))
            .clip(RoundedCornerShape(rdp(16)))
            .border(rdp(1), if (on) ProfileTokens.AccentDeep else ProfileTokens.Border, RoundedCornerShape(rdp(16)))
            .background(if (on) Color(0x1A6D28D9) else ProfileTokens.Bg2)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (on) ProfileTokens.AccentDeep else ProfileTokens.Sub, fontSizeOverride = 12f)
    }
}

@Composable
private fun SenderRow(person: ProfilePerson, rank: Int, diamonds: String) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(20), vertical = rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(34))
                .clip(CircleShape)
                .background(ProfileTokens.Cta),
            contentAlignment = Alignment.Center,
        ) {
            XaniText("#$rank", Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
        }
        Spacer(Modifier.width(rdp(12)))
        Avatar(person)
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            XaniText(person.name, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
            XaniText(person.handle, Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            XaniText("💎", Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 13f)
            Spacer(Modifier.width(rdp(4)))
            XaniText(diamonds, Type.LabelBold, color = ProfileTokens.AccentDeep, fontSizeOverride = 14f)
        }
    }
}

@Composable
private fun PeopleRow(copy: Copy, kind: ProfileStatsKind, person: ProfilePerson) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(vertical = rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Avatar(person, rdp(46))
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            XaniText(person.name, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
            XaniText(
                if (person.mutual) "${person.handle} · ${copy.t(Copy.ProfileMutual)}" else person.handle,
                Type.Micro,
                color = ProfileTokens.Sub,
                fontSizeOverride = 11f,
            )
        }
        val label = when {
            kind == ProfileStatsKind.Following && person.mutual -> copy.t(Copy.ProfileUnfollow)
            kind == ProfileStatsKind.Following -> copy.t(Copy.ProfileFollowingBtn)
            person.mutual -> copy.t(Copy.ProfileFollowBack)
            else -> copy.t(Copy.ProfileFollow)
        }
        val muted = kind == ProfileStatsKind.Following && person.mutual
        Box(
            Modifier
                .clip(RoundedCornerShape(rdp(20)))
                .then(
                    if (muted) Modifier
                        .background(ProfileTokens.Bg2)
                        .border(rdp(1), ProfileTokens.BorderStrong, RoundedCornerShape(rdp(20)))
                    else Modifier.background(ProfileTokens.Cta),
                )
                .pressable(onClick = { })
                .padding(horizontal = rdp(16), vertical = rdp(7)),
        ) {
            XaniText(label, Type.LabelBold, color = if (muted) ProfileTokens.Text else Color.White, fontSizeOverride = 12f)
        }
    }
}

@Composable
private fun Avatar(person: ProfilePerson, size: Dp = rdp(40)) {
    Box(
        Modifier
            .size(size)
            .clip(CircleShape)
            .background(Brush.linearGradient(listOf(Color(person.tintA), Color(person.tintB)))),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(person.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
    }
}

private fun diamondOverride(period: ReceivingPeriod, base: String): String = when (period) {
    ReceivingPeriod.Daily -> base
    ReceivingPeriod.Weekly -> when (base) {
        "124" -> "840"
        "98" -> "612"
        "62" -> "388"
        "44" -> "210"
        else -> "78"
    }
    ReceivingPeriod.Monthly -> when (base) {
        "124" -> "3.2K"
        "98" -> "2.4K"
        "62" -> "1.5K"
        "44" -> "840"
        else -> "312"
    }
}
