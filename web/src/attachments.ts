import { maxAttachmentBytes, type Attachment, type SupportClient } from "./sdk";

const translations = {
  "zh-CN": { choose: "选择附件", record: "录制语音", stop: "停止录音", send: "发送附件", cancel: "取消", recording: "正在录音，最长 60 秒", opening: "等待麦克风", sending: "正在发送", tooLarge: "请选择 10 MiB 以内的非空文件", mic: "无法录音，请检查麦克风权限", retry: "发送失败，可以重试", play: "播放语音", close: "关闭", download: "下载", loading: "加载中", failed: "无法打开附件" },
  "en-US": { choose: "Choose file", record: "Record voice", stop: "Stop recording", send: "Send attachment", cancel: "Cancel", recording: "Recording, up to 60 seconds", opening: "Waiting for microphone", sending: "Sending", tooLarge: "Choose a non-empty file up to 10 MiB", mic: "Recording failed. Check microphone permissions", retry: "Send failed. You can retry", play: "Play voice message", close: "Close", download: "Download", loading: "Loading", failed: "Could not open the attachment" },
  "ms-MY": { choose: "Pilih fail", record: "Rakam suara", stop: "Henti rakaman", send: "Hantar lampiran", cancel: "Batal", recording: "Sedang merakam, hingga 60 saat", opening: "Menunggu mikrofon", sending: "Sedang menghantar", tooLarge: "Pilih fail bukan kosong sehingga 10 MiB", mic: "Rakaman gagal. Semak kebenaran mikrofon", retry: "Penghantaran gagal. Cuba lagi", play: "Mainkan mesej suara", close: "Tutup", download: "Muat turun", loading: "Sedang memuatkan", failed: "Lampiran tidak dapat dibuka" },
};

type ElementByID = <T extends HTMLElement>(id: string) => T;
type Draft = { content: Blob; name: string; kind: Attachment["kind"]; key: string };
type Recording = { recorder: MediaRecorder; stream: MediaStream; timer: number };

export class AttachmentPanel {
  private client?: SupportClient;
  private room?: string;
  private enabled = false;
  private writable = false;
  private controller = new AbortController();
  private draft?: Draft;
  private recording?: Recording;
  private opening = false;
  private sending = false;
  private notice?: "tooLarge" | "mic" | "retry";
  private playback?: string;

  constructor(private readonly element: ElementByID, private readonly locale: () => string,
    private readonly onSend: () => void, private readonly onError: (error: unknown) => void) {
    this.button("choose").onclick = () => this.input().click();
    this.input().onchange = () => {
      const file = this.input().files?.[0];
      this.input().value = "";
      if (file) this.stage(file, file.name, "file");
    };
    this.button("record").onclick = () => {
      if (this.recording) {
        if (this.recording.recorder.state === "recording") this.recording.recorder.stop();
        return;
      }
      void this.record();
    };
    this.button("send").onclick = () => void this.send();
    this.button("cancel").onclick = () => {
      this.draft = undefined;
      this.notice = undefined;
      this.refresh();
    };
    this.dialog().addEventListener("close", () => { if (!this.dialog().open) this.releasePlayback(); });
  }

  async connect(client: SupportClient) {
    this.render(client, undefined, false);
    try {
      const capabilities = await client.capabilities();
      if (this.client === client) { this.enabled = capabilities.attachments; this.refresh(); }
    } catch (cause) {
      if (this.client === client) this.onError(cause);
    }
  }

  render(client: SupportClient | undefined, room: string | undefined, writable: boolean) {
    if (this.client !== client || this.room !== room || (this.writable && !writable)) {
      this.resetRoom();
    }
    if (this.client !== client) this.enabled = false;
    this.client = client;
    this.room = room;
    this.writable = writable;
    this.refresh();
  }

  message(client: SupportClient, room: string, sequence: number, attachment: Attachment) {
    const copy = this.copy();
    const item = document.createElement("div");
    item.className = "message-attachment";
    const name = document.createElement("span");
    name.textContent = attachment.name;
    const action = document.createElement("button");
    action.type = "button";
    action.className = "outline";
    action.textContent = attachment.kind === "voice" ? copy.play : copy.download;
    action.setAttribute("aria-label", action.textContent + " " + attachment.name);
    action.onclick = async () => {
      const { signal } = this.controller;
      action.disabled = true;
      const label = action.textContent;
      action.textContent = copy.loading;
      try {
        const content = await client.downloadAttachment(room, sequence, signal);
        if (signal.aborted) return;
        const address = URL.createObjectURL(content);
        if (attachment.kind === "voice") {
          this.releasePlayback();
          this.playback = address;
          this.element("voice-message-title").textContent = attachment.name;
          this.audio().src = address;
          if (!this.dialog().open) this.dialog().showModal();
        } else {
          const link = document.createElement("a");
          link.href = address;
          link.download = attachment.name;
          link.click();
          window.setTimeout(() => URL.revokeObjectURL(address), 1000);
        }
      } catch {
        if (!signal.aborted) this.onError(new Error(copy.failed));
      } finally {
        action.disabled = false;
        action.textContent = label;
      }
    };
    item.append(name, action);
    return item;
  }

  private copy() {
    return translations[this.locale() as keyof typeof translations] ?? translations["zh-CN"];
  }

  private button(id: string) { return this.element<HTMLButtonElement>("attachment-" + id); }
  private input() { return this.element<HTMLInputElement>("attachment-file"); }
  private dialog() { return this.element<HTMLDialogElement>("voice-message"); }
  private audio() { return this.element<HTMLAudioElement>("voice-message-audio"); }

  private refresh() {
    const copy = this.copy();
    this.element("attachment-tools").hidden = !this.enabled || !this.writable;
    this.button("choose").textContent = copy.choose;
    this.button("choose").disabled = this.opening || this.sending || !!this.recording;
    this.button("record").textContent = this.recording ? copy.stop : copy.record;
    this.button("record").disabled = this.opening || this.sending || !navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined";
    this.button("send").textContent = copy.send;
    this.button("cancel").textContent = copy.cancel;
    this.button("send").hidden = this.button("cancel").hidden = !this.draft || this.opening || !!this.recording;
    this.button("send").disabled = this.button("cancel").disabled = this.sending;
    this.element("voice-message-close").textContent = copy.close;
    this.element("attachment-status").textContent = this.sending ? copy.sending : this.opening ? copy.opening :
      this.recording ? copy.recording : this.notice ? copy[this.notice] : this.draft?.name ?? "";
  }

  private stage(content: Blob, name: string, kind: Attachment["kind"]) {
    if (!this.writable || this.sending) return;
    this.notice = undefined;
    if (!content.size || content.size > maxAttachmentBytes) {
      this.draft = undefined;
      this.notice = "tooLarge";
    } else {
      this.draft = { content, name, kind, key: crypto.randomUUID() };
    }
    this.refresh();
  }

  private async send() {
    const { client, room, draft } = this;
    const { signal } = this.controller;
    if (!client || !room || !draft || !this.writable || this.sending) return;
    this.sending = true;
    this.notice = undefined;
    this.refresh();
    try {
      await client.sendAttachment(room, draft.content, draft.name, draft.kind, draft.key, signal);
      if (!signal.aborted) { this.draft = undefined; this.onSend(); }
    } catch {
      if (!signal.aborted) this.notice = "retry";
    } finally {
      if (!signal.aborted) { this.sending = false; this.refresh(); }
    }
  }

  private async record() {
    const { signal } = this.controller;
    let stream: MediaStream | undefined;
    this.opening = true;
    this.notice = undefined;
    this.refresh();
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      if (signal.aborted) { stream.getTracks().forEach(track => track.stop()); return; }
      const mimeType = ["audio/webm;codecs=opus", "audio/ogg;codecs=opus", "audio/mp4"]
        .find(type => MediaRecorder.isTypeSupported(type));
      if (!mimeType) throw new Error("No supported voice recording format");
      const recorder = new MediaRecorder(stream, { mimeType });
      const chunks: Blob[] = [];
      const timer = window.setTimeout(() => { if (recorder.state === "recording") recorder.stop(); }, 60000);
      this.recording = { recorder, stream, timer };
      let failed = false;
      recorder.ondataavailable = ({ data }) => { if (!signal.aborted && data.size) chunks.push(data); };
      recorder.onerror = () => {
        failed = true;
        if (!signal.aborted) {
          this.stopRecording();
          this.notice = "mic";
          this.refresh();
        }
      };
      recorder.onstop = () => {
        if (signal.aborted || failed) return;
        this.stopRecording();
        const type = mimeType.split(";")[0];
        this.stage(new Blob(chunks, { type }), "voice-" + Date.now() + "." + type.split("/")[1], "voice");
      };
      recorder.start();
    } catch {
      stream?.getTracks().forEach(track => track.stop());
      if (!signal.aborted) {
        this.stopRecording();
        this.notice = "mic";
      }
    } finally {
      if (!signal.aborted) { this.opening = false; this.refresh(); }
    }
  }

  private stopRecording() {
    const recording = this.recording;
    this.recording = undefined;
    if (!recording) return;
    window.clearTimeout(recording.timer);
    if (recording.recorder.state !== "inactive") recording.recorder.stop();
    recording.stream.getTracks().forEach(track => track.stop());
  }

  private releasePlayback() {
    if (!this.playback) return;
    this.audio().pause();
    this.audio().removeAttribute("src");
    this.audio().load();
    URL.revokeObjectURL(this.playback);
    this.playback = undefined;
  }

  private resetRoom() {
    this.controller.abort();
    this.controller = new AbortController();
    this.stopRecording();
    this.opening = this.sending = false;
    this.draft = undefined;
    this.notice = undefined;
    if (this.dialog().open) this.dialog().close();
    this.releasePlayback();
  }
}
