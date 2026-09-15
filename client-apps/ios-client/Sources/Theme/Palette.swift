import SwiftUI

extension Color {
    /// Explicit sRGB so a screen renders identically on Android and iOS. The design
    /// pins dark and light surfaces per screen, so no semantic system colours here.
    init(rgb: UInt32, opacity: Double = 1) {
        self.init(
            .sRGB,
            red: Double((rgb >> 16) & 0xFF) / 255,
            green: Double((rgb >> 8) & 0xFF) / 255,
            blue: Double(rgb & 0xFF) / 255,
            opacity: opacity
        )
    }
}

enum Dark {
    static let background = Color(rgb: 0x07070F)
    static let foreground = Color(rgb: 0xF0EEFF)
    static let card = Color(rgb: 0x111124)
    static let primary = Color(rgb: 0x8B5CF6)
    static let primarySoft = Color(rgb: 0xA78BFA)
    static let accent = Color(rgb: 0xEC4899)
    static let accentSoft = Color(rgb: 0xF472B6)
    static let secondary = Color(rgb: 0x1A1A35)
    static let muted = Color(rgb: 0x1E1E38)
    static let mutedForeground = Color(rgb: 0x7C7CA8)
    static let dim = Color(rgb: 0x5C5C84)
    static let faint = Color(rgb: 0x4A4A72)
    static let cyan = Color(rgb: 0x22D3EE)
    static let gold = Color(rgb: 0xFCD34D)
    static let success = Color(rgb: 0x34D399)
    static let warning = Color(rgb: 0xF59E0B)
    static let markStart = Color(rgb: 0xA78BFA)
    static let markEnd = Color(rgb: 0xF472B6)
}

enum Light {
    static let background = Color(rgb: 0xFFFFFF)
    static let surface = Color(rgb: 0xF7F7F7)
    static let input = Color(rgb: 0xFAFAFA)
    static let text = Color(rgb: 0x111111)
    static let textSoft = Color(rgb: 0x555555)
    static let sub = Color(rgb: 0x888888)
    static let hint = Color(rgb: 0x999999)
    static let muted = Color(rgb: 0xAAAAAA)
    static let border = Color(rgb: 0xEBEBEB)
    static let borderStrong = Color(rgb: 0xDBDBDB)
    static let borderIcon = Color(rgb: 0xD0D0D0)
    static let disabled = Color(rgb: 0xE5E5E5)
    static let divider = Color(rgb: 0xE8E8E8)
    static let error = Color(rgb: 0xEF4444)
}

enum Gradients {
    static let brand = LinearGradient(
        colors: [Dark.primary, Dark.accent],
        startPoint: .leading,
        endPoint: .trailing
    )
    static let wordmark = LinearGradient(
        colors: [Color(rgb: 0xE2D9FF), Color(rgb: 0xF9D6EE)],
        startPoint: .leading,
        endPoint: .trailing
    )
    static let mark = LinearGradient(
        colors: [Dark.markStart, Dark.markEnd],
        startPoint: .topLeading,
        endPoint: .bottomTrailing
    )
    static let darkGlow = RadialGradient(
        colors: [Dark.primary.opacity(0.18), .clear],
        center: .center,
        startRadius: 0,
        endRadius: 460
    )
}
