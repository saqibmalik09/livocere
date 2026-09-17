import SwiftUI

enum CreateIco {
    static func music(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M8 16.5V5.5l10-2v9", .stroke(tint, 1.6)),
            .circle(6.5, 16.5, 2.4, .fill(tint)),
            .circle(16.5, 12.5, 2.4, .fill(tint)),
        ], viewport: 22, side: side)
    }

    static func flash(_ tint: Color, side: CGFloat, off: Bool = false) -> some View {
        var shapes: [VShape] = [.data("M12 2L6 13h5l-1 9 8-13h-5L12 2z", .fill(tint))]
        if off { shapes.append(.line(4, 4, 18, 18, .stroke(tint, 1.8))) }
        return VectorCanvas(shapes, viewport: 22, side: side)
    }

    static func grid(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .box(3, 3, 6.5, 6.5, 1.2, .stroke(tint, 1.5)),
            .box(12.5, 3, 6.5, 6.5, 1.2, .stroke(tint, 1.5)),
            .box(3, 12.5, 6.5, 6.5, 1.2, .stroke(tint, 1.5)),
            .box(12.5, 12.5, 6.5, 6.5, 1.2, .stroke(tint, 1.5)),
        ], viewport: 22, side: side)
    }

    static func speed(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .data("M4 16a8 8 0 1 1 14 0", .stroke(tint, 1.6)),
            .data("M11 16L16 9", .stroke(tint, 1.7)),
            .circle(11, 16, 1.4, .fill(tint)),
        ], viewport: 22, side: side)
    }

    static func users(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .circle(8, 8, 3.2, .stroke(tint, 1.5)),
            .data("M3 18c0-2.6 2.2-4.5 5-4.5s5 1.9 5 4.5", .stroke(tint, 1.5)),
            .circle(15.5, 8.5, 2.4, .stroke(tint, 1.4)),
            .data("M14 18c.4-2 2-3.4 4.2-3.4 1.2 0 2.2.4 3 1", .stroke(tint, 1.4)),
        ], viewport: 22, side: side)
    }

    static func photo(_ tint: Color, side: CGFloat) -> some View {
        VectorCanvas([
            .box(3, 5.5, 16, 12, 2.2, .stroke(tint, 1.5)),
            .circle(11, 11.5, 3.2, .stroke(tint, 1.5)),
            .data("M7 5.5l1.6-2h4.8L15 5.5", .stroke(tint, 1.5)),
        ], viewport: 22, side: side)
    }
}
