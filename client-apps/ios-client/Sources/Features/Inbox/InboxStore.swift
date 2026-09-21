import SwiftUI
import Combine
import UIKit

enum InboxLane: String, CaseIterable {
    case chats, notifications, activity
}

enum MsgKind { case text, image, video, voice, contact, location, document, poll, event, ai }
enum VanishTimer { case off, seen, hours, days }

/// Where one of my messages is: on its way, on the server, on their phone, read.
enum Delivery { case sending, sent, delivered, seen }
enum ThreadPane { case chat, profile, search, theme, nicknames, disappear, media, audioCall, videoCall }

struct InboxMember: Identifiable, Equatable {
    var id: String { handle }
    let name: String
    let handle: String
    let initials: String
    let color: UInt32
}

struct InboxChat: Identifiable, Equatable {
    let id: Int
    var name: String
    let handle: String
    var preview: String
    var time: String
    var unread: Int
    let initials: String
    let color: UInt32
    var group: Bool = false
    var members: [InboxMember] = []
    /// The other account's id; 0 for groups and for a row still being resolved.
    var peerId: Int64 = 0
    /// Storage key or absolute URL; empty paints initials.
    var avatarUrl: String = ""
    var online: Bool = false
    /// Epoch seconds of their last device leaving; 0 while online or unknown.
    var lastSeenAt: TimeInterval = 0
    /// The signed-in user has blocked this person.
    var blocked: Bool = false
    /// Epoch seconds of the last activity, for ordering.
    var sortAt: TimeInterval = 0
}

struct MsgReactor: Equatable {
    let name: String
    let initials: String
    let color: UInt32
    let emoji: String
    var mine: Bool = false
}

struct ChatMessage: Identifiable, Equatable {
    let id: Int64
    let chatId: Int
    let mine: Bool
    let from: String
    let initials: String
    let color: UInt32
    var text: String
    let time: String
    var kind: MsgKind = .text
    var mediaURL: URL? = nil
    var replyTo: Int64? = nil
    var reaction: String? = nil
    var reactors: [MsgReactor] = []
    var edited: Bool = false
    var delivery: Delivery = .sent
    /// The phone's own name for a send, so an ack or a stream echo finds the bubble.
    var clientId: String = ""
    /// Epoch seconds when a disappearing message leaves the screen; 0 for never.
    var expiresAt: TimeInterval = 0
}

struct ActivityItem: Identifiable {
    let id: Int
    let type: String
    let user: String
    let handle: String
    let msg: String
    let time: String
    let initials: String
    let color: UInt32
}

struct FollowNotice: Identifiable {
    var id: String { handle }
    let name: String
    let handle: String
    let initials: String
    let color: UInt32
    let time: String
}

struct SystemNotice: Identifiable {
    var id: String { title }
    let title: String
    let msg: String
    let time: String
}

struct PendingAttach: Equatable {
    var kind: MsgKind
    var url: URL? = nil
    var label: String = ""
}

struct ChatTheme {
    let label: String
    let bg: UInt32
    let start: UInt32
    let end: UInt32
}

let chatThemes: [ChatTheme] = [
    ChatTheme(label: "Default", bg: 0xFFFFFF, start: 0x8B5CF6, end: 0xEC4899),
    ChatTheme(label: "Midnight", bg: 0x0F0F1A, start: 0x1A1A3E, end: 0x6D28D9),
    ChatTheme(label: "Sunset", bg: 0xFFF5F0, start: 0xF97316, end: 0xEC4899),
    ChatTheme(label: "Forest", bg: 0xF0FDF4, start: 0x059669, end: 0x10B981),
    ChatTheme(label: "Ocean", bg: 0xF0F9FF, start: 0x0284C7, end: 0x38BDF8),
    ChatTheme(label: "Rose", bg: 0xFFF1F2, start: 0xF43F5E, end: 0xFB7185),
    ChatTheme(label: "Gold", bg: 0xFFFBEB, start: 0xD97706, end: 0xF59E0B),
    ChatTheme(label: "Lavender", bg: 0xFAF5FF, start: 0x7C3AED, end: 0xA78BFA),
    ChatTheme(label: "Slate", bg: 0xF8FAFC, start: 0x475569, end: 0x94A3B8),
]

final class InboxController: ObservableObject {
    @Published var chats: [InboxChat]
    @Published var threads: [Int: [ChatMessage]]
    @Published var pinned: Set<Int> = [4]
    @Published var muted: Set<Int> = []
    @Published var archived: Set<Int> = []
    @Published var nicknames: [String: String] = [:]
    @Published var themes: [Int: Int] = [:]
    @Published var wallpapers: [Int: String] = [:]
    @Published var bubbleColors: [Int: UInt32] = [:]
    @Published var vanish: VanishTimer = .off
    @Published var mediaVisibility = true
    @Published var readReceipts = true
    @Published var followingBack: Set<String> = []
    @Published var myStory: String?
    @Published var pollMine: [Int64: Set<Int>] = [:]
    @Published var pollTally: [Int64: [Int]] = [:]

    let activity: [ActivityItem]
    let followers: [FollowNotice]
    let system: [SystemNotice]
    let stories: [InboxChat]

    private var clock: Int64 = 1000
    private let stamp: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "HH:mm"
        return f
    }()

    var unreadTotal: Int {
        chats.reduce(0) { $0 + (muted.contains($1.id) ? 0 : $1.unread) }
    }

    init(appName: String) {
        let seed = InboxCatalog.load(appName)
        chats = seed.chats
        activity = seed.activity
        followers = seed.followers
        system = seed.system
        stories = Array(seed.chats.prefix(4))
        threads = seed.threads
    }

    func chat(_ id: Int) -> InboxChat? { chats.first { $0.id == id } }

    func displayName(_ chat: InboxChat) -> String {
        nicknames[chat.handle] ?? chat.name
    }

    func themeIndex(for id: Int) -> Int {
        min(max(themes[id] ?? 0, 0), chatThemes.count - 1)
    }

    func send(chatId: Int, text: String, kind: MsgKind = .text, media: URL? = nil, replyTo: Int64? = nil) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty || media != nil || kind != .text else { return }
        clock += 1
        let msg = ChatMessage(
            id: clock, chatId: chatId, mine: true, from: "You", initials: "ME", color: 0x8B5CF6,
            text: trimmed, time: stamp.string(from: Date()), kind: kind, mediaURL: media, replyTo: replyTo
        )
        var list = threads[chatId] ?? []
        list.append(msg)
        if list.count > 80 { list.removeFirst(list.count - 80) }
        threads[chatId] = list
        if kind == .poll {
            pollMine[msg.id] = []
            pollTally[msg.id] = Array(repeating: 0, count: pollOptions(trimmed).count)
        }
        if let i = chats.firstIndex(where: { $0.id == chatId }) {
            chats[i].preview = preview(of: msg)
            chats[i].time = "now"
            chats[i].unread = 0
            let row = chats.remove(at: i)
            chats.insert(row, at: 0)
        }
    }

    func react(chatId: Int, msgId: Int64, emoji: String) {
        guard var list = threads[chatId], let i = list.firstIndex(where: { $0.id == msgId }) else { return }
        let others = list[i].reactors.filter { !$0.mine }
        let mine = list[i].reactors.first(where: { $0.mine })
        let next: [MsgReactor]
        if mine?.emoji == emoji {
            next = others
        } else {
            next = others + [MsgReactor(name: "You", initials: "ME", color: 0xFF8B5CF6, emoji: emoji, mine: true)]
        }
        list[i].reactors = next
        list[i].reaction = next.last?.emoji
        threads[chatId] = list
    }

    func clearMineReaction(chatId: Int, msgId: Int64) {
        guard var list = threads[chatId], let i = list.firstIndex(where: { $0.id == msgId }) else { return }
        let next = list[i].reactors.filter { !$0.mine }
        list[i].reactors = next
        list[i].reaction = next.last?.emoji
        threads[chatId] = list
    }

    func patch(chatId: Int, msgId: Int64, text: String) {
        guard var list = threads[chatId], let i = list.firstIndex(where: { $0.id == msgId }) else { return }
        let next = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if next == list[i].text { return }
        list[i].text = next
        list[i].edited = true
        threads[chatId] = list
    }

    func votePoll(msgId: Int64, index: Int, optionCount: Int, multi: Bool) {
        guard index >= 0, index < optionCount else { return }
        var mine = pollMine[msgId] ?? []
        var counts = pollTally[msgId] ?? Array(repeating: 0, count: optionCount)
        while counts.count < optionCount { counts.append(0) }
        if multi {
            if mine.contains(index) {
                mine.remove(index)
                counts[index] = max(0, counts[index] - 1)
            } else {
                mine.insert(index)
                counts[index] += 1
            }
        } else {
            mine.forEach { counts[$0] = max(0, counts[$0] - 1) }
            mine = [index]
            counts[index] += 1
        }
        pollMine[msgId] = mine
        pollTally[msgId] = counts
    }

    func unsend(chatId: Int, msgId: Int64) {
        threads[chatId]?.removeAll { $0.id == msgId && $0.mine }
    }

    func clear(chatId: Int) {
        threads[chatId] = []
        if let i = chats.firstIndex(where: { $0.id == chatId }) { chats[i].preview = "" }
    }

    func markRead(_ id: Int) {
        if let i = chats.firstIndex(where: { $0.id == id }) { chats[i].unread = 0 }
    }

    func togglePin(_ id: Int) { if pinned.contains(id) { pinned.remove(id) } else { pinned.insert(id) } }
    func toggleMute(_ id: Int) { if muted.contains(id) { muted.remove(id) } else { muted.insert(id) } }
    func toggleArchive(_ id: Int) { if archived.contains(id) { archived.remove(id) } else { archived.insert(id) } }

    func createGroup(name: String, members: [InboxChat]) -> InboxChat {
        let id = (chats.map(\.id).max() ?? 0) + 1
        let chat = InboxChat(
            id: id, name: name, handle: "group", preview: "You created this group", time: "now",
            unread: 0, initials: String(name.prefix(2)).uppercased(), color: 0x7C3AED, group: true,
            members: members.map { InboxMember(name: $0.name, handle: $0.handle, initials: $0.initials, color: $0.color) }
        )
        chats.insert(chat, at: 0)
        threads[id] = []
        return chat
    }

    func openDirect(name: String) -> InboxChat {
        let n = name.trimmingCharacters(in: .whitespacesAndNewlines)
        if let existing = chats.first(where: { !$0.group && $0.name.compare(n, options: .caseInsensitive) == .orderedSame }) {
            return existing
        }
        let id = (chats.map(\.id).max() ?? 0) + 1
        let letters = n.filter { $0.isLetter || $0.isNumber }
        let initials = String((letters.isEmpty ? n : letters).prefix(2)).uppercased()
        let handle = "@" + String(n.lowercased().filter { $0.isLetter || $0.isNumber }.prefix(24))
        let chat = InboxChat(
            id: id,
            name: n.isEmpty ? "Chat" : n,
            handle: handle.isEmpty ? "@user\(id)" : handle,
            preview: "",
            time: "now",
            unread: 0,
            initials: initials.isEmpty ? "?" : initials,
            color: 0x7C3AED,
            group: false
        )
        chats.insert(chat, at: 0)
        threads[id] = []
        return chat
    }
}

func preview(of msg: ChatMessage) -> String {
    switch msg.kind {
    case .image: return msg.text.isEmpty ? "📷 Photo" : msg.text
    case .video: return msg.text.isEmpty ? "🎥 Video" : msg.text
    case .voice: return "🎤 \(msg.text.isEmpty ? "Voice message" : msg.text)"
    case .contact: return msg.text.isEmpty ? "👤 Contact" : msg.text
    case .location: return "📍 \(msg.text.isEmpty ? "Location" : msg.text)"
    case .document: return msg.text.isEmpty ? "📄 Document" : msg.text
    case .poll: return "📊 \(msg.text)"
    case .event: return "📅 \(msg.text)"
    case .ai: return msg.text.isEmpty ? "✨ AI image" : msg.text
    case .text: return msg.text
    }
}

struct EventPayload {
    var name: String
    var desc: String
    var at: TimeInterval
    var loc: String
    var reminder: Int
}

func encodeEvent(_ e: EventPayload) -> String {
    [e.name, e.desc.replacingOccurrences(of: "\n", with: " "), String(Int64(e.at * 1000)), e.loc.replacingOccurrences(of: "\n", with: " "), String(e.reminder)].joined(separator: "\n")
}

func parseEvent(_ text: String) -> EventPayload {
    let p = text.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
    let ms = Double(p.count > 2 ? p[2] : "0") ?? 0
    return EventPayload(name: p.first ?? "", desc: p.count > 1 ? p[1] : "", at: ms / 1000, loc: p.count > 3 ? p[3] : "", reminder: Int(p.count > 4 ? p[4] : "60") ?? 60)
}

func pollQuestion(_ text: String) -> String { text.split(whereSeparator: \.isNewline).first.map(String.init) ?? "" }

func pollOptions(_ text: String) -> [String] {
    text.split(whereSeparator: \.isNewline).dropFirst().map(String.init).filter { !$0.isEmpty && $0 != "#multi" }
}

func pollMulti(_ text: String) -> Bool { text.split(whereSeparator: \.isNewline).contains { $0 == "#multi" } }

private let chatLinkRegex = try! NSRegularExpression(pattern: #"(?i)((?:https?://|www\.)[^\s<>"]+)"#)

func linkedChatText(_ text: String, base: Color, link: Color) -> AttributedString {
    var out = AttributedString(text)
    out.foregroundColor = base
    let ns = text as NSString
    chatLinkRegex.matches(in: text, range: NSRange(location: 0, length: ns.length)).forEach { m in
        guard let range = Range(m.range, in: text) else { return }
        let raw = String(text[range]).trimmingCharacters(in: CharacterSet(charactersIn: ".,;)]!?"))
        let href = raw.lowercased().hasPrefix("http") ? raw : "https://\(raw)"
        guard let attrRange = Range(m.range, in: out) else { return }
        out[attrRange].foregroundColor = link
        out[attrRange].underlineStyle = .single
        out[attrRange].link = URL(string: href)
    }
    return out
}

func openMaps(_ text: String) {
    let raw = text.replacingOccurrences(of: "📍 ", with: "")
    let q = raw.hasPrefix("http") ? raw : "https://maps.google.com/?q=\(raw.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? raw)"
    if let url = URL(string: q) { UIApplication.shared.open(url) }
}

func openCalendar(_ e: EventPayload) {
    let name = e.name.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? e.name
    let loc = e.loc.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? e.loc
    let desc = e.desc.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? e.desc
    let df = DateFormatter(); df.dateFormat = "yyyyMMdd'T'HHmmss'Z'"; df.timeZone = TimeZone(secondsFromGMT: 0)
    let start = df.string(from: Date(timeIntervalSince1970: e.at))
    if let url = URL(string: "https://calendar.google.com/calendar/render?action=TEMPLATE&text=\(name)&dates=\(start)/\(start)&details=\(desc)&location=\(loc)") {
        UIApplication.shared.open(url)
    }
}

enum InboxCatalog {
    struct Seed {
        let chats: [InboxChat]
        let threads: [Int: [ChatMessage]]
        let activity: [ActivityItem]
        let followers: [FollowNotice]
        let system: [SystemNotice]
    }

    static func load(_ app: String) -> Seed {
        let one: [InboxChat] = [
            InboxChat(id: 0, name: "Maya Laurent", handle: "@maya_creates", preview: "Omg that collab was 🔥", time: "2m", unread: 3, initials: "ML", color: 0xEC4899),
            InboxChat(id: 1, name: "Jay Ramos", handle: "@jay_music", preview: "Bro check this new beat 🎧", time: "18m", unread: 0, initials: "JR", color: 0x0EA5E9),
            InboxChat(id: 2, name: "Zara K.", handle: "@zara_festivals", preview: "Are you going to the event?", time: "1h", unread: 1, initials: "ZK", color: 0xF59E0B),
            InboxChat(id: 3, name: "Leo M.", handle: "@leo_street", preview: "Practice session tmrw 10am 🕺", time: "3h", unread: 0, initials: "LM", color: 0x10B981),
            InboxChat(id: 4, name: "\(app) Team", handle: "@\(app.lowercased())_official", preview: "Your video got featured! 🎉", time: "1d", unread: 1, initials: "X", color: 0x8B5CF6),
        ]
        let groups: [InboxChat] = [
            InboxChat(id: 100, name: "Dance Crew 🕺", handle: "group", preview: "Marcus: Let's practice tmrw!", time: "5m", unread: 7, initials: "DC", color: 0x7C3AED, group: true, members: [
                InboxMember(name: "Marcus B.", handle: "@marcus_dance", initials: "MB", color: 0x7C3AED),
                InboxMember(name: "Maya L.", handle: "@maya_creates", initials: "ML", color: 0xEC4899),
                InboxMember(name: "Leo M.", handle: "@leo_street", initials: "LM", color: 0x10B981),
            ]),
            InboxChat(id: 101, name: "Music Vibes 🎵", handle: "group", preview: "Jay: New track dropping Friday 🔥", time: "1h", unread: 0, initials: "MV", color: 0xEC4899, group: true, members: [
                InboxMember(name: "Jay Ramos", handle: "@jay_music", initials: "JR", color: 0x0EA5E9),
                InboxMember(name: "SoulSinger", handle: "@soul_singer", initials: "SS", color: 0xEC4899),
            ]),
        ]
        let chats = one + groups
        var threads: [Int: [ChatMessage]] = [:]
        for chat in chats {
            threads[chat.id] = seedMessages(chat)
        }
        return Seed(
            chats: chats,
            threads: threads,
            activity: [
                ActivityItem(id: 0, type: "like", user: "Maya Laurent", handle: "@maya_creates", msg: "liked your video", time: "2m", initials: "ML", color: 0xEC4899),
                ActivityItem(id: 1, type: "follow", user: "KingGamer", handle: "@king_gamer99", msg: "started following you", time: "14m", initials: "KG", color: 0x7C3AED),
                ActivityItem(id: 2, type: "comment", user: "Jay Ramos", handle: "@jay_music", msg: "commented on your video: \"Bro this is fire 🔥\"", time: "1h", initials: "JR", color: 0x0EA5E9),
                ActivityItem(id: 3, type: "save", user: "Zara K.", handle: "@zara_festivals", msg: "saved your video", time: "2h", initials: "ZK", color: 0xF59E0B),
                ActivityItem(id: 4, type: "profile", user: "Leo M.", handle: "@leo_street", msg: "viewed your profile", time: "3h", initials: "LM", color: 0x10B981),
                ActivityItem(id: 5, type: "system", user: app, handle: "@\(app.lowercased())_official", msg: "Your video 'Dance challenge 🔥' was featured on For You!", time: "1d", initials: "X", color: 0x8B5CF6),
            ],
            followers: [
                FollowNotice(name: "SoulSinger", handle: "@soul_singer", initials: "SS", color: 0xEC4899, time: "5m"),
                FollowNotice(name: "FitWithAli", handle: "@fit_ali", initials: "FA", color: 0x10B981, time: "22m"),
            ],
            system: [
                SystemNotice(title: "Weekly screen time", msg: "You spent 4h 32m on \(app) this week.", time: "1d"),
                SystemNotice(title: "\(app) Update", msg: "New filters & effects are now available in Create!", time: "2d"),
                SystemNotice(title: "Report update", msg: "We reviewed content you reported. Thank you.", time: "3d"),
            ]
        )
    }
}

private func seedMessages(_ chat: InboxChat) -> [ChatMessage] {
    if chat.group {
        let m = chat.members
        func row(_ id: Int64, _ member: InboxMember?, _ text: String, _ time: String, mine: Bool = false) -> ChatMessage {
            ChatMessage(id: id, chatId: chat.id, mine: mine, from: mine ? "You" : (member?.name ?? chat.name), initials: mine ? "ME" : (member?.initials ?? chat.initials), color: mine ? 0x8B5CF6 : (member?.color ?? chat.color), text: text, time: time)
        }
        return [
            row(1, m[safe: 0], "yo everyone free this weekend?", "11:00"),
            row(2, nil, "I'm free Saturday!", "11:01", mine: true),
            row(3, m[safe: 1], "Same! what are we doing 👀", "11:02"),
            row(4, m[safe: 0], "Let's practice the collab choreo 🔥🔥", "11:03"),
            row(5, m[safe: 2], "I'm in but late, maybe 3pm?", "11:05"),
            row(6, nil, "3pm works for me!", "11:06", mine: true),
            row(7, m[safe: 1], "Let's gooo 🙌🙌", "11:07"),
        ]
    }
    return [
        ChatMessage(id: 1, chatId: chat.id, mine: false, from: chat.name, initials: chat.initials, color: chat.color, text: "Hey! Did you see that new dance trend? 🔥", time: "10:24"),
        ChatMessage(id: 2, chatId: chat.id, mine: true, from: "You", initials: "ME", color: 0x8B5CF6, text: "Yes omg!! I've been practicing it all morning 😂", time: "10:25"),
        ChatMessage(id: 3, chatId: chat.id, mine: false, from: chat.name, initials: chat.initials, color: chat.color, text: "We should collab on it! Could go viral fr", time: "10:26"),
        ChatMessage(id: 4, chatId: chat.id, mine: true, from: "You", initials: "ME", color: 0x8B5CF6, text: "I'm in! My place this weekend?", time: "10:27"),
        ChatMessage(id: 5, chatId: chat.id, mine: false, from: chat.name, initials: chat.initials, color: chat.color, text: "", time: "10:28", kind: .image),
        ChatMessage(id: 6, chatId: chat.id, mine: true, from: "You", initials: "ME", color: 0x8B5CF6, text: "HAHA yes we're professionals now 😭✨", time: "10:29"),
        ChatMessage(id: 7, chatId: chat.id, mine: false, from: chat.name, initials: chat.initials, color: chat.color, text: "Send me the audio link when you get a chance", time: "10:31"),
    ]
}

private extension Array {
    subscript(safe index: Int) -> Element? {
        indices.contains(index) ? self[index] : nil
    }
}
