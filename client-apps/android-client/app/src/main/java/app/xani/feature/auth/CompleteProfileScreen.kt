package app.xani.feature.auth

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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextAlign
import app.xani.core.net.AccountUser
import app.xani.feature.auth.help.CountryPickerSheet
import app.xani.feature.auth.help.DialCountries
import app.xani.feature.profile.AvatarPickerSheet
import app.xani.feature.profile.AvatarStore
import app.xani.feature.profile.MyAvatar
import app.xani.feature.profile.ProfileStore
import app.xani.i18n.Copy
import app.xani.i18n.rememberCopy
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.BirthdayPicker
import app.xani.ui.components.CameraIcon
import app.xani.ui.components.ChevronDownIcon
import app.xani.ui.components.CountedField
import app.xani.ui.components.LightField
import app.xani.ui.components.PasswordField
import app.xani.ui.components.TextLink
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.components.daysInMonth
import app.xani.ui.components.pressable
import app.xani.ui.components.sanitizeUsername
import app.xani.ui.theme.Colors
import app.xani.ui.theme.LocalXaniColors
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale

data class CompleteProfileForm(
    val fullName: String,
    val username: String,
    val birthday: String,
    val password: String,
    val confirmPassword: String,
    val gender: String = "",
    val country: String = "",
)

/**
 * Post-Google onboarding. completeSocialProfile accepts name, username,
 * birthday, password and country. Gender is sent afterwards through the
 * existing profile update.
 */
@Composable
fun CompleteProfileScreen(
    appName: String,
    user: AccountUser,
    busy: Boolean,
    error: String,
    onSignOut: () -> Unit,
    onSubmit: (CompleteProfileForm) -> Unit,
) {
    CompositionLocalProvider(LocalXaniColors provides AuthLight.SheetColors) {
        CompleteProfileBody(
            appName = appName,
            user = user,
            busy = busy,
            error = error,
            onSignOut = onSignOut,
            onSubmit = onSubmit,
        )
    }
}

@Composable
private fun CompleteProfileBody(
    appName: String,
    user: AccountUser,
    busy: Boolean,
    error: String,
    onSignOut: () -> Unit,
    onSubmit: (CompleteProfileForm) -> Unit,
) {
    SystemBarIcons(lightBackground = true)
    val copy = rememberCopy()
    val context = LocalContext.current

    val now = remember { LocalDate.now() }
    val maxYear = now.year - 13
    val minYear = now.year - 100
    val seed = remember(user.birthday) { parseBirthday(user.birthday) ?: LocalDate.of(maxYear, 1, 1) }

    var fullName by rememberSaveable(user.id) { mutableStateOf(user.fullName) }
    var username by rememberSaveable(user.id) { mutableStateOf(user.username) }
    var month by rememberSaveable(user.id) { mutableIntStateOf(seed.monthValue) }
    var day by rememberSaveable(user.id) { mutableIntStateOf(seed.dayOfMonth) }
    var year by rememberSaveable(user.id) { mutableIntStateOf(seed.year.coerceIn(minYear, maxYear)) }
    var birthdayOpen by rememberSaveable { mutableStateOf(false) }
    var birthdayPicked by rememberSaveable(user.id) { mutableStateOf(user.birthday.isNotBlank()) }
    var man by rememberSaveable(user.id) { mutableStateOf(true) }
    var password by rememberSaveable { mutableStateOf("") }
    var confirm by rememberSaveable { mutableStateOf("") }
    var revealed by rememberSaveable { mutableStateOf(false) }
    var photoSheet by rememberSaveable { mutableStateOf(false) }
    var pickingCountry by rememberSaveable { mutableStateOf(false) }

    BackHandler(enabled = !busy && !photoSheet && !pickingCountry) { onSignOut() }

    val avatar by AvatarStore.state.collectAsState()
    val snapshot by ProfileStore.state.collectAsState()
    val hasPhoto = avatar.preview != null || snapshot.avatarUrl.isNotEmpty()
    val suggested = remember(context) { DialCountries.suggested(context) }
    var countryIso by rememberSaveable(user.id) { mutableStateOf(suggested.iso) }
    val country = remember(countryIso, suggested) {
        DialCountries.all.firstOrNull { it.iso.equals(countryIso, ignoreCase = true) } ?: suggested
    }

    val age = remember(year, month, day, now) { ageYears(year, month, day, now) }
    val tooYoung = age != null && age < 13
    val valid = fullName.trim().length >= 2 &&
        username.trim().length >= 3 &&
        password.length >= 8 &&
        password == confirm &&
        birthdayPicked &&
        age != null &&
        age >= 13

    val formPad = Modifier
        .fillMaxWidth()
        .padding(horizontal = rdp(24))
    val dateLabel = remember(year, month, day) {
        runCatching {
            LocalDate.of(year, month, day).format(DateTimeFormatter.ofPattern("d MMM yyyy", Locale.getDefault()))
        }.getOrDefault("")
    }

    Box(Modifier.fillMaxSize()) {
        AuthScaffold(background = AuthLight.Page) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = rdp(24), end = rdp(24), top = rdp(8), bottom = rdp(4)),
                horizontalArrangement = Arrangement.End,
            ) {
                TextLink(
                    text = copy.t(Copy.AuthSignOut),
                    onClick = { if (!busy) onSignOut() },
                    color = AuthLight.Sub,
                )
            }

            Column(
                modifier = formPad,
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                ProfileMark(
                    hasPhoto = hasPhoto,
                    name = fullName.ifBlank { username },
                    onPick = { photoSheet = true },
                )
                Spacer(Modifier.height(rdp(10)))
                XaniText(
                    text = copy.t(Copy.AuthUploadPhoto),
                    style = Type.LabelStrong,
                    color = AuthLight.Ink,
                    align = TextAlign.Center,
                )
                val photoHint = when {
                    avatar.uploading -> copy.t(Copy.AuthPhotoUploading)
                    avatar.error.isNotEmpty() -> avatar.error
                    else -> ""
                }
                if (photoHint.isNotEmpty()) {
                    Spacer(Modifier.height(rdp(6)))
                    XaniText(
                        photoHint,
                        Type.Caption,
                        color = if (avatar.error.isEmpty()) AuthLight.Teal else Colors.Error,
                        align = TextAlign.Center,
                    )
                }
            }

            Spacer(Modifier.height(rdp(22)))

            Column(
                modifier = formPad,
                horizontalAlignment = Alignment.Start,
                verticalArrangement = Arrangement.spacedBy(rdp(16)),
            ) {
                Column {
                    AuthFieldLabel(copy.t(Copy.AuthFullName))
                    Spacer(Modifier.height(rdp(8)))
                    LightField(
                        value = fullName,
                        onValueChange = { fullName = it },
                        placeholder = copy.t(Copy.AuthFullName),
                        maxChars = 30,
                        capitalization = KeyboardCapitalization.Words,
                        imeAction = ImeAction.Next,
                        pill = true,
                    )
                }

                Column {
                    AuthFieldLabel(copy.t(Copy.AuthUsername))
                    Spacer(Modifier.height(rdp(8)))
                    CountedField(
                        value = username,
                        onValueChange = { username = sanitizeUsername(it) },
                        placeholder = copy.t(Copy.AuthUsername),
                        maxChars = 30,
                        sanitize = ::sanitizeUsername,
                        imeAction = ImeAction.Next,
                        pill = true,
                    )
                }

                Column {
                    AuthFieldLabel(copy.t(Copy.AuthMenOrWomen))
                    Spacer(Modifier.height(rdp(8)))
                    GenderToggle(
                        man = man,
                        manLabel = copy.t(Copy.AuthMan),
                        womanLabel = copy.t(Copy.AuthWoman),
                        onMan = { man = true },
                        onWoman = { man = false },
                    )
                }

                Column {
                    AuthFieldLabel(copy.t(Copy.AuthBirthday))
                    Spacer(Modifier.height(rdp(8)))
                    BirthdayPill(
                        label = if (birthdayPicked) dateLabel else copy.t(Copy.AuthPickBirthday),
                        muted = !birthdayPicked,
                        onClick = { birthdayOpen = !birthdayOpen },
                    )
                    if (birthdayOpen) {
                        Spacer(Modifier.height(rdp(10)))
                        BirthdayPicker(
                            month = month,
                            day = day,
                            year = year,
                            minYear = minYear,
                            maxYear = maxYear,
                            onMonthChange = { next ->
                                month = next
                                day = day.coerceAtMost(daysInMonth(next, year))
                                birthdayPicked = true
                            },
                            onDayChange = {
                                day = it
                                birthdayPicked = true
                            },
                            onYearChange = { next ->
                                year = next
                                day = day.coerceAtMost(daysInMonth(month, next))
                                birthdayPicked = true
                            },
                        )
                    }
                    if (tooYoung) {
                        Spacer(Modifier.height(rdp(8)))
                        XaniText(
                            copy.t(Copy.AuthTooYoung, "name" to appName),
                            Type.Micro,
                            color = Colors.Error,
                        )
                    }
                }

                Column {
                    AuthFieldLabel(copy.t(Copy.AuthSetPassword))
                    Spacer(Modifier.height(rdp(8)))
                    PasswordField(
                        value = password,
                        onValueChange = { password = it },
                        placeholder = copy.t(Copy.AuthPasswordHint),
                        revealed = revealed,
                        onToggleReveal = { revealed = !revealed },
                        imeAction = ImeAction.Next,
                        pill = true,
                    )
                    Spacer(Modifier.height(rdp(8)))
                    XaniText(
                        text = copy.t(Copy.AuthPasswordRule),
                        style = Type.Micro,
                        color = AuthLight.Warn,
                    )
                    Spacer(Modifier.height(rdp(10)))
                    PasswordField(
                        value = confirm,
                        onValueChange = { confirm = it },
                        placeholder = copy.t(Copy.AuthConfirmPassword),
                        revealed = revealed,
                        onToggleReveal = { revealed = !revealed },
                        showStrength = false,
                        imeAction = ImeAction.Done,
                        pill = true,
                    )
                    if (password.isNotEmpty() && confirm.isNotEmpty() && password != confirm) {
                        Spacer(Modifier.height(rdp(8)))
                        XaniText(copy.t(Copy.AuthPasswordMismatch), Type.Caption, color = Colors.Error)
                    }
                }

                Column {
                    AuthFieldLabel(copy.t(Copy.AuthSelectCountry))
                    Spacer(Modifier.height(rdp(8)))
                    CountryDisplay(
                        iso = country.iso,
                        name = country.name,
                        dial = country.label,
                        onClick = { pickingCountry = true },
                    )
                }
            }

            Spacer(Modifier.height(rdp(20)))

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = rdp(24), end = rdp(24), bottom = rdp(36)),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                AuthMessageCard(text = error)
                if (error.isNotEmpty()) Spacer(Modifier.height(rdp(10)))

                AuthFillCta(
                    text = copy.t(Copy.AuthContinue),
                    fill = AuthLight.Purple,
                    enabled = valid && !busy,
                    loading = busy,
                    onClick = {
                        onSubmit(
                            CompleteProfileForm(
                                fullName = fullName.trim(),
                                username = username.trim(),
                                birthday = "%04d-%02d-%02d".format(year, month, day),
                                password = password,
                                confirmPassword = confirm,
                                gender = if (man) "male" else "female",
                                country = country.iso,
                            ),
                        )
                    },
                )
            }
        }

        if (photoSheet) {
            AvatarPickerSheet(copy = copy, onClose = { photoSheet = false })
        }
        if (pickingCountry) {
            CountryPickerSheet(
                selectedIso = country.iso,
                onSelect = { next ->
                    countryIso = next.iso
                    pickingCountry = false
                },
                onClose = { pickingCountry = false },
            )
        }
    }
}

@Composable
private fun GenderToggle(
    man: Boolean,
    manLabel: String,
    womanLabel: String,
    onMan: () -> Unit,
    onWoman: () -> Unit,
) {
    val shape = RoundedCornerShape(rdp(28))
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(rdp(48))
            .clip(shape)
            .background(AuthLight.Field),
    ) {
        GenderSlice(
            label = "♂  $manLabel",
            selected = man,
            onClick = onMan,
            modifier = Modifier.weight(1f),
        )
        GenderSlice(
            label = "♀  $womanLabel",
            selected = !man,
            onClick = onWoman,
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
private fun GenderSlice(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val shape = RoundedCornerShape(rdp(28))
        Box(
            modifier = modifier
                .height(rdp(48))
                .then(
                    if (selected) Modifier.clip(shape).background(AuthLight.Purple) else Modifier,
                )
                .pressable(onClick = onClick),
            contentAlignment = Alignment.Center,
        ) {
        XaniText(
            text = label,
            style = Type.LabelStrong,
            color = if (selected) Color.White else AuthLight.Sub,
        )
    }
}

@Composable
private fun BirthdayPill(label: String, muted: Boolean, onClick: () -> Unit) {
    val shape = RoundedCornerShape(rdp(18))
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(rdp(52))
            .clip(shape)
            .background(AuthLight.Field)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(16)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText(
            text = label,
            style = Type.Body,
            color = if (muted) AuthLight.Mute else AuthLight.Ink,
            modifier = Modifier.weight(1f),
            maxLines = 1,
        )
        ChevronDownIcon(size = rdp(14), tint = AuthLight.Sub)
    }
}

@Composable
private fun CountryDisplay(iso: String, name: String, dial: String, onClick: () -> Unit) {
    val shape = RoundedCornerShape(rdp(18))
    val flag = remember(iso) { isoFlag(iso) }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(rdp(52))
            .clip(shape)
            .background(AuthLight.Field)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(16)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(10)),
    ) {
        if (flag.isNotEmpty()) {
            XaniText(text = flag, style = Type.Body, color = AuthLight.Ink)
        }
        XaniText(
            text = "$name  ($iso)  $dial",
            style = Type.Body,
            color = AuthLight.Ink,
            maxLines = 1,
            modifier = Modifier.weight(1f),
        )
        ChevronDownIcon(size = rdp(14), tint = AuthLight.Sub)
    }
}

@Composable
private fun ProfileMark(
    hasPhoto: Boolean,
    name: String,
    onPick: () -> Unit,
) {
    val plate = rdp(88)
    val badge = rdp(26)
    val pad = rdp(8)
    Box(
        modifier = Modifier
            .size(plate + pad * 2)
            .pressable(onClick = onPick),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .size(plate)
                .clip(CircleShape)
                .then(if (hasPhoto) Modifier else Modifier.background(AuthLight.Field)),
            contentAlignment = Alignment.Center,
        ) {
            if (hasPhoto) {
                MyAvatar(size = plate, name = name)
            } else {
                XaniMark(size = rdp(52))
            }
        }
        Box(
            Modifier
                .align(Alignment.BottomEnd)
                .padding(end = rdp(2), bottom = rdp(2))
                .size(badge)
                .clip(CircleShape)
                .background(AuthLight.Purple)
                .border(rdp(1.5f), Color.White, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            CameraIcon(size = rdp(13), tint = Color.White)
        }
    }
}

private fun parseBirthday(raw: String): LocalDate? =
    runCatching { LocalDate.parse(raw.trim()) }.getOrNull()

private fun isoFlag(iso: String): String {
    val code = iso.trim().uppercase(Locale.US)
    if (code.length != 2) return ""
    val a = code[0]
    val b = code[1]
    if (a !in 'A'..'Z' || b !in 'A'..'Z') return ""
    return String(intArrayOf(0x1F1E6 + (a - 'A'), 0x1F1E6 + (b - 'A')), 0, 2)
}
