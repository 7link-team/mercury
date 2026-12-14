plugins { id("com.android.application") }
if (file("google-services.json").isFile) apply(plugin = "com.google.gms.google-services")
// CI passes -PmercuryVersion=MAJOR.MINOR.PATCH from the release tag; other builds are development builds.
val release = providers.gradleProperty("mercuryVersion").orNull
android {
    namespace = "im.sevenlink.demo"
    compileSdk = 36
    defaultConfig {
        applicationId = "im.sevenlink.demo"
        minSdk = 26
        targetSdk = 36
        versionCode = release?.split('.')?.map(String::toInt)?.let { (major, minor, patch) -> major * 1_000_000 + minor * 1_000 + patch } ?: 1
        versionName = release ?: "0.0.0-dev"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
}
dependencies {
    implementation(project(":sdk"))
    implementation("io.agora.rtc:voice-rtc-basic:4.6.3")
    implementation("com.google.firebase:firebase-messaging:25.0.1")
    androidTestImplementation("androidx.test:runner:1.7.0")
}
