import SwiftUI

struct ChatThreadView: View {
    let chat: InboxChat
    @ObservedObject var inbox: InboxController
    let onBack: () -> Void

    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    @State private var pane: ThreadPane = .chat
    @State private var vanish = false
    @State private var menu = false
    @State private var reply: ChatMessage?
    @State private var longPress: Int64 = -1
    @State private var share = false
    @State private var swipe: CGFloat = 0

    var body: some View {
        switch pane {
        case .profile, .search, .theme, .nicknames, .disappear, .media:
            ChatProfileView(chat: chat, inbox: inbox, pane: $pane, onBack: { pane = .chat })
        case .audioCall:
            AudioCallView(chat: chat, onEnd: { pane = .chat }, onVideo: { pane = .videoCall })
        case .videoCall:
            VideoCallView(chat: chat, onEnd: { pane = .chat })
        case .chat:
            chatBody
        }
    }

    private var theme: ChatTheme { chatThemes[min(inbox.themeIndex, chatThemes.count - 1)] }
    private var bg: Color { vanish ? Color(rgb: 0x0D0D12) : Color(rgb: theme.bg) }
    private var msgs: [ChatMessage] { inbox.threads[chat.id] ?? [] }

    private var chatBody: some View {
        VStack(spacing: 0) {
            if vanish {
                AppText(Copy.t(.inboxVanish), style: Type.labelBold, color: .white, sizeOverride: 12)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 6 * scale)
                    .background(Gradients.brand)
            }
            header
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 6 * scale) {
                        ForEach(msgs) { msg in
                            bubble(msg)
                                .id(msg.id)
                                .onLongPressGesture { longPress = msg.id }
                        }
                    }
                    .padding(.horizontal, 12 * scale)
                    .padding(.vertical, 8 * scale)
                    .padding(.bottom, 88 * scale)
                }
                .onChange(of: msgs.count) { _ in
                    if let last = msgs.last?.id {
                        proxy.scrollTo(last, anchor: .bottom)
                    }
                }
            }
            .overlay(alignment: .bottom) {
                vanishHint
            }
            ChatComposer(inbox: inbox, chat: chat, vanish: vanish, reply: $reply)
        }
        .background(bg.ignoresSafeArea())
        .overlay(menuOverlay)
        .overlay(reactOverlay)
        .navigationBarHidden(true)
    }

    private var header: some View {
        HStack(spacing: 8 * scale) {
            Button(action: onBack) {
                Image(systemName: "chevron.left")
                    .font(.system(size: 16 * scale, weight: .semibold))
                    .foregroundColor(vanish ? .white : Light.text)
                    .frame(width: 36 * scale, height: 36 * scale)
            }
            Button { pane = .profile } label: {
                HStack(spacing: 10 * scale) {
                    initials(chat.initials, color: chat.color, group: chat.group, size: 40)
                    VStack(alignment: .leading, spacing: 2) {
                        AppText(inbox.displayName(chat), style: Type.labelBold, color: vanish ? .white : Light.text, sizeOverride: 15)
                        AppText(
                            chat.group ? Copy.t(.inboxOnlineShort, ["n": "\(max(chat.members.count, 1))"]) : (vanish ? "Vanish mode on" : Copy.t(.inboxOnline)),
                            style: Type.micro,
                            color: Color(rgb: 0x10B981),
                            sizeOverride: 11
                        )
                    }
                    Spacer(minLength: 0)
                }
            }
            roundBtn { pane = .audioCall } icon: { ChatIco.phone(callIcon, side: 18 * scale) }
            roundBtn { pane = .videoCall } icon: { ChatIco.video(callIcon, side: 18 * scale) }
            roundBtn { menu.toggle() } icon: { ChatIco.moreV(callIcon, side: 16 * scale) }
        }
        .padding(.horizontal, 8 * scale)
        .padding(.top, insets.top)
        .padding(.bottom, 8 * scale)
        .background(bg)
    }

    private func bubble(_ msg: ChatMessage) -> some View {
        HStack {
            if msg.mine { Spacer(minLength: 40 * scale) }
            if !msg.mine && chat.group {
                initials(msg.initials, color: msg.color, group: false, size: 28)
            }
            VStack(alignment: msg.mine ? .trailing : .leading, spacing: 4 * scale) {
                if !msg.mine && chat.group {
                    AppText(msg.from, style: Type.micro, color: Color(rgb: msg.color), sizeOverride: 10)
                }
                VStack(alignment: msg.mine ? .trailing : .leading, spacing: 4 * scale) {
                    content(msg)
                    HStack(spacing: 4 * scale) {
                        AppText(msg.time, style: Type.micro, color: msg.mine ? Color.white.opacity(0.7) : Light.muted, sizeOverride: 10)
                        if msg.mine { ChatIco.doubleTick(read: true, side: 16 * scale) }
                    }
                }
                .padding(.horizontal, 12 * scale)
                .padding(.vertical, 8 * scale)
                .background(
                    Group {
                        if msg.mine {
                            LinearGradient(colors: [Color(rgb: theme.start), Color(rgb: theme.end)], startPoint: .leading, endPoint: .trailing)
                        } else {
                            LinearGradient(colors: [vanish ? Color.white.opacity(0.08) : Color(rgb: 0xF0F0F0)], startPoint: .leading, endPoint: .trailing)
                        }
                    }
                )
                .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
                if let reaction = msg.reaction {
                    AppText(reaction, style: Type.caption, sizeOverride: 13)
                        .padding(.horizontal, 6 * scale)
                        .background(Color.white)
                        .clipShape(Capsule())
                }
            }
            if !msg.mine { Spacer(minLength: 40 * scale) }
        }
    }

    @ViewBuilder
    private func content(_ msg: ChatMessage) -> some View {
        let color: Color = msg.mine ? .white : (vanish ? Color.white.opacity(0.9) : Light.text)
        switch msg.kind {
        case .image, .video, .ai:
            LocalThumb(url: msg.mediaURL, fallback: chat.color)
                .frame(width: 200 * scale, height: 140 * scale)
                .clipShape(RoundedRectangle(cornerRadius: 10 * scale))
        case .voice: AppText("🎤 \(msg.text)", style: Type.label, color: color)
        case .contact: AppText("👤 \(msg.text)", style: Type.label, color: color)
        case .location: AppText("📍 \(msg.text)", style: Type.label, color: color)
        case .document: AppText("📄 \(msg.text)", style: Type.label, color: color)
        case .poll: AppText("📊 \(msg.text)", style: Type.label, color: color)
        case .event: AppText("📅 \(msg.text)", style: Type.label, color: color)
        case .text: AppText(msg.text, style: Type.label, color: color)
        }
    }

    private var callIcon: Color { vanish ? Color.white.opacity(0.7) : Color(rgb: 0x555555) }

    private func roundBtn<V: View>(_ action: @escaping () -> Void, @ViewBuilder icon: () -> V) -> some View {
        Button(action: action) {
            Circle()
                .fill(vanish ? Color.white.opacity(0.08) : Color(rgb: 0xF5F5F5))
                .frame(width: 36 * scale, height: 36 * scale)
                .overlay(icon())
        }
    }

    private var vanishHint: some View {
        VStack(spacing: 8 * scale) {
            VanishProgressRing(progress: min(1, swipe / 90), vanish: vanish)
            AppText(
                Copy.t(vanish ? .inboxVanishHintOff : .inboxVanishHintOn),
                style: Type.caption,
                color: vanish ? Color.white.opacity(0.45) : Color.black.opacity(0.35),
                sizeOverride: 11
            )
        }
        .padding(.bottom, 8 * scale)
        .gesture(
            DragGesture(minimumDistance: 8)
                .onChanged { v in swipe = max(0, min(90, -v.translation.height)) }
                .onEnded { _ in
                    if swipe >= 90 {
                        vanish.toggle()
                        inbox.vanish = vanish ? .seen : .off
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                    swipe = 0
                }
        )
    }

    @ViewBuilder
    private var menuOverlay: some View {
        if menu {
            ZStack(alignment: .topTrailing) {
                Color.black.opacity(0.01).ignoresSafeArea().onTapGesture { menu = false }
                VStack(alignment: .leading, spacing: 0) {
                    menuRow(Copy.t(.inboxReadReceipts)) { inbox.readReceipts.toggle() }
                    menuRow(Copy.t(.inboxMedia)) { menu = false; pane = .media }
                    menuRow(Copy.t(.inboxMarkRead)) { menu = false; inbox.markRead(chat.id) }
                    menuRow(Copy.t(.inboxMuteNotifs)) { menu = false; inbox.toggleMute(chat.id) }
                    menuRow(Copy.t(.inboxShareProfile)) { menu = false; share = true }
                    menuRow(Copy.t(.inboxClearChat), danger: true) { menu = false; inbox.clear(chatId: chat.id) }
                }
                .frame(width: 220 * scale)
                .background(vanish ? Color(rgb: 0x1A1A2E) : Color.white)
                .clipShape(RoundedRectangle(cornerRadius: 16 * scale))
                .padding(.trailing, 10 * scale)
                .padding(.top, insets.top + 50 * scale)
            }
        }
    }

    private func menuRow(_ label: String, danger: Bool = false, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            AppText(label, style: Type.labelStrong, color: danger ? Color(rgb: 0xEF4444) : (vanish ? .white : Light.text), sizeOverride: 14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 16 * scale)
                .padding(.vertical, 13 * scale)
        }
    }

    @ViewBuilder
    private var reactOverlay: some View {
        if longPress >= 0, let target = msgs.first(where: { $0.id == longPress }) {
            ZStack {
                Color.black.opacity(0.28).ignoresSafeArea().onTapGesture { longPress = -1 }
                VStack(spacing: 8 * scale) {
                    HStack {
                        ForEach(["❤️", "😂", "🔥", "😍", "😮", "😢", "👍"], id: \.self) { e in
                            Button {
                                inbox.react(chatId: chat.id, msgId: target.id, emoji: e)
                                longPress = -1
                            } label: {
                                AppText(e, style: Type.label, sizeOverride: 20)
                                    .frame(width: 36 * scale, height: 36 * scale)
                            }
                        }
                    }
                    Button { reply = target; longPress = -1 } label: {
                        AppText(Copy.t(.inboxReply), style: Type.labelStrong, color: vanish ? .white : Light.text)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    Button { longPress = -1 } label: {
                        AppText(Copy.t(.inboxForward), style: Type.labelStrong, color: vanish ? .white : Light.text)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    if target.mine {
                        Button { inbox.unsend(chatId: chat.id, msgId: target.id); longPress = -1 } label: {
                            AppText(Copy.t(.inboxUnsend), style: Type.labelStrong, color: Color(rgb: 0xEF4444))
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }
                .padding(12 * scale)
                .background(vanish ? Color(rgb: 0x1A1A2E) : Color.white)
                .clipShape(RoundedRectangle(cornerRadius: 18 * scale))
                .padding(.horizontal, 24 * scale)
            }
        }
    }
}

func initials(_ text: String, color: UInt32, group: Bool, size: CGFloat) -> some View {
    Text(text)
        .font(.system(size: size * 0.32, weight: .bold))
        .foregroundColor(.white)
        .frame(width: size, height: size)
        .background(Color(rgb: color))
        .clipShape(RoundedRectangle(cornerRadius: group ? size * 0.3 : size / 2, style: .continuous))
}
