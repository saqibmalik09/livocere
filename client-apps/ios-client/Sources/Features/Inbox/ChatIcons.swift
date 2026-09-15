import SwiftUI

enum ChatIco {
    static func emoji(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(11, 11, 9, .stroke(tint, 1.5)),
            .data("M7.5 13c.8 1.2 2 2 3.5 2s2.7-0.8 3.5-2", .stroke(tint, 1.4)),
            .circle(8, 9, 1.1, .fill(tint)),
            .circle(14, 9, 1.1, .fill(tint)),
        ], viewport: 22, side: side)
    }

    static func paperclip(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M18 11.5L10 19.5C7.8 21.7 4.3 21.7 2 19.5C-0.2 17.3-0.2 13.8 2 11.5L11 2.5C12.5 1 14.8 1 16.3 2.5C17.8 4 17.8 6.3 16.3 7.8L8.3 15.8C7.5 16.6 6.3 16.6 5.5 15.8C4.7 15 4.7 13.8 5.5 13L12.5 6", .stroke(tint, 1.5)),
        ], viewport: 22, side: side)
    }

    static func camera(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M3 7h16a1 1 0 011 1v10a1 1 0 01-1 1H3a1 1 0 01-1-1V8a1 1 0 011-1z", .stroke(tint, 1.5)),
            .circle(11, 13, 3, .stroke(tint, 1.4)),
            .data("M8 7l1.5-2h3L14 7", .stroke(tint, 1.4)),
        ], viewport: 22, side: side)
    }

    static func mic(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .box(8, 2, 6, 12, 3, .fill(tint)),
            .data("M4 11C4 15.4 7.1 19 11 19C14.9 19 18 15.4 18 11", .stroke(tint, 1.8)),
            .line(11, 19, 11, 21, .stroke(tint, 1.8)),
        ], viewport: 22, side: side)
    }

    static func send(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([.data("M2 9L16 2l-4.5 13.5L9 9 2 9z", .fill(tint))], viewport: 18, side: side)
    }

    static func sendTri(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([.data("M5 3L19 11 5 19z", .fill(tint))], viewport: 22, side: side)
    }

    static func phone(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M3.5 3.5C5 2 6.5 3.5 6.5 3.5L8 5c0.7 0.7 0.7 1.8 0 2.5L7 8.5C7.8 9.8 9.2 11.2 10.5 12l1-0.9c0.7-0.7 1.8-0.7 2.5 0l1.5 1.5c1.5 1.5 0 3 0 3C8 19.5-0.5 11 3.5 3.5z", .fill(tint)),
        ], viewport: 19, side: side)
    }

    static func video(_ tint: Color, side: CGFloat, off: Bool = false) -> some View {
        var shapes: [VShape] = [
            .box(1, 5, 13, 12, 2.5, .fill(tint, alpha: off ? 0.35 : 0.9)),
            .data("M14 9l7-4v12l-7-4V9z", .fill(tint, alpha: off ? 0.35 : 0.9)),
        ]
        if off { shapes.append(.line(1, 21, 21, 1, .stroke(tint, 2))) }
        return VectorCanvas(shapes, viewport: 22, side: side)
    }

    static func hangup(_ tint: Color = .white, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M2 16.5C5.5 10 11 6 14 6C17 6 22.5 10 26 16.5L23 19C22.5 19.5 21.5 19.5 21 18.5L19.5 15.5C19 14.5 19.5 13.5 20.5 13C19 11 16.5 9.5 14 9.5C11.5 9.5 9 11 7.5 13C8.5 13.5 9 14.5 8.5 15.5L7 18.5C6.5 19.5 5.5 19.5 5 19L2 16.5Z", .fill(tint)),
        ], viewport: 28, side: side)
    }

    static func speaker(_ tint: Color, side: CGFloat, dim: Bool = false) -> some View {
        VectorCanvas([
            .data("M3 8H7L13 3v16L7 14H3V8Z", .fill(tint, alpha: dim ? 0.55 : 1)),
            .data("M16 8C17.5 9.5 17.5 12.5 16 14", .stroke(tint, 1.7)),
            .data("M19 5C22 7.5 22 14.5 19 17", .stroke(tint, 1.7)),
        ], viewport: 22, side: side)
    }

    static func mute(_ tint: Color, side: CGFloat, muted: Bool = false) -> some View {
        var shapes: [VShape] = [
            .box(7.5, 2, 7, 12, 3.5, .fill(tint, alpha: muted ? 0.35 : 0.9)),
            .data("M4 11C4 15.4 7.1 19 11 19C14.9 19 18 15.4 18 11", .stroke(tint, 1.7)),
            .line(11, 19, 11, 21, .stroke(tint, 1.7)),
        ]
        if muted { shapes.append(.line(2, 2, 20, 20, .stroke(tint, 2.2))) }
        return VectorCanvas(shapes, viewport: 22, side: side)
    }

    static func moreH(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(5.5, 11, 1.8, .fill(tint, alpha: 0.85)),
            .circle(11, 11, 1.8, .fill(tint, alpha: 0.85)),
            .circle(16.5, 11, 1.8, .fill(tint, alpha: 0.85)),
        ], viewport: 22, side: side)
    }

    static func moreV(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(9, 3.5, 1.5, .fill(tint)),
            .circle(9, 9, 1.5, .fill(tint)),
            .circle(9, 14.5, 1.5, .fill(tint)),
        ], viewport: 18, side: side)
    }

    static func share(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M13 3V17M8 8l5-5 5 5", .stroke(tint, 2)),
            .data("M5 14V21H21V14", .stroke(tint, 2)),
        ], viewport: 26, side: side)
    }

    static func person(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(11, 8, 4, .stroke(tint, 1.6)),
            .data("M3 20C3 16.5 6.6 14 11 14s8 2.5 8 6", .stroke(tint, 1.6)),
        ], viewport: 22, side: side)
    }

    static func search(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(9, 9, 6, .stroke(tint, 1.6)),
            .data("M15 15L20 20", .stroke(tint, 1.6)),
        ], viewport: 22, side: side)
    }

    static func bell(_ tint: Color, side: CGFloat, muted: Bool = false) -> some View {
        var shapes: [VShape] = [
            .data("M11 3C7 3 4 5.7 4 9v5l-2 2.5h18L18 14V9C18 5.7 15 3 11 3z", .stroke(tint, 1.6)),
            .data("M9 19a2 2 0 004 0", .stroke(tint, 1.6)),
        ]
        if muted { shapes.append(.line(3, 3, 19, 19, .stroke(tint, 1.6))) }
        return VectorCanvas(shapes, viewport: 22, side: side)
    }

    static func trash(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([.data("M4 6h14M9 6V4h4v2M8 10v7M14 10v7M5 6l1 13h10L17 6", .stroke(tint, 1.7))], viewport: 22, side: side)
    }

    static func pause(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .box(4, 3, 4, 14, 1.5, .fill(tint)),
            .box(12, 3, 4, 14, 1.5, .fill(tint)),
        ], viewport: 20, side: side)
    }

    static func close(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([.data("M4 4l8 8M12 4l-8 8", .stroke(tint, 1.5))], viewport: 16, side: side)
    }

    static func doubleTick(read: Bool, side: CGFloat) -> some View {
        let c = read ? Color(rgb: 0x3B82F6) : Color(rgb: 0x9CA3AF)
        return VectorCanvas([
            .data("M1 5l3 3 5-7", .stroke(c, 1.5)),
            .data("M5 5l3 3 5-7", .stroke(c, 1.5)),
        ], viewport: 16, side: side)
    }

    static func clock(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(9, 9, 7, .stroke(tint, 1.4)),
            .data("M9 5v4l2.5 2.5", .stroke(tint, 1.4)),
        ], viewport: 18, side: side)
    }

    static func pencil(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M13 3l2 2-8 8H5v-2L13 3z", .stroke(tint, 1.4)),
            .data("M2 15h14", .stroke(tint, 1.3)),
        ], viewport: 18, side: side)
    }

    static func mediaVis(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .box(2, 4, 14, 11, 2, .stroke(tint, 1.4)),
            .data("M2 8l5 4 3-3 4 4", .stroke(tint, 1.3)),
            .circle(6, 7, 1.2, .fill(tint)),
        ], viewport: 18, side: side)
    }

    static func createGroup(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(7, 7, 3, .stroke(tint, 1.5)),
            .circle(14, 7, 2.5, .stroke(tint, 1.3)),
            .data("M1 17c0-3 2.7-5 6-5s6 2 6 5", .stroke(tint, 1.5)),
            .data("M14 10c2 0.5 4 1.8 4 4.5", .stroke(tint, 1.3)),
            .data("M17 7v4M15 9h4", .stroke(tint, 1.3)),
        ], viewport: 20, side: side)
    }

    static func attach(_ kind: Int, side: CGFloat) -> some View {
        switch kind {
        case 0:
            return AnyView(VectorCanvas([
                .box(2, 4, 22, 18, 3, .fill(Color(rgb: 0x4F46E5))),
                .data("M2 12l7 5 5-4 5 5 5-3", .stroke(.white, 1.6)),
                .circle(8, 9, 2, .fill(.white, alpha: 0.8)),
            ], viewport: 26, side: side))
        case 1:
            return AnyView(VectorCanvas([
                .box(2, 5, 22, 17, 3, .fill(Color(rgb: 0xEC4899))),
                .circle(13, 13.5, 4.5, .stroke(.white, 1.8)),
                .circle(13, 13.5, 2, .fill(.white, alpha: 0.5)),
                .data("M8 6l2-2h6l2 2", .stroke(.white, 1.5)),
            ], viewport: 26, side: side))
        case 2:
            return AnyView(VectorCanvas([
                .circle(13, 13, 11, .fill(Color(rgb: 0x10B981))),
                .circle(13, 10, 3.5, .stroke(.white, 1.5)),
                .data("M6 22c0-3.5 3.1-6 7-6s7 2.5 7 6", .stroke(.white, 1.5)),
            ], viewport: 26, side: side))
        case 3:
            return AnyView(VectorCanvas([
                .circle(13, 11, 7, .stroke(Color(rgb: 0xEF4444), 1.8)),
                .circle(13, 11, 2.5, .fill(Color(rgb: 0xEF4444))),
                .data("M13 18l-3 5h6l-3-5z", .fill(Color(rgb: 0xEF4444))),
            ], viewport: 26, side: side))
        case 4:
            return AnyView(VectorCanvas([
                .box(4, 3, 18, 20, 3, .fill(Color(rgb: 0xF97316))),
                .data("M8 9h10M8 13h10M8 17h6", .stroke(.white, 1.6)),
            ], viewport: 26, side: side))
        case 5:
            return AnyView(VectorCanvas([
                .box(3, 5, 20, 16, 3, .fill(Color(rgb: 0x8B5CF6))),
                .data("M8 11h10M8 15h6", .stroke(.white, 1.6)),
                .circle(6, 11, 1.5, .fill(.white)),
                .circle(6, 15, 1.5, .fill(.white)),
            ], viewport: 26, side: side))
        case 6:
            return AnyView(VectorCanvas([
                .box(3, 3, 20, 20, 3, .fill(Color(rgb: 0xEF4444))),
                .box(7, 6, 12, 3, 1, .fill(.white)),
                .circle(9, 5, 1.5, .fill(.white)),
                .circle(17, 5, 1.5, .fill(.white)),
                .data("M7 13h12M7 17h8", .stroke(.white, 1.5)),
            ], viewport: 26, side: side))
        default:
            return AnyView(VectorCanvas([
                .box(3, 3, 20, 20, 3, .fill(Color(rgb: 0x06B6D4))),
                .data("M8 13l3 3 7-7", .stroke(.white, 2)),
            ], viewport: 26, side: side))
        }
    }
}

struct VanishProgressRing: View {
    let progress: CGFloat
    let vanish: Bool

    var body: some View {
        let accent = vanish ? Color(rgb: 0xEC4899) : Color(rgb: 0x8B5CF6)
        let track = vanish ? Color.white.opacity(0.12) : Color.black.opacity(0.1)
        ZStack {
            Circle().stroke(track, lineWidth: 3)
            Circle()
                .trim(from: 0, to: min(1, max(0, progress)))
                .stroke(accent, style: StrokeStyle(lineWidth: 3, lineCap: .round))
                .rotationEffect(.degrees(-90))
            if progress >= 1 {
                Path { p in
                    p.move(to: CGPoint(x: 13, y: 20))
                    p.addLine(to: CGPoint(x: 17, y: 24))
                    p.addLine(to: CGPoint(x: 27, y: 16))
                }
                .stroke(accent, style: StrokeStyle(lineWidth: 2, lineCap: .round, lineJoin: .round))
            } else {
                Path { p in
                    p.move(to: CGPoint(x: 20, y: 24))
                    p.addLine(to: CGPoint(x: 20, y: 16))
                    p.move(to: CGPoint(x: 16, y: 20))
                    p.addLine(to: CGPoint(x: 20, y: 16))
                    p.addLine(to: CGPoint(x: 24, y: 20))
                }
                .stroke(progress > 0 ? accent : track, style: StrokeStyle(lineWidth: 1.8, lineCap: .round, lineJoin: .round))
            }
        }
        .frame(width: 40, height: 40)
        .shadow(color: progress > 0 ? accent.opacity(0.5) : .clear, radius: 6)
    }
}
