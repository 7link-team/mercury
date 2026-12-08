plugins { id("com.android.library") }
dependencies {
    implementation("io.github.centrifugal:centrifuge-java:0.8.1")
    testImplementation("junit:junit:4.13.2")
    testImplementation("com.squareup.okhttp3:mockwebserver:4.12.0")
    testImplementation("com.google.protobuf:protobuf-javalite:3.25.5")
    testImplementation("org.json:json:20250517")
}
android {
    namespace = "im.sevenlink.sdk"
    compileSdk = 36
    defaultConfig { minSdk = 26 }
    buildTypes.getByName("debug").enableUnitTestCoverage = true
}
