# Pluggable RTC providers

[简体中文](rtc-providers.zh-CN.md)

Voice is configured per tenant. Agora is the available media provider. Text chat and tickets remain available when voice is disabled.

The Go service owns call initiation, ringing, concurrent acceptance, rejection, hangup, authorization, expiry, and auditing. Centrifuge and mobile push deliver signaling. The media provider issues short-lived credentials to the authorized participants. Each call records the provider and configuration version so in-flight calls can finish during a provider change.

Clients choose the media adapter from the credentials response. The adapter owns join, leave, mute, credential renewal, and connection events. A future provider must implement the same server and client contracts and pass the media and signaling checks on each target platform.

## Enable Agora

Store the following configuration in a service-readable file and set `IM_RTC_CONFIG` to its path. Use the same configuration across replicas. Keep the previous provider configuration available until its calls finish.

~~~json
{
  "agora": [
    { "version": "v1", "app_id": "<32-character hex App ID>", "certificate": "<32-character hex certificate>" }
  ],
  "tenants": {
    "demo": { "provider": "agora", "version": "v1" }
  }
}
~~~

The Web SDK exposes `capabilities`, `activeCalls`, `latestCall`, `startCall`, `changeCallState`, and `callCredentials`. Credentials are issued to the initiating session and the session that accepted the call. The default ringing window is 45 seconds, an accepted call can last up to two hours, and a join credential lasts at most two minutes.

## Verify a provider

Use two endpoints and an HTTPS or localhost page with microphone access. Verify initiation, answer, decline, hangup, two-way audio, mute, credential renewal, and a network change. Use physical devices to verify background calls. The Web browser test exercises actual server signaling with simulated audio. Real media and provider-specific device delivery require test accounts and devices.

For a provider change, verify new calls use the new configuration while existing calls can still renew and finish with their original provider. Any added callback integration needs provider-specific authentication, tenant checks, and event deduplication.
