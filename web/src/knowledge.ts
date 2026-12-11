import { APIError, type Article, type SupportClient } from "./sdk";

const messages = {
  "zh-CN": ["知识库","搜索文章","搜索","加载更多","新建草稿","标题","正文","保存草稿","发布","撤回","插入回复","关闭","没有匹配的文章","操作失败","文章版本已变化，请重新打开","草稿已保存","发布状态已更新","回复超过长度限制","阅读已发布内容","已发布","草稿","请选择文章","返回结果","从左侧列表选择一篇文章查看。","从左侧列表选择文章查看或编辑，或新建草稿。","正在加载","找不到该文章，或你已无法访问。"],
  "en-US": ["Knowledge base","Search articles","Search","Load more","New draft","Title","Body","Save draft","Publish","Withdraw","Insert reply","Close","No matching articles","Action failed","The article changed. Open it again.","Draft saved","Publication updated","The reply exceeds the length limit","Read published copy","Published","Draft","Select an article","Back to results","Select an article from the list to read it.","Select an article to read or edit it, or start a new draft.","Loading","This article is missing or no longer accessible."],
  "ms-MY": ["Pangkalan pengetahuan","Cari artikel","Cari","Muat lagi","Draf baharu","Tajuk","Kandungan","Simpan draf","Terbitkan","Tarik balik","Masukkan balasan","Tutup","Tiada artikel sepadan","Tindakan gagal","Artikel berubah. Buka semula.","Draf disimpan","Penerbitan dikemas kini","Balasan melebihi had panjang","Baca salinan terbitan","Diterbitkan","Draf","Pilih artikel","Kembali ke hasil","Pilih artikel daripada senarai untuk membacanya.","Pilih artikel untuk membaca atau mengeditnya, atau mulakan draf baharu.","Sedang memuatkan","Artikel ini tiada atau tidak lagi boleh diakses."],
};

/** What the address holds for the knowledge view: the search and the open article or a new draft. */
export interface ArticlePlace { id?: string; create?: boolean; q?: string }

interface Options {
  /** Whether a published article can go into the reply now. */
  canInsert(): boolean;
  /** Adds the body to the reply; false when it would be too long. */
  insert(body: string): boolean;
  /** Called after an article is opened, so a phone can show it. */
  opened?(): void;
  /** Called after an article went into the reply. */
  inserted?(): void;
  /** Called by the close button. */
  close?(): void;
  /**
   * Set for the knowledge view, whose address names the article: rows become
   * links, and opening, searching and drafting change the address (`route`).
   */
  address?: { link(place: ArticlePlace): string; go(place: ArticlePlace, replace?: boolean): void };
}

/**
 * Knowledge search, reading and (for administrators) drafting. One instance
 * runs the side panel next to a conversation (ids "kb-…") and another the
 * knowledge view (ids "knowledge-…"); parts a layout leaves out are inert.
 */
export function initKnowledge(prefix: string, language: HTMLSelectElement, options: Options) {
  const part = <T extends HTMLElement>(name: string, tag = "div") =>
    (document.getElementById(prefix + name) ?? document.createElement(tag)) as T;
  const button = (name: string) => part<HTMLButtonElement>(name, "button");
  const preview = part("preview", "article");
  const editor = part<HTMLFormElement>("editor", "form");
  const list = part("results", "ul");
  const status = part("status", "p");
  const name = part<HTMLInputElement>("name", "input");
  const body = part<HTMLTextAreaElement>("body", "textarea");
  const search = part<HTMLInputElement>("query", "input");
  const heading = part("heading", "h2");
  const state = part("state", "p");
  let client: SupportClient | undefined;
  let admin = false;
  let generation = 0;
  let busy = false;
  let loaded = false;
  let cursor = "";
  let query = "";
  let entries: Article[] = [];
  let draft: Article | undefined;
  let published: Article | undefined;
  let editing = false;
  /** An article the address named that the server did not return. */
  let missing = "";
  let opening = 0;
  const copy = () => messages[language.value as keyof typeof messages] ?? messages["zh-CN"];

  function render() {
    const labels = copy();
    part("title", "h2").textContent = labels[0];
    part("query-label", "label").textContent = labels[1];
    search.placeholder = labels[1];
    part("name-label", "label").textContent = labels[5];
    part("body-label", "label").textContent = labels[6];
    const names = ["more","save","publish","withdraw","insert","back","live"];
    const indices = [3,7,8,9,10,22,18];
    names.forEach((key, index) => {
      button(key).textContent = labels[indices[index]];
      button(key).disabled = busy;
    });
    for (const key of ["new", "close"]) {
      const control = button(key);
      const text = labels[key === "new" ? 4 : 11];
      const hidden = control.querySelector(".sr-only");
      if (hidden) hidden.textContent = text; else control.textContent = text;
      control.title = text;
      control.disabled = busy && key === "new";
    }
    button("new").hidden = !admin || !client;
    button("more").hidden = !cursor;
    button("publish").hidden = !draft;
    button("publish").disabled = busy || !draft || name.value.trim() !== draft.title || body.value.trim() !== draft.body;
    button("withdraw").hidden = !draft?.published;
    button("live").hidden = !draft?.published;
    button("insert").hidden = !published || !options.canInsert();
    heading.textContent = editing ? (draft?.title || labels[4]) : published ? published.title : labels[21];
    state.textContent = editing ? (draft ? labels[draft.published ? 19 : 20] : labels[20]) : published ? labels[19] : labels[admin ? 24 : 23];
    list.querySelectorAll("button").forEach(control => { control.disabled = busy; });
  }

  function showDraft(article?: Article) {
    draft = article;
    editing = true;
    editor.hidden = false;
    name.value = article?.title ?? "";
    body.value = article?.body ?? "";
    published = undefined;
    preview.hidden = true;
  }

  async function perform(action: (active: SupportClient, current: () => boolean) => Promise<void>) {
    const active = client;
    if (!active || busy) return;
    const request = ++generation;
    const current = () => request === generation && client === active;
    busy = true;
    status.textContent = "";
    render();
    try {
      await action(active, current);
    } catch (error) {
      if (current()) status.textContent = copy()[error instanceof APIError && error.status === 409 ? 14 : 13];
    } finally {
      if (current()) { busy = false; render(); }
    }
  }

  function showPublished(article: Article) {
    published = article;
    editing = false;
    preview.querySelector("h3")!.textContent = article.title;
    preview.querySelector("p")!.textContent = article.body ?? "";
    preview.hidden = false;
  }

  function selectedID() { return editing ? draft?.id : published?.id; }

  function drawEntries() {
    const labels = copy();
    const address = options.address;
    list.replaceChildren(...entries.map(article => {
      const entry = document.createElement("li");
      const view = document.createElement(address ? "a" : "button");
      if (view instanceof HTMLAnchorElement) {
        view.href = address!.link({ id: article.id, q: query || undefined });
        if (article.id === selectedID()) view.setAttribute("aria-current", "page");
      } else {
        view.type = "button";
        view.setAttribute("aria-pressed", String(article.id === selectedID()));
      }
      view.className = "item";
      const title = document.createElement("strong");
      title.textContent = article.title;
      view.append(title);
      if (admin) {
        const tag = document.createElement("small");
        tag.className = article.published ? "tag tag-ok" : "tag";
        tag.textContent = labels[article.published ? 19 : 20];
        view.append(tag);
      }
      if (!address) view.onclick = () => { if (!busy) void open(article.id); };
      entry.append(view);
      return entry;
    }));
  }

  /** Opens an article: the draft for administrators, the published copy for agents. */
  async function open(id: string) {
    const active = client;
    if (!active) return;
    const request = ++opening;
    const current = () => request === opening && client === active;
    try {
      const result = await active.article(id, admin);
      if (!current()) return;
      if (admin) showDraft(result);
      else showPublished(result);
    } catch (error) {
      if (!current()) return;
      const gone = error instanceof APIError && (error.status === 404 || error.status === 403);
      clearSelection();
      missing = id;
      status.textContent = copy()[gone ? 26 : 13];
    }
    drawEntries();
    render();
    options.opened?.();
  }

  function clearSelection() {
    editing = false;
    draft = published = undefined;
    editor.hidden = preview.hidden = true;
  }

  async function searchPage(active: SupportClient, current: () => boolean, append: boolean) {
    if (!append) status.textContent = copy()[25];
    const page = await active.knowledge(query, append ? cursor : "", admin);
    if (!current()) return;
    status.textContent = "";
    entries = append ? [...entries, ...page] : page;
    cursor = page.length === 50 ? page.at(-1)!.id : "";
    loaded = true;
    drawEntries();
    if (!entries.length) status.textContent = copy()[12];
  }

  part<HTMLFormElement>("search-form", "form").onsubmit = event => {
    event.preventDefault();
    if (options.address) { options.address.go({ ...place(), q: search.value.trim() || undefined }); return; }
    query = search.value;
    void perform((active, current) => searchPage(active, current, false));
  };
  // Clearing the search box lists every article again.
  search.addEventListener("input", () => {
    if (search.value || !query) return;
    if (options.address) { options.address.go({ ...place(), q: undefined }, true); return; }
    query = "";
    void perform((active, current) => searchPage(active, current, false));
  });
  /** The address of what is shown now. */
  const place = (): ArticlePlace => ({ id: editing && !draft ? undefined : selectedID(), create: editing && !draft || undefined, q: query || undefined });
  button("more").onclick = () => void perform((active, current) => searchPage(active, current, true));
  button("new").onclick = () => {
    if (options.address) { options.address.go({ create: true, q: query || undefined }); name.focus(); return; }
    showDraft(); drawEntries(); render(); options.opened?.(); name.focus();
  };
  button("close").onclick = () => options.close?.();
  button("back").onclick = () => {
    published = undefined;
    preview.hidden = true;
    render();
    list.querySelector<HTMLElement>("button")?.focus();
  };
  editor.addEventListener("input", render);
  editor.onsubmit = event => {
    event.preventDefault();
    void perform(async (active, current) => {
      const article = await active.saveArticle(name.value, body.value, draft);
      if (!current()) return;
      const created = !draft;
      showDraft(article);
      // A new draft gets its own address once saved.
      if (created) options.address?.go({ id: article.id, q: query || undefined }, true);
      await searchPage(active, current, false);
      if (current()) status.textContent = copy()[15];
    });
  };
  const publish = (live: boolean) => void perform(async (active, current) => {
    if (!draft) return;
    const article = await active.publishArticle(draft, live);
    if (!current()) return;
    showDraft(article);
    await searchPage(active, current, false);
    if (current()) status.textContent = copy()[16];
  });
  button("publish").onclick = () => publish(true);
  button("withdraw").onclick = () => publish(false);
  button("live").onclick = () => {
    const id = draft?.id;
    if (!id) return;
    void perform(async (active, current) => {
      const result = await active.article(id);
      if (current()) { editor.hidden = true; draft = undefined; showPublished(result); drawEntries(); }
    });
  };
  button("insert").onclick = () => {
    if (!published?.body || !options.canInsert()) return;
    if (options.insert(published.body)) options.inserted?.();
    else status.textContent = copy()[17];
  };
  language.addEventListener("change", () => { drawEntries(); render(); });
  render();

  return {
    render,
    /** Shows what the address holds: the search, then the article, a new draft or nothing. */
    route(next: ArticlePlace) {
      const q = next.q ?? "";
      if (q !== query || !loaded) {
        query = search.value = q;
        // The address wins over a search still running.
        if (busy) { generation++; busy = false; }
        if (client) void perform((active, current) => searchPage(active, current, false));
      }
      if (next.create) {
        if (!editing || draft) { missing = ""; showDraft(); drawEntries(); render(); }
        return;
      }
      if (!next.id) {
        if (editing || published || missing) { missing = ""; clearSelection(); drawEntries(); render(); }
        return;
      }
      if (next.id !== selectedID() && next.id !== missing) {
        missing = "";
        void open(next.id);
      }
    },
    /** The open article's title, or the new-draft label. */
    title: () => editing ? (draft?.title || copy()[4]) : published?.title,
    /** Lists articles the first time the panel or view is shown. */
    show() {
      if (loaded || busy) return;
      query = search.value;
      void perform((active, current) => searchPage(active, current, false));
    },
    setClient(next?: SupportClient, manager = false) {
      client = next;
      admin = manager;
      generation++;
      busy = loaded = editing = false;
      missing = "";
      opening++;
      cursor = query = search.value = "";
      entries = [];
      draft = published = undefined;
      editor.hidden = preview.hidden = true;
      list.replaceChildren();
      status.textContent = "";
      render();
    },
  };
}
