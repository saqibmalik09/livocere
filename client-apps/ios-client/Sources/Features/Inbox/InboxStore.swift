import SwiftUI
import Combine

enum InboxLane: String, CaseIterable {
    case chats, notifications, activity
}

enum MsgKind { case text, image, video, voice, contact, location, document, poll, event, ai }
enum VanishTimer { case off, seen, hours, days }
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
    @Published var themeIndex = 0
    @Published var wallpapers: [Int: String] = [:]
    @Published var bubbleColors: [Int: UInt32] = [:]
    @Published var vanish: VanishTimer = .off
    @Published var mediaVisibility = true
    @Published var readReceipts = true
    @Published var followingBack: Set<String> = []
    @Published var myStory: String?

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
        list[i].reaction = list[i].reaction == emoji ? nil : emoji
        threads[chatId] = list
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
