package app.xani.feature.team

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.net.TeamMemberDetail
import app.xani.core.net.TeamMemberRow
import app.xani.core.net.TeamOverview
import app.xani.core.net.TeamRoleTotal
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileIco
import app.xani.feature.profile.ProfileTokens
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch
import java.text.NumberFormat
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/**
 * Management: role cards with people + sent/received, then the people in
 * that role, then one person's day-by-day sending. Period chips apply at
 * every level. Commission is a different screen and is not opened from here.
 */
@Composable
internal fun TeamScreen(copy: Copy, onBack: () -> Unit) {
    var period by rememberSaveable { mutableStateOf("today") }
    var role by remember { mutableStateOf<TeamRoleTotal?>(null) }
    var memberId by remember { mutableStateOf(0L) }
    var memberTitle by remember { mutableStateOf("") }

    BackHandler {
        when {
            memberId != 0L -> memberId = 0L
            role != null -> role = null
            else -> onBack()
        }
    }

    Box(Modifier.fillMaxSize().background(ProfileTokens.Bg)) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            val title = when {
                memberId != 0L -> memberTitle
                role != null -> role!!.roleTitle.ifBlank { copy.t(Copy.TeamAll) }
                else -> copy.t(Copy.TeamTitle)
            }
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(20), vertical = rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(rdp(32)).clip(CircleShape).background(ProfileTokens.Bg2).pressable(onClick = {
                        when {
                            memberId != 0L -> memberId = 0L
                            role != null -> role = null
                            else -> onBack()
                        }
                    }),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(ProfileTokens.Text, rdp(18)) }
                Spacer(Modifier.width(rdp(12)))
                XaniText(
                    title,
                    Type.H2,
                    color = ProfileTokens.Text,
                    fontSizeOverride = 18f,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
            }

            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())
                    .padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                listOf(
                    "today" to Copy.TeamToday,
                    "week" to Copy.TeamWeek,
                    "month" to Copy.TeamMonth,
                ).forEach { (id, key) ->
                    TeamChip(copy.t(key), period == id) { period = id }
                }
            }

            when {
                memberId != 0L -> TeamMemberPane(copy, memberId, period)
                role != null -> TeamMembersPane(
                    copy = copy,
                    roleId = role!!.roleId,
                    period = period,
                    onOpen = { row ->
                        memberId = row.membershipId
                        memberTitle = row.displayName
                    },
                )
                else -> TeamHomePane(
                    copy = copy,
                    period = period,
                    onOpenRole = { role = it },
                    onOpenAll = {
                        role = TeamRoleTotal(0, copy.t(Copy.TeamAll), "", "", 0L, 0L, 0L)
                    },
                )
            }
        }
    }
}

@Composable
private fun TeamHomePane(
    copy: Copy,
    period: String,
    onOpenRole: (TeamRoleTotal) -> Unit,
    onOpenAll: () -> Unit,
) {
    var me by remember { mutableStateOf<TeamOverview?>(null) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var key by remember { mutableIntStateOf(0) }

    LaunchedEffect(period, key) {
        loading = true
        val r = Xani.team.overview(period)
        val got = r.value
        if (got != null) {
            me = got
            error = ""
        } else if (me == null) {
            error = r.message.ifBlank { copy.t(Copy.TeamLoadFailed) }
        }
        loading = false
    }

    when {
        loading && me == null -> TeamLoading()
        error.isNotEmpty() && me == null -> TeamFailed(copy, error) { key++ }
        me != null && !me!!.eligible && me!!.roles.isEmpty() && me!!.people == 0L ->
            TeamBanner(copy.t(Copy.TeamEmpty))
        else -> {
            val page = me!!
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
                item(key = "hint") {
                    XaniText(
                        copy.t(Copy.TeamHint),
                        Type.Caption,
                        color = ProfileTokens.Sub,
                        fontSizeOverride = 12f,
                        modifier = Modifier.padding(horizontal = rdp(20)).padding(bottom = rdp(8)),
                    )
                }
                if (page.people > 0L || page.roles.isNotEmpty()) {
                    item(key = "all") {
                        TeamRoleCard(
                            title = copy.t(Copy.TeamAll),
                            people = copy.t(Copy.TeamPeople, "n" to fmtNum(page.people)),
                            sent = fmtNum(page.sentCoins),
                            received = fmtNum(page.receivedDiamonds),
                            copy = copy,
                            onClick = onOpenAll,
                        )
                        Spacer(Modifier.height(rdp(8)))
                    }
                } else {
                    item(key = "empty") { TeamBanner(copy.t(Copy.TeamEmpty)) }
                }
                itemsIndexed(page.roles, key = { _, r -> r.roleId }) { _, r ->
                    TeamRoleCard(
                        title = r.roleTitle.ifBlank { r.roleSlug },
                        people = copy.t(Copy.TeamPeople, "n" to fmtNum(r.people)),
                        sent = fmtNum(r.sentCoins),
                        received = fmtNum(r.receivedDiamonds),
                        copy = copy,
                        onClick = { onOpenRole(r) },
                    )
                    Spacer(Modifier.height(rdp(8)))
                }
                if (loading) item(key = "spin") { TeamLoading() }
            }
        }
    }
}

@Composable
private fun TeamMembersPane(
    copy: Copy,
    roleId: Int,
    period: String,
    onOpen: (TeamMemberRow) -> Unit,
) {
    val members = remember(roleId) { mutableStateListOf<TeamMemberRow>() }
    var next by remember { mutableStateOf("") }
    var loading by remember { mutableStateOf(true) }
    var loadingMore by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    var key by remember { mutableIntStateOf(0) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(roleId, period, key) {
        loading = true
        members.clear()
        next = ""
        val r = Xani.team.members(roleId, period)
        val got = r.value
        if (got != null) {
            members.addAll(got.items)
            next = got.next
            error = ""
        } else {
            error = r.message.ifBlank { copy.t(Copy.TeamLoadFailed) }
        }
        loading = false
    }

    fun more() {
        if (loadingMore || next.isEmpty()) return
        loadingMore = true
        val cursor = next
        scope.launch {
            val r = Xani.team.members(roleId, period, cursor)
            val got = r.value
            if (got != null) {
                val seen = members.mapTo(HashSet()) { it.membershipId }
                members.addAll(got.items.filter { seen.add(it.membershipId) })
                next = got.next
            }
            loadingMore = false
        }
    }

    when {
        loading && members.isEmpty() -> TeamLoading()
        error.isNotEmpty() && members.isEmpty() -> TeamFailed(copy, error) { key++ }
        members.isEmpty() -> TeamBanner(copy.t(Copy.TeamMemberEmpty))
        else -> LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
            itemsIndexed(members, key = { _, m -> m.membershipId }) { i, m ->
                TeamPersonRow(copy, m, showRole = roleId == 0, onClick = { onOpen(m) })
                if (i == members.lastIndex && next.isNotEmpty() && !loadingMore) {
                    LaunchedEffect(m.membershipId) { more() }
                }
            }
            if (loadingMore) item(key = "more") { TeamLoading() }
        }
    }
}

@Composable
private fun TeamMemberPane(copy: Copy, membershipId: Long, period: String) {
    var detail by remember { mutableStateOf<TeamMemberDetail?>(null) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var key by remember { mutableIntStateOf(0) }

    LaunchedEffect(membershipId, period, key) {
        loading = true
        val r = Xani.team.member(membershipId, period)
        val got = r.value
        if (got != null) {
            detail = got
            error = ""
        } else if (detail == null) {
            error = r.message.ifBlank { copy.t(Copy.TeamLoadFailed) }
        }
        loading = false
    }

    when {
        loading && detail == null -> TeamLoading()
        error.isNotEmpty() && detail == null -> TeamFailed(copy, error) { key++ }
        detail != null -> {
            val d = detail!!
            val m = d.member
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
                item(key = "head") {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(8)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        PersonAvatar(m.userId, m.displayName, m.avatarUrl, rdp(48))
                        Spacer(Modifier.width(rdp(12)))
                        Column(Modifier.weight(1f)) {
                            XaniText(m.displayName, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f)
                            XaniText(
                                m.roleTitle + if (m.username.isNotBlank()) " · @${m.username}" else "",
                                Type.Caption,
                                color = ProfileTokens.Sub,
                                fontSizeOverride = 12f,
                            )
                        }
                    }
                }
                item(key = "tot") {
                    Column(
                        Modifier.padding(horizontal = rdp(16)).fillMaxWidth()
                            .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(16)),
                    ) {
                        TeamStat(copy.t(Copy.TeamSent), fmtNum(d.sentCoins))
                        TeamStat(copy.t(Copy.TeamReceived), fmtNum(d.receivedDiamonds))
                    }
                    Spacer(Modifier.height(rdp(8)))
                }
                if (d.days.isEmpty()) {
                    item(key = "empty") { TeamBanner(copy.t(Copy.TeamNoDays)) }
                } else {
                    itemsIndexed(d.days, key = { _, day -> day.day }) { _, day ->
                        Column(
                            Modifier.padding(horizontal = rdp(16), vertical = rdp(4))
                                .fillMaxWidth().clip(RoundedCornerShape(rdp(14)))
                                .background(ProfileTokens.Bg2).padding(rdp(14)),
                        ) {
                            XaniText(fmtDay(day.day), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                            Spacer(Modifier.height(rdp(6)))
                            TeamStat(copy.t(Copy.TeamSent), fmtNum(day.sentCoins))
                            TeamStat(copy.t(Copy.TeamReceived), fmtNum(day.receivedDiamonds))
                        }
                    }
                }
                if (loading) item(key = "spin") { TeamLoading() }
            }
        }
    }
}

@Composable
private fun TeamRoleCard(
    title: String,
    people: String,
    sent: String,
    received: String,
    copy: Copy,
    onClick: (() -> Unit)?,
) {
    var mod = Modifier
        .padding(horizontal = rdp(16))
        .fillMaxWidth()
        .clip(RoundedCornerShape(rdp(16)))
        .background(ProfileTokens.Bg2)
    if (onClick != null) mod = mod.pressable(onClick = onClick)
    Column(mod.padding(rdp(16))) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            XaniText(title, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f, modifier = Modifier.weight(1f))
            if (onClick != null) ProfileIco.Chevron(Color(0xFFCCCCCC), rdp(15))
        }
        Spacer(Modifier.height(rdp(4)))
        XaniText(people, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
        Spacer(Modifier.height(rdp(10)))
        TeamStat(copy.t(Copy.TeamSent), sent)
        TeamStat(copy.t(Copy.TeamReceived), received)
    }
}

@Composable
private fun TeamPersonRow(copy: Copy, m: TeamMemberRow, showRole: Boolean, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().pressable(onClick = onClick).padding(horizontal = rdp(16), vertical = rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        PersonAvatar(m.userId, m.displayName, m.avatarUrl, rdp(44))
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            XaniText(m.displayName, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, maxLines = 1)
            XaniText(
                buildString {
                    if (showRole && m.roleTitle.isNotBlank()) append(m.roleTitle)
                    if (isNotEmpty()) append(" · ")
                    append(copy.t(Copy.TeamSent))
                    append(" ")
                    append(fmtNum(m.sentCoins))
                    append(" · ")
                    append(copy.t(Copy.TeamReceived))
                    append(" ")
                    append(fmtNum(m.receivedDiamonds))
                },
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 12f,
                maxLines = 2,
            )
        }
        ProfileIco.Chevron(Color(0xFFCCCCCC), rdp(15))
    }
}

@Composable
private fun TeamStat(label: String, value: String) {
    Row(Modifier.fillMaxWidth().padding(vertical = rdp(2)), verticalAlignment = Alignment.CenterVertically) {
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.weight(1f))
        XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
    }
}

@Composable
private fun TeamChip(label: String, active: Boolean, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(rdp(12)))
            .background(if (active) ProfileTokens.Text else ProfileTokens.Bg2)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(9)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (active) Color.White else ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
    }
}

@Composable
private fun TeamLoading() {
    Box(Modifier.fillMaxWidth().padding(rdp(24)), contentAlignment = Alignment.Center) {
        Spinner(rdp(20), ProfileTokens.Accent)
    }
}

@Composable
private fun TeamFailed(copy: Copy, text: String, retry: () -> Unit) {
    Column(Modifier.fillMaxWidth().padding(rdp(24)), horizontalAlignment = Alignment.CenterHorizontally) {
        XaniText(text, Type.Label, color = ProfileTokens.Text, fontSizeOverride = 14f)
        XaniText(
            copy.t(Copy.NotifyRetry),
            Type.LabelBold,
            color = ProfileTokens.Accent,
            fontSizeOverride = 14f,
            modifier = Modifier.padding(top = rdp(10)).pressable(onClick = retry),
        )
    }
}

@Composable
private fun TeamBanner(text: String) {
    Box(
        Modifier.fillMaxWidth().padding(horizontal = rdp(16)).padding(bottom = rdp(8))
            .clip(RoundedCornerShape(rdp(12)))
            .background(ProfileTokens.AccentSoft)
            .padding(rdp(12)),
    ) {
        XaniText(text, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f)
    }
}

private val teamNum: NumberFormat = NumberFormat.getIntegerInstance()

private fun fmtNum(n: Long): String = teamNum.format(n)

private fun fmtDay(day: String): String =
    runCatching { LocalDate.parse(day).format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM)) }
        .getOrDefault(day)
