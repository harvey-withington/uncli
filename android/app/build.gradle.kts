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

// A release carries UNCLI's own version (UNCLI_VERSION, 0.34.0-alpha), and
// a code Android can order: a pre-release below its release.
val release = System.getenv("UNCLI_VERSION")?.removePrefix("v")?.ifEmpty { null }
fun codeOf(version: String): Int {
    val (major, minor, patch) = version.substringBefore('-').split('.').map(String::toInt)
    val stage = when (version.substringAfter('-', "").takeWhile(Char::isLetter)) { "" -> 9; "alpha" -> 1; "beta" -> 2; else -> 3 }
    return ((major * 1000 + minor) * 1000 + patch) * 10 + stage
}

android {
    namespace = "software.goodegg.uncli"
    compileSdk = 35
    defaultConfig {
        applicationId = "software.goodegg.uncli"
        minSdk = 29
        targetSdk = 35
        versionCode = release?.let(::codeOf) ?: 7
        versionName = release ?: "0.3.2"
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

// Every library in the app is in THIRD-PARTY-NOTICES.md, through
// notices/libraries.json: one that's missing there, or gone from here, fails.
tasks.register("checkNotices") {
    val listed = rootProject.file("notices/libraries.json")
    val used = configurations.named("releaseRuntimeClasspath").flatMap { it.incoming.resolutionResult.rootComponent }
    doLast {
        val names = mutableSetOf<String>()
        fun walk(c: org.gradle.api.artifacts.result.ResolvedComponentResult) {
            for (d in c.dependencies.filterIsInstance<org.gradle.api.artifacts.result.ResolvedDependencyResult>()) {
                val id = d.selected.moduleVersion ?: continue
                if (names.add("${id.group}:${id.name}")) walk(d.selected)
            }
        }
        walk(used.get())
        val known = Regex("\"([\\w.-]+:[\\w.-]+)\"").findAll(listed.readText()).map { it.groupValues[1] }.toSet()
        val wrong = (names - known).map { "$it isn't listed" } + (known - names).map { "$it isn't used" }
        check(wrong.isEmpty()) { "android/notices/libraries.json: " + wrong.joinToString("; ") + ". Then run npm run notices." }
    }
}
