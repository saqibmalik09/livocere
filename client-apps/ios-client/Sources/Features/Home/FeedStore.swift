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

struct LiveTile: Identifiable, Equatable {
    let id: Int
    let host: String
    let name: String
    let viewers: String
    let category: String
    let initials: String
    let color: UInt32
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
        .ok(liveCatalog, cursor: "live:6")
    }
}

private let catalog: [FeedPost] = [
    FeedPost(id: 0, creator: Creator(handle: "@marcus_dance", name: "Marcus B.", verified: true, initials: "MB", color: 0x7C3AED), description: "Best dance challenge of 2024 🔥 who's doing it with me?? #fyp #dancechallenge #viral", sound: "As It Was – Harry Styles (Remix)", likes: "847.3K", comments: "12.4K", shares: "28.6K", saves: "41.2K"),
    FeedPost(id: 1, creator: Creator(handle: "@maya_creates", name: "Maya Laurent", verified: true, initials: "ML", color: 0xEC4899), description: "GRWM for my first brand collab 💜✨ details in bio! #fashion #grwm #lifestyle", sound: "Espresso – Sabrina Carpenter", likes: "523.1K", comments: "8.7K", shares: "15.2K", saves: "67.8K"),
    FeedPost(id: 2, creator: Creator(handle: "@jay_music", name: "Jay Ramos", verified: false, initials: "JR", color: 0x0EA5E9), description: "Dropped the new verse 🎤 what do y'all think?? 👇 #music #rap #newmusic", sound: "Original Sound – Jay Ramos", likes: "1.2M", comments: "34.5K", shares: "89.3K", saves: "102.4K"),
    FeedPost(id: 3, creator: Creator(handle: "@zara_festivals", name: "Zara K.", verified: true, initials: "ZK", color: 0xF59E0B), description: "This concert was INSANE 🎪🔊 you had to be there!! #concert #festival #music", sound: "Blinding Lights – The Weeknd", likes: "382.7K", comments: "5.1K", shares: "11.4K", saves: "29.6K"),
    FeedPost(id: 4, creator: Creator(handle: "@leo_street", name: "Leo M.", verified: false, initials: "LM", color: 0x10B981), description: "Street freestyle 🕺 catch me every Friday downtown! #streetdance #freestyle", sound: "HIGHEST IN THE ROOM – Travis Scott", likes: "291.4K", comments: "3.8K", shares: "9.7K", saves: "18.3K"),
]

private let liveCatalog: [LiveTile] = [
    LiveTile(id: 0, host: "@king_gamer99", name: "KingGamer", viewers: "12.4K", category: "Gaming", initials: "KG", color: 0x7C3AED),
    LiveTile(id: 1, host: "@soul_singer", name: "SoulSinger", viewers: "8.7K", category: "Music", initials: "SS", color: 0xEC4899),
    LiveTile(id: 2, host: "@fit_ali", name: "FitWithAli", viewers: "5.2K", category: "Fitness", initials: "FA", color: 0x10B981),
    LiveTile(id: 3, host: "@chef_marcus", name: "Chef Marcus", viewers: "3.1K", category: "Cooking", initials: "CM", color: 0xF59E0B),
    LiveTile(id: 4, host: "@art_luna", name: "ArtByLuna", viewers: "2.8K", category: "Art", initials: "AL", color: 0x0EA5E9),
    LiveTile(id: 5, host: "@comedy_rex", name: "ComedyKing", viewers: "1.9K", category: "Comedy", initials: "CK", color: 0xEF4444),
]
