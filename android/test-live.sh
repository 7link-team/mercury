#!/usr/bin/env bash
set -euo pipefail

report_dir=android/demo/build/reports
mkdir -p "$report_dir"
server_log="$report_dir/live-server.log"
server_pid=
stage=migrate
cleanup() {
  local status=$?
  if (( status != 0 )); then
    echo "::error title=Android live acceptance failed::Stage: $stage (exit $status)"
    if [[ -f "$server_log" ]]; then
      cat "$server_log"
    fi
  fi
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
  fi
}
trap cleanup EXIT
"$RUNNER_TEMP/mercury-android" migrate
stage=provision
"$RUNNER_TEMP/mercury-android" provision android-test "Android integration" >/dev/null
stage=readiness
"$RUNNER_TEMP/mercury-android" >"$server_log" 2>&1 &
server_pid=$!
curl --fail --silent --show-error --retry 15 --retry-connrefused --retry-delay 1 --max-time 3 http://127.0.0.1:24960/readyz
stage=install
adb install -r android/demo/build/outputs/apk/debug/demo-debug.apk
adb install -r -t android/demo/build/outputs/apk/androidTest/debug/demo-debug-androidTest.apk
stage=instrumentation
report="$report_dir/live-instrumentation.txt"
adb shell am instrument -w -r \
  -e mercuryEndpoint http://10.0.2.2:24960 \
  -e mercuryTenant android-test \
  im.sevenlink.demo.test/androidx.test.runner.AndroidJUnitRunner | tee "$report"
# adb can exit successfully even when JUnit reports a failure or no tests ran.
grep -Eq '^OK \([1-9][0-9]* tests?\)' "$report"
if grep -Eq '^INSTRUMENTATION_STATUS_CODE: -(2|3|4)$' "$report"; then
  exit 1
fi
