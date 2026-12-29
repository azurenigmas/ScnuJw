import java.util.Properties

plugins {
    id("com.android.application")
    // AGP 9 内置 Kotlin 编译，不再应用 org.jetbrains.kotlin.android
    id("org.jetbrains.kotlin.plugin.compose")
    id("com.google.devtools.ksp")
}

// 正式签名信息：优先读 local.properties（已 gitignore），其次读同名环境变量。
// 四项必须齐全，缺任何一项时 assembleRelease 直接失败，不会退回 debug 签名。
val signingProps = Properties().apply {
    val file = rootProject.file("local.properties")
    if (file.exists()) file.inputStream().use { load(it) }
}

fun signingValue(key: String): String? =
    (signingProps.getProperty(key) ?: System.getenv(key))?.takeIf { it.isNotBlank() }

val releaseStoreFile = signingValue("RELEASE_STORE_FILE")
val releaseStorePassword = signingValue("RELEASE_STORE_PASSWORD")
val releaseKeyAlias = signingValue("RELEASE_KEY_ALIAS")
val releaseKeyPassword = signingValue("RELEASE_KEY_PASSWORD")
val hasReleaseSigning = listOf(
    releaseStoreFile,
    releaseStorePassword,
    releaseKeyAlias,
    releaseKeyPassword
).all { it != null }

android {
    namespace = "com.azur.scnujw"
    // Compose 1.13 的 aar 要求 compileSdk 37.1 以上；写法按 developer.android.com 的 minorApiLevel 配置。运行行为仍按 targetSdk 35
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        applicationId = "com.azur.scnujw"
        minSdk = 26
        targetSdk = 35
        // 发版规则：每次发版 versionCode +1；versionName 与 GitHub Release 的 tag（vX.Y.Z）一致
        versionCode = 3
        versionName = "1.0.2"
        vectorDrawables { useSupportLibrary = true }
    }

    signingConfigs {
        if (hasReleaseSigning) {
            create("release") {
                storeFile = file(releaseStoreFile!!)
                storePassword = releaseStorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
    }

    buildTypes {
        // debug 包独立包名，与正式签名的 release 包并存；DebugDump 只在 debug 包生效
        debug {
            applicationIdSuffix = ".debug"
        }
        release {
            // 自用侧载，但必须用正式签名：应用内更新的新包要覆盖安装旧包，签名必须一致
            signingConfig = if (hasReleaseSigning) signingConfigs.getByName("release") else null
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
        }
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    // 内置 Kotlin 的 jvmTarget 跟随这里的 targetCompatibility
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    packaging {
        resources.excludes += "/META-INF/{AL2.0,LGPL2.1}"
    }

    testOptions {
        unitTests.isReturnDefaultValues = true
    }
}

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2026.11.01")
    implementation(composeBom)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.animation:animation")
    implementation("androidx.compose.material3:material3")
    debugImplementation("androidx.compose.ui:ui-tooling")

    implementation("androidx.core:core-ktx:1.19.1")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.11.1")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.11.1")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.11.1")

    // 毛玻璃（chrisbanes/haze）与液态玻璃（Kyant0/AndroidLiquidGlass）
    implementation("dev.chrisbanes.haze:haze:2.1.0")
    implementation("dev.chrisbanes.haze:haze-blur:2.1.0")
    implementation("io.github.kyant0:backdrop:2.0.1")

    // 网络与 HTML 解析
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("com.squareup.okhttp3:logging-interceptor:4.12.0")
    implementation("org.jsoup:jsoup:1.18.3")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.13.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")

    // 本地持久化与硬件级加密
    implementation("androidx.room:room-runtime:2.8.5")
    implementation("androidx.room:room-ktx:2.8.5")
    ksp("androidx.room:room-compiler:2.8.5")
    implementation("androidx.security:security-crypto:1.1.0-alpha06")

    // 后台 30 分钟定时同步
    implementation("androidx.work:work-runtime-ktx:2.12.0")

    // 离线扫码同步电脑端 wstoken（CameraX + ZXing Core，无 GMS 依赖）
    val cameraxVersion = "1.4.2"
    implementation("androidx.camera:camera-core:$cameraxVersion")
    implementation("androidx.camera:camera-camera2:$cameraxVersion")
    implementation("androidx.camera:camera-lifecycle:$cameraxVersion")
    implementation("androidx.camera:camera-view:$cameraxVersion")
    implementation("com.google.zxing:core:3.5.3")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}

// 打 release 包前再做一次显式校验：签名信息缺失时直接失败，避免产出无法覆盖安装的未签名包
gradle.taskGraph.whenReady {
    val buildsRelease = allTasks.any { it.path.contains("assembleRelease") || it.path.contains("bundleRelease") }
    if (buildsRelease && !hasReleaseSigning) {
        throw GradleException(
            "缺少正式签名配置：在 local.properties 或环境变量中填写 " +
                "RELEASE_STORE_FILE / RELEASE_STORE_PASSWORD / RELEASE_KEY_ALIAS / RELEASE_KEY_PASSWORD"
        )
    }
}
