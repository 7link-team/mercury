import { APIError, type Article, type SupportClient } from "./sdk";

const messages = {
  "zh-CN": ["知识库","搜索文章","搜索","加载更多","新建草稿","标题","正文","保存草稿","发布","撤回","插入回复","关闭","没有匹配的文章","操作失败","文章版本已变化，请重新打开","草稿已保存","发布状态已更新","回复超过长度限制","阅读已发布内容"],
  "en-US": ["Knowledge base","Search articles","Search","Load more","New draft","Title","Body","Save draft","Publish","Withdraw","Insert reply","Close","No matching articles","Action failed","The article changed. Open it again.","Draft saved","Publication updated","The reply exceeds the length limit","Read published copy"],
  "ms-MY": ["Pangkalan pengetahuan","Cari artikel","Cari","Muat lagi","Draf baharu","Tajuk","Kandungan","Simpan draf","Terbitkan","Tarik balik","Masukkan balasan","Tutup","Tiada artikel sepadan","Tindakan gagal","Artikel berubah. Buka semula.","Draf disimpan","Penerbitan dikemas kini","Balasan melebihi had panjang","Baca salinan terbitan"],
};

export function initKnowledge(get: <T extends HTMLElement>(id: string) => T, language: HTMLSelectElement,
  canInsert: () => boolean, insert: (body: string) => boolean) {
  const button = (name: string) => get<HTMLButtonElement>("knowledge-" + name);
  const form = (name: string) => get<HTMLFormElement>("knowledge-" + name);
  const dialog = get<HTMLDialogElement>("knowledge-dialog");
  const preview = get("knowledge-preview");
  const editor = form("editor");
  const list = get("knowledge-results");
  const status = get("knowledge-status");
  const name = get<HTMLInputElement>("knowledge-name");
  const body = get<HTMLTextAreaElement>("knowledge-body");
  const search = get<HTMLInputElement>("knowledge-query");
  let client: SupportClient | undefined;
  let admin = false;
  let generation = 0;
  let busy = false;
  let cursor = "";
  let query = "";
  let entries: Article[] = [];
  let draft: Article | undefined;
  let published: Article | undefined;
  const copy = () => messages[language.value as keyof typeof messages] ?? messages["zh-CN"];

  function render() {
    const labels = copy();
    get("knowledge-title").textContent = button("open").textContent = labels[0];
    get("knowledge-query-label").textContent = labels[1];
    get("knowledge-name-label").textContent = labels[5];
    get("knowledge-body-label").textContent = labels[6];
    const names = ["search","more","new","save","publish","withdraw","insert","close"];
    const indices = [2,3,4,7,8,9,10,11];
    names.forEach((key, index) => {
      button(key).textContent = labels[indices[index]];
      button(key).disabled = busy;
    });
    button("open").hidden = !client;
    button("new").hidden = !admin;
    button("more").hidden = !cursor;
    button("publish").hidden = !draft;
    button("publish").disabled = busy || !draft || name.value.trim() !== draft.title || body.value.trim() !== draft.body;
    button("withdraw").hidden = !draft?.published;
    button("insert").hidden = !published || !canInsert();
    list.querySelectorAll("button").forEach(control => { control.disabled = busy; });
  }

  function showDraft(article?: Article) {
    draft = article;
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
    preview.querySelector("h3")!.textContent = article.title;
    preview.querySelector("p")!.textContent = article.body ?? "";
    preview.hidden = false;
  }

  function drawEntries() {
    list.replaceChildren(...entries.map(article => {
      const entry = document.createElement("li");
      const view = document.createElement("button");
      view.type = "button";
      view.className = "outline";
      view.textContent = article.title;
      view.onclick = () => void perform(async (active, current) => {
        const result = await active.article(article.id, admin);
        if (!current()) return;
        if (admin) showDraft(result);
        else showPublished(result);
      });
      entry.append(view);
      if (admin && article.published) {
        const live = document.createElement("button");
        live.type = "button";
        live.className = "outline";
        live.textContent = copy()[18];
        live.onclick = () => void perform(async (active, current) => {
          const result = await active.article(article.id);
          if (current()) { editor.hidden = true; draft = undefined; showPublished(result); }
        });
        entry.append(live);
      }
      return entry;
    }));
  }

  async function searchPage(active: SupportClient, current: () => boolean, append: boolean) {
    const page = await active.knowledge(query, append ? cursor : "", admin);
    if (!current()) return;
    entries = append ? [...entries, ...page] : page;
    cursor = page.length === 50 ? page.at(-1)!.id : "";
    drawEntries();
    if (!entries.length) status.textContent = copy()[12];
  }

  button("open").onclick = () => {
    dialog.showModal();
    query = search.value;
    void perform((active, current) => searchPage(active, current, false));
  };
  button("close").onclick = () => dialog.close();
  form("search-form").onsubmit = event => {
    event.preventDefault();
    query = search.value;
    void perform((active, current) => searchPage(active, current, false));
  };
  button("more").onclick = () => void perform((active, current) => searchPage(active, current, true));
  button("new").onclick = () => { showDraft(); render(); name.focus(); };
  editor.addEventListener("input", render);
  editor.onsubmit = event => {
    event.preventDefault();
    void perform(async (active, current) => {
      const article = await active.saveArticle(name.value, body.value, draft);
      if (!current()) return;
      showDraft(article);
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
  button("insert").onclick = () => {
    if (!published?.body || !canInsert()) return;
    if (insert(published.body)) dialog.close();
    else status.textContent = copy()[17];
  };
  language.addEventListener("change", () => { drawEntries(); render(); });
  render();

  return { setClient(next?: SupportClient, manager = false) {
    client = next;
    admin = manager;
    generation++;
    busy = false;
    cursor = query = search.value = "";
    entries = [];
    draft = published = undefined;
    editor.hidden = preview.hidden = true;
    list.replaceChildren();
    status.textContent = "";
    if (dialog.open) dialog.close();
    render();
  } };
}
