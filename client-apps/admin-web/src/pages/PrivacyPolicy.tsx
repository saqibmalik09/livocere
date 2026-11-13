import { useEffect, useState, type ReactNode } from 'react'
import { get, appName } from '../lib/api'
import { useAuth } from '../lib/auth'

/** The operator of every brand this site serves. The product name itself comes from Settings → Branding. */
const COMPANY = 'Wave Games'
const COMPANY_FULL = 'Wave Games (wavegames.online) and WaveTech'
const LAST_UPDATED = '23 October 2026'
const DEFAULT_GRACE_HOURS = 48

/** Section numbers are derived from order, so cross-references link by id rather than by number. */
type Section = { id: string; title: string; body: ReactNode }

const REPORT_PATH = 'Settings → Help Centre → Report a problem'

function SeeSection({ id, children }: { id: string; children: ReactNode }) {
  return <a href={`#${id}`}>{children}</a>
}

function sections(app: string, graceHours: number): Section[] {
  return [
    {
      id: 'who-we-are',
      title: 'Who we are',
      body: (
        <>
          <p>
            {app} is a social platform where people create and share videos and posts, go live, chat one-to-one and in
            groups, make audio and video calls, make friends, and earn from their content. {app} is a product of{' '}
            {COMPANY_FULL} (together, “{COMPANY}”, “we”, “us” or “our”).
          </p>
          <p>
            This Privacy Policy explains what information we collect, why we collect it, how we protect it, who can see
            it, the rules that keep the community safe, and the choices and rights you have. It applies to the {app} apps,
            website and related services (together, the “Service”). By using the Service you agree to this policy.
          </p>
        </>
      ),
    },
    {
      id: 'summary',
      title: 'The short version',
      body: (
        <ul>
          <li>{app} is not for anyone under 13. Dating, romance and other adult interactions are only for people aged 18 and over.</li>
          <li>We have zero tolerance for child sexual abuse material, pornography and sexual exploitation. It is removed immediately and the account is suspended.</li>
          <li>We do not sell your personal information, and we do not share it with third parties for their own advertising or marketing.</li>
          <li>Your private messages and calls are only for the people in that conversation. They are encrypted in transit and protected on our servers by strict access controls.</li>
          <li>You decide what is public. Live streams, public posts and your public profile can be seen by others; your private chats cannot.</li>
          <li>You can report and block anyone, at any time, and reports are confidential.</li>
          <li>You can delete your account in the app. You have {graceHours} hours to change your mind; after that your account is permanently closed.</li>
          <li>Earnings, coins and gifts are recorded in a secure ledger so your balance is always accurate and protected.</li>
        </ul>
      ),
    },
    {
      id: 'data-safety',
      title: 'Data safety at a glance',
      body: (
        <ul>
          <li><b>Data sold:</b> none.</li>
          <li><b>Data shared for advertising:</b> none.</li>
          <li><b>Data shared with others:</b> only with the people you choose to talk to or broadcast to, service providers working for us, and authorities where the law requires (<SeeSection id="sharing">see “When we share information”</SeeSection>).</li>
          <li><b>Encryption:</b> all data is encrypted in transit between your device and our servers.</li>
          <li><b>Your control:</b> you can delete your content at any time and delete your account from the app.</li>
          <li><b>Optional data:</b> contacts, camera, microphone and identity verification are only used when you choose to turn them on.</li>
          <li><b>Children:</b> we do not knowingly collect data from anyone under 13, and we close those accounts when we find them.</li>
        </ul>
      ),
    },
    {
      id: 'collect',
      title: 'Information we collect',
      body: (
        <>
          <h3>Information you give us</h3>
          <ul>
            <li><b>Account details:</b> your name, username, email address or phone number, password (stored only in a securely hashed form), country, date of birth or age confirmation, and profile photo.</li>
            <li><b>Profile and content:</b> bio, posts, photos, videos, stories, comments, captions, stickers, likes, and anything you broadcast in a live stream (audio, video, chat and gifts).</li>
            <li><b>Messages and calls:</b> the messages, photos, videos, voice notes and files you send in one-to-one and group chats, and the fact that a call took place (who, when, and how long). We do not record the audio or video of your calls.</li>
            <li><b>Contacts (optional):</b> if you turn on “Find friends”, the phone numbers in your address book are used to show you people you already know on {app}. This is off unless you enable it, and you can turn it off at any time.</li>
            <li><b>Monetization and payments:</b> your coin purchases, gifts sent and received, diamonds or earnings, withdrawal requests, and the payout details you provide (for example a bank account or mobile wallet). Card details are handled by the payment provider, not stored by us.</li>
            <li><b>Identity verification (where offered):</b> to become a host, agent or other verified role, or to protect a payout, we may ask you to verify your identity, which can include a face check. We only do this with your consent, use it only to verify you and prevent fraud and duplicate accounts, and never use it for advertising.</li>
            <li><b>Reports and support:</b> what you send us when you contact support, report a problem, or report another user or piece of content, including any screenshots or links you attach.</li>
          </ul>
          <h3>Information collected automatically</h3>
          <ul>
            <li><b>Device and app information:</b> device model, operating system, app version, language, and a device identifier we use to keep your account secure, to limit how many accounts can be used on one device, and to stop banned users from coming back.</li>
            <li><b>Log and network information:</b> IP address, approximate location derived from it (country or city level), connection type, and crash and performance data.</li>
            <li><b>Usage information:</b> what you watch, like, follow, share and search for, and how long you watch, so we can build your feed and keep the Service working well.</li>
            <li><b>Notifications:</b> a push-notification token so we can tell you about new messages, calls, live streams and activity.</li>
          </ul>
          <h3>Camera and microphone</h3>
          <p>
            We only use your camera and microphone when you choose to: to record, take a photo, go live, or join a call.
            Beauty filters and camera effects are processed on your device.
          </p>
        </>
      ),
    },
    {
      id: 'use',
      title: 'How we use your information',
      body: (
        <ul>
          <li>To create and run your account and keep you signed in securely.</li>
          <li>To deliver your messages, group chats, voice and video calls, and live streams in real time.</li>
          <li>To show you a feed of videos, posts and live streams you are likely to enjoy, and to suggest people to follow.</li>
          <li>To process coin purchases, gifts, earnings and withdrawals, and to keep an accurate record of every transaction.</li>
          <li>To keep the community safe: review reports, detect spam, fraud, fake accounts and abuse, remove harmful content, and enforce the rules in <SeeSection id="community">“Community safety and content rules”</SeeSection>.</li>
          <li>To send you notifications you have asked for, and important messages about your account or security.</li>
          <li>To fix bugs, measure performance, and improve the Service.</li>
          <li>To meet our legal obligations, such as tax, accounting, child-safety reporting and responding to lawful requests.</li>
        </ul>
      ),
    },
    {
      id: 'public',
      title: 'What others can see',
      body: (
        <>
          <p>
            <b>Public by default:</b> your username, name, profile photo, bio, follower and following counts, public posts and
            videos, and anything you do in a live stream (your video, audio, comments and gifts). Viewers of a live stream
            can be many people, and anyone with a shared link to your profile, post or live stream can open it.
          </p>
          <p>
            <b>Private:</b> your messages, group chats you are not a member of, calls, email address, phone number, contacts,
            balance, earnings, payout details and identity-verification data. These are never shown on your public profile.
          </p>
          <p>
            Please think before you share: people who can see your public content may save it or share it outside {app}.
          </p>
        </>
      ),
    },
    {
      id: 'community',
      title: 'Community safety and content rules',
      body: (
        <>
          <p>
            {app} is built for creativity, learning and fun. We promote real educational, entertainment, creative, cartoon and
            animation content that is suitable for a general audience aged 13 and over. Content that can harm young people,
            or put anyone in danger, is not allowed anywhere on the Service: in videos, posts, stories, comments, profiles,
            live streams, chats, group chats or calls.
          </p>

          <h3>Zero tolerance: child sexual abuse and exploitation</h3>
          <ul>
            <li>Any content that sexualises, exploits or endangers a minor, including child sexual abuse material (CSAM), is removed immediately.</li>
            <li>The account that posted or shared it is suspended at once and permanently, and the devices used may be banned so the person cannot return.</li>
            <li>Grooming, asking a minor for sexual images, sextortion, or arranging to meet a minor for sexual purposes is treated the same way.</li>
            <li>We preserve the evidence and report it to the relevant law-enforcement and child-protection authorities as the law requires.</li>
          </ul>

          <h3>No sexual content or sexual exploitation</h3>
          <ul>
            <li>Pornography, nudity, sexual acts, and sexually explicit or suggestive content are not allowed, including in live streams and private chats.</li>
            <li>Sexual solicitation, offering or buying sexual services, sharing intimate images without consent, and sexual harassment are not allowed.</li>
            <li>We do not promote, recommend or monetize sexual content. It is removed, and accounts that post it are restricted or suspended.</li>
          </ul>

          <h3>No content that incites hatred, violence or unrest</h3>
          <ul>
            <li>Content that attacks or insults any religion, faith, ethnicity, nationality or community, or spreads religious hatred, is not allowed.</li>
            <li>Political or religious content that incites violence, riots, unrest, or harm against any group is not allowed, and {app} does not promote political or religious campaigning.</li>
            <li>Hate speech, threats, bullying, harassment, and glorifying terrorism or violent extremism are not allowed.</li>
          </ul>

          <h3>No dangerous acts or stunts</h3>
          <ul>
            <li>Dangerous stunts, challenges and pranks that could lead to injury, or that others might copy and get hurt, are not allowed.</li>
            <li>Content that shows, encourages or instructs self-harm, suicide, eating disorders, or violence against people or animals is not allowed. If someone is at risk, we may share resources or contact emergency services.</li>
          </ul>

          <h3>No regulated goods or risky services</h3>
          <p>
            Do not promote, sell or show the use of goods or services that could pose health or safety risks. This includes,
            but is not limited to: alcohol, tobacco and vaping, cannabis, weapons, ammunition, explosives, illegal drugs, or
            substance abuse, including the recreational use of medication. Gambling with real money, scams and fraudulent
            schemes are also not allowed.
          </p>

          <h3>Age rules</h3>
          <ul>
            <li>{app} is not for anyone under 13 (or the older minimum age required in your country). Accounts found to belong to someone under the minimum age are closed.</li>
            <li>Dating, romance, and any adult interaction are only for users aged 18 and over. Adults must never seek romantic or sexual contact with a minor.</li>
            <li>Going live, buying coins, receiving gifts and withdrawing earnings are only for users aged 18 and over.</li>
          </ul>

          <h3>Other things that are not allowed</h3>
          <ul>
            <li>Impersonation, fake accounts, spam, and misleading or deceptive content.</li>
            <li>Sharing someone else’s private information (such as their address or phone number) without permission.</li>
            <li>Content that breaks the law or infringes someone else’s copyright or trademarks.</li>
          </ul>
        </>
      ),
    },
    {
      id: 'report-block',
      title: 'How to report and block',
      body: (
        <>
          <p>If you see anything that breaks these rules, please tell us. Reports are confidential: the person you report is never told who reported them.</p>

          <h3>Report a person</h3>
          <ol>
            <li>Open the chat with them, tap the menu and choose <b>Report</b>. You can also report a specific message, so our team sees exactly what was sent.</li>
            <li>To report someone you have not chatted with, go to <b>{REPORT_PATH}</b>, give their username, and tell us what happened.</li>
          </ol>

          <h3>Report a video, post or live stream</h3>
          <ol>
            <li>Go to <b>{REPORT_PATH}</b>.</li>
            <li>Describe what you saw and attach a screenshot, or paste the shared link of the video, post or live stream.</li>
            <li>Follow the progress of your reports in the Help Centre under “My reports”.</li>
          </ol>

          <h3>Block someone</h3>
          <ul>
            <li>Open the chat with them, tap the menu and choose <b>Block</b>. A blocked person can no longer message you or call you. You can see and undo your blocks under <b>Blocked accounts</b> in your settings.</li>
            <li><b>In your live stream:</b> as a host you can block a viewer from your live streams, and the moderators you appoint can mute or remove people. People blocked from your lives cannot rejoin them.</li>
            <li>Blocks are enforced on our servers, not just in the app, so they work on every device.</li>
          </ul>

          <h3>In an emergency</h3>
          <p>If someone is in immediate danger, contact your local emergency services first, then report it to us.</p>
        </>
      ),
    },
    {
      id: 'enforcement',
      title: 'What happens after a report',
      body: (
        <>
          <ul>
            <li>Our safety team reviews reports, with the most serious ones (such as child safety, sexual exploitation and threats of violence) handled first.</li>
            <li>To review a report we look at the reported content and, for a chat report, the specific messages reported. We do not browse private conversations otherwise.</li>
            <li>Content that breaks the rules is removed or restricted, and a live stream that breaks them can be ended immediately.</li>
          </ul>
          <p>Depending on how serious it is, and whether it has happened before, we may:</p>
          <ul>
            <li>warn the account;</li>
            <li>remove or restrict the post, video or live stream;</li>
            <li>stop the account from posting, going live or joining live streams;</li>
            <li>suspend or permanently ban the account, and ban the devices used so the person cannot return;</li>
            <li>withhold earnings that were made by breaking the rules;</li>
            <li>report the matter to law enforcement.</li>
          </ul>
          <p>
            Child sexual abuse material and sexual exploitation always lead to immediate removal and permanent suspension. If
            you believe we made a mistake about your content or account, contact us through <b>{REPORT_PATH}</b> and we will
            look at it again.
          </p>
        </>
      ),
    },
    {
      id: 'messages',
      title: 'Chats, groups and calls',
      body: (
        <ul>
          <li>Messages and calls travel over encrypted connections (TLS and encrypted media for calls), so they cannot be read on the network.</li>
          <li>Stored messages are protected by strict access controls. Our staff do not browse your private conversations. We only look at specific messages when you or another participant report them, or when the law requires it.</li>
          <li>The community rules apply in private chats and calls too. Sharing sexual content, child sexual abuse material or anything else that is not allowed is a violation wherever it happens.</li>
          <li>In a group chat, everything posted can be seen by every member of that group.</li>
          <li>Disappearing messages, when you turn them on, are removed from the conversation after the time you choose.</li>
          <li>When you delete a message “for everyone”, its content is wiped for all participants.</li>
          <li>People you block cannot message or call you.</li>
        </ul>
      ),
    },
    {
      id: 'monetize',
      title: 'Going live, gifts and earnings',
      body: (
        <>
          <p>
            Eligible users aged 18 and over can go live with video or audio, free of charge, to an audience of any size.
            Viewers can send virtual gifts bought with coins. Hosts receive earnings for gifts, which they can withdraw
            according to the rules shown in the app.
          </p>
          <ul>
            <li>Live streams must follow the community rules. A stream that breaks them can be ended immediately, and the host can lose the ability to go live.</li>
            <li>Prices of coin packages are set by the Service, never by your device, and every purchase, gift and payout is recorded once in a double-entry ledger, so a retry or a bad connection can never charge you twice.</li>
            <li>To pay you, we need the payout details you provide and, where required, identity verification. We share these only with the payment provider that sends the money.</li>
            <li>We keep transaction records for as long as financial and tax laws require, even after an account is closed.</li>
            <li>Top senders, top recipients and gift totals may be shown publicly in live streams and on profiles.</li>
          </ul>
        </>
      ),
    },
    {
      id: 'sharing',
      title: 'When we share information',
      body: (
        <>
          <p>
            <b>We do not sell your personal information, and we do not share it with third parties for their advertising.</b>{' '}
            We share information only in these limited cases:
          </p>
          <ul>
            <li><b>With the people you choose:</b> the friends, groups and audiences you message, call or broadcast to.</li>
            <li><b>Service providers working for us:</b> hosting and storage, content delivery, push notifications, payment processing, and sign-in providers you choose to use (for example signing in with Google). They act only on our instructions, under contract, and may not use your information for their own purposes.</li>
            <li><b>Within {COMPANY}:</b> between the companies that operate the Service, under this same policy.</li>
            <li><b>For safety and the law:</b> when we believe in good faith it is required by law, a court order or a valid government request, or needed to protect a child or anyone else from harm, prevent fraud, or enforce our rules. This includes reporting child sexual abuse material to the authorities.</li>
            <li><b>Business changes:</b> if the Service is merged or sold, your information would move under the same protections, and we would tell you first.</li>
          </ul>
        </>
      ),
    },
    {
      id: 'controls',
      title: 'Your privacy controls',
      body: (
        <ul>
          <li><b>Block and report:</b> see <SeeSection id="report-block">“How to report and block”</SeeSection>.</li>
          <li><b>Find friends:</b> turn contact matching on or off at any time.</li>
          <li><b>Your content:</b> you can edit or delete your posts, videos, comments and messages at any time.</li>
          <li><b>Notifications and permissions:</b> you can turn notifications, camera, microphone and contacts access on or off in the app or in your phone’s settings.</li>
        </ul>
      ),
    },
    {
      id: 'delete',
      title: 'Deleting your account',
      body: (
        <>
          <p>You can delete your account at any time from Settings in the app. Here is exactly what happens:</p>
          <ol>
            <li>You are signed out on every device straight away.</li>
            <li>
              For the next <b>{graceHours} hours</b> your account can still be recovered. If you change your mind, just sign
              in again within {graceHours} hours and your account is kept, with nothing lost.
            </li>
            <li>
              After {graceHours} hours your account is permanently closed. It can no longer be signed in to, and your profile,
              posts, videos, followers and messages are no longer visible to anyone.
            </li>
            <li>
              We keep a limited record afterwards only where we must: financial and transaction records required by law,
              information needed to resolve an open dispute or prevent fraud and abuse (for example, stopping a banned user
              from signing up again), and records we are legally required to preserve, such as evidence in child-safety
              cases. This information is not used for anything else.
            </li>
          </ol>
          <p>
            Any unwithdrawn balance should be withdrawn before you delete your account. If you want us to erase data beyond
            what the app does, <SeeSection id="contact">contact us</SeeSection>.
          </p>
        </>
      ),
    },
    {
      id: 'retention',
      title: 'How long we keep information',
      body: (
        <p>
          We keep your information for as long as your account is open and you use the Service. When you delete content it is
          removed from the Service. When your account is closed we keep only what{' '}
          <SeeSection id="delete">“Deleting your account”</SeeSection> describes, for no longer than the law or the purpose
          requires. Logs used for security and troubleshooting are kept for a short, limited period.
        </p>
      ),
    },
    {
      id: 'security',
      title: 'How we protect your information',
      body: (
        <ul>
          <li>Encryption in transit for all connections between your device and our servers.</li>
          <li>Passwords are stored only as secure hashes; we never know your password.</li>
          <li>Access to user data is limited to authorised staff who need it for their job, and that access is logged.</li>
          <li>We never write passwords, sign-in codes or message contents into our logs.</li>
          <li>Spam, fraud and abuse are detected and acted on, including banning devices used for abuse.</li>
        </ul>
      ),
    },
    {
      id: 'children',
      title: 'Children and teens',
      body: (
        <>
          <p>
            {app} is not for children under 13 (or the older minimum age required in your country). We do not knowingly
            collect information from them, and if we learn that an account belongs to someone under the minimum age, we
            close it.
          </p>
          <p>
            For users aged 13 to 17, we work to keep the experience safe: sexual content, dating, adult interactions and
            regulated goods are not allowed for anyone, and going live, buying coins and earning are only for adults.
            Parents or guardians who believe their child is using {app} under age, or is at risk, can{' '}
            <SeeSection id="contact">contact us</SeeSection> and we will act quickly.
          </p>
        </>
      ),
    },
    {
      id: 'transfers',
      title: 'International use',
      body: (
        <p>
          {app} is used around the world, so your information may be stored and processed in countries other than your own.
          Wherever it is processed, we protect it as described in this policy and use appropriate safeguards required by law
          for international transfers.
        </p>
      ),
    },
    {
      id: 'rights',
      title: 'Your rights',
      body: (
        <>
          <p>Depending on where you live, you may have the right to:</p>
          <ul>
            <li>access the personal information we hold about you and get a copy of it;</li>
            <li>correct information that is wrong;</li>
            <li>delete your information or your account;</li>
            <li>object to or restrict certain uses, and withdraw consent you gave (for example contacts or identity verification);</li>
            <li>complain to your local data-protection authority.</li>
          </ul>
          <p>We will not treat you differently for using these rights. We may need to confirm your identity before acting on a request.</p>
        </>
      ),
    },
    {
      id: 'contact',
      title: 'Contact us',
      body: (
        <p>
          For any privacy, safety or child-protection question or request, open {app} and go to <b>{REPORT_PATH}</b> and tell
          us what it is about. You can also reach {COMPANY} through wavegames.online. Child-safety reports are handled first;
          other privacy requests are answered within 30 days.
        </p>
      ),
    },
    {
      id: 'changes',
      title: 'Changes to this policy',
      body: (
        <p>
          We may update this policy as the Service grows. If we make important changes we will tell you in the app before they
          take effect. The date at the top shows when it was last updated.
        </p>
      ),
    },
  ]
}

/**
 * Public privacy policy: https://{website}/privacy-policy
 * No sign-in. The product name comes from /v1/config (Settings → Branding) and the
 * deletion window from the value the server enforces.
 */
export function PrivacyPolicyPage() {
  const { appName: brand } = useAuth()
  const app = brand || appName()
  const [graceHours, setGraceHours] = useState(DEFAULT_GRACE_HOURS)

  useEffect(() => {
    let cancelled = false
    void get<{ account_deletion_grace_hours?: number }>('/v1/config', { auth: false }).then((r) => {
      const hours = r.ok ? r.data.account_deletion_grace_hours : undefined
      if (!cancelled && typeof hours === 'number' && hours > 0) setGraceHours(hours)
    })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    const previous = document.title
    document.title = `Privacy Policy · ${app}`
    return () => {
      document.title = previous
    }
  }, [app])

  const list = sections(app, graceHours)

  return (
    <div style={{ minHeight: '100%', background: 'var(--wash)', padding: '32px 16px 64px' }}>
      <article
        style={{
          maxWidth: 820,
          margin: '0 auto',
          background: 'var(--surface)',
          border: '1px solid var(--line)',
          borderRadius: 16,
          boxShadow: 'var(--shadow)',
          padding: 'clamp(20px, 4vw, 40px)',
          lineHeight: 1.65,
          fontSize: 15,
        }}
      >
        <div style={{ fontSize: 13, fontWeight: 700, color: 'var(--muted)', letterSpacing: 0.4 }}>{app}</div>
        <h1 style={{ margin: '6px 0 4px', fontSize: 30 }}>Privacy Policy</h1>
        <p className="muted" style={{ margin: 0, fontSize: 14 }}>
          Last updated: {LAST_UPDATED}
        </p>

        <nav aria-label="Contents" style={{ margin: '24px 0', padding: '16px 20px', background: 'var(--wash)', borderRadius: 12 }}>
          <div style={{ fontWeight: 700, marginBottom: 8 }}>Contents</div>
          <ol style={{ margin: 0, paddingLeft: 20, columns: '2 260px', columnGap: 24 }}>
            {list.map((s) => (
              <li key={s.id} style={{ breakInside: 'avoid' }}>
                <a href={`#${s.id}`}>{s.title}</a>
              </li>
            ))}
          </ol>
        </nav>

        {list.map((s, i) => (
          <section key={s.id} id={s.id} style={{ scrollMarginTop: 16, marginTop: 28 }}>
            <h2 style={{ fontSize: 20, margin: '0 0 8px' }}>
              {i + 1}. {s.title}
            </h2>
            {s.body}
          </section>
        ))}

        <p className="muted" style={{ marginTop: 40, fontSize: 13 }}>
          © {new Date().getFullYear()} {COMPANY}. {app} is a product of {COMPANY_FULL}.
        </p>
      </article>
    </div>
  )
}
