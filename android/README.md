# Android SDK and demo

[简体中文](README.zh-CN.md)

Use JDK 17, Android SDK 36, and the included Gradle wrapper. Run from the repository root.

~~~powershell
.\android\gradlew.bat -p android :sdk:assembleRelease :demo:assembleDebug
~~~

When consuming the local AAR, declare `io.github.centrifugal:centrifuge-java:0.8.1` and the Kotlin standard library in your application. Call the synchronous SDK methods from a worker thread. Use HTTPS for deployed services. The emulator can reach a host development server at `10.0.2.2`.

Launch the demo with a test tenant and create a conversation as a guest. Claim it in the Web workbench and exchange messages. The demo listens for Centrifuge sync events, fills history gaps by sequence after reconnecting, and refreshes history every 15 seconds. It reports read cursors and reuses the request key when retrying a send.

The SDK exposes `watch` for connection status and sync events. Callbacks run on the Centrifuge client thread. Dispatch UI updates to the main thread and close the returned `AutoCloseable` when finished. The SDK also handles conversations, history, read cursors, device registration, call signaling, and RTC credentials.

With Agora enabled, choose **Join audio** in an accepted call and grant microphone access. The demo supports muting and releases audio on hangup or backgrounding.

## Test and verify notifications

~~~powershell
.\android\gradlew.bat -p android :sdk:createDebugUnitTestCoverageReport
.\android\gradlew.bat -p android :demo:assembleDebug :demo:assembleDebugAndroidTest
adb install -r android/demo/build/outputs/apk/debug/demo-debug.apk
adb install -r -t android/demo/build/outputs/apk/androidTest/debug/demo-debug-androidTest.apk
adb shell am instrument -w -r im.sevenlink.demo.test/androidx.test.runner.AndroidJUnitRunner
~~~

The SDK coverage report is at `android/sdk/build/reports/coverage/test/debug/index.html`. The JVM tests exercise the HTTP and WebSocket contracts. Emulator tests cover incoming-call notification registration, expiry, and duplicates.

To validate device delivery, configure FCM on the server and place the same Firebase project's `google-services.json` for `im.sevenlink.demo` in `android/demo/`. Rebuild, sign in, and select **Enable notifications**. Tapping a call notification opens its conversation. The demo checks that the call is still ringing before showing accept and decline actions.

To run the live messaging instrumentation test, provision a tenant on a test
Mercury server with guest sessions enabled. Pass the server origin and tenant
slug to the runner. On the standard emulator, use `10.0.2.2` for the host.

~~~sh
adb shell am instrument -w -r \
  -e mercuryEndpoint http://10.0.2.2:24960 \
  -e mercuryTenant android-test \
  im.sevenlink.demo.test/androidx.test.runner.AndroidJUnitRunner
~~~
