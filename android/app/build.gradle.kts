import java.util.Properties
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// The release key stays out of the repo: android.properties (storeFile,
// password) in .uncli-signing in the user's folder, or in the folder
// UNCLI_ANDROID_SIGNING names. Without it a release build is unsigned.
val signing = File(System.getenv("UNCLI_ANDROID_SIGNING") ?: "${System.getProperty("user.home")}/.uncli-signing", "android.properties")

android {
    namespace = "software.goodegg.uncli"
    compileSdk = 35
    defaultConfig {
        applicationId = "software.goodegg.uncli"
        minSdk = 29
        targetSdk = 35
        versionCode = 5
        versionName = "0.3.0"
    }
    if (signing.exists()) {
        val key = Properties().apply { signing.inputStream().use { load(it) } }
        signingConfigs.create("release") {
            storeFile = signing.resolveSibling(key.getProperty("storeFile"))
            storePassword = key.getProperty("password")
            keyAlias = "uncli"
            keyPassword = key.getProperty("password")
        }
        buildTypes.getByName("release").signingConfig = signingConfigs.getByName("release")
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

kotlin { compilerOptions { jvmTarget.set(JvmTarget.JVM_17) } }

dependencies {
    // Standard Web Push, received through Google Play services with no
    // Firebase project (each PC's own VAPID key) and no relay.
    implementation("org.unifiedpush.android:connector:3.3.6")
    implementation("org.unifiedpush.android:embedded-fcm-distributor:3.1.0")
    // Scans a pairing QR code without the camera permission.
    implementation("com.google.android.gms:play-services-code-scanner:16.1.0")
    implementation("androidx.webkit:webkit:1.12.1")
    testImplementation("junit:junit:4.13.2")
}
