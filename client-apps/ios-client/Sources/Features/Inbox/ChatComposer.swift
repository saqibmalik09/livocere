import SwiftUI

struct ChatComposer: View {
    @ObservedObject var inbox: InboxController
    let chat: InboxChat
    let vanish: Bool
    @Binding var reply: ChatMessage?
    @Environment(\.uiScale) private var scale

    @State private var draft = ""
    @State private var attach = false
    @State private var recording = false
    @State private var paused = false
    @State private var secs = 0
    @State private var camera = false
    @State private var gallery = false
    @State private var docs = false
    @State private var recorder = VoiceRecorder()

    private var iconTint: Color { vanish ? Color.white.opacity(0.5) : Color(rgb: 0x888888) }

    var body: some View {
        VStack(spacing: 0) {
            if let reply {
                HStack {
                    RoundedRectangle(cornerRadius: 2 * scale).fill(Gradients.brand).frame(width: 3 * scale, height: 28 * scale)
                    VStack(alignment: .leading, spacing: 2) {
                        AppText(Copy.t(.inboxReply), style: Type.labelBold, color: Dark.primary, sizeOverride: 11)
                        AppText(reply.text.isEmpty ? preview(of: reply) : reply.text, style: Type.caption, color: vanish ? Color.white.opacity(0.7) : Light.sub, lineLimit: 1)
                    }
                    Spacer()
                    Button { self.reply = nil } label: {
                        AppText("×", style: Type.labelBold, color: Light.sub, sizeOverride: 18)
                    }
                }
                .padding(.horizontal, 12 * scale)
                .padding(.vertical, 8 * scale)
            }
            if recording {
                voiceBar
            } else {
                HStack(alignment: .bottom, spacing: 8 * scale) {
                    HStack(spacing: 6 * scale) {
                        ChatIco.emoji(iconTint, side: 22 * scale)
                        TextField(Copy.t(.inboxTypeMessage), text: $draft)
                            .font(.system(size: 15 * scale, weight: .medium))
                            .foregroundColor(vanish ? .white : Light.text)
                            .submitLabel(.send)
                            .onSubmit(sendText)
                        Button { attach.toggle() } label: {
                            ChatIco.paperclip(attach ? Dark.primary : iconTint, side: 22 * scale)
                        }
                        .buttonStyle(PressScaleStyle())
                        if draft.trimmingCharacters(in: .whitespaces).isEmpty {
                            Button {
                                camera = true
                                attach = false
                            } label: {
                                ChatIco.camera(iconTint, side: 22 * scale)
                            }
                            .buttonStyle(PressScaleStyle())
                        }
                    }
                    .padding(.leading, 14 * scale)
                    .padding(.trailing, 10 * scale)
                    .padding(.vertical, 8 * scale)
                    .background(vanish ? Color.white.opacity(0.06) : Color(rgb: 0xF0F0F0))
                    .clipShape(RoundedRectangle(cornerRadius: 26 * scale, style: .continuous))
                    Button {
                        if draft.trimmingCharacters(in: .whitespaces).isEmpty {
                            if recorder.start() {
                                recording = true
                                paused = false
                                secs = 0
                                attach = false
                            }
                        } else {
                            sendText()
                        }
                    } label: {
                        Circle()
                            .fill(Gradients.brand)
                            .frame(width: 46 * scale, height: 46 * scale)
                            .overlay {
                                if draft.trimmingCharacters(in: .whitespaces).isEmpty {
                                    ChatIco.mic(.white, side: 22 * scale)
                                } else {
                                    ChatIco.send(.white, side: 18 * scale)
                                }
                            }
                            .shadow(color: Dark.primary.opacity(0.35), radius: 8 * scale, y: 2 * scale)
                    }
                    .buttonStyle(PressScaleStyle(pressedScale: 0.9))
                }
                .padding(.horizontal, 10 * scale)
                .padding(.vertical, 8 * scale)
            }
            if attach && !recording { attachSheet }
        }
        .background(vanish ? Color(rgb: 0x0D0D12) : Color.white)
        .sheet(isPresented: $camera) {
            MediaPicker(source: .camera) { url in
                inbox.send(chatId: chat.id, text: "", kind: .image, media: url, replyTo: reply?.id)
                reply = nil
            }
        }
        .sheet(isPresented: $gallery) {
            MediaPicker(source: .photoLibrary) { url in
                inbox.send(chatId: chat.id, text: "", kind: .image, media: url, replyTo: reply?.id)
                reply = nil
            }
        }
        .sheet(isPresented: $docs) {
            DocumentPick { url in
                inbox.send(chatId: chat.id, text: url.lastPathComponent, kind: .document, media: url, replyTo: reply?.id)
                reply = nil
            }
        }
        .onReceive(Timer.publish(every: 1, on: .main, in: .common).autoconnect()) { _ in
            if recording && !paused { secs += 1 }
        }
        .onDisappear { recorder.cancel() }
    }

    private func sendText() {
        let t = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !t.isEmpty else { return }
        inbox.send(chatId: chat.id, text: t, replyTo: reply?.id)
        draft = ""
        reply = nil
        attach = false
    }

    private var voiceBar: some View {
        VStack(spacing: 8 * scale) {
            HStack(spacing: 8 * scale) {
                Circle().fill(Color(rgb: 0xEF4444)).frame(width: 8 * scale, height: 8 * scale)
                AppText(String(format: "%02d:%02d", secs / 60, secs % 60), style: Type.labelBold, color: vanish ? .white : Light.text)
                Spacer()
            }
            .padding(.horizontal, 16 * scale)
            HStack(spacing: 12 * scale) {
                Button {
                    recorder.cancel()
                    recording = false
                    secs = 0
                } label: {
                    Circle().fill(Color(rgb: 0xFEE2E2)).frame(width: 52 * scale, height: 52 * scale)
                        .overlay(ChatIco.trash(Color(rgb: 0xEF4444), side: 22 * scale))
                }
                Button { paused.toggle() } label: {
                    HStack(spacing: 8 * scale) {
                        if paused { ChatIco.mic(Light.text, side: 18 * scale) }
                        else { ChatIco.pause(Light.text, side: 16 * scale) }
                        AppText(paused ? Copy.t(.inboxResume) : Copy.t(.inboxPause), style: Type.labelBold, color: Light.text, sizeOverride: 15)
                    }
                    .frame(maxWidth: .infinity)
                    .frame(height: 46 * scale)
                    .background(Color(rgb: 0xF5F5F5))
                    .clipShape(Capsule())
                }
                Button {
                    let url = recorder.stop()
                    recording = false
                    let label = String(format: "%02d:%02d", secs / 60, secs % 60)
                    secs = 0
                    inbox.send(chatId: chat.id, text: "\(Copy.t(.inboxVoiceHint)) · \(label)", kind: .voice, media: url, replyTo: reply?.id)
                    reply = nil
                } label: {
                    Circle().fill(Color(rgb: 0x111111)).frame(width: 52 * scale, height: 52 * scale)
                        .overlay(ChatIco.sendTri(.white, side: 18 * scale))
                }
            }
            .padding(.horizontal, 16 * scale)
        }
        .padding(.vertical, 10 * scale)
    }

    private var attachSheet: some View {
        let items: [(CopyKey, Int, () -> Void)] = [
            (.inboxGallery, 0, { gallery = true; attach = false }),
            (.inboxCamera, 1, { camera = true; attach = false }),
            (.inboxContact, 2, { inbox.send(chatId: chat.id, text: "Contact card", kind: .contact); attach = false }),
            (.inboxLocation, 3, { inbox.send(chatId: chat.id, text: "Shared location", kind: .location); attach = false }),
            (.inboxDocument, 4, { docs = true; attach = false }),
            (.inboxPoll, 5, { inbox.send(chatId: chat.id, text: "Weekend practice?", kind: .poll); attach = false }),
            (.inboxEvent, 6, { inbox.send(chatId: chat.id, text: "Collab shoot · Sat 3pm", kind: .event); attach = false }),
            (.inboxAi, 7, { inbox.send(chatId: chat.id, text: "AI image", kind: .ai); attach = false }),
        ]
        return VStack(spacing: 8 * scale) {
            Capsule().fill(Color(rgb: 0xE0E0E0)).frame(width: 36 * scale, height: 4 * scale).padding(.top, 8 * scale)
            LazyVGrid(columns: Array(repeating: GridItem(.flexible()), count: 4), spacing: 12 * scale) {
                ForEach(Array(items.enumerated()), id: \.offset) { _, item in
                    Button(action: item.2) {
                        VStack(spacing: 6 * scale) {
                            Circle().fill(vanish ? Color.white.opacity(0.08) : Color(rgb: 0xF5F5F5))
                                .frame(width: 52 * scale, height: 52 * scale)
                                .overlay(ChatIco.attach(item.1, side: 26 * scale))
                            AppText(Copy.t(item.0), style: Type.micro, color: vanish ? Color.white.opacity(0.75) : Light.textSoft, sizeOverride: 11)
                        }
                    }
                    .buttonStyle(PressScaleStyle())
                }
            }
            HStack {
                AppText(Copy.t(.inboxRecents), style: Type.labelBold, color: vanish ? Color.white.opacity(0.7) : Color(rgb: 0x555555), sizeOverride: 12)
                Spacer()
                Button { gallery = true; attach = false } label: {
                    AppText(Copy.t(.inboxSeeAll), style: Type.labelBold, color: Dark.primary, sizeOverride: 12)
                }
            }
            .padding(.horizontal, 16 * scale)
            .padding(.bottom, 8 * scale)
        }
        .padding(.horizontal, 8 * scale)
        .background(vanish ? Color(rgb: 0x0D0D12) : Color.white)
    }
}
