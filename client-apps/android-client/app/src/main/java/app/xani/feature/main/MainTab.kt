package app.xani.feature.main

enum class MainTab {
    Home,
    Games,
    Create,
    Inbox,
    Profile,
    ;

    val lightSurface: Boolean
        get() = this == Profile || this == Inbox
}
