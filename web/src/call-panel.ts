import { connectAudio, type AudioLink } from "./media";
import { APIError, type Call, type SupportClient } from "./sdk";
import { conversationErrorLabel, conversationLabel, type ConversationLabel } from "./conversation-copy";

interface Controls {
  panel: HTMLElement;
  text: HTMLElement;
  error: HTMLElement;
  start: HTMLButtonElement;
  accept: HTMLButtonElement;
  decline: HTMLButtonElement;
  end: HTMLButtonElement;
  join: HTMLButtonElement;
  mute: HTMLButtonElement;
  playback: HTMLButtonElement;
}

export class CallPanel {
  private call?: Call;
  private link?: AudioLink;
  private joining?: AbortController;
  private renewal?: number;
  private renewing?: AbortController;
  private expiresAt = 0;
  private activeClient?: SupportClient;
  private startedHere?: string;
  private voiceEnabled = false;
  private busy = false;
  private refreshNumber = 0;
  private mediaState?: ConversationLabel;
  private blocked = false;
  private muted = false;
  private lastStatus?: ConversationLabel;
  private error?: ConversationLabel;
  private request?: { room: string; key: string };

  constructor(private readonly controls: Controls, private readonly room: () => string | undefined,
    private readonly actor: () => string, private readonly language: () => string) {
    controls.start.onclick = () => void this.perform(async (client) => {
      const room = this.room();
      if (!room) return;
      if (this.request?.room !== room) this.request = { room, key: crypto.randomUUID() };
      const call = await client.startCall(room, this.request.key);
      if (this.activeClient !== client) return;
      this.request = undefined;
      this.startedHere = call.id;
      this.adopt(call);
    });
    for (const [button, action] of [
      [controls.accept, "accept"], [controls.decline, "decline"], [controls.end, "end"],
    ] as const) {
      button.onclick = () => void this.perform(async (client) => {
        const call = this.call;
        if (!call) return;
        const result = await client.changeCallState(call.conversation_id, call.id, action);
        if (this.activeClient !== client) return;
        this.adopt(result);
        if (action === "accept") void this.joinAudio();
      });
    }
    controls.join.onclick = () => void this.perform(async () => { void this.joinAudio(); });
    controls.mute.onclick = () => void this.perform(async () => {
      const link = this.link;
      if (!link) return;
      const muted = !this.muted;
      await link.mute(muted);
      if (this.link === link) this.muted = muted;
    });
    controls.playback.onclick = () => this.link?.resumePlayback();
  }

  setClient(client?: SupportClient) {
    this.refreshNumber++;
    this.clearMedia();
    this.activeClient = client;
    this.voiceEnabled = false;
    this.call = undefined;
    this.startedHere = undefined;
    this.request = undefined;
    this.busy = false;
    this.lastStatus = undefined;
    this.error = undefined;
    this.render();
    if (client) void this.enable(client);
  }

  private async enable(client: SupportClient) {
    try {
      const capabilities = await client.capabilities();
      if (this.activeClient === client) {
        this.voiceEnabled = capabilities.voice;
        await this.refresh();
      }
    } catch (cause) {
      if (this.activeClient === client) this.showError(cause);
    }
  }

  async refresh() {
    const client = this.activeClient;
    if (!client || !this.voiceEnabled || this.busy) return;
    const version = ++this.refreshNumber;
    try {
      const calls = await client.activeCalls();
      if (version !== this.refreshNumber || this.activeClient !== client) return;
      const previous = this.call;
      const next = calls.find((call) => call.id === previous?.id)
        ?? calls.find((call) => call.callee_id === this.actor() && call.state === "ringing")
        ?? calls[0];
      if (!next && previous) {
        const latest = await client.latestCall(previous.conversation_id);
        if (version !== this.refreshNumber || this.activeClient !== client) return;
        this.adopt(latest.id === previous.id ? latest : undefined);
      } else {
        this.adopt(next);
      }
      if (this.call?.state === "accepted" && this.startedHere === this.call.id && !this.link && !this.joining) {
        this.startedHere = undefined;
        await this.joinAudio();
      }
    } catch (cause) {
      if (version !== this.refreshNumber || this.activeClient !== client) return;
      if (cause instanceof APIError && (cause.status === 401 || cause.status === 404)) this.adopt(undefined);
      else this.showError(cause);
    }
  }

  private adopt(call?: Call) {
    if (this.call?.id !== call?.id || call?.state !== "accepted") this.clearMedia();
    if (call && (call.state === "ringing" || call.state === "accepted")) {
      this.call = call;
      this.lastStatus = undefined;
    } else {
      this.call = undefined;
      if (call?.state === "declined") this.lastStatus = "callDeclined";
      else if (call?.state === "expired") this.lastStatus = "callExpired";
      else if (call?.state === "ended") this.lastStatus = "callEnded";
    }
    this.render();
  }

  private async joinAudio() {
    const client = this.activeClient, call = this.call;
    if (!client || call?.state !== "accepted" || this.link || this.joining) return;
    const joining = new AbortController();
    this.joining = joining;
    this.mediaState = "audioConnecting";
    this.render();
    try {
      const credentials = await client.callCredentials(call.conversation_id, call.id);
      joining.signal.throwIfAborted();
      const link = await connectAudio(credentials, {
        state: (state) => {
          if (joining.signal.aborted) return;
          this.mediaState = ({
            connecting: "audioConnecting", connected: "audioConnected",
            reconnecting: "audioReconnecting", disconnected: "audioDisconnected",
          } as const)[state];
          this.render();
        },
        playbackBlocked: (blocked) => {
          if (joining.signal.aborted) return;
          this.blocked = blocked;
          this.render();
        },
        renew: () => { if (!joining.signal.aborted) void this.renew(); },
      }, joining.signal);
      if (joining.signal.aborted) { await link.close(); return; }
      this.link = link;
      this.mediaState = "audioConnected";
      this.scheduleRenewal(credentials.expires_at);
      this.render();
    } catch (cause) {
      if (!joining.signal.aborted) {
        this.mediaState = "audioUnavailable";
        this.error = cause instanceof APIError ? conversationErrorLabel(cause) : "audioFailure";
      }
    } finally {
      if (this.joining === joining && !this.link) this.joining = undefined;
      this.render();
    }
  }

  private scheduleRenewal(expiresAt: string) {
    window.clearTimeout(this.renewal);
    this.expiresAt = Date.parse(expiresAt);
    this.renewal = window.setTimeout(() => void this.renew(), Math.max(1000, this.expiresAt - Date.now() - 25000));
  }

  private async renew() {
    const client = this.activeClient, call = this.call, link = this.link;
    if (!client || !call || !link || this.renewing) return;
    const renewal = new AbortController();
    this.renewing = renewal;
    try {
      const credentials = await client.callCredentials(call.conversation_id, call.id);
      renewal.signal.throwIfAborted();
      await link.renew(credentials);
      if (!renewal.signal.aborted) this.scheduleRenewal(credentials.expires_at);
    } catch (cause) {
      if (renewal.signal.aborted) return;
      if ((cause instanceof APIError && [401, 403, 404, 409].includes(cause.status)) || Date.now() >= this.expiresAt) {
        this.clearMedia();
        this.mediaState = "audioCredentialsExpired";
        this.render();
        void this.refresh();
      } else {
        window.clearTimeout(this.renewal);
        this.renewal = window.setTimeout(() => void this.renew(), 3000);
      }
    } finally {
      if (this.renewing === renewal) this.renewing = undefined;
    }
  }

  private clearMedia() {
    this.joining?.abort();
    this.joining = undefined;
    this.renewing?.abort();
    this.renewing = undefined;
    window.clearTimeout(this.renewal);
    const link = this.link;
    this.link = undefined;
    void link?.close().catch(() => undefined);
    this.mediaState = undefined;
    this.blocked = false;
    this.muted = false;
  }

  private async perform(action: (client: SupportClient) => Promise<void>) {
    const client = this.activeClient;
    if (!client || this.busy) return;
    this.refreshNumber++;
    this.busy = true;
    this.error = undefined;
    this.render();
    try { await action(client); }
    catch (cause) { if (this.activeClient === client) this.showError(cause); }
    finally {
      if (this.activeClient === client) {
        this.busy = false;
        this.render();
        void this.refresh();
      }
    }
  }

  private showError(cause: unknown) {
    this.error = conversationErrorLabel(cause) ?? "requestFailed";
    this.render();
  }

  render() {
    const { panel, text, start, accept, decline, end, join, mute, playback } = this.controls;
    const incoming = this.call?.state === "ringing" && this.call.callee_id === this.actor();
    const calling = this.call?.state === "ringing" && !incoming;
    const accepted = this.call?.state === "accepted";
    start.hidden = !this.voiceEnabled || !!this.call || !this.room();
    panel.hidden = !this.call && !this.lastStatus && !this.error;
    accept.hidden = decline.hidden = !incoming;
    end.hidden = !calling && !accepted;
    join.hidden = !accepted || !!this.link || !!this.joining;
    mute.hidden = !this.link;
    mute.setAttribute("aria-pressed", String(this.muted));
    playback.hidden = !this.link || !this.blocked;
    const language = this.language();
    panel.setAttribute("aria-label", conversationLabel(language, "callStart"));
    const label = incoming ? "callIncoming" : calling ? "callRinging" : accepted ? (this.mediaState ?? "callWaitingAudio") : this.lastStatus;
    const status = label ? conversationLabel(language, label) : "";
    if (text.textContent !== status) text.textContent = status;
    const error = this.error ? conversationLabel(language, this.error) : "";
    if (this.controls.error.textContent !== error) this.controls.error.textContent = error;
    for (const [button, key] of [
      [start, "callStart"], [accept, "callAccept"], [decline, "callDecline"], [end, "callEnd"],
      [join, "callJoin"], [mute, this.muted ? "callUnmute" : "callMute"], [playback, "callPlayback"],
    ] as const) {
      const label = conversationLabel(language, key);
      if (button.textContent !== label) button.textContent = label;
      button.disabled = this.busy;
    }
  }
}
