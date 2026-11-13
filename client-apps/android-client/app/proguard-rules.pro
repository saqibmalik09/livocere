-dontwarn kotlinx.**
-keepclasseswithmembernames,includedescriptorclasses class * {
    native <methods>;
}
-assumenosideeffects class android.util.Log {
    public static *** v(...);
    public static *** d(...);
}

# Credential Manager / Google ID — release minify must not strip these.
-keep class com.google.android.libraries.identity.googleid.** { *; }
-keep class androidx.credentials.** { *; }
-keep class com.google.android.gms.auth.** { *; }
-keep class com.google.android.gms.common.** { *; }
-dontwarn androidx.credentials.**
-dontwarn com.google.android.gms.**

# Xani Lens: ML Kit face + selfie models must survive minify.
-keep class com.google.mlkit.** { *; }
-keep class com.google.android.gms.vision.** { *; }
-dontwarn com.google.mlkit.**

# Tencent Effect beauty panel (TEBeautyKit). The AAR ships an empty proguard.txt,
# so nothing below comes for free. Its whole panel — tabs, items, slider ranges,
# default levels — is deserialised by Gson from assets/beauty_panel/*.json into
# TEUIProperty/TESDKParam, matched on *field name*. Minified without these keeps
# the JSON still parses and every field lands null, so the panel comes up empty
# with nothing in logcat to say why. Signature is what lets Gson read the
# List<TESDKParam> type token.
-keepattributes Signature,InnerClasses,EnclosingMethod
-keep class com.tencent.effect.beautykit.** { *; }
-dontwarn com.tencent.effect.beautykit.**
-dontwarn okhttp3.**
-dontwarn okio.**

