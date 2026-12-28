# ScnuJw Release R8 / ProGuard Rules

# Kotlin metadata & coroutines
-keepattributes *Annotation*, Signature, InnerClasses, EnclosingMethod
-dontwarn kotlin.**
-dontwarn kotlinx.coroutines.**
-dontwarn kotlinx.serialization.**

# kotlinx.serialization
-if @kotlinx.serialization.Serializable class **
-keepclassmembers class <1> {
    static <1>$Companion Companion;
}
-if @kotlinx.serialization.Serializable class ** {
    public static ** Companion;
}
-keepclassmembers class <1>$Companion {
    kotlinx.serialization.KSerializer serializer(...);
}
-keepclasseswithmembers class kotlinx.serialization.json.** { *; }

# OkHttp & Okio
-dontwarn okhttp3.**
-dontwarn okio.**
-keepattributes RuntimeVisibleAnnotations, RuntimeVisibleParameterAnnotations

# Jsoup HTML parser
-keep class org.jsoup.** { *; }
-dontwarn org.jsoup.**

# Room entities, DAOs & generated implementations
-keep class com.azur.scnujw.data.local.** { *; }
-keep class * extends androidx.room.RoomDatabase { *; }
-dontwarn androidx.room.**

# WorkManager workers instantiated via reflection
-keep class com.azur.scnujw.worker.** {
    public <init>(android.content.Context, androidx.work.WorkerParameters);
}

# Android AppWidget & BroadcastReceivers
-keep public class com.azur.scnujw.CrashReportActivity
-keep public class com.azur.scnujw.widget.** extends android.appwidget.AppWidgetProvider
-keep public class com.azur.scnujw.widget.WidgetTickReceiver
-keep public class com.azur.scnujw.worker.BootCompletedReceiver
-keep public class com.azur.scnujw.data.notification.DeadlineReminderReceiver

# AndroidX Security Crypto / Tink
-keep class androidx.security.crypto.** { *; }
-dontwarn com.google.crypto.tink.**

# WebView JS bridge (if any annotations used)
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}

# Compose / LiquidGlass Backdrop
-dontwarn com.kyant.backdrop.**
-dontwarn dev.chrisbanes.haze.**
