import AgoraRTC from "agora-rtc-sdk-ng";
import type { IAgoraRTCRemoteUser, ILocalAudioTrack } from "agora-rtc-sdk-ng";
import type { AudioLink, MediaEvents } from "./media";
import type { CallCredentials } from "./sdk";

export async function connect(credentials: CallCredentials, events: MediaEvents, signal: AbortSignal): Promise<AudioLink> {
  if (!credentials.app_id) throw new Error("Agora 通话配置缺少 App ID。");
  const client = AgoraRTC.createClient({ mode: "rtc", codec: "vp8" });
  let microphone: ILocalAudioTrack | undefined;
  let closed = false;
  const playbackFailed = () => {
    if (!closed && client.remoteUsers.some((user) => user.audioTrack)) events.playbackBlocked(true);
  };

  async function close() {
    if (closed) return;
    closed = true;
    AgoraRTC.off("autoplay-failed", playbackFailed);
    client.removeAllListeners();
    microphone?.close();
    await client.leave();
  }

  client.on("user-published", async (user: IAgoraRTCRemoteUser, type) => {
    if (type !== "audio" || closed) return;
    try {
      await client.subscribe(user, "audio");
      if (!closed) user.audioTrack?.play();
    } catch {
      if (!closed) events.playbackBlocked(true);
    }
  });
  client.on("connection-state-change", (state) => {
    if (closed) return;
    switch (state) {
      case "CONNECTED": events.state("connected"); break;
      case "RECONNECTING": events.state("reconnecting"); break;
      case "DISCONNECTED": events.state("disconnected"); break;
    }
  });
  client.on("token-privilege-will-expire", events.renew);
  client.on("token-privilege-did-expire", events.renew);
  AgoraRTC.on("autoplay-failed", playbackFailed);

  try {
    await client.join(credentials.app_id, credentials.room, credentials.token, credentials.participant);
    signal.throwIfAborted();
    microphone = await AgoraRTC.createMicrophoneAudioTrack();
    signal.throwIfAborted();
    await client.publish(microphone);
    signal.throwIfAborted();
  } catch (cause) {
    await close().catch(() => undefined);
    throw cause;
  }

  return {
    async mute(muted) { await microphone?.setMuted(muted); },
    async renew(next) { await client.renewToken(next.token); },
    resumePlayback() {
      events.playbackBlocked(false);
      for (const user of client.remoteUsers) user.audioTrack?.play();
    },
    close,
  };
}
