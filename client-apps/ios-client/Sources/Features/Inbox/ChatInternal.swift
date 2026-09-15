import SwiftUI

struct ChatProfileView: View {
    let chat: InboxChat
    @ObservedObject var inbox: InboxController
    @Binding var pane: ThreadPane
    let onBack: () -> Void

    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        switch pane {
        case .search: SearchChatView(chat: chat, inbox: inbox, onBack: onBack)
        case .theme: ThemePickerView(inbox: inbox, onBack: onBack)
        case .nicknames: NicknamesView(chat: chat, inbox: inbox, onBack: onBack)
        case .disappear: DisappearView(inbox: inbox, onBack: onBack)
        case .media: ChatMediaView(chat: chat, inbox: inbox, onBack: onBack)
        default: main
        }
    }

    private var main: some View {
        VStack(spacing: 0) {
            HStack {
                back
                Spacer()
            }
            .padding(.horizontal, 12 * scale)
            .padding(.top, insets.top)
            VStack(spacing: 12 * scale) {
                initials(chat.initials, color: chat.color, group: chat.group, size: 96 * scale)
                AppText(inbox.displayName(chat), style: Type.h2, color: Light.text, sizeOverride: 22)
                AppText(chat.group ? Copy.t(.inboxOnlineShort, ["n": "\(max(chat.members.count, 1))"]) : chat.handle, style: Type.caption, color: Light.sub)
            }
            .padding(.top, 16 * scale)
            HStack {
                profileAction(Copy.t(.inboxProfile), { }) { ChatIco.person(Light.text, side: 22 * scale) }
                profileAction("Search", { pane = .search }) { ChatIco.search(Light.text, side: 22 * scale) }
                profileAction(inbox.muted.contains(chat.id) ? Copy.t(.inboxUnmute) : Copy.t(.inboxMute), { inbox.toggleMute(chat.id) }) {
                    ChatIco.bell(inbox.muted.contains(chat.id) ? Color(rgb: 0xEF4444) : Light.text, side: 22 * scale, muted: inbox.muted.contains(chat.id))
                }
                profileAction(Copy.t(.inboxOptions), { }) { ChatIco.moreH(Color(rgb: 0x444444), side: 22 * scale) }
            }
            .padding(.vertical, 20 * scale)
            row(Copy.t(.inboxMedia)) { pane = .media }
            row(Copy.t(.inboxNicknames)) { pane = .nicknames }
            row(Copy.t(.inboxDisappear)) { pane = .disappear }
            HStack(spacing: 14 * scale) {
                Circle().fill(Color(rgb: 0xF0FFF4)).frame(width: 38 * scale, height: 38 * scale)
                    .overlay(ChatIco.mediaVis(Color(rgb: 0x10B981), side: 18 * scale))
                VStack(alignment: .leading, spacing: 2) {
                    AppText(Copy.t(.inboxMediaVis), style: Type.labelStrong, color: Light.text, sizeOverride: 14)
                    AppText(Copy.t(inbox.mediaVisibility ? .inboxSavingMedia : .inboxNotSavingMedia), style: Type.caption, color: Light.sub, sizeOverride: 12)
                }
                Spacer()
                Button { inbox.mediaVisibility.toggle() } label: {
                    Capsule().fill(inbox.mediaVisibility ? Color(rgb: 0x10B981) : Color(rgb: 0xD1D5DB))
                        .frame(width: 44 * scale, height: 26 * scale)
                        .overlay(alignment: inbox.mediaVisibility ? .trailing : .leading) {
                            Circle().fill(Color.white).frame(width: 20 * scale, height: 20 * scale).padding(3 * scale)
                        }
                }
            }
            .padding(.horizontal, 16 * scale)
            .padding(.vertical, 13 * scale)
            if !chat.group {
                row(Copy.t(.inboxCreateGroup)) { }
            }
            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Light.background.ignoresSafeArea())
    }

    private var back: some View {
        Button(action: onBack) {
            Image(systemName: "chevron.left")
                .font(.system(size: 16 * scale, weight: .semibold))
                .foregroundColor(Light.text)
                .frame(width: 36 * scale, height: 36 * scale)
        }
    }

    private func profileAction<V: View>(_ label: String, _ action: @escaping () -> Void, @ViewBuilder icon: () -> V) -> some View {
        Button(action: action) {
            VStack(spacing: 6 * scale) {
                Circle().fill(Color(rgb: 0xF5F5F5)).frame(width: 52 * scale, height: 52 * scale)
                    .overlay(icon())
                AppText(label, style: Type.micro, color: Light.textSoft, sizeOverride: 11)
            }
            .frame(maxWidth: .infinity)
        }
        .buttonStyle(PressScaleStyle())
    }

    private func row(_ label: String, _ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack {
                AppText(label, style: Type.labelStrong, color: Light.text)
                Spacer()
                Image(systemName: "chevron.right").font(.system(size: 12 * scale)).foregroundColor(Light.muted)
            }
            .padding(.horizontal, 20 * scale)
            .padding(.vertical, 16 * scale)
        }
    }
}

struct SearchChatView: View {
    let chat: InboxChat
    @ObservedObject var inbox: InboxController
    let onBack: () -> Void
    @State private var query = ""
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        let msgs = inbox.threads[chat.id] ?? []
        let results = query.isEmpty ? [] : msgs.filter { $0.text.localizedCaseInsensitiveContains(query) }
        VStack(spacing: 0) {
            HStack {
                Button(action: onBack) {
                    Image(systemName: "chevron.left").foregroundColor(Light.text).frame(width: 36 * scale, height: 36 * scale)
                }
                TextField(Copy.t(.inboxSearchChat), text: $query)
                    .padding(10 * scale)
                    .background(Color(rgb: 0xF5F5F5))
                    .clipShape(RoundedRectangle(cornerRadius: 12 * scale))
            }
            .padding(.horizontal, 12 * scale)
            .padding(.top, insets.top)
            if query.isEmpty {
                Spacer()
                AppText(Copy.t(.inboxTypeSearch), style: Type.caption, color: Light.sub)
                Spacer()
            } else if results.isEmpty {
                Spacer()
                AppText(Copy.t(.inboxNoResults, ["q": query]), style: Type.caption, color: Light.sub)
                Spacer()
            } else {
                List(results) { msg in
                    VStack(alignment: .leading) {
                        AppText(msg.mine ? "You" : chat.name, style: Type.labelBold, color: Light.text, sizeOverride: 13)
                        AppText(msg.text, style: Type.caption, color: Light.sub, lineLimit: 1)
                    }
                }
                .listStyle(.plain)
            }
        }
        .background(Light.background.ignoresSafeArea())
    }
}

struct ThemePickerView: View {
    @ObservedObject var inbox: InboxController
    let onBack: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        let sel = min(inbox.themeIndex, chatThemes.count - 1)
        let theme = chatThemes[sel]
        VStack(alignment: .leading, spacing: 12 * scale) {
            header(Copy.t(.inboxChatTheme))
            RoundedRectangle(cornerRadius: 16 * scale)
                .fill(Color(rgb: theme.bg))
                .frame(height: 140 * scale)
                .overlay(
                    VStack(alignment: .trailing) {
                        Spacer()
                        AppText("Hey, looking great! 👋", style: Type.caption, color: .white)
                            .padding(8 * scale)
                            .background(LinearGradient(colors: [Color(rgb: theme.start), Color(rgb: theme.end)], startPoint: .leading, endPoint: .trailing))
                            .clipShape(RoundedRectangle(cornerRadius: 14 * scale))
                    }
                    .padding(12 * scale)
                )
                .padding(.horizontal, 16 * scale)
            LazyVGrid(columns: Array(repeating: GridItem(.flexible()), count: 3), spacing: 14 * scale) {
                ForEach(Array(chatThemes.enumerated()), id: \.offset) { i, t in
                    Button { inbox.themeIndex = i } label: {
                        VStack {
                            RoundedRectangle(cornerRadius: 14 * scale)
                                .fill(LinearGradient(colors: [Color(rgb: t.start), Color(rgb: t.end)], startPoint: .topLeading, endPoint: .bottomTrailing))
                                .aspectRatio(1, contentMode: .fit)
                                .overlay(RoundedRectangle(cornerRadius: 14 * scale).stroke(i == sel ? Color(rgb: 0x111111) : Color.clear, lineWidth: 3))
                            AppText(t.label, style: Type.micro, color: i == sel ? Light.text : Light.sub, sizeOverride: 11)
                        }
                    }
                }
            }
            .padding(16 * scale)
            Spacer()
        }
        .background(Light.background.ignoresSafeArea())
    }

    private func header(_ title: String) -> some View {
        HStack {
            Button(action: onBack) {
                Image(systemName: "chevron.left").foregroundColor(Light.text).frame(width: 36 * scale, height: 36 * scale)
            }
            AppText(title, style: Type.labelBold, color: Light.text, sizeOverride: 16)
            Spacer()
        }
        .padding(.horizontal, 12 * scale)
        .padding(.top, insets.top)
    }
}

struct NicknamesView: View {
    let chat: InboxChat
    @ObservedObject var inbox: InboxController
    let onBack: () -> Void
    @State private var editing: InboxMember?
    @State private var draft = ""
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        let people = (chat.group ? chat.members : [InboxMember(name: chat.name, handle: chat.handle, initials: chat.initials, color: chat.color)])
            + [InboxMember(name: "You", handle: "me", initials: "ME", color: 0x8B5CF6)]
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Button(action: onBack) {
                    Image(systemName: "chevron.left").foregroundColor(Light.text).frame(width: 36 * scale, height: 36 * scale)
                }
                AppText(Copy.t(.inboxNicknames), style: Type.labelBold, color: Light.text, sizeOverride: 16)
                Spacer()
            }
            .padding(.horizontal, 12 * scale)
            .padding(.top, insets.top)
            AppText("Set a nickname for anyone in this chat. Only you can see it.", style: Type.caption, color: Light.sub)
                .padding(16 * scale)
            ForEach(people) { m in
                Button {
                    editing = m
                    draft = inbox.nicknames[m.handle] ?? ""
                } label: {
                    HStack {
                        initials(m.initials, color: m.color, group: false, size: 44 * scale)
                        VStack(alignment: .leading) {
                            AppText(m.name, style: Type.labelStrong, color: Light.text)
                            AppText(inbox.nicknames[m.handle] ?? Copy.t(.inboxAddNick), style: Type.caption, color: inbox.nicknames[m.handle] != nil ? Dark.primary : Light.muted)
                        }
                        Spacer()
                    }
                    .padding(.horizontal, 16 * scale)
                    .padding(.vertical, 12 * scale)
                }
            }
            Spacer()
        }
        .background(Light.background.ignoresSafeArea())
        .sheet(item: $editing) { m in
            VStack(spacing: 14 * scale) {
                initials(m.initials, color: m.color, group: false, size: 48 * scale)
                AppText(m.name, style: Type.labelBold, color: Light.text, sizeOverride: 15)
                TextField(Copy.t(.inboxAddNick), text: $draft)
                    .padding(14 * scale)
                    .background(Color(rgb: 0xF5F5F5))
                    .clipShape(RoundedRectangle(cornerRadius: 12 * scale))
                HStack {
                    Button(Copy.t(.inboxCancel)) { editing = nil }
                        .frame(maxWidth: .infinity, minHeight: 46 * scale)
                        .background(Color(rgb: 0xF0F0F0))
                        .clipShape(RoundedRectangle(cornerRadius: 12 * scale))
                    Button(Copy.t(.profileSave)) {
                        let t = draft.trimmingCharacters(in: .whitespaces)
                        if t.isEmpty { inbox.nicknames[m.handle] = nil } else { inbox.nicknames[m.handle] = t }
                        editing = nil
                    }
                    .frame(maxWidth: .infinity, minHeight: 46 * scale)
                    .foregroundColor(.white)
                    .background(Gradients.brand)
                    .clipShape(RoundedRectangle(cornerRadius: 12 * scale))
                }
            }
            .padding(20 * scale)
        }
    }
}

struct DisappearView: View {
    @ObservedObject var inbox: InboxController
    let onBack: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        let opts: [(VanishTimer, String, String)] = [
            (.off, Copy.t(.inboxOff), "Messages will stay in the chat"),
            (.seen, Copy.t(.inboxOnceSeen), "Disappear after being viewed"),
            (.hours, Copy.t(.inboxHours), "Disappear 24 hours after sent"),
            (.days, Copy.t(.inboxDays), "Disappear 7 days after sent"),
        ]
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Button(action: onBack) {
                    Image(systemName: "chevron.left").foregroundColor(Light.text).frame(width: 36 * scale, height: 36 * scale)
                }
                AppText(Copy.t(.inboxDisappear), style: Type.labelBold, color: Light.text, sizeOverride: 16)
                Spacer()
            }
            .padding(.horizontal, 12 * scale)
            .padding(.top, insets.top)
            VStack(spacing: 8 * scale) {
                Circle().fill(Color(rgb: 0xDCFCE7)).frame(width: 100 * scale, height: 100 * scale)
                AppText(Copy.t(.inboxMakeVanish), style: Type.labelBold, color: Light.text, sizeOverride: 17)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 24 * scale)
            ForEach(opts, id: \.1) { opt in
                Button { inbox.vanish = opt.0 } label: {
                    HStack {
                        Circle().stroke(inbox.vanish == opt.0 ? Dark.primary : Light.muted, lineWidth: 2)
                            .frame(width: 22 * scale, height: 22 * scale)
                            .overlay(Circle().fill(inbox.vanish == opt.0 ? Dark.primary : Color.clear).frame(width: 11 * scale, height: 11 * scale))
                        VStack(alignment: .leading) {
                            AppText(opt.1, style: Type.labelStrong, color: Light.text)
                            AppText(opt.2, style: Type.caption, color: Light.sub)
                        }
                        Spacer()
                    }
                    .padding(.horizontal, 20 * scale)
                    .padding(.vertical, 14 * scale)
                }
            }
            Spacer()
        }
        .background(Light.background.ignoresSafeArea())
    }
}

struct ChatMediaView: View {
    let chat: InboxChat
    @ObservedObject var inbox: InboxController
    let onBack: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        let media = (inbox.threads[chat.id] ?? []).filter { $0.kind == .image || $0.kind == .video || $0.mediaURL != nil }
        VStack {
            HStack {
                Button(action: onBack) {
                    Image(systemName: "chevron.left").foregroundColor(Light.text).frame(width: 36 * scale, height: 36 * scale)
                }
                AppText(Copy.t(.inboxMedia), style: Type.labelBold, color: Light.text, sizeOverride: 16)
                Spacer()
            }
            .padding(.horizontal, 12 * scale)
            .padding(.top, insets.top)
            LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 2), count: 3), spacing: 2) {
                ForEach(media) { msg in
                    LocalThumb(url: msg.mediaURL, fallback: chat.color)
                        .aspectRatio(1, contentMode: .fill)
                        .clipped()
                }
            }
            Spacer()
        }
        .background(Light.background.ignoresSafeArea())
    }
}
