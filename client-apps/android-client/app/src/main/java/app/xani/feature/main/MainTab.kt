package app.xani.feature.main

enum class MainTab {
    Home,
    Feed,
    Games,
    Create,
    Inbox,
    Profile,
    ;

    val cinematic: Boolean
        get() = this == Home || this == Feed || this == Games || this == Create || this == Profile

    val lightSurface: Boolean
        get() = this == Inbox
}
