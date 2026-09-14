-dontwarn kotlinx.**
-keepclasseswithmembernames,includedescriptorclasses class * {
    native <methods>;
}
-assumenosideeffects class android.util.Log {
    public static *** v(...);
    public static *** d(...);
}
