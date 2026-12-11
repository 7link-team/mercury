import { APIError, SupportClient, type RealtimeUsers, type StaffMember, staffName } from "./sdk";
import { formError } from "./form-error";

const strings = {
  "zh-CN": {
    tenant: "组织", username: "坐席账号", password: "密码", signIn: "坐席登录", signOut: "退出登录",
    acceptInvite: "接受邀请", inviteToken: "邀请码", newPassword: "设置密码", activate: "激活坐席账号",
    manage: "管理坐席", inviteLogin: "邀请账号", createInvite: "生成邀请码", issued: "一次性邀请码",
    members: "坐席成员", more: "更多坐席", language: "界面语言", disabled: "已停用", admin: "管理员",
    disable: "停用", confirm: "停用该坐席并撤销其会话？", ready: "账号已激活，请登录。", invalid: "组织、账号或密码不正确。",
    expired: "邀请不存在或已失效。", throttled: "请求过多，请稍后重试。", failure: "操作失败，请重试。",
    online: "在线用户", refresh: "刷新", onlineSummary: "{users} 人在线 · {connections} 个连接 · {nodes} 个节点", onlineNone: "当前没有在线用户。",
    agent: "坐席", guest: "访客", customer: "用户", merchant: "商家", connectionCount: "{count} 个连接", truncated: "仅显示连接最多的 500 人。",
    unavailable: "未启用实时连接，无法查询在线用户。", loadingOnline: "正在查询所有节点…",
  },
  "en-US": {
    tenant: "Organization", username: "Staff username", password: "Password", signIn: "Staff sign-in", signOut: "Sign out",
    acceptInvite: "Accept invitation", inviteToken: "Invitation code", newPassword: "Set password", activate: "Activate staff account",
    manage: "Manage staff", inviteLogin: "Username to invite", createInvite: "Generate invitation", issued: "Single-use invitation code",
    members: "Staff members", more: "More staff", language: "Language", disabled: "Disabled", admin: "Administrator",
    disable: "Disable", confirm: "Disable this staff member and revoke their sessions?", ready: "Account activated. Sign in to continue.",
    invalid: "The organization, username, or password is incorrect.", expired: "The invitation is missing or expired.",
    throttled: "Too many requests. Try again shortly.", failure: "The action failed. Try again.",
    online: "Online users", refresh: "Refresh", onlineSummary: "{users} online · {connections} connections · {nodes} nodes", onlineNone: "Nobody is online.",
    agent: "Agent", guest: "Guest", customer: "Customer", merchant: "Merchant", connectionCount: "{count} connections", truncated: "Showing the 500 users with the most connections.",
    unavailable: "Realtime delivery is not enabled, so online users cannot be listed.", loadingOnline: "Asking every node…",
  },
  "ms-MY": {
    tenant: "Organisasi", username: "Nama pengguna staf", password: "Kata laluan", signIn: "Log masuk staf", signOut: "Log keluar",
    acceptInvite: "Terima jemputan", inviteToken: "Kod jemputan", newPassword: "Tetapkan kata laluan", activate: "Aktifkan akaun staf",
    manage: "Urus staf", inviteLogin: "Nama pengguna untuk dijemput", createInvite: "Jana jemputan", issued: "Kod jemputan sekali guna",
    members: "Ahli staf", more: "Lagi ahli staf", language: "Bahasa", disabled: "Dinyahaktifkan", admin: "Pentadbir",
    disable: "Nyahaktifkan", confirm: "Nyahaktifkan ahli staf ini dan batalkan sesi mereka?", ready: "Akaun diaktifkan. Sila log masuk.",
    invalid: "Organisasi, nama pengguna atau kata laluan tidak betul.", expired: "Jemputan tiada atau telah tamat tempoh.",
    throttled: "Terlalu banyak permintaan. Cuba lagi sebentar.", failure: "Tindakan gagal. Cuba lagi.",
    online: "Pengguna dalam talian", refresh: "Muat semula", onlineSummary: "{users} dalam talian · {connections} sambungan · {nodes} nod", onlineNone: "Tiada pengguna dalam talian.",
    agent: "Ejen", guest: "Pelawat", customer: "Pelanggan", merchant: "Peniaga", connectionCount: "{count} sambungan", truncated: "Memaparkan 500 pengguna dengan sambungan terbanyak.",
    unavailable: "Penghantaran masa nyata tidak didayakan, jadi pengguna dalam talian tidak dapat disenaraikan.", loadingOnline: "Sedang bertanya kepada semua nod…",
  },
};

type Locale = keyof typeof strings;
const byID = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

export function initStaffUI(start: (token: string, id: string, agent: boolean, admin?: boolean, boundQueue?: string, tenant?: string) => void) {
  const signIn = byID<HTMLFormElement>("staff-login");
  const accept = byID<HTMLFormElement>("staff-accept");
  const invite = byID<HTMLFormElement>("staff-invite");
  const loginStatus = byID("staff-status");
  const status = byID("staff-manage-status");
  const code = byID<HTMLInputElement>("staff-issued");
  const list = byID("staff-list");
  const more = byID<HTMLButtonElement>("staff-more");
  const language = byID<HTMLSelectElement>("staff-language");
  const online = byID<HTMLDetailsElement>("online-users");
  const onlineSummary = byID("online-summary");
  const onlineList = byID("online-list");
  const onlineRefresh = byID<HTMLButtonElement>("online-refresh");
  let snapshot: RealtimeUsers | undefined;
  let onlineError = "";

  let client: SupportClient | undefined;
  let people: StaffMember[] = [];
  let cursor = "";
  let hasMore = false;
  let loading = false;
  const locale = () => strings[language.value as Locale] ?? strings["zh-CN"];

  function render() {
    const t = locale();
    list.replaceChildren(...people.map((member) => {
      const line = document.createElement("li");
      const name = document.createElement("span");
      name.textContent = staffName(member) + (member.admin ? " · " + t.admin : member.enabled ? "" : " · " + t.disabled);
      line.append(name);
      if (member.enabled && !member.admin) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "outline";
        button.textContent = t.disable;
        button.setAttribute("aria-label", t.disable + " " + staffName(member));
        button.onclick = async () => {
          const active = client;
          if (!active || !window.confirm(locale().confirm)) return;
          button.disabled = true;
          try {
            await active.disableStaff(member.id);
            if (active === client) { member.enabled = false; render(); }
          } catch { if (active === client) status.textContent = locale().failure; }
          finally { button.disabled = false; }
        };
        line.append(button);
      }
      return line;
    }));
    more.hidden = !hasMore;
  }

  function renderOnline() {
    const t = locale();
    if (onlineError) { onlineSummary.textContent = onlineError; onlineList.replaceChildren(); return; }
    if (!snapshot) { onlineSummary.textContent = onlineRefresh.disabled ? t.loadingOnline : ""; onlineList.replaceChildren(); return; }
    onlineSummary.textContent = snapshot.users.length ? t.onlineSummary.replace("{users}", String(snapshot.users.length))
      .replace("{connections}", String(snapshot.connections)).replace("{nodes}", String(snapshot.nodes.length))
      + (snapshot.truncated ? " " + t.truncated : "") : t.onlineNone;
    onlineList.replaceChildren(...snapshot.users.map((user) => {
      const line = document.createElement("li");
      const role = user.role === "agent" ? t.agent : !user.requester ? t.guest : user.requester.label ? user.requester.label : user.requester.kind === "merchant" ? t.merchant : t.customer;
      const label = user.requester ? [user.requester.shop, user.requester.name].filter(Boolean).join(" · ") : user.name;
      line.textContent = [role, label || user.id].join(" · ") + " — " + t.connectionCount.replace("{count}", String(user.connections));
      return line;
    }));
  }

  async function loadOnline() {
    const active = client;
    if (!active || onlineRefresh.disabled) return;
    onlineRefresh.disabled = true;
    onlineError = "";
    snapshot = undefined;
    renderOnline();
    try {
      const result = await active.realtimeUsers();
      if (active === client) snapshot = result;
    } catch (cause) {
      if (active === client) onlineError = cause instanceof APIError && cause.status === 503 ? locale().unavailable : locale().failure;
    } finally {
      onlineRefresh.disabled = false;
      if (active === client) renderOnline();
    }
  }

  async function load() {
    if (!client || loading) return;
    const active = client;
    loading = true;
    more.disabled = true;
    try {
      const page = await active.staffMembers({ after: cursor });
      if (active !== client) return;
      people.push(...page);
      cursor = page.at(-1)?.login ?? cursor;
      hasMore = page.length === 100;
      render();
    } catch { if (active === client) status.textContent = locale().failure; }
    finally {
      if (active === client) { loading = false; more.disabled = false; }
    }
  }

  function wire(form: HTMLFormElement, action: (data: FormData) => Promise<void>) {
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      const button = form.querySelector("button");
      if (button?.disabled) return;
      if (button) button.disabled = true;
      status.textContent = loginStatus.textContent = "";
      formError(form, "");
      try { await action(new FormData(form)); }
      catch (cause) {
        const t = locale();
        const http = cause instanceof APIError ? cause.status : 0;
        formError(form, http === 401 ? t.invalid : http === 404 ? t.expired : http === 429 ? t.throttled : t.failure);
      } finally { if (button) button.disabled = false; }
    });
  }

  wire(signIn, async (data) => {
    const session = await new SupportClient().staffLogin(String(data.get("tenant")).trim(),
      String(data.get("login")).trim(), String(data.get("password")));
    const identity = await new SupportClient(session.token).identity();
    signIn.reset();
    start(session.token, session.actor_id, true, identity.admin, "", identity.tenant.slug);
  });
  wire(accept, async (data) => {
    await new SupportClient().acceptInvitation(String(data.get("token")).trim(), String(data.get("password")));
    accept.reset();
    loginStatus.textContent = locale().ready;
  });
  wire(invite, async (data) => {
    const active = client;
    if (!active) return;
    const invitation = await active.inviteStaff(String(data.get("login")).trim());
    if (active !== client) return;
    code.value = invitation.token;
    code.hidden = byID("issued-label").hidden = false;
    invite.reset();
  });
  /** Lists the staff again each time the panel opens. */
  function show() {
    if (!client || loading) return;
    people = []; cursor = ""; hasMore = false;
    render(); void load();
  }
  more.onclick = () => void load();
  online.ontoggle = () => { if (online.open) void loadOnline(); };
  onlineRefresh.onclick = () => void loadOnline();

  language.onchange = () => {
    const t = locale();
    document.querySelectorAll<HTMLElement>("[data-account-label]").forEach((element) => {
      element.textContent = t[element.dataset.accountLabel as keyof typeof t];
    });
    list.setAttribute("aria-label", t.members);
    onlineList.setAttribute("aria-label", t.online);
    render();
    renderOnline();
  };

  return {
    show,
    setClient(next?: SupportClient) {
      client = next;
      people = [];
      cursor = "";
      hasMore = false;
      loading = false;
      code.value = "";
      status.textContent = "";
      code.hidden = byID("issued-label").hidden = true;
      online.open = false;
      snapshot = undefined;
      onlineError = "";
      render();
      renderOnline();
    },
  };
}
