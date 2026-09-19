import SwiftUI

struct Creator: Equatable {
    let handle: String
    let name: String
    let verified: Bool
    let initials: String
    let color: UInt32
}

struct FeedPost: Identifiable, Equatable {
    let id: Int
    let creator: Creator
    let description: String
    let sound: String
    let likes: String
    let comments: String
    let shares: String
    let saves: String
}

enum LiveKind { case video, audio }

struct LiveTile: Identifiable, Equatable {
    let id: Int
    let host: String
    let name: String
    let viewers: String
    let category: String
    let initials: String
    let color: UInt32
    var flag: String = "🌍"
    var country: String = "ALL"
    var diamonds: String = "0"
    var kind: LiveKind = .video
    var pk: Bool = false
}

struct LiveCountry: Identifiable, Equatable {
    let code: String
    let flag: String
    let label: String
    var id: String { code }
}

struct FeedReply: Identifiable, Equatable {
    let id: Int
    let user: String
    let text: String
    let time: String
    let likes: String
    let color: UInt32
}

struct FeedComment: Identifiable, Equatable {
    let id: Int
    let user: String
    let text: String
    let time: String
    let likes: Int
    let color: UInt32
    var replies: [FeedReply] = []
}

struct FeedPage {
    let items: [FeedPost]
    let cursor: String?
}

enum HomeLane: String {
    case following, forYou, live
}

enum FeedStore {
    static func forYou() -> Envelope<FeedPage> {
        .ok(FeedPage(items: catalog, cursor: "fy:5"), cursor: "fy:5")
    }

    static func following(_ followed: Set<String>) -> Envelope<FeedPage> {
        let items = catalog.filter { followed.contains($0.creator.handle) }
        if items.isEmpty { return .empty(cursor: "fol:0") }
        return .ok(FeedPage(items: items, cursor: "fol:\(items.count)"), cursor: "fol:\(items.count)")
    }

    static func live() -> Envelope<[LiveTile]> {
        .ok(liveCatalog, cursor: "live:\(liveCatalog.count)")
    }

    static func comments(_ postId: Int) -> Envelope<[FeedComment]> {
        .ok(commentCatalog, cursor: "c:\(postId)")
    }

    static let countries: [LiveCountry] = [
        LiveCountry(code: "ALL", flag: "🌍", label: "Worldwide"),
        LiveCountry(code: "US", flag: "🇺🇸", label: "USA"),
        LiveCountry(code: "UK", flag: "🇬🇧", label: "UK"),
        LiveCountry(code: "AE", flag: "🇦🇪", label: "UAE"),
        LiveCountry(code: "SA", flag: "🇸🇦", label: "Saudi"),
        LiveCountry(code: "FR", flag: "🇫🇷", label: "France"),
        LiveCountry(code: "DE", flag: "🇩🇪", label: "Germany"),
        LiveCountry(code: "BR", flag: "🇧🇷", label: "Brazil"),
        LiveCountry(code: "IN", flag: "🇮🇳", label: "India"),
        LiveCountry(code: "JP", flag: "🇯🇵", label: "Japan"),
        LiveCountry(code: "KR", flag: "🇰🇷", label: "Korea"),
        LiveCountry(code: "TR", flag: "🇹🇷", label: "Turkey"),
        LiveCountry(code: "PK", flag: "🇵🇰", label: "Pakistan"),
        LiveCountry(code: "EG", flag: "🇪🇬", label: "Egypt"),
        LiveCountry(code: "ID", flag: "🇮🇩", label: "Indonesia"),
        LiveCountry(code: "IT", flag: "🇮🇹", label: "Italy"),
        LiveCountry(code: "ES", flag: "🇪🇸", label: "Spain"),
    ]

    static let banners: [(a: UInt32, b: UInt32)] = [
        (0x7C3AED, 0xEC4899),
        (0x0EA5E9, 0x8B5CF6),
        (0xF59E0B, 0xEC4899),
        (0x10B981, 0x0EA5E9),
    ]
}

private let catalog: [FeedPost] = [
    FeedPost(id: 0, creator: Creator(handle: "@marcus_dance", name: "Marcus B.", verified: true, initials: "MB", color: 0x7C3AED), description: "Best dance challenge of 2024 🔥 who's doing it with me?? #fyp #dancechallenge #viral", sound: "As It Was – Harry Styles (Remix)", likes: "847.3K", comments: "12.4K", shares: "28.6K", saves: "41.2K"),
    FeedPost(id: 1, creator: Creator(handle: "@maya_creates", name: "Maya Laurent", verified: true, initials: "ML", color: 0xEC4899), description: "GRWM for my first brand collab 💜✨ details in bio! #fashion #grwm #lifestyle", sound: "Espresso – Sabrina Carpenter", likes: "523.1K", comments: "8.7K", shares: "15.2K", saves: "67.8K"),
    FeedPost(id: 2, creator: Creator(handle: "@jay_music", name: "Jay Ramos", verified: false, initials: "JR", color: 0x0EA5E9), description: "Dropped the new verse 🎤 what do y'all think?? 👇 #music #rap #newmusic", sound: "Original Sound – Jay Ramos", likes: "1.2M", comments: "34.5K", shares: "89.3K", saves: "102.4K"),
    FeedPost(id: 3, creator: Creator(handle: "@zara_festivals", name: "Zara K.", verified: true, initials: "ZK", color: 0xF59E0B), description: "This concert was INSANE 🎪🔊 you had to be there!! #concert #festival #music", sound: "Blinding Lights – The Weeknd", likes: "382.7K", comments: "5.1K", shares: "11.4K", saves: "29.6K"),
    FeedPost(id: 4, creator: Creator(handle: "@leo_street", name: "Leo M.", verified: false, initials: "LM", color: 0x10B981), description: "Street freestyle 🕺 catch me every Friday downtown! #streetdance #freestyle", sound: "HIGHEST IN THE ROOM – Travis Scott", likes: "291.4K", comments: "3.8K", shares: "9.7K", saves: "18.3K"),
]

private let liveCatalog: [LiveTile] = [
    LiveTile(id: 0, host: "@king_gamer99", name: "KingGamer", viewers: "12.4K", category: "Gaming", initials: "KG", color: 0x7C3AED, flag: "🇺🇸", country: "US", diamonds: "45.2K"),
    LiveTile(id: 1, host: "@soul_singer", name: "SoulSinger", viewers: "8.7K", category: "Music", initials: "SS", color: 0xEC4899, flag: "🇬🇧", country: "UK", diamonds: "32.8K"),
    LiveTile(id: 2, host: "@fit_ali", name: "FitWithAli", viewers: "5.2K", category: "Fitness", initials: "FA", color: 0x10B981, flag: "🇵🇰", country: "PK", diamonds: "18.4K", pk: true),
    LiveTile(id: 3, host: "@chef_marcus", name: "Chef Marcus", viewers: "3.1K", category: "Cooking", initials: "CM", color: 0xF59E0B, flag: "🇫🇷", country: "FR", diamonds: "9.6K"),
    LiveTile(id: 4, host: "@art_luna", name: "ArtByLuna", viewers: "2.8K", category: "Art", initials: "AL", color: 0x0EA5E9, flag: "🇧🇷", country: "BR", diamonds: "7.1K", kind: .audio),
    LiveTile(id: 5, host: "@comedy_rex", name: "ComedyKing", viewers: "1.9K", category: "Comedy", initials: "CK", color: 0xEF4444, flag: "🇮🇳", country: "IN", diamonds: "5.8K", pk: true),
    LiveTile(id: 6, host: "@dj_nova", name: "DJ Nova", viewers: "9.3K", category: "Music", initials: "DN", color: 0x6366F1, flag: "🇦🇪", country: "AE", diamonds: "27.5K"),
    LiveTile(id: 7, host: "@talk_zoe", name: "Zoe Talks", viewers: "4.4K", category: "Chat", initials: "ZT", color: 0xF472B6, flag: "🇹🇷", country: "TR", diamonds: "12.9K", kind: .audio),
]

private let commentCatalog: [FeedComment] = [
    FeedComment(id: 1, user: "sarah_jj", text: "This is literally the best video I've seen all week 😭🔥", time: "2h", likes: 1240, color: 0xEC4899, replies: [
        FeedReply(id: 11, user: "marcus_dance", text: "appreciate you!! 💜", time: "1h", likes: "234", color: 0x7C3AED),
        FeedReply(id: 12, user: "leo_street", text: "fr fr", time: "45m", likes: "18", color: 0x10B981),
    ]),
    FeedComment(id: 2, user: "dev_mm", text: "the transition at 0:07 is so clean 👏", time: "3h", likes: 856, color: 0x0EA5E9),
    FeedComment(id: 3, user: "nova.star", text: "tutorial pls!! I need to learn this 🙏", time: "5h", likes: 642, color: 0xF59E0B, replies: [
        FeedReply(id: 31, user: "marcus_dance", text: "coming this weekend!", time: "4h", likes: "156", color: 0x7C3AED),
    ]),
    FeedComment(id: 4, user: "rex_c", text: "who else is here before 1M views 😂", time: "6h", likes: 421, color: 0xEF4444),
    FeedComment(id: 5, user: "mia_j", text: "the sound is stuck in my head now", time: "8h", likes: 287, color: 0xA78BFA),
    FeedComment(id: 6, user: "sky_lines", text: "POV: you've watched this 12 times already", time: "10h", likes: 198, color: 0x34D399),
    FeedComment(id: 7, user: "zara.k", text: "okay but the outfit tho ✨", time: "12h", likes: 154, color: 0xF472B6),
    FeedComment(id: 8, user: "jay_music", text: "beat goes hard 🎧", time: "14h", likes: 96, color: 0x60A5FA),
]
