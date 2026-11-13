package app.xani.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import app.xani.ui.components.BackIcon
import app.xani.ui.components.CircleIconButton
import app.xani.ui.components.XaniText
import app.xani.ui.system.systemContentInsets
import app.xani.ui.theme.Colors
import app.xani.ui.theme.Dark
import app.xani.ui.theme.LocalXaniColors
import app.xani.ui.theme.MatchWindowTo
import app.xani.ui.theme.NightColors
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

private const val Company = "Wave Games"
private const val CompanyFull = "Wave Games (wavegames.online) and WaveTech"
private const val LastUpdated = "23 October 2026"
private const val GraceHours = 48
private const val ReportPath = "Settings → Help Centre → Report a problem"

private data class PolicySection(val title: String, val parts: List<PolicyPart>)

private sealed class PolicyPart {
    data class P(val text: String) : PolicyPart()
    data class H(val text: String) : PolicyPart()
    data class Ul(val items: List<String>) : PolicyPart()
    data class Ol(val items: List<String>) : PolicyPart()
}

@Composable
fun AuthPrivacyPolicyScreen(
    appName: String,
    onBack: () -> Unit,
) {
    CompositionLocalProvider(LocalXaniColors provides NightColors) {
        AuthPrivacyPolicyBody(appName = appName, onBack = onBack)
    }
}

@Composable
private fun AuthPrivacyPolicyBody(
    appName: String,
    onBack: () -> Unit,
) {
    SystemBarIcons(lightBackground = false)
    MatchWindowTo(Dark.Background)
    BackHandler(onBack = onBack)

    val sections = remember(appName) { privacyPolicySections(appName) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Dark.Background)
            .systemContentInsets(),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(16), vertical = rdp(10)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CircleIconButton(
                diameter = rdp(36),
                borderColor = Dark.Faint,
                onClick = onBack,
                contentDescription = "Back",
            ) {
                BackIcon(size = rdp(16), tint = Dark.Foreground)
            }
            Spacer(Modifier.padding(start = rdp(10)))
            XaniText(
                text = "Privacy Policy",
                style = Type.LabelStrong,
                color = Dark.Foreground,
                maxLines = 1,
            )
        }

        LazyColumn(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
            contentPadding = PaddingValues(
                start = rdp(24),
                end = rdp(24),
                top = rdp(8),
                bottom = rdp(40),
            ),
        ) {
            item {
                XaniText(text = appName, style = Type.Caption, color = Dark.Gold)
                Spacer(Modifier.height(rdp(4)))
                XaniText(text = "Privacy Policy", style = Type.H2, color = Dark.Foreground)
                Spacer(Modifier.height(rdp(6)))
                XaniText(text = "Last updated: $LastUpdated", style = Type.Caption, color = Dark.MutedFg)
                Spacer(Modifier.height(rdp(20)))
                XaniText(text = "Contents", style = Type.LabelStrong, color = Dark.Foreground)
                Spacer(Modifier.height(rdp(8)))
            }
            itemsIndexed(sections, key = { index, _ -> index }) { index, section ->
                XaniText(
                    text = "${index + 1}. ${section.title}",
                    style = Type.Caption,
                    color = Dark.MutedFg,
                    modifier = Modifier.padding(bottom = rdp(4)),
                )
            }
            itemsIndexed(sections, key = { index, _ -> "body-$index" }) { index, section ->
                Spacer(Modifier.height(rdp(22)))
                XaniText(
                    text = "${index + 1}. ${section.title}",
                    style = Type.LabelStrong,
                    color = Dark.Gold,
                )
                Spacer(Modifier.height(rdp(8)))
                section.parts.forEach { part ->
                    when (part) {
                        is PolicyPart.H -> {
                            Spacer(Modifier.height(rdp(10)))
                            XaniText(text = part.text, style = Type.LabelStrong, color = Dark.Foreground)
                            Spacer(Modifier.height(rdp(6)))
                        }
                        is PolicyPart.P -> {
                            XaniText(text = part.text, style = Type.Caption, color = Colors.TextSoft)
                            Spacer(Modifier.height(rdp(8)))
                        }
                        is PolicyPart.Ul -> {
                            part.items.forEach { item ->
                                PolicyLine(prefix = "•", text = item)
                            }
                            Spacer(Modifier.height(rdp(6)))
                        }
                        is PolicyPart.Ol -> {
                            part.items.forEachIndexed { n, item ->
                                PolicyLine(prefix = "${n + 1}.", text = item)
                            }
                            Spacer(Modifier.height(rdp(6)))
                        }
                    }
                }
            }
            item {
                Spacer(Modifier.height(rdp(24)))
                XaniText(
                    text = "© $Company. $appName is a product of $CompanyFull.",
                    style = Type.Micro,
                    color = Dark.MutedFg,
                )
            }
        }
    }
}

@Composable
private fun PolicyLine(prefix: String, text: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(bottom = rdp(6)),
        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
    ) {
        XaniText(text = prefix, style = Type.Caption, color = Dark.Gold)
        XaniText(
            text = text,
            style = Type.Caption,
            color = Colors.TextSoft,
            modifier = Modifier.weight(1f),
        )
    }
}

private fun privacyPolicySections(app: String): List<PolicySection> {
    val hours = GraceHours.toString()
    return listOf(
        PolicySection(
            "Who we are",
            listOf(
                PolicyPart.P(
                    "$app is a social platform where people create and share videos and posts, go live, chat one-to-one and in groups, make audio and video calls, make friends, and earn from their content. $app is a product of $CompanyFull (together, “$Company”, “we”, “us” or “our”).",
                ),
                PolicyPart.P(
                    "This Privacy Policy explains what information we collect, why we collect it, how we protect it, who can see it, the rules that keep the community safe, and the choices and rights you have. It applies to the $app apps, website and related services (together, the “Service”). By using the Service you agree to this policy.",
                ),
            ),
        ),
        PolicySection(
            "The short version",
            listOf(
                PolicyPart.Ul(
                    listOf(
                        "$app is not for anyone under 13. Dating, romance and other adult interactions are only for people aged 18 and over.",
                        "We have zero tolerance for child sexual abuse material, pornography and sexual exploitation. It is removed immediately and the account is suspended.",
                        "We do not sell your personal information, and we do not share it with third parties for their own advertising or marketing.",
                        "Your private messages and calls are only for the people in that conversation. They are encrypted in transit and protected on our servers by strict access controls.",
                        "You decide what is public. Live streams, public posts and your public profile can be seen by others; your private chats cannot.",
                        "You can report and block anyone, at any time, and reports are confidential.",
                        "You can delete your account in the app. You have $hours hours to change your mind; after that your account is permanently closed.",
                        "Earnings, coins and gifts are recorded in a secure ledger so your balance is always accurate and protected.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "Data safety at a glance",
            listOf(
                PolicyPart.Ul(
                    listOf(
                        "Data sold: none.",
                        "Data shared for advertising: none.",
                        "Data shared with others: only with the people you choose to talk to or broadcast to, service providers working for us, and authorities where the law requires (see “When we share information”).",
                        "Encryption: all data is encrypted in transit between your device and our servers.",
                        "Your control: you can delete your content at any time and delete your account from the app.",
                        "Optional data: contacts, camera, microphone and identity verification are only used when you choose to turn them on.",
                        "Children: we do not knowingly collect data from anyone under 13, and we close those accounts when we find them.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "Information we collect",
            listOf(
                PolicyPart.H("Information you give us"),
                PolicyPart.Ul(
                    listOf(
                        "Account details: your name, username, email address or phone number, password (stored only in a securely hashed form), country, date of birth or age confirmation, and profile photo.",
                        "Profile and content: bio, posts, photos, videos, stories, comments, captions, stickers, likes, and anything you broadcast in a live stream (audio, video, chat and gifts).",
                        "Messages and calls: the messages, photos, videos, voice notes and files you send in one-to-one and group chats, and the fact that a call took place (who, when, and how long). We do not record the audio or video of your calls.",
                        "Contacts (optional): if you turn on “Find friends”, the phone numbers in your address book are used to show you people you already know on $app. This is off unless you enable it, and you can turn it off at any time.",
                        "Monetization and payments: your coin purchases, gifts sent and received, diamonds or earnings, withdrawal requests, and the payout details you provide (for example a bank account or mobile wallet). Card details are handled by the payment provider, not stored by us.",
                        "Identity verification (where offered): to become a host, agent or other verified role, or to protect a payout, we may ask you to verify your identity, which can include a face check. We only do this with your consent, use it only to verify you and prevent fraud and duplicate accounts, and never use it for advertising.",
                        "Reports and support: what you send us when you contact support, report a problem, or report another user or piece of content, including any screenshots or links you attach.",
                    ),
                ),
                PolicyPart.H("Information collected automatically"),
                PolicyPart.Ul(
                    listOf(
                        "Device and app information: device model, operating system, app version, language, and a device identifier we use to keep your account secure, to limit how many accounts can be used on one device, and to stop banned users from coming back.",
                        "Log and network information: IP address, approximate location derived from it (country or city level), connection type, and crash and performance data.",
                        "Usage information: what you watch, like, follow, share and search for, and how long you watch, so we can build your feed and keep the Service working well.",
                        "Notifications: a push-notification token so we can tell you about new messages, calls, live streams and activity.",
                    ),
                ),
                PolicyPart.H("Camera and microphone"),
                PolicyPart.P(
                    "We only use your camera and microphone when you choose to: to record, take a photo, go live, or join a call. Beauty filters and camera effects are processed on your device.",
                ),
            ),
        ),
        PolicySection(
            "How we use your information",
            listOf(
                PolicyPart.Ul(
                    listOf(
                        "To create and run your account and keep you signed in securely.",
                        "To deliver your messages, group chats, voice and video calls, and live streams in real time.",
                        "To show you a feed of videos, posts and live streams you are likely to enjoy, and to suggest people to follow.",
                        "To process coin purchases, gifts, earnings and withdrawals, and to keep an accurate record of every transaction.",
                        "To keep the community safe: review reports, detect spam, fraud, fake accounts and abuse, remove harmful content, and enforce the rules in “Community safety and content rules”.",
                        "To send you notifications you have asked for, and important messages about your account or security.",
                        "To fix bugs, measure performance, and improve the Service.",
                        "To meet our legal obligations, such as tax, accounting, child-safety reporting and responding to lawful requests.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "What others can see",
            listOf(
                PolicyPart.P(
                    "Public by default: your username, name, profile photo, bio, follower and following counts, public posts and videos, and anything you do in a live stream (your video, audio, comments and gifts). Viewers of a live stream can be many people, and anyone with a shared link to your profile, post or live stream can open it.",
                ),
                PolicyPart.P(
                    "Private: your messages, group chats you are not a member of, calls, email address, phone number, contacts, balance, earnings, payout details and identity-verification data. These are never shown on your public profile.",
                ),
                PolicyPart.P(
                    "Please think before you share: people who can see your public content may save it or share it outside $app.",
                ),
            ),
        ),
        PolicySection(
            "Community safety and content rules",
            listOf(
                PolicyPart.P(
                    "$app is built for creativity, learning and fun. We promote real educational, entertainment, creative, cartoon and animation content that is suitable for a general audience aged 13 and over. Content that can harm young people, or put anyone in danger, is not allowed anywhere on the Service: in videos, posts, stories, comments, profiles, live streams, chats, group chats or calls.",
                ),
                PolicyPart.H("Zero tolerance: child sexual abuse and exploitation"),
                PolicyPart.Ul(
                    listOf(
                        "Any content that sexualises, exploits or endangers a minor, including child sexual abuse material (CSAM), is removed immediately.",
                        "The account that posted or shared it is suspended at once and permanently, and the devices used may be banned so the person cannot return.",
                        "Grooming, asking a minor for sexual images, sextortion, or arranging to meet a minor for sexual purposes is treated the same way.",
                        "We preserve the evidence and report it to the relevant law-enforcement and child-protection authorities as the law requires.",
                    ),
                ),
                PolicyPart.H("No sexual content or sexual exploitation"),
                PolicyPart.Ul(
                    listOf(
                        "Pornography, nudity, sexual acts, and sexually explicit or suggestive content are not allowed, including in live streams and private chats.",
                        "Sexual solicitation, offering or buying sexual services, sharing intimate images without consent, and sexual harassment are not allowed.",
                        "We do not promote, recommend or monetize sexual content. It is removed, and accounts that post it are restricted or suspended.",
                    ),
                ),
                PolicyPart.H("No content that incites hatred, violence or unrest"),
                PolicyPart.Ul(
                    listOf(
                        "Content that attacks or insults any religion, faith, ethnicity, nationality or community, or spreads religious hatred, is not allowed.",
                        "Political or religious content that incites violence, riots, unrest, or harm against any group is not allowed, and $app does not promote political or religious campaigning.",
                        "Hate speech, threats, bullying, harassment, and glorifying terrorism or violent extremism are not allowed.",
                    ),
                ),
                PolicyPart.H("No dangerous acts or stunts"),
                PolicyPart.Ul(
                    listOf(
                        "Dangerous stunts, challenges and pranks that could lead to injury, or that others might copy and get hurt, are not allowed.",
                        "Content that shows, encourages or instructs self-harm, suicide, eating disorders, or violence against people or animals is not allowed. If someone is at risk, we may share resources or contact emergency services.",
                    ),
                ),
                PolicyPart.H("No regulated goods or risky services"),
                PolicyPart.P(
                    "Do not promote, sell or show the use of goods or services that could pose health or safety risks. This includes, but is not limited to: alcohol, tobacco and vaping, cannabis, weapons, ammunition, explosives, illegal drugs, or substance abuse, including the recreational use of medication. Gambling with real money, scams and fraudulent schemes are also not allowed.",
                ),
                PolicyPart.H("Age rules"),
                PolicyPart.Ul(
                    listOf(
                        "$app is not for anyone under 13 (or the older minimum age required in your country). Accounts found to belong to someone under the minimum age are closed.",
                        "Dating, romance, and any adult interaction are only for users aged 18 and over. Adults must never seek romantic or sexual contact with a minor.",
                        "Going live, buying coins, receiving gifts and withdrawing earnings are only for users aged 18 and over.",
                    ),
                ),
                PolicyPart.H("Other things that are not allowed"),
                PolicyPart.Ul(
                    listOf(
                        "Impersonation, fake accounts, spam, and misleading or deceptive content.",
                        "Sharing someone else’s private information (such as their address or phone number) without permission.",
                        "Content that breaks the law or infringes someone else’s copyright or trademarks.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "How to report and block",
            listOf(
                PolicyPart.P(
                    "If you see anything that breaks these rules, please tell us. Reports are confidential: the person you report is never told who reported them.",
                ),
                PolicyPart.H("Report a person"),
                PolicyPart.Ol(
                    listOf(
                        "Open the chat with them, tap the menu and choose Report. You can also report a specific message, so our team sees exactly what was sent.",
                        "To report someone you have not chatted with, go to $ReportPath, give their username, and tell us what happened.",
                    ),
                ),
                PolicyPart.H("Report a video, post or live stream"),
                PolicyPart.Ol(
                    listOf(
                        "Go to $ReportPath.",
                        "Describe what you saw and attach a screenshot, or paste the shared link of the video, post or live stream.",
                        "Follow the progress of your reports in the Help Centre under “My reports”.",
                    ),
                ),
                PolicyPart.H("Block someone"),
                PolicyPart.Ul(
                    listOf(
                        "Open the chat with them, tap the menu and choose Block. A blocked person can no longer message you or call you. You can see and undo your blocks under Blocked accounts in your settings.",
                        "In your live stream: as a host you can block a viewer from your live streams, and the moderators you appoint can mute or remove people. People blocked from your lives cannot rejoin them.",
                        "Blocks are enforced on our servers, not just in the app, so they work on every device.",
                    ),
                ),
                PolicyPart.H("In an emergency"),
                PolicyPart.P("If someone is in immediate danger, contact your local emergency services first, then report it to us."),
            ),
        ),
        PolicySection(
            "What happens after a report",
            listOf(
                PolicyPart.Ul(
                    listOf(
                        "Our safety team reviews reports, with the most serious ones (such as child safety, sexual exploitation and threats of violence) handled first.",
                        "To review a report we look at the reported content and, for a chat report, the specific messages reported. We do not browse private conversations otherwise.",
                        "Content that breaks the rules is removed or restricted, and a live stream that breaks them can be ended immediately.",
                    ),
                ),
                PolicyPart.P("Depending on how serious it is, and whether it has happened before, we may:"),
                PolicyPart.Ul(
                    listOf(
                        "warn the account;",
                        "remove or restrict the post, video or live stream;",
                        "stop the account from posting, going live or joining live streams;",
                        "suspend or permanently ban the account, and ban the devices used so the person cannot return;",
                        "withhold earnings that were made by breaking the rules;",
                        "report the matter to law enforcement.",
                    ),
                ),
                PolicyPart.P(
                    "Child sexual abuse material and sexual exploitation always lead to immediate removal and permanent suspension. If you believe we made a mistake about your content or account, contact us through $ReportPath and we will look at it again.",
                ),
            ),
        ),
        PolicySection(
            "Chats, groups and calls",
            listOf(
                PolicyPart.Ul(
                    listOf(
                        "Messages and calls travel over encrypted connections (TLS and encrypted media for calls), so they cannot be read on the network.",
                        "Stored messages are protected by strict access controls. Our staff do not browse your private conversations. We only look at specific messages when you or another participant report them, or when the law requires it.",
                        "The community rules apply in private chats and calls too. Sharing sexual content, child sexual abuse material or anything else that is not allowed is a violation wherever it happens.",
                        "In a group chat, everything posted can be seen by every member of that group.",
                        "Disappearing messages, when you turn them on, are removed from the conversation after the time you choose.",
                        "When you delete a message “for everyone”, its content is wiped for all participants.",
                        "People you block cannot message or call you.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "Going live, gifts and earnings",
            listOf(
                PolicyPart.P(
                    "Eligible users aged 18 and over can go live with video or audio, free of charge, to an audience of any size. Viewers can send virtual gifts bought with coins. Hosts receive earnings for gifts, which they can withdraw according to the rules shown in the app.",
                ),
                PolicyPart.Ul(
                    listOf(
                        "Live streams must follow the community rules. A stream that breaks them can be ended immediately, and the host can lose the ability to go live.",
                        "Prices of coin packages are set by the Service, never by your device, and every purchase, gift and payout is recorded once in a double-entry ledger, so a retry or a bad connection can never charge you twice.",
                        "To pay you, we need the payout details you provide and, where required, identity verification. We share these only with the payment provider that sends the money.",
                        "We keep transaction records for as long as financial and tax laws require, even after an account is closed.",
                        "Top senders, top recipients and gift totals may be shown publicly in live streams and on profiles.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "When we share information",
            listOf(
                PolicyPart.P(
                    "We do not sell your personal information, and we do not share it with third parties for their advertising. We share information only in these limited cases:",
                ),
                PolicyPart.Ul(
                    listOf(
                        "With the people you choose: the friends, groups and audiences you message, call or broadcast to.",
                        "Service providers working for us: hosting and storage, content delivery, push notifications, payment processing, and sign-in providers you choose to use (for example signing in with Google). They act only on our instructions, under contract, and may not use your information for their own purposes.",
                        "Within $Company: between the companies that operate the Service, under this same policy.",
                        "For safety and the law: when we believe in good faith it is required by law, a court order or a valid government request, or needed to protect a child or anyone else from harm, prevent fraud, or enforce our rules. This includes reporting child sexual abuse material to the authorities.",
                        "Business changes: if the Service is merged or sold, your information would move under the same protections, and we would tell you first.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "Your privacy controls",
            listOf(
                PolicyPart.Ul(
                    listOf(
                        "Block and report: see “How to report and block”.",
                        "Find friends: turn contact matching on or off at any time.",
                        "Your content: you can edit or delete your posts, videos, comments and messages at any time.",
                        "Notifications and permissions: you can turn notifications, camera, microphone and contacts access on or off in the app or in your phone’s settings.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "Deleting your account",
            listOf(
                PolicyPart.P("You can delete your account at any time from Settings in the app. Here is exactly what happens:"),
                PolicyPart.Ol(
                    listOf(
                        "You are signed out on every device straight away.",
                        "For the next $hours hours your account can still be recovered. If you change your mind, just sign in again within $hours hours and your account is kept, with nothing lost.",
                        "After $hours hours your account is permanently closed. It can no longer be signed in to, and your profile, posts, videos, followers and messages are no longer visible to anyone.",
                        "We keep a limited record afterwards only where we must: financial and transaction records required by law, information needed to resolve an open dispute or prevent fraud and abuse (for example, stopping a banned user from signing up again), and records we are legally required to preserve, such as evidence in child-safety cases. This information is not used for anything else.",
                    ),
                ),
                PolicyPart.P(
                    "Any unwithdrawn balance should be withdrawn before you delete your account. If you want us to erase data beyond what the app does, contact us.",
                ),
            ),
        ),
        PolicySection(
            "How long we keep information",
            listOf(
                PolicyPart.P(
                    "We keep your information for as long as your account is open and you use the Service. When you delete content it is removed from the Service. When your account is closed we keep only what “Deleting your account” describes, for no longer than the law or the purpose requires. Logs used for security and troubleshooting are kept for a short, limited period.",
                ),
            ),
        ),
        PolicySection(
            "How we protect your information",
            listOf(
                PolicyPart.Ul(
                    listOf(
                        "Encryption in transit for all connections between your device and our servers.",
                        "Passwords are stored only as secure hashes; we never know your password.",
                        "Access to user data is limited to authorised staff who need it for their job, and that access is logged.",
                        "We never write passwords, sign-in codes or message contents into our logs.",
                        "Spam, fraud and abuse are detected and acted on, including banning devices used for abuse.",
                    ),
                ),
            ),
        ),
        PolicySection(
            "Children and teens",
            listOf(
                PolicyPart.P(
                    "$app is not for children under 13 (or the older minimum age required in your country). We do not knowingly collect information from them, and if we learn that an account belongs to someone under the minimum age, we close it.",
                ),
                PolicyPart.P(
                    "For users aged 13 to 17, we work to keep the experience safe: sexual content, dating, adult interactions and regulated goods are not allowed for anyone, and going live, buying coins and earning are only for adults. Parents or guardians who believe their child is using $app under age, or is at risk, can contact us and we will act quickly.",
                ),
            ),
        ),
        PolicySection(
            "International use",
            listOf(
                PolicyPart.P(
                    "$app is used around the world, so your information may be stored and processed in countries other than your own. Wherever it is processed, we protect it as described in this policy and use appropriate safeguards required by law for international transfers.",
                ),
            ),
        ),
        PolicySection(
            "Your rights",
            listOf(
                PolicyPart.P("Depending on where you live, you may have the right to:"),
                PolicyPart.Ul(
                    listOf(
                        "access the personal information we hold about you and get a copy of it;",
                        "correct information that is wrong;",
                        "delete your information or your account;",
                        "object to or restrict certain uses, and withdraw consent you gave (for example contacts or identity verification);",
                        "complain to your local data-protection authority.",
                    ),
                ),
                PolicyPart.P("We will not treat you differently for using these rights. We may need to confirm your identity before acting on a request."),
            ),
        ),
        PolicySection(
            "Contact us",
            listOf(
                PolicyPart.P(
                    "For any privacy, safety or child-protection question or request, open $app and go to $ReportPath and tell us what it is about. You can also reach $Company through wavegames.online. Child-safety reports are handled first; other privacy requests are answered within 30 days.",
                ),
            ),
        ),
        PolicySection(
            "Changes to this policy",
            listOf(
                PolicyPart.P(
                    "We may update this policy as the Service grows. If we make important changes we will tell you in the app before they take effect. The date at the top shows when it was last updated.",
                ),
            ),
        ),
    )
}
