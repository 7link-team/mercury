import { attachmentPreview, maxAttachmentBytes, type Attachment, type SupportClient } from "./sdk";

const translations = {
  "zh-CN": { choose: "选择附件", record: "录制语音", stop: "停止录音", send: "发送附件", cancel: "取消", recording: "正在录音，最长 60 秒", opening: "等待麦克风", sending: "正在发送", tooLarge: "请选择 10 MiB 以内的非空文件", mic: "无法录音，请检查麦克风权限", retry: "发送失败，可以重试", play: "播放语音", close: "关闭", download: "下载", loading: "加载中", failed: "无法打开附件", preview: "预览", playVideo: "播放视频", unsupported: "当前设备无法预览此格式，请下载后查看" },
  "en-US": { choose: "Choose file", record: "Record voice", stop: "Stop recording", send: "Send attachment", cancel: "Cancel", recording: "Recording, up to 60 seconds", opening: "Waiting for microphone", sending: "Sending", tooLarge: "Choose a non-empty file up to 10 MiB", mic: "Recording failed. Check microphone permissions", retry: "Send failed. You can retry", play: "Play voice message", close: "Close", download: "Download", loading: "Loading", failed: "Could not open the attachment", preview: "Preview", playVideo: "Play video", unsupported: "This device cannot preview this format. Download the file to open it" },
  "ms-MY": { choose: "Pilih fail", record: "Rakam suara", stop: "Henti rakaman", send: "Hantar lampiran", cancel: "Batal", recording: "Sedang merakam, hingga 60 saat", opening: "Menunggu mikrofon", sending: "Sedang menghantar", tooLarge: "Pilih fail bukan kosong sehingga 10 MiB", mic: "Rakaman gagal. Semak kebenaran mikrofon", retry: "Penghantaran gagal. Cuba lagi", play: "Mainkan mesej suara", close: "Tutup", download: "Muat turun", loading: "Sedang memuatkan", failed: "Lampiran tidak dapat dibuka", preview: "Pratonton", playVideo: "Main video", unsupported: "Peranti ini tidak dapat memaparkan format ini. Muat turun fail untuk membukanya" },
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
  private contents = new Map<string, Promise<string>>();
  private previewing?: { name: string; address: string };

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
    this.previewDownload().onclick = () => { if (this.previewing) this.save(this.previewing.name, this.previewing.address); };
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
    const preview = attachmentPreview(attachment);
    const item = document.createElement("div");
    item.className = "message-attachment";
    const name = document.createElement("span");
    name.textContent = attachment.name;
    const actions = document.createElement("div");
    actions.className = "attachment-actions";
    const action = (label: string, run: () => Promise<void>) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "outline";
      button.textContent = label;
      button.setAttribute("aria-label", label + " " + attachment.name);
      button.onclick = async () => {
        const { signal } = this.controller;
        button.disabled = true;
        button.textContent = copy.loading;
        try { await run(); } catch {
          if (!signal.aborted) this.onError(new Error(copy.failed));
        } finally {
          button.disabled = false;
          button.textContent = label;
        }
      };
      return button;
    };
    const load = () => this.load(client, room, sequence, preview?.type);
    const open = async () => {
      const address = await load();
      if (preview && address) this.open(attachment.name, preview.kind, address);
    };
    if (preview?.kind === "image") {
      const thumb = document.createElement("button");
      thumb.type = "button";
      thumb.className = "attachment-thumb";
      thumb.setAttribute("aria-label", copy.preview + " " + attachment.name);
      const image = document.createElement("img");
      image.alt = attachment.name;
      image.loading = "lazy";
      image.onerror = () => { thumb.hidden = true; };
      thumb.append(image);
      thumb.onclick = () => void open().catch(() => this.onError(new Error(copy.failed)));
      void load().then((address) => { if (address) image.src = address; }, () => { thumb.hidden = true; });
      item.append(thumb);
    }
    if (preview) {
      actions.append(action(preview.kind === "audio" ? copy.play : preview.kind === "video" ? copy.playVideo : copy.preview, open));
    }
    actions.append(action(copy.download, async () => {
      const address = await load();
      if (address) this.save(attachment.name, address);
    }));
    item.append(name, actions);
    return item;
  }

  private load(client: SupportClient, room: string, sequence: number, type?: string) {
    const key = room + "\u0000" + sequence;
    const { signal } = this.controller;
    let content = this.contents.get(key);
    if (!content) {
      content = client.downloadAttachment(room, sequence, signal).then((blob) =>
        URL.createObjectURL(type ? new Blob([blob], { type }) : blob));
      content.catch(() => { if (this.contents.get(key) === content) this.contents.delete(key); });
      this.contents.set(key, content);
    }
    return content.then((address) => signal.aborted ? undefined : address);
  }

  private save(name: string, address: string) {
    const link = document.createElement("a");
    link.href = address;
    link.download = name;
    link.click();
  }

  private open(name: string, kind: NonNullable<ReturnType<typeof attachmentPreview>>["kind"], address: string) {
    const copy = this.copy();
    this.releasePlayback();
    this.previewing = { name, address };
    const stage = this.element("attachment-preview");
    const note = this.element("attachment-preview-note");
    const unsupported = () => { note.textContent = copy.unsupported; };
    note.textContent = "";
    this.element("voice-message-title").textContent = name;
    this.dialog().classList.toggle("visual", kind !== "audio");
    this.audio().hidden = kind !== "audio";
    if (kind === "audio") {
      this.audio().onerror = unsupported;
      this.audio().src = address;
    } else if (kind === "image") {
      const image = document.createElement("img");
      image.alt = name;
      image.onerror = unsupported;
      image.src = address;
      stage.append(image);
    } else if (kind === "video") {
      const video = document.createElement("video");
      video.controls = true;
      video.playsInline = true;
      video.preload = "metadata";
      video.onerror = unsupported;
      video.src = address;
      stage.append(video);
    } else {
      const document_ = document.createElement("object");
      document_.type = "application/pdf";
      document_.data = address;
      document_.setAttribute("aria-label", name);
      const fallback = document.createElement("p");
      fallback.textContent = copy.unsupported;
      document_.append(fallback);
      stage.append(document_);
    }
    if (!this.dialog().open) this.dialog().showModal();
  }

  private copy() {
    return translations[this.locale() as keyof typeof translations] ?? translations["zh-CN"];
  }

  private button(id: string) { return this.element<HTMLButtonElement>("attachment-" + id); }
  private input() { return this.element<HTMLInputElement>("attachment-file"); }
  private dialog() { return this.element<HTMLDialogElement>("voice-message"); }
  private audio() { return this.element<HTMLAudioElement>("voice-message-audio"); }
  private previewDownload() { return this.element<HTMLButtonElement>("attachment-preview-download"); }

  /** Icon buttons carry their name as a tooltip and as hidden text for screen readers. */
  private label(id: string, text: string) {
    const button = this.button(id);
    button.title = text;
    button.querySelector(".sr-only")!.textContent = text;
  }

  private refresh() {
    const copy = this.copy();
    this.element("attachment-tools").hidden = !this.enabled || !this.writable;
    this.label("choose", copy.choose);
    this.button("choose").disabled = this.opening || this.sending || !!this.recording;
    this.label("record", this.recording ? copy.stop : copy.record);
    this.button("record").classList.toggle("recording", !!this.recording);
    this.button("record").disabled = this.opening || this.sending || !navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined";
    this.button("send").textContent = copy.send;
    this.button("cancel").textContent = copy.cancel;
    this.button("send").hidden = this.button("cancel").hidden = !this.draft || this.opening || !!this.recording;
    this.button("send").disabled = this.button("cancel").disabled = this.sending;
    this.element("voice-message-close").textContent = copy.close;
    this.previewDownload().textContent = copy.download;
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
    this.previewing = undefined;
    this.audio().pause();
    this.audio().onerror = null;
    this.audio().removeAttribute("src");
    this.audio().load();
    this.element("attachment-preview").replaceChildren();
  }

  private releaseContents() {
    const contents = [...this.contents.values()];
    this.contents.clear();
    for (const content of contents) content.then((address) => URL.revokeObjectURL(address), () => undefined);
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
    this.releaseContents();
  }
}
