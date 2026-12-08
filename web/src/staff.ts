import { APIError, SupportClient, type StaffMember } from "./sdk";

const strings = {
  "zh-CN": {
    tenant: "租户标识", username: "坐席账号", password: "密码", signIn: "坐席登录", signOut: "退出登录",
    acceptInvite: "接受邀请", inviteToken: "邀请码", newPassword: "设置密码", activate: "激活坐席账号",
    manage: "管理坐席", inviteLogin: "邀请账号", createInvite: "生成邀请码", issued: "一次性邀请码",
    members: "坐席成员", more: "更多坐席", language: "账号界面语言", disabled: "已停用", admin: "管理员",
    disable: "停用", confirm: "停用该坐席并撤销其会话？", ready: "账号已激活，请登录。", invalid: "租户、账号或密码不正确。",
    expired: "邀请不存在或已失效。", throttled: "请求过多，请稍后重试。", failure: "操作失败，请重试。",
  },
  "en-US": {
    tenant: "Tenant", username: "Staff username", password: "Password", signIn: "Staff sign-in", signOut: "Sign out",
    acceptInvite: "Accept invitation", inviteToken: "Invitation code", newPassword: "Set password", activate: "Activate staff account",
    manage: "Manage staff", inviteLogin: "Username to invite", createInvite: "Generate invitation", issued: "Single-use invitation code",
    members: "Staff members", more: "More staff", language: "Account interface language", disabled: "Disabled", admin: "Administrator",
    disable: "Disable", confirm: "Disable this staff member and revoke their sessions?", ready: "Account activated. Sign in to continue.",
    invalid: "The tenant, username, or password is incorrect.", expired: "The invitation is missing or expired.",
    throttled: "Too many requests. Try again shortly.", failure: "The action failed. Try again.",
  },
  "ms-MY": {
    tenant: "Penyewa", username: "Nama pengguna staf", password: "Kata laluan", signIn: "Log masuk staf", signOut: "Log keluar",
    acceptInvite: "Terima jemputan", inviteToken: "Kod jemputan", newPassword: "Tetapkan kata laluan", activate: "Aktifkan akaun staf",
    manage: "Urus staf", inviteLogin: "Nama pengguna untuk dijemput", createInvite: "Jana jemputan", issued: "Kod jemputan sekali guna",
    members: "Ahli staf", more: "Lagi ahli staf", language: "Bahasa antara muka akaun", disabled: "Dinyahaktifkan", admin: "Pentadbir",
    disable: "Nyahaktifkan", confirm: "Nyahaktifkan ahli staf ini dan batalkan sesi mereka?", ready: "Akaun diaktifkan. Sila log masuk.",
    invalid: "Penyewa, nama pengguna atau kata laluan tidak betul.", expired: "Jemputan tiada atau telah tamat tempoh.",
    throttled: "Terlalu banyak permintaan. Cuba lagi sebentar.", failure: "Tindakan gagal. Cuba lagi.",
  },
};

type Locale = keyof typeof strings;
const byID = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

export function initStaffUI(start: (token: string, id: string, agent: boolean, admin?: boolean) => void) {
  const signIn = byID<HTMLFormElement>("staff-login");
  const accept = byID<HTMLFormElement>("staff-accept");
  const invite = byID<HTMLFormElement>("staff-invite");
  const manager = byID<HTMLDetailsElement>("staff-management");
  const status = byID("staff-status");
  const code = byID<HTMLInputElement>("staff-issued");
  const list = byID("staff-list");
  const more = byID<HTMLButtonElement>("staff-more");
  const language = byID<HTMLSelectElement>("staff-language");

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
      name.textContent = member.login + (member.admin ? " · " + t.admin : member.enabled ? "" : " · " + t.disabled);
      line.append(name);
      if (member.enabled && !member.admin) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "outline";
        button.textContent = t.disable;
        button.setAttribute("aria-label", t.disable + " " + member.login);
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

  async function load() {
    if (!client || loading) return;
    const active = client;
    loading = true;
    more.disabled = true;
    try {
      const page = await active.staffMembers(cursor);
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
      status.textContent = "";
      try { await action(new FormData(form)); }
      catch (cause) {
        const t = locale();
        const http = cause instanceof APIError ? cause.status : 0;
        status.textContent = http === 401 ? t.invalid : http === 404 ? t.expired : http === 429 ? t.throttled : t.failure;
      } finally { if (button) button.disabled = false; }
    });
  }

  wire(signIn, async (data) => {
    const session = await new SupportClient().staffLogin(String(data.get("tenant")).trim(),
      String(data.get("login")).trim(), String(data.get("password")));
    const identity = await new SupportClient(session.token).identity();
    signIn.reset();
    start(session.token, session.actor_id, true, identity.admin);
  });
  wire(accept, async (data) => {
    await new SupportClient().acceptInvitation(String(data.get("token")).trim(), String(data.get("password")));
    accept.reset();
    status.textContent = locale().ready;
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
  manager.ontoggle = () => {
    if (!manager.open || loading) return;
    people = []; cursor = ""; hasMore = false;
    render(); void load();
  };
  more.onclick = () => void load();

  language.onchange = () => {
    const t = locale();
    document.querySelectorAll<HTMLElement>("[data-account-label]").forEach((element) => {
      element.textContent = t[element.dataset.accountLabel as keyof typeof t];
    });
    list.setAttribute("aria-label", t.members);
    render();
  };

  return {
    setClient(next?: SupportClient) {
      client = next;
      people = [];
      cursor = "";
      hasMore = false;
      loading = false;
      code.value = "";
      status.textContent = "";
      code.hidden = byID("issued-label").hidden = true;
      manager.open = false;
      manager.hidden = !client;
      render();
    },
  };
}
