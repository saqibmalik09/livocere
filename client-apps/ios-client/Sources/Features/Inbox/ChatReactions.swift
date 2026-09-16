import SwiftUI
import UIKit

private let QuickReactions = ["❤️", "😂", "😮", "😢", "😡", "👍"]
private let EmojiSmileys = [
    "😀", "😃", "😄", "😁", "😆", "😅", "🤣", "😂", "🙂", "😊", "😍", "🥰",
    "😘", "🤩", "🥳", "😏", "😒", "😞", "😔", "😢", "😭", "😤", "😠", "😡",
]
private let EmojiGestures = [
    "👋", "🤚", "🖐", "✋", "🤙", "👌", "✌️", "🤞", "🤟", "🤘", "👍", "👎",
    "👏", "🙌", "🫶", "🤝", "🙏", "💪",
]
private let EmojiRecent = ["🤔", "😏", "🙌", "🙏", "😎", "🤩", "💀", "😢", "🥹", "❤️", "😂", "👍"]

struct MessageActionOverlay: View {
    let msg: ChatMessage
    let vanish: Bool
    let selectedEmoji: String?
    let onReact: (String) -> Void
    let onPlus: () -> Void
    let onReply: () -> Void
    let onForward: () -> Void
    let onCopy: () -> Void
    let onDownload: () -> Void
    let onMore: () -> Void
    let onDelete: () -> Void
    let onUnsend: () -> Void
    let onDismiss: () -> Void
    @Environment(\.uiScale) private var scale
    @State private var expandDel = false

    var body: some View {
        ZStack(alignment: msg.mine ? .trailing : .leading) {
            Color.black.opacity(0.45).ignoresSafeArea().onTapGesture(perform: onDismiss)
            VStack(alignment: msg.mine ? .trailing : .leading, spacing: 6 * scale) {
                HStack(spacing: 2 * scale) {
                    ForEach(QuickReactions, id: \.self) { em in
                        Button { onReact(em) } label: {
                            AppText(em, style: Type.label, sizeOverride: 26)
                                .frame(width: 40 * scale, height: 40 * scale)
                                .background(selectedEmoji == em ? Color(rgb: 0xF3E8FF) : Color.clear)
                                .clipShape(Circle())
                        }
                    }
                    Button(action: onPlus) {
                        Circle()
                            .fill(Color(rgb: 0xF0F0F0))
                            .frame(width: 40 * scale, height: 40 * scale)
                            .overlay(ChatIco.plus(Color(rgb: 0x555555), side: 18 * scale))
                    }
                }
                .padding(.horizontal, 6 * scale)
                .padding(.vertical, 4 * scale)
                .background(Color.white.opacity(0.97))
                .clipShape(Capsule())

                VStack(spacing: 0) {
                    action(Copy.t(.inboxReply), { ChatIco.reply(Color(rgb: 0x333333), side: 18 * scale) }, onReply)
                    action(Copy.t(.inboxForward), { ChatIco.forward(Color(rgb: 0x333333), side: 18 * scale) }, onForward)
                    action(Copy.t(.inboxDeleteMsg), { ChatIco.trash(Color(rgb: 0xEF4444), side: 18 * scale) }, { expandDel.toggle() }, red: true)
                    if expandDel {
                        action(Copy.t(.inboxFromYou), { ChatIco.trash(Color(rgb: 0x333333), side: 16 * scale) }, onDelete)
                        if msg.mine {
                            action(Copy.t(.inboxEveryone), { ChatIco.unsend(Color(rgb: 0xEF4444), side: 16 * scale) }, onUnsend, red: true)
                        }
                    }
                    action(Copy.t(.inboxCopyAction), { ChatIco.copyLines(Color(rgb: 0x333333), side: 18 * scale) }, onCopy)
                    if msg.kind == .image || msg.kind == .video {
                        action(Copy.t(.inboxDownload), { ChatIco.download(Color(rgb: 0x333333), side: 18 * scale) }, onDownload)
                    }
                    action(Copy.t(.inboxMore), { ChatIco.moreH(Color(rgb: 0x333333), side: 18 * scale) }, onMore, last: true)
                }
                .frame(width: 210 * scale, alignment: .leading)
                .background(Color.white)
                .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
            }
            .padding(.horizontal, 10 * scale)
            .frame(maxWidth: 280 * scale, alignment: msg.mine ? .trailing : .leading)
        }
    }

    private func action<V: View>(_ label: String, _ icon: () -> V, _ tap: @escaping () -> Void, red: Bool = false, last: Bool = false) -> some View {
        Button(action: tap) {
            HStack(spacing: 12 * scale) {
                icon().frame(width: 18 * scale, height: 18 * scale)
                AppText(label, style: Type.labelStrong, color: red ? Color(rgb: 0xEF4444) : Color(rgb: 0x111111), sizeOverride: 14)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 16 * scale)
            .padding(.vertical, 12 * scale)
            .overlay(alignment: .bottom) {
                if !last { Color(rgb: 0xF5F5F5).frame(height: 1) }
            }
        }
    }
}

struct MsgMoreSheet: View {
    let msg: ChatMessage
    let pinned: Bool
    let onPin: () -> Void
    let onInfo: () -> Void
    let onReport: () -> Void
    let onTranslate: () -> Void
    let onDismiss: () -> Void
    @Environment(\.uiScale) private var scale

    var body: some View {
        ZStack(alignment: .bottom) {
            Color.black.opacity(0.4).ignoresSafeArea().onTapGesture(perform: onDismiss)
            VStack(spacing: 0) {
                Capsule().fill(Color(rgb: 0xE0E0E0)).frame(width: 40 * scale, height: 4 * scale).padding(.top, 10 * scale)
                moreRow(Copy.t(pinned ? .inboxMsgUnpin : .inboxMsgPin), { ChatIco.pin(pinned ? Dark.primary : Color(rgb: 0x333333), side: 18 * scale, filled: pinned) }, onPin)
                if msg.mine {
                    moreRow(Copy.t(.inboxInfo), { ChatIco.info(Color(rgb: 0x333333), side: 18 * scale) }, onInfo)
                }
                moreRow(Copy.t(.inboxReport), { ChatIco.report(Color(rgb: 0xEF4444), side: 18 * scale) }, onReport, red: true)
                moreRow(Copy.t(.inboxTranslate), { ChatIco.translate(Color(rgb: 0x333333), side: 18 * scale) }, onTranslate, last: true)
            }
            .padding(.bottom, 12 * scale)
            .background(Color.white)
            .clipShape(RoundedRectangle(cornerRadius: 24 * scale, style: .continuous))
        }
    }

    private func moreRow<V: View>(_ label: String, _ icon: () -> V, _ tap: @escaping () -> Void, red: Bool = false, last: Bool = false) -> some View {
        Button(action: tap) {
            HStack(spacing: 12 * scale) {
                icon().frame(width: 18 * scale, height: 18 * scale)
                AppText(label, style: Type.labelStrong, color: red ? Color(rgb: 0xEF4444) : Color(rgb: 0x111111), sizeOverride: 14)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 16 * scale)
            .padding(.vertical, 14 * scale)
            .overlay(alignment: .bottom) {
                if !last { Color(rgb: 0xF5F5F5).frame(height: 1) }
            }
        }
    }
}

struct EmojiPickSheet: View {
    let selected: String?
    let onPick: (String) -> Void
    let onDismiss: () -> Void
    @Environment(\.uiScale) private var scale
    @State private var query = ""
    @State private var cat = 0

    private var pool: [String] {
        if query.isEmpty {
            return [EmojiRecent, EmojiSmileys, EmojiGestures][min(max(cat, 0), 2)]
        }
        return Array(Set(EmojiRecent + EmojiSmileys + EmojiGestures))
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            Color.black.opacity(0.5).ignoresSafeArea().onTapGesture(perform: onDismiss)
            VStack(spacing: 0) {
                Capsule().fill(Color(rgb: 0xE0E0E0)).frame(width: 40 * scale, height: 4 * scale).padding(.top, 10 * scale)
                HStack(spacing: 8 * scale) {
                    ChatIco.search(Color(rgb: 0x9CA3AF), side: 16 * scale)
                    TextField(Copy.t(.inboxSearchShort), text: $query)
                        .font(.system(size: 14 * scale))
                }
                .padding(.horizontal, 14 * scale)
                .padding(.vertical, 9 * scale)
                .background(Color(rgb: 0xF3F4F6))
                .clipShape(Capsule())
                .padding(.horizontal, 16 * scale)
                .padding(.vertical, 6 * scale)

                ScrollView {
                    VStack(alignment: .leading, spacing: 10 * scale) {
                        if query.isEmpty {
                            HStack {
                                AppText(Copy.t(.inboxYourReactions), style: Type.labelBold, color: Color(rgb: 0x111111), sizeOverride: 15)
                                Spacer()
                                AppText(Copy.t(.inboxCustomize), style: Type.labelBold, color: Color(rgb: 0x3B82F6), sizeOverride: 13)
                            }
                            HStack(spacing: 8 * scale) {
                                ForEach(QuickReactions, id: \.self) { em in
                                    Button { onPick(em) } label: {
                                        AppText(em, style: Type.label, sizeOverride: 28)
                                            .frame(maxWidth: .infinity)
                                            .padding(.vertical, 8 * scale)
                                            .background(selected == em ? Color(rgb: 0xF3E8FF) : Color(rgb: 0xF9FAFB))
                                            .clipShape(RoundedRectangle(cornerRadius: 16 * scale))
                                    }
                                }
                            }
                        }
                        LazyVGrid(columns: Array(repeating: GridItem(.flexible()), count: 6), spacing: 8 * scale) {
                            ForEach(pool, id: \.self) { em in
                                Button { onPick(em) } label: {
                                    AppText(em, style: Type.label, sizeOverride: 26)
                                        .frame(maxWidth: .infinity)
                                        .padding(.vertical, 6 * scale)
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 16 * scale)
                }
                .frame(maxHeight: 320 * scale)

                HStack {
                    ForEach(Array(["🕒", "😊", "🤟"].enumerated()), id: \.offset) { i, mark in
                        Button { cat = i; query = "" } label: {
                            VStack(spacing: 4 * scale) {
                                AppText(mark, style: Type.label, sizeOverride: 20)
                                Capsule()
                                    .fill(cat == i && query.isEmpty ? Dark.primary : Color.clear)
                                    .frame(width: 20 * scale, height: 2 * scale)
                            }
                            .frame(maxWidth: .infinity)
                        }
                    }
                }
                .padding(.bottom, 10 * scale)
            }
            .background(Color.white)
            .clipShape(RoundedRectangle(cornerRadius: 24 * scale, style: .continuous))
        }
    }
}

struct ForwardPickSheet: View {
    let inbox: InboxController
    let preview: String
    let onDismiss: () -> Void
    let onSend: ([InboxChat], String) -> Void
    @Environment(\.uiScale) private var scale
    @State private var query = ""
    @State private var note = ""
    @State private var picked: Set<Int> = []

    @State private var frac: CGFloat = 0.52
    @State private var startFrac: CGFloat = 0.52

    private var people: [InboxChat] {
        inbox.chats.filter { !$0.group && (query.isEmpty || $0.name.localizedCaseInsensitiveContains(query) || $0.handle.localizedCaseInsensitiveContains(query)) }
    }

    private var shown: [InboxChat] {
        let extra = Int(((frac - 0.48) / 0.44) * 18)
        return Array(people.prefix(max(6, 6 + extra)))
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            Color.black.opacity(0.45).ignoresSafeArea().onTapGesture(perform: onDismiss)
            VStack(spacing: 0) {
                Color.clear.frame(height: 28 * scale)
                    .overlay(Capsule().fill(Color(rgb: 0xE0E0E0)).frame(width: 40 * scale, height: 4 * scale))
                    .contentShape(Rectangle())
                    .gesture(
                        DragGesture(minimumDistance: 2)
                            .onChanged { v in
                                let h = UIScreen.main.bounds.height
                                frac = min(0.90, max(0.42, startFrac - v.translation.height / h))
                            }
                            .onEnded { _ in startFrac = frac }
                    )
                    .onAppear { startFrac = frac }
                HStack {
                    AppText(Copy.t(.inboxForward), style: Type.labelBold, color: Color(rgb: 0x111111), sizeOverride: 16)
                    Spacer()
                    Button(action: onDismiss) { ChatIco.close(Color(rgb: 0x999999), side: 16 * scale) }
                }
                .padding(.horizontal, 16 * scale)
                .padding(.vertical, 8 * scale)
                VStack(alignment: .leading, spacing: 2 * scale) {
                    AppText(Copy.t(.inboxForwarding), style: Type.labelBold, color: Dark.primary, sizeOverride: 12)
                    AppText(preview, style: Type.caption, color: Color(rgb: 0x555555), sizeOverride: 13, lineLimit: 1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 12 * scale)
                .padding(.vertical, 10 * scale)
                .background(Color(rgb: 0xF8F8FF))
                .clipShape(RoundedRectangle(cornerRadius: 12 * scale))
                .padding(.horizontal, 16 * scale)
                HStack(spacing: 8 * scale) {
                    ChatIco.search(Color(rgb: 0x888888), side: 16 * scale)
                    TextField(Copy.t(.inboxSearchShort), text: $query)
                        .font(.system(size: 14 * scale))
                }
                .padding(.horizontal, 14 * scale)
                .padding(.vertical, 8 * scale)
                .background(Color(rgb: 0xF3F4F6))
                .clipShape(Capsule())
                .padding(16 * scale)

                ScrollView {
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible()), count: 3), spacing: 16 * scale) {
                        ForEach(shown) { c in
                            let on = picked.contains(c.id)
                            Button {
                                if on { picked.remove(c.id) } else { picked.insert(c.id) }
                            } label: {
                                VStack(spacing: 6 * scale) {
                                    ZStack(alignment: .bottomTrailing) {
                                        Circle()
                                            .fill(Color(rgb: c.color))
                                            .frame(width: 64 * scale, height: 64 * scale)
                                            .overlay(AppText(c.initials, style: Type.labelBold, color: .white, sizeOverride: 18))
                                            .overlay(Circle().stroke(on ? Color(rgb: c.color) : Color.clear, lineWidth: 3))
                                        if on {
                                            Circle()
                                                .fill(Color(rgb: 0x3B82F6))
                                                .frame(width: 20 * scale, height: 20 * scale)
                                                .overlay(Circle().stroke(Color.white, lineWidth: 2))
                                                .overlay(ChatIco.tick(.white, side: 10 * scale))
                                        }
                                    }
                                    AppText(c.name, style: Type.micro, color: Color(rgb: 0x333333), sizeOverride: 11, lineLimit: 1)
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 12 * scale)
                }
                .frame(maxHeight: .infinity)

                VStack(spacing: 10 * scale) {
                    TextField(Copy.t(.inboxWriteMsg), text: $note)
                        .padding(.horizontal, 14 * scale)
                        .padding(.vertical, 10 * scale)
                        .background(Color(rgb: 0xF3F4F6))
                        .clipShape(RoundedRectangle(cornerRadius: 12 * scale))
                    let ready = !picked.isEmpty
                    Button {
                        onSend(inbox.chats.filter { picked.contains($0.id) }, note.trimmingCharacters(in: .whitespacesAndNewlines))
                    } label: {
                        AppText(
                            ready ? "\(Copy.t(.inboxSendBtn)) (\(picked.count))" : Copy.t(.inboxSendBtn),
                            style: Type.labelBold,
                            color: ready ? .white : Color(rgb: 0x9CA3AF),
                            sizeOverride: 16
                        )
                        .frame(maxWidth: .infinity)
                        .frame(height: 48 * scale)
                        .background(ready ? AnyShapeStyle(Gradients.brand) : AnyShapeStyle(Color(rgb: 0xE5E7EB)))
                        .clipShape(Capsule())
                    }
                    .disabled(!ready)
                }
                .padding(.horizontal, 16 * scale)
                .padding(.vertical, 10 * scale)
            }
            .background(Color.white)
            .clipShape(RoundedRectangle(cornerRadius: 24 * scale, style: .continuous))
            .frame(maxHeight: UIScreen.main.bounds.height * frac)
        }
        .onAppear {
            UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
        }
    }
}

struct MessageInfoSheet: View {
    let msg: ChatMessage
    let theme: ChatTheme
    let onDismiss: () -> Void
    @Environment(\.uiScale) private var scale

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Button(action: onDismiss) {
                    Image(systemName: "chevron.left")
                        .font(.system(size: 16 * scale, weight: .semibold))
                        .foregroundColor(Light.text)
                        .frame(width: 36 * scale, height: 36 * scale)
                }
                AppText(Copy.t(.inboxInfo), style: Type.labelBold, color: Color(rgb: 0x111111), sizeOverride: 17)
                Spacer()
            }
            .padding(.horizontal, 8 * scale)
            .padding(.vertical, 12 * scale)
            Group {
                if msg.kind == .image || msg.kind == .video || msg.kind == .ai {
                    LocalThumb(url: msg.mediaURL, fallback: theme.start)
                        .frame(maxWidth: .infinity)
                        .frame(height: 280 * scale)
                        .clipped()
                } else {
                    AppText(msg.text.isEmpty ? preview(of: msg) : msg.text, style: Type.label, color: .white)
                        .padding(.horizontal, 14 * scale)
                        .padding(.vertical, 10 * scale)
                }
            }
            .frame(maxWidth: .infinity, alignment: .trailing)
            .background(LinearGradient(colors: [Color(rgb: theme.start), Color(rgb: theme.end)], startPoint: .leading, endPoint: .trailing))
            .clipShape(RoundedRectangle(cornerRadius: 14 * scale))
            .padding(14 * scale)
            .overlay(RoundedRectangle(cornerRadius: 16 * scale).stroke(Color(rgb: 0x22C55E), lineWidth: 2))
            .padding(.horizontal, 16 * scale)

            VStack(spacing: 0) {
                infoLine(Copy.t(.inboxSeen), Copy.t(.inboxJustNow), true)
                infoLine(Copy.t(.inboxDelivered), Copy.t(.inboxMinutesAgo, ["n": "4"]), false)
            }
            .overlay(RoundedRectangle(cornerRadius: 16 * scale).stroke(Color(rgb: 0xF0F0F0), lineWidth: 1))
            .padding(.horizontal, 16 * scale)
            Spacer()
        }
        .background(Color.white.ignoresSafeArea())
    }

    private func infoLine(_ title: String, _ sub: String, _ seen: Bool) -> some View {
        HStack(spacing: 12 * scale) {
            ChatIco.doubleTick(read: seen, side: 16 * scale)
            VStack(alignment: .leading, spacing: 2 * scale) {
                AppText(title, style: Type.labelBold, color: Color(rgb: 0x111111), sizeOverride: 15)
                AppText(sub, style: Type.caption, color: Color(rgb: 0x888888), sizeOverride: 12)
            }
            Spacer()
        }
        .padding(.horizontal, 18 * scale)
        .padding(.vertical, 16 * scale)
    }
}
