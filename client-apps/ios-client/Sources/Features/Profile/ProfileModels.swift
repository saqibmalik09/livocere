import SwiftUI
import UIKit

enum ProfileFilter { case posts, locked, saved, liked }
enum ProfileSort { case latest, popular }
enum ProfileStatsKind { case following, followers, receiving }
enum ProfileGender { case male, female, preferNot }
enum ReceivingPeriod { case daily, weekly, monthly }
enum ProfileRoute { case home, edit, settings, stats }

struct ProfilePost: Identifiable {
    let id: Int
    let color: UInt32
    let views: String
    let rank: Float
}

struct ProfilePerson: Identifiable {
    let id: String
    let name: String
    let handle: String
    let initials: String
    let tintA: UInt32
    let tintB: UInt32
    var mutual: Bool = false
    var diamonds: String = ""
}

struct ProfileReceivingSummary {
    let diamonds: String
    let coins: String
    let gifts: String
}

struct ProfileDraft {
    var displayName: String
    var username: String
    var bio: String
    var gender: ProfileGender
    var status: String
}

struct ProfileSnapshot {
    var displayName: String
    var username: String
    var email: String
    var bio: String
    var status: String
    var gender: ProfileGender
    var verified: Bool
    var following: String
    var followers: String
    var receiving: String
    var coins: String
    var diamonds: String
    var balanceCoins: String
    var posts: [ProfilePost]
    var people: [ProfilePerson]
    var receivingDaily: ProfileReceivingSummary
    var receivingWeekly: ProfileReceivingSummary
    var receivingMonthly: ProfileReceivingSummary
}

protocol ProfileTransport: AnyObject {
    func enqueue(_ draft: ProfileDraft)
}

enum ProfileTokens {
    static let bg = Color.white
    static let bg2 = Color(rgb: 0xF7F7F7)
    static let text = Color(rgb: 0x111111)
    static let sub = Color(rgb: 0x888888)
    static let muted = Color(rgb: 0xBBBBBB)
    static let border = Color(rgb: 0xEBEBEB)
    static let borderStrong = Color(rgb: 0xDBDBDB)
    static let hairline = Color(rgb: 0xF0F0F0)
    static let rowLine = Color(rgb: 0xF5F5F5)
    static let accent = Dark.primary
    static let accentDeep = Color(rgb: 0x7C3AED)
    static let accentSoft = Dark.primary.opacity(0.08)
    static let accentWash = Dark.primary.opacity(0.1)
    static let avatarRing = Dark.primary
    static let online = Color(rgb: 0x10B981)
    static let danger = Color(rgb: 0xEF4444)
    static let dangerSoft = Color(rgb: 0xEF4444).opacity(0.06)
    static var cta: LinearGradient {
        LinearGradient(colors: [Dark.primary, Dark.accent], startPoint: .topLeading, endPoint: .bottomTrailing)
    }
    static let scrim = Color.black.opacity(0.4)
    static let sheetScrim = Color.black.opacity(0.35)
}

final class ProfileStore: ObservableObject {
    static let shared = ProfileStore()
    @Published private(set) var snapshot: ProfileSnapshot
    private var transport: ProfileTransport?

    private init() {
        snapshot = ProfileStore.seed
    }

    func bind(transport: ProfileTransport) {
        self.transport = transport
    }

    func save(_ draft: ProfileDraft) {
        snapshot.displayName = draft.displayName
        snapshot.username = draft.username
        snapshot.bio = draft.bio
        snapshot.gender = draft.gender
        snapshot.status = draft.status
        transport?.enqueue(draft)
    }

    func updateStatus(_ status: String) {
        snapshot.status = status
        transport?.enqueue(
            ProfileDraft(
                displayName: snapshot.displayName,
                username: snapshot.username,
                bio: snapshot.bio,
                gender: snapshot.gender,
                status: status
            )
        )
    }

    func applyAccount(displayName: String, username: String, email: String, bio: String = "") {
        if displayName.isEmpty && username.isEmpty { return }
        if !displayName.isEmpty { snapshot.displayName = displayName }
        if !username.isEmpty { snapshot.username = username }
        if !email.isEmpty { snapshot.email = email }
        if !bio.isEmpty { snapshot.bio = bio }
    }

    private static let seedPeople: [ProfilePerson] = [
        ProfilePerson(id: "1", name: "alex_k", handle: "@alex_k", initials: "AK", tintA: 0x8B5CF6, tintB: 0xEC4899, mutual: true, diamonds: "124"),
        ProfilePerson(id: "2", name: "zara_w", handle: "@zara_w", initials: "ZW", tintA: 0x10B981, tintB: 0x3B82F6, mutual: true, diamonds: "62"),
        ProfilePerson(id: "3", name: "leo99", handle: "@leo99", initials: "LO", tintA: 0xF59E0B, tintB: 0xEF4444, mutual: false, diamonds: "98"),
        ProfilePerson(id: "4", name: "mika_v", handle: "@mika_v", initials: "MV", tintA: 0x06B6D4, tintB: 0x8B5CF6, mutual: false, diamonds: "12"),
        ProfilePerson(id: "5", name: "sky_9", handle: "@sky_9", initials: "S9", tintA: 0xEC4899, tintB: 0xF59E0B, mutual: true, diamonds: "44"),
        ProfilePerson(id: "6", name: "pure_", handle: "@pure_", initials: "PU", tintA: 0x34D399, tintB: 0x60A5FA, mutual: false, diamonds: "8"),
    ]

    private static let seed = ProfileSnapshot(
        displayName: "Your Name",
        username: "you_xani",
        email: "",
        bio: "✨ Creator · Dancer · Dreamer\n📍 Los Angeles, CA\n🔗 xani.app/you",
        status: "",
        gender: .preferNot,
        verified: true,
        following: "247",
        followers: "18.4K",
        receiving: "3.2K",
        coins: "12,450",
        diamonds: "3,200",
        balanceCoins: "1,240",
        posts: [
            ProfilePost(id: 0, color: 0x7C3AED, views: "24.3K", rank: 24.3),
            ProfilePost(id: 1, color: 0x10B981, views: "18.1K", rank: 18.1),
            ProfilePost(id: 2, color: 0xEC4899, views: "41.2K", rank: 41.2),
            ProfilePost(id: 3, color: 0x0EA5E9, views: "9.7K", rank: 9.7),
            ProfilePost(id: 4, color: 0xF59E0B, views: "32.8K", rank: 32.8),
            ProfilePost(id: 5, color: 0x8B5CF6, views: "15.5K", rank: 15.5),
        ],
        people: seedPeople,
        receivingDaily: ProfileReceivingSummary(diamonds: "340", coins: "1,240", gifts: "18"),
        receivingWeekly: ProfileReceivingSummary(diamonds: "2.1K", coins: "7.8K", gifts: "112"),
        receivingMonthly: ProfileReceivingSummary(diamonds: "8.4K", coins: "31K", gifts: "448")
    )
}
