#!/usr/bin/env bash
set -euo pipefail

"$RUNNER_TEMP/mercury-android" migrate
"$RUNNER_TEMP/mercury-android" provision android-test "Android integration" >/dev/null
"$RUNNER_TEMP/mercury-android" >"$RUNNER_TEMP/mercury-android.log" 2>&1 &
server_pid=$!
cleanup() {
  local status=$?
  if (( status != 0 )); then
    cat "$RUNNER_TEMP/mercury-android.log"
  fi
  kill "$server_pid" 2>/dev/null || true
}
trap cleanup EXIT
curl --fail --silent --show-error --retry 15 --retry-connrefused --retry-delay 1 --max-time 3 http://127.0.0.1:24960/readyz
adb install -r android/demo/build/outputs/apk/debug/demo-debug.apk
adb install -r -t android/demo/build/outputs/apk/androidTest/debug/demo-debug-androidTest.apk
mkdir -p android/demo/build/reports
report=android/demo/build/reports/live-instrumentation.txt
adb shell am instrument -w -r \
  -e mercuryEndpoint http://10.0.2.2:24960 \
  -e mercuryTenant android-test \
  im.sevenlink.demo.test/androidx.test.runner.AndroidJUnitRunner | tee "$report"
# adb can exit successfully even when JUnit reports a failure or no tests ran.
grep -Eq '^OK \([1-9][0-9]* tests?\)' "$report"
if grep -Eq '^INSTRUMENTATION_STATUS_CODE: -(2|3|4)$' "$report"; then
  exit 1
fi
