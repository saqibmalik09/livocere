import SwiftUI

/// Shared frame for every auth screen: safe areas respected, keyboard handled, and
/// content capped in width so iPads and landscape phones keep phone-like line
/// lengths instead of stretching the layout across the display.
struct AuthScaffold<Content: View>: View {
    let background: Color
    var glow: Bool = false
    var scrollable: Bool = true
    @ViewBuilder var content: () -> Content

    var body: some View {
        ZStack {
            background.ignoresSafeArea()

            if glow {
                Gradients.darkGlow
                    .ignoresSafeArea()
                    .allowsHitTesting(false)
            }

            if scrollable {
                ScrollView(.vertical, showsIndicators: false) {
                    frame
                }
                .modifier(InteractiveKeyboardDismiss())
            } else {
                // Only the non-scrolling branch gets an unbounded height, so a
                // Spacer inside a scrolling column can never collapse or, worse,
                // try to fill an infinite scroll extent.
                frame.frame(maxHeight: .infinity)
            }
        }
    }

    private var frame: some View {
        VStack(spacing: 0) {
            content()
        }
        .frame(maxWidth: Layout.contentMaxWidth)
        .frame(maxWidth: .infinity, alignment: .center)
    }
}

/// Drag-to-dismiss on the keyboard is iOS 16; on 15 the field's own return key and
/// the tap-outside gesture cover it, so the modifier degrades instead of gating the
/// deployment target.
private struct InteractiveKeyboardDismiss: ViewModifier {
    func body(content: Content) -> some View {
        if #available(iOS 16.0, *) {
            content.scrollDismissesKeyboard(.interactively)
        } else {
            content
        }
    }
}

/// The design pins each screen to a fixed light or dark surface rather than
/// following the system appearance, so the status bar has to be told explicitly.
struct StatusBarStyle: ViewModifier {
    let lightBackground: Bool

    func body(content: Content) -> some View {
        content
            .preferredColorScheme(lightBackground ? .light : .dark)
    }
}

extension View {
    func statusBar(lightBackground: Bool) -> some View {
        modifier(StatusBarStyle(lightBackground: lightBackground))
    }
}
