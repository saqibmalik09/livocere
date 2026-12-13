package app.xani.feature.main

enum class MainTab {
    Home,
    Party,
    Feed,
    Games,
    Create,
    Inbox,
    Profile,
    ;

    val cinematic: Boolean
        get() = this == Feed || this == Games || this == Create

    val lightSurface: Boolean
        get() = this == Home || this == Party || this == Inbox || this == Profile
}
