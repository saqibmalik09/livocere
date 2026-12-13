import SwiftUI

/// Default audio / party-room wallpaper: the chandelier lounge. A host who
/// picks their own photo replaces this; until then every audio room shows it.
struct PartyLiveBackdrop: View {
    var veil: Double = 0.28

    var body: some View {
        ZStack {
            Image("PartyLiveBg")
                .resizable()
                .scaledToFill()
                .frame(minWidth: 0, maxWidth: .infinity, minHeight: 0, maxHeight: .infinity)
                .clipped()
            Color.black.opacity(veil)
        }
        .ignoresSafeArea()
        .allowsHitTesting(false)
    }
}
