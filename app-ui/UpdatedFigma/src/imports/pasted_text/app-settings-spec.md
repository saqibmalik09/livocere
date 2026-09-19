When Edit profile is tapped → swipe-left / push transition to:

Edit Profile

Header: ‹ Edit profile
Large centered profile picture
Change photo
Name
Input
Current name shown as placeholder/value
Username
Input
Current username
Username link
appname.com/@username
Copy icon on right
Gender
Male
Female
Prefer not to say
Bio
Multiline input
Bottom: Save

I would not make the username link editable. Treat it as a generated/shareable value with only a copy button.

2. Profile → ☰ Hamburger

The hamburger should open a right-side drawer / menu.

Menu

Account

Balance
Wallet / Coins
Diamonds
Transaction history

Creator

Creator tools
Analytics
LIVE center

Settings

Settings

Support

Help Centre
Report a problem

Legal

Terms & Policies

Then:

Settings → swipe-left

3. Settings — Main Page

Keep the main settings page relatively short.

Settings

Account

Switch accounts ›
Account settings ›

Privacy & Safety

Privacy ›
Direct messages ›
Blocked accounts ›
Safe mode ›

Content & Display

Display ›
Language ›
Translation ›

Notifications

Notifications ›

Support & Legal

Help Centre ›
Terms & Policies ›
Location & Contacts ›

This is much better UX than putting every toggle directly on the main page.

4. Account Settings

Settings → Account settings

Account Settings

Account information ›
Phone number
Email
Password & security ›
Switch accounts ›
Deactivate or delete account ›

You mentioned sync device contacts / phone number permissions. I recommend moving these into Privacy & Contacts, rather than Account Settings.

5. Privacy & Contacts

Settings → Privacy

Privacy

Discoverability

Private account — OFF/ON
Suggest your account to others ›
Who can see your profile ›
Who can see your online status ›

Contacts

Sync device contacts — ON
Sync Facebook friends — OFF
Phone number permissions ›

Interactions

Direct messages ›
Comments ›
Mentions & tags ›
Reposts ›
Downloads ›

Safety

Safe mode ›
Blocked accounts ›
Blocked words ›
6. Direct Messages

Privacy → Direct messages

Direct Messages

Who can message you

Everyone
Friends
No one

Message safety

Safe mode ON
Sensitive content in direct messages will be hidden unless you choose to view it.

Message controls

Read receipts ON/OFF
Typing indicator ON/OFF
Voice calls ›
Video calls ›

Blocked words

Block message words ›
Add words
List of blocked words
Delete individual word

This should be another drill-down page rather than putting the word list directly into Privacy.

7. Online Status

Privacy → Online status

Who can see you're online?

○ Everyone
○ Friends
○ No one

Small description underneath:

Your online status is only visible to people you allow.

8. Safe Mode

Privacy → Safe mode

Safe Mode

Safe mode ON

Sensitive content in direct messages will be hidden unless you choose to view it.

Then:

Filter sensitive images
Filter sensitive videos
Filter potentially harmful messages

Keep this page visually simple because the user needs to understand what the toggle actually does.

9. Display

Settings → Display

Display

Appearance

Light
Dark
System default

Other

Auto brightness
Reduce motion
Data saver

You specifically wanted dark/light, so Light / Dark / System is cleaner than a single toggle.

10. Language

Settings → Language

Language

App Language

Current:
English (EN) ›

Selection list:

🇺🇸 English
🇨🇳 Chinese
🇸🇦 Arabic
🇷🇺 Russian
🇵🇰 Urdu
🇮🇳 Hindi
🇫🇷 French
🇳🇱 Dutch

Use a radio/check selection page.

11. Translation

Settings → Translation

Translation

Translate post descriptions
ON / OFF

Translate descriptions into

English ›
Chinese
Arabic
Russian
Urdu
Hindi
French
Dutch

You could later add:

Translate comments ON/OFF
Translate direct messages ON/OFF

But don't add them unless your app actually supports them.

12. Notifications

This deserves its own page because you have many options.

Settings → Notifications

Notifications

Push Notifications
ON / OFF

Then:

Activity
Likes ON/OFF
Saves ON/OFF
Comments ON/OFF
New followers ON/OFF
Profile views ON/OFF
Reposts ON/OFF
Posts you interacted with ON/OFF
Direct Messages
Direct messages ON/OFF
Voice calls ON/OFF
Video calls ON/OFF
Message preview ON/OFF
Content
Posts from accounts you follow ON/OFF
Posts you might like ON/OFF
Screen Time
Weekly screen-time notification ON/OFF
LIVE
Rewards ON/OFF
Gifts ON/OFF
Transaction notifications ON/OFF
LIVE from accounts you follow ON/OFF
13. Location & Contacts

Settings → Location & Contacts

Location

Location services
ON/OFF

Precise location
Location history
Location-based recommendations
Contacts
Sync device contacts ON/OFF
Phone number permissions ›

This separation will make your Settings architecture much easier to understand.

Recommended Figma Page/Frame Hierarchy

I would actually build the Figma file like this:

PROFILE
│
├── Profile
│
├── Edit Profile
│   ├── Change Photo
│   └── Edit Gender
│
└── Hamburger Menu
    │
    ├── Balance
    ├── Wallet
    ├── Transaction History
    │
    ├── Settings
    │   │
    │   ├── Account Settings
    │   │   ├── Account Information
    │   │   ├── Password & Security
    │   │   └── Switch Accounts
    │   │
    │   ├── Privacy
    │   │   ├── Online Status
    │   │   ├── Direct Messages
    │   │   ├── Safe Mode
    │   │   ├── Blocked Words
    │   │   └── Blocked Accounts
    │   │
    │   ├── Display
    │   │
    │   ├── Language
    │   │
    │   ├── Translation
    │   │
    │   ├── Notifications
    │   │
    │   └── Location & Contacts
    │
    ├── Help Centre
    └── Terms & Policies
Figma interaction style

Use a consistent navigation pattern:

Page → Page
Smart Animate / Push Left

Page → sub-page
Push Left

Edit profile → Change photo
Bottom Sheet

Gender selector
Bottom Sheet

Language selector
Push Left or centered selection sheet

Blocked words → Add word
Bottom Sheet

Switch accounts
Bottom Sheet if only 2–5 accounts; otherwise full page.