plugins {
    id("com.android.application") version "9.5.2" apply false
    // AGP 9 内置 Kotlin：app 模块不再应用 kotlin.android，这里只用来锁定 Kotlin Gradle 插件版本
    id("org.jetbrains.kotlin.android") version "2.4.21" apply false
    id("org.jetbrains.kotlin.plugin.compose") version "2.4.21" apply false
    id("com.google.devtools.ksp") version "2.3.14" apply false
}
