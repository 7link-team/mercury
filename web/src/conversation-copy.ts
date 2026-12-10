import { APIError } from "./sdk";

const labels = {
  callStart: ["语音通话","Voice call","Panggilan suara"],
  callAccept: ["接听","Accept","Terima"],
  callDecline: ["拒接","Decline","Tolak"],
  callEnd: ["挂断","Hang up","Tamatkan panggilan"],
  callJoin: ["加入语音","Join audio","Sertai audio"],
  callMute: ["静音","Mute","Senyapkan"],
  callUnmute: ["取消静音","Unmute","Nyahsenyap"],
  callPlayback: ["播放对方声音","Play incoming audio","Mainkan audio masuk"],
  callDeclined: ["对方未接听","Call declined","Panggilan ditolak"],
  callExpired: ["通话已超时","Call timed out","Panggilan tamat masa"],
  callEnded: ["通话已结束","Call ended","Panggilan ditamatkan"],
  audioConnecting: ["正在连接语音","Connecting audio","Menyambungkan audio"],
  audioConnected: ["语音已连接","Audio connected","Audio disambungkan"],
  audioReconnecting: ["正在恢复语音","Reconnecting audio","Menyambungkan semula audio"],
  audioDisconnected: ["语音连接中断","Audio disconnected","Audio terputus"],
  audioUnavailable: ["语音未连接","Audio unavailable","Audio tidak tersedia"],
  audioCredentialsExpired: ["语音凭证已失效","Audio credentials expired","Kelayakan audio telah tamat"],
  audioFailure: ["语音连接失败，请检查麦克风权限或重试。","Could not connect audio. Check microphone permissions and try again.","Audio gagal disambungkan. Semak kebenaran mikrofon dan cuba lagi."],
  callIncoming: ["收到语音来电","Incoming voice call","Panggilan suara masuk"],
  callRinging: ["等待对方接听","Waiting for an answer","Menunggu jawapan"],
  callWaitingAudio: ["已接听，等待加入音频","Call accepted. Join audio to continue.","Panggilan diterima. Sertai audio untuk meneruskan."],
  brand: ["客服","Support","Khidmat pelanggan"],
  skip: ["跳到主要内容","Skip to content","Langkau ke kandungan"],
  help: ["帮助中心","Help center","Pusat bantuan"],
  conversations: ["会话","Conversations","Perbualan"],
  tenant: ["组织","Organization","Organisasi"],
  colon: ["：",": ",": "],
  guest: ["以访客进入","Continue as guest","Teruskan sebagai pelawat"],
  requesterEntry: ["使用客户会话令牌","Use a customer session token","Gunakan token sesi pelanggan"],
  requesterGuest: ["访客","Guest","Pelawat"],
  requesterCustomer: ["用户","Customer","Pelanggan"],
  requesterMerchant: ["商家","Merchant","Peniaga"],
  platformContact: ["联系平台客服","Contact platform support","Hubungi sokongan platform"],
  contactParent: ["联系{name}","Contact {name}","Hubungi {name}"],
  platformContactBlocked: ["浏览器拦截了新窗口，请允许弹出窗口后重试。","The browser blocked the new window. Allow pop-ups and try again.","Pelayar menyekat tetingkap baharu. Benarkan tetingkap timbul dan cuba lagi."],
  requesterToken: ["客户会话令牌","Customer session token","Token sesi pelanggan"],
  requesterLogin: ["进入客服会话","Open support conversations","Buka perbualan khidmat pelanggan"],
  requesterTokenError: ["请输入有效的客户会话令牌。","Enter a valid customer session token.","Masukkan token sesi pelanggan yang sah."],
  handoffExpired: ["这个链接已失效或已用过，请回到平台重新打开客服。","This link has expired or was already used. Open support again from the platform.","Pautan ini telah tamat tempoh atau sudah digunakan. Buka sokongan semula dari platform."],
  agentToken: ["坐席令牌","Agent token","Token ejen"],
  agentLogin: ["进入坐席工作台","Open agent workspace","Buka ruang kerja ejen"],
  subject: ["咨询主题","Subject","Subjek"],
  create: ["新建会话","New conversation","Perbualan baharu"],
  claim: ["领取","Claim","Ambil perbualan"],
  message: ["回复内容","Reply","Balasan"],
  input: ["输入消息","Enter a message","Masukkan mesej"],
  send: ["发送","Send","Hantar"],
  composerHint: ["按 Enter 发送，Shift+Enter 换行","Press Enter to send, Shift+Enter for a new line","Tekan Enter untuk hantar, Shift+Enter untuk baris baharu"],
  log: ["消息记录","Message history","Sejarah mesej"],
  select: ["请选择会话","Select a conversation","Pilih perbualan"],
  selectHint: ["选择一个会话查看消息。","Select a conversation to see its messages.","Pilih perbualan untuk melihat mesej."],
  assigned: ["接待中","In progress","Sedang dikendalikan"],
  unassigned: ["待领取","Unassigned","Belum ditugaskan"],
  waiting: ["等待坐席领取","Waiting for an agent","Menunggu ejen"],
  own: ["我","You","Anda"],
  peer: ["对方","Other participant","Peserta lain"],
  badToken: ["请输入坐席令牌","Enter an agent token","Masukkan token ejen"],
  signedOut: ["尚未连接","Not connected","Belum disambungkan"],
  connecting: ["实时连接中","Connecting in real time","Menyambung dalam masa nyata"],
  connected: ["实时在线","Realtime online","Dalam talian"],
  disconnected: ["实时断开 · 使用历史同步","Realtime disconnected · syncing history","Sambungan terputus · menyegerakkan sejarah"],
  invalidRequest: ["请检查输入后重试。", "Check your input and try again.", "Semak input anda dan cuba lagi."],
  invalidToken: ["令牌无效或已过期，请检查后重试。", "This token is invalid or has expired. Check it and try again.", "Token ini tidak sah atau telah tamat tempoh. Semak dan cuba lagi."],
  sessionExpired: ["会话已失效，请重新登录。", "Your session has expired. Sign in again.", "Sesi anda telah tamat. Log masuk semula."],
  forbidden: ["你没有权限执行此操作。", "You don’t have permission to do this.", "Anda tidak mempunyai kebenaran untuk tindakan ini."],
  unavailableResource: ["找不到该资源，或你已无法访问。", "This item is missing or no longer accessible.", "Item ini tiada atau tidak lagi boleh diakses."],
  conflict: ["记录状态已改变，请刷新后重试。", "The record has changed. Refresh and try again.", "Rekod telah berubah. Muat semula dan cuba lagi."],
  rateLimited: ["操作过于频繁，请稍后重试。", "Too many requests. Try again shortly.", "Terlalu banyak permintaan. Cuba lagi sebentar nanti."],
  serviceUnavailable: ["客服服务暂时不可用，请稍后重试。", "Support is temporarily unavailable. Try again shortly.", "Khidmat pelanggan tidak tersedia buat sementara waktu. Cuba lagi sebentar nanti."],
  requestFailed: ["操作失败，请重试。", "The request failed. Try again.", "Permintaan gagal. Cuba lagi."],
};

export type ConversationLabel = keyof typeof labels;

export function conversationLabel(language: string, key: ConversationLabel) {
  const index = language === "en-US" ? 1 : language === "ms-MY" ? 2 : 0;
  return labels[key][index];
}

const httpErrorLabels: Partial<Record<number, ConversationLabel>> = {
  400: "invalidRequest",
  401: "sessionExpired",
  403: "forbidden",
  404: "unavailableResource",
  409: "conflict",
  422: "invalidRequest",
  429: "rateLimited",
  503: "serviceUnavailable",
};

export function conversationErrorLabel(cause: unknown): ConversationLabel | undefined {
  if (cause instanceof APIError) return httpErrorLabels[cause.status] ?? "requestFailed";
  if (cause instanceof TypeError) return "requestFailed";
}
