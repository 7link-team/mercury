plugins { id("com.android.application") }
if (file("google-services.json").isFile) apply(plugin = "com.google.gms.google-services")
android {
    namespace = "im.sevenlink.demo"
    compileSdk = 36
    defaultConfig {
        applicationId = "im.sevenlink.demo"
        minSdk = 26
        targetSdk = 36
        versionCode = 1
        versionName = "1.0.0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
}
dependencies {
    implementation(project(":sdk"))
    implementation("io.agora.rtc:voice-rtc-basic:4.6.3")
    implementation("com.google.firebase:firebase-messaging:25.0.1")
    androidTestImplementation("androidx.test:runner:1.7.0")
}
