package app.xani.feature.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import app.xani.core.net.MediaConfig
import app.xani.i18n.Copy
import app.xani.i18n.rememberCopy
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.BackIcon
import app.xani.ui.components.BirthdayPicker
import app.xani.ui.components.CircleIconButton
import app.xani.ui.components.CountedField
import app.xani.ui.components.HelpIcon
import app.xani.ui.components.LightField
import app.xani.ui.components.PasswordField
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.components.daysInMonth
import app.xani.ui.components.sanitizeUsername
import app.xani.ui.theme.Colors
import app.xani.ui.theme.LocalXaniColors
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import java.time.DateTimeException
import java.time.LocalDate
import java.time.Period

private const val MinimumAgeYears = 13
private const val FullNameMax = 30
private const val UsernameMax = 24
private const val UsernameMin = 2

/** Matches the server's password policy so the two cannot drift. */
private const val PasswordMin = 8

@Composable
fun SignUpScreen(
    appName: String,
    busy: Boolean,
    error: String,
    onBack: () -> Unit,
    onHelp: () -> Unit,
    onSubmit: (SignUpForm) -> Unit,
    onLogIn: () -> Unit = onBack,
) {
    CompositionLocalProvider(LocalXaniColors provides AuthLight.SheetColors) {
        SignUpBody(
            appName = appName,
            busy = busy,
            error = error,
            onBack = onBack,
            onHelp = onHelp,
            onSubmit = onSubmit,
            onLogIn = onLogIn,
        )
    }
}

@Composable
private fun SignUpBody(
    appName: String,
    busy: Boolean,
    error: String,
    onBack: () -> Unit,
    onHelp: () -> Unit,
    onSubmit: (SignUpForm) -> Unit,
    onLogIn: () -> Unit,
) {
    SystemBarIcons(lightBackground = true)
    val copy = rememberCopy()

    var fullName by rememberSaveable { mutableStateOf("") }
    var username by rememberSaveable { mutableStateOf("") }
    var email by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var revealed by remember { mutableStateOf(false) }

    val today = remember { LocalDate.now() }
    val defaultBirth = remember(today) { today.minusYears(18) }
    val minYear = today.year - 120
    val maxYear = today.year
    var month by rememberSaveable { mutableIntStateOf(defaultBirth.monthValue) }
    var day by rememberSaveable { mutableIntStateOf(defaultBirth.dayOfMonth) }
    var year by rememberSaveable { mutableIntStateOf(defaultBirth.year) }

    val age = remember(month, day, year, today) { ageYears(year, month, day, today) }
    val tooYoung = age != null && age < MinimumAgeYears
    val valid = fullName.trim().length >= 2 &&
        username.length >= UsernameMin &&
        isPlausibleEmail(email) &&
        password.length >= PasswordMin &&
        age != null && age >= MinimumAgeYears

    val formPad = Modifier
        .fillMaxWidth()
        .padding(horizontal = rdp(32))

    AuthScaffold(background = AuthLight.Page, glow = AuthLight.Sky) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(20), vertical = rdp(8)),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CircleIconButton(
                diameter = rdp(36),
                borderColor = AuthLight.Line,
                onClick = onBack,
                contentDescription = copy.t(Copy.AuthBack),
            ) {
                BackIcon(size = rdp(16), tint = AuthLight.Ink)
            }
            CircleIconButton(
                diameter = rdp(36),
                borderColor = AuthLight.Line,
                onClick = onHelp,
                contentDescription = copy.t(Copy.AuthHelp),
            ) {
                HelpIcon(size = rdp(16), tint = AuthLight.Sub)
            }
        }

        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.TopCenter) {
            AuthFireworks()
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(28)),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                XaniMark(size = rdp(84))
                Spacer(Modifier.height(rdp(16)))
                XaniText(
                    text = copy.t(Copy.AuthCreateAccount),
                    style = Type.H1,
                    color = AuthLight.Ink,
                    align = TextAlign.Center,
                )
            }
        }

        Spacer(Modifier.height(rdp(20)))

        Column(
            modifier = formPad,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(rdp(14)),
            ) {
                AuthFieldLabel(copy.t(Copy.AuthFullName))
                CountedField(
                    value = fullName,
                    onValueChange = { fullName = it },
                    placeholder = copy.t(Copy.AuthFullName),
                    maxChars = FullNameMax,
                    capitalization = KeyboardCapitalization.Words,
                    pill = true,
                )

                AuthFieldLabel(copy.t(Copy.AuthUsername))
                CountedField(
                    value = username,
                    onValueChange = { username = it },
                    placeholder = copy.t(Copy.AuthUsername),
                    maxChars = UsernameMax,
                    prefix = "@",
                    keyboardType = KeyboardType.Ascii,
                    sanitize = ::sanitizeUsername,
                    footnote = copy.t(Copy.AuthUsernameChangeDays, "n" to MediaConfig.usernameChangeDays.toString()),
                    pill = true,
                )

                AuthFieldLabel(copy.t(Copy.AuthEmail))
                LightField(
                    value = email,
                    onValueChange = { email = it.trim() },
                    placeholder = copy.t(Copy.AuthEmailHint),
                    keyboardType = KeyboardType.Email,
                    maxChars = 254,
                    pill = true,
                )

                AuthFieldLabel(copy.t(Copy.AuthSetPassword))
                PasswordField(
                    value = password,
                    onValueChange = { password = it },
                    placeholder = copy.t(Copy.AuthPasswordMin, "n" to PasswordMin.toString()),
                    revealed = revealed,
                    onToggleReveal = { revealed = !revealed },
                    showStrength = true,
                    imeAction = ImeAction.Done,
                    pill = true,
                )

                Column(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalAlignment = Alignment.Start,
                ) {
                    AuthFieldLabel(copy.t(Copy.AuthBirthday))
                    Spacer(Modifier.height(rdp(4)))
                    XaniText(
                        text = copy.t(Copy.AuthBirthdayPrivate),
                        style = Type.Caption,
                        color = AuthLight.Sub,
                    )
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
                        },
                        onDayChange = { day = it },
                        onYearChange = { next ->
                            year = next
                            day = day.coerceAtMost(daysInMonth(month, next))
                        },
                    )
                    if (tooYoung) {
                        Spacer(Modifier.height(rdp(8)))
                        XaniText(
                            text = copy.t(Copy.AuthTooYoung, "name" to appName),
                            style = Type.Micro,
                            color = Colors.Error,
                        )
                    }
                }
            }
        }

        Spacer(Modifier.height(rdp(20)))

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = rdp(32), end = rdp(32), bottom = rdp(28)),
            verticalArrangement = Arrangement.spacedBy(rdp(14)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            AuthMessageCard(text = error)

            AuthFillCta(
                text = copy.t(Copy.AuthContinue),
                fill = AuthLight.Purple,
                enabled = valid && !busy,
                loading = busy,
                onClick = {
                    onSubmit(
                        SignUpForm(
                            fullName = fullName,
                            username = username,
                            email = email,
                            password = password,
                        ),
                    )
                },
            )

            AuthSwitchRow(
                prompt = copy.t(Copy.AuthHaveAccount),
                action = copy.t(Copy.AuthSignIn),
                onClick = onLogIn,
            )
        }
    }
}

fun isPlausibleEmail(value: String): Boolean {
    val trimmed = value.trim()
    val at = trimmed.indexOf('@')
    if (at <= 0 || at != trimmed.lastIndexOf('@')) return false
    val domain = trimmed.substring(at + 1)
    val dot = domain.lastIndexOf('.')
    return dot > 0 && dot < domain.length - 1 && !trimmed.contains(' ')
}

/**
 * Age gate is evaluated client-side purely to keep the CTA honest; the server is
 * still the authority on eligibility at registration time. Invalid calendar
 * dates return null instead of throwing, so a partial wheel never crashes.
 */
fun ageYears(year: Int, month: Int, day: Int, today: LocalDate): Int? {
    val birth = try {
        LocalDate.of(year, month, day)
    } catch (_: DateTimeException) {
        return null
    }
    if (birth.isAfter(today)) return null
    return Period.between(birth, today).years
}
