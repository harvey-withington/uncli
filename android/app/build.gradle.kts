import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "software.goodegg.uncli.trial"
    compileSdk = 35
    defaultConfig {
        // Its own id, so the trial never stands in the way of the real app.
        applicationId = "software.goodegg.uncli.trial"
        minSdk = 29
        targetSdk = 35
        versionCode = 1
        versionName = "trial-1"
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
    testImplementation("junit:junit:4.13.2")
}
