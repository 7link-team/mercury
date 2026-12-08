import type { CallCredentials } from "./sdk";

export interface AudioLink {
  mute(muted: boolean): Promise<void>;
  renew(credentials: CallCredentials): Promise<void>;
  resumePlayback(): void;
  close(): Promise<void>;
}

export interface MediaEvents {
  state(state: "connecting" | "connected" | "reconnecting" | "disconnected"): void;
  playbackBlocked(blocked: boolean): void;
  renew(): void;
}

type Connect = (credentials: CallCredentials, events: MediaEvents, signal: AbortSignal) => Promise<AudioLink>;

const providers: Readonly<Record<string, () => Promise<Connect>>> = {
  agora: () => import("./media-agora").then(({ connect }) => connect),
};

export async function connectAudio(credentials: CallCredentials, events: MediaEvents, signal: AbortSignal) {
  const load = Object.hasOwn(providers, credentials.provider) ? providers[credentials.provider] : undefined;
  if (!load) throw new Error("当前浏览器未安装此语音供应商的适配器。");
  const connect = await load();
  signal.throwIfAborted();
  return connect(credentials, events, signal);
}
