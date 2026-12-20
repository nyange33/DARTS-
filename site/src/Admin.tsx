import { useEffect, useState, type FormEvent } from "react";
import { go, send, upload } from "./api";
import { BlocksView, emptyBlock } from "./Blocks";
import { BLOCK_TYPES, type AdminPage, type Block, type Chrome, type PublicMaster, type Settings, type Staff, type SupportChat, type Message } from "./types";

export function AdminApp() {
  const [staff, setStaff] = useState<Staff | null>(null);
  const [error, setError] = useState("");

  async function refresh() {
    setStaff(await send("/api/admin/status"));
  }

  useEffect(() => { refresh().catch((e) => setError(e.message)); }, []);

  if (!staff) return <p className="wrap lead">Открываю редактор…</p>;
  if (!staff.loggedIn) return <LoginScreen staff={staff} onDone={refresh} error={error} />;
  if (staff.role !== "admin") {
    return <StaffInbox staff={staff} />;
  }
  return <Editor staff={staff} />;
}

function LoginScreen(props: { staff: Staff; onDone: () => Promise<void>; error: string }) {
  const [login, setLogin] = useState("admin");
  const [password, setPassword] = useState("");
  const [error, setError] = useState(props.error);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      if (props.staff.needsSetup) await send("/api/admin/setup", { password });
      else await send("/api/admin/login", { login, password });
      await props.onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : "не получилось");
    }
  }

  return (
    <div className="wrap" style={{ maxWidth: 420 }}>
      <h1>{props.staff.needsSetup ? "Пароль администратора" : "Вход"}</h1>
      <p className="lead">Редактор сайта открывается только администратору. Работник после входа видит чаты поддержки.</p>
      {error && <p className="error">{error}</p>}
      <form className="card" onSubmit={submit}>
        {!props.staff.needsSetup && <label>Логин<input value={login} onChange={(e) => setLogin(e.target.value)} /></label>}
        <label>Пароль<input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required /></label>
        <button className="btn">{props.staff.needsSetup ? "Задать пароль" : "Войти"}</button>
      </form>
    </div>
  );
}

function Editor(props: { staff: Staff }) {
  const [pages, setPages] = useState<AdminPage[]>([]);
  const [slug, setSlug] = useState("home");
  const [page, setPage] = useState<AdminPage | null>(null);
  const [chrome, setChrome] = useState<Chrome | null>(null);
  const [settings, setSettings] = useState<Settings>({ name: "DARTS", color: "#0f766e", address: "" });
  const [masters, setMasters] = useState<PublicMaster[]>([]);
  const [tab, setTab] = useState<"page" | "chrome" | "chats">("page");
  const [selected, setSelected] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [drag, setDrag] = useState<number | null>(null);

  async function load() {
    const [list, st, ch, tops] = await Promise.all([
      send("/api/admin/pages"),
      send("/api/public/settings"),
      send("/api/admin/chrome"),
      send("/api/public/masters"),
    ]);
    setPages(list || []);
    setSettings(st);
    setMasters(tops || []);
    setChrome(JSON.parse(typeof ch.draft === "string" ? ch.draft : JSON.stringify(ch.draft)));
    const current = (list || []).find((p: AdminPage) => p.slug === slug) || list[0];
    if (current) {
      setSlug(current.slug);
      setPage({ ...current, draft: current.draft || [] });
    }
  }

  useEffect(() => { load().catch((e) => setError(e.message)); }, []);

  useEffect(() => {
    const found = pages.find((p) => p.slug === slug);
    if (found) setPage({ ...found, draft: found.draft || [] });
  }, [slug]);

  function updateBlocks(blocks: Block[]) {
    if (!page) return;
    setPage({ ...page, draft: blocks });
  }

  async function save() {
    if (!page) return;
    setError("");
    try {
      const saved = await send("/api/admin/pages/" + page.slug, { title: page.title, blocks: page.draft }, "PUT");
      setNotice("Черновик сохранён. На сайте пока старая версия.");
      setPage(saved);
      setPages(await send("/api/admin/pages"));
    } catch (e) {
      setError(e instanceof Error ? e.message : "не получилось");
    }
  }

  async function publish() {
    if (!page) return;
    setError("");
    try {
      await send("/api/admin/pages/" + page.slug, { title: page.title, blocks: page.draft }, "PUT");
      const saved = await send("/api/admin/pages/" + page.slug + "/publish", {});
      setNotice("Страница опубликована.");
      setPage(saved);
      setPages(await send("/api/admin/pages"));
    } catch (e) {
      setError(e instanceof Error ? e.message : "не получилось");
    }
  }

  async function saveChrome(publishToo: boolean) {
    if (!chrome) return;
    try {
      await send("/api/admin/chrome", chrome, "PUT");
      if (publishToo) await send("/api/admin/chrome/publish", {});
      setNotice(publishToo ? "Меню и подвал опубликованы." : "Черновик меню сохранён.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "не получилось");
    }
  }

  const blocks = page?.draft || [];

  return (
    <div className="admin">
      <aside className="admin-side">
        <strong>Редактор сайта</strong>
        <p className="muted">{props.staff.name}</p>
        <div className="tabs">
          <button className={tab === "page" ? "on" : ""} onClick={() => setTab("page")}>Страницы</button>
          <button className={tab === "chrome" ? "on" : ""} onClick={() => setTab("chrome")}>Меню</button>
          <button className={tab === "chats" ? "on" : ""} onClick={() => setTab("chats")}>Чаты</button>
        </div>
        {tab === "page" && pages.map((p) => (
          <button key={p.slug} className={p.slug === slug ? "btn" : "ghost"} style={{ width: "100%", marginBottom: 6 }} onClick={() => setSlug(p.slug)}>
            {p.title}
          </button>
        ))}
        {tab === "page" && (
          <>
            <p className="muted">Добавить блок</p>
            {BLOCK_TYPES.map((t) => (
              <button key={t.type} className="ghost" style={{ width: "100%", marginBottom: 6 }} onClick={() => {
                const block = emptyBlock(t.type);
                updateBlocks([...blocks, block]);
                setSelected(block.id);
              }}>{t.label}</button>
            ))}
          </>
        )}
        <button className="ghost" style={{ width: "100%", marginTop: 12 }} onClick={() => go("/")}>Открыть сайт</button>
        <button className="ghost" style={{ width: "100%", marginTop: 6 }} onClick={async () => { await send("/api/admin/logout", {}); go("/admin"); window.location.reload(); }}>Выйти</button>
      </aside>
      <main className="admin-main">
        {error && <p className="error">{error}</p>}
        {notice && <p className="lead">{notice}</p>}
        {tab === "page" && page && (
          <>
            <div className="row" style={{ marginBottom: 12 }}>
              <input value={page.title} onChange={(e) => setPage({ ...page, title: e.target.value })} />
              <button className="ghost" onClick={save}>Сохранить</button>
              <button className="btn" onClick={publish}>Опубликовать</button>
            </div>
            <div className="grid">
              <div>
                {blocks.map((b, i) => (
                  <div
                    key={b.id}
                    className={selected === b.id ? "block-item on" : "block-item"}
                    draggable
                    onDragStart={() => setDrag(i)}
                    onDragOver={(e) => e.preventDefault()}
                    onDrop={() => {
                      if (drag === null || drag === i) return;
                      const next = blocks.slice();
                      const [moved] = next.splice(drag, 1);
                      next.splice(i, 0, moved);
                      updateBlocks(next);
                      setDrag(null);
                    }}
                    onClick={() => setSelected(b.id)}
                    title="Перетащите, чтобы поменять порядок"
                  >
                    <span className="drag">⋮⋮ {BLOCK_TYPES.find((t) => t.type === b.type)?.label || b.type}</span>
                    <button className="ghost" onClick={(e) => { e.stopPropagation(); updateBlocks(blocks.filter((x) => x.id !== b.id)); }}>Удалить</button>
                  </div>
                ))}
              </div>
              <div className="preview">
                <p className="muted">Предпросмотр. Тексты можно править прямо здесь.</p>
                {selected && ["hero", "image", "gallery"].includes(blocks.find((b) => b.id === selected)?.type || "") && (
                  <PhotoPick onPick={async (file) => {
                    const up = await upload("/api/admin/uploads", file);
                    const current = blocks.find((b) => b.id === selected);
                    if (!current) return;
                    if (current.type === "hero") updateBlocks(blocks.map((b) => b.id === selected ? { ...b, data: { ...b.data, imageUrl: up.url } } : b));
                    if (current.type === "image") updateBlocks(blocks.map((b) => b.id === selected ? { ...b, data: { ...b.data, url: up.url } } : b));
                    if (current.type === "gallery") updateBlocks(blocks.map((b) => {
                      if (b.id !== selected) return b;
                      const images = Array.isArray(b.data.images) ? b.data.images as { url: string }[] : [];
                      return { ...b, data: { ...b.data, images: [...images, { url: up.url, alt: "", caption: "" }] } };
                    }));
                  }} />
                )}
                <BlocksView
                  blocks={blocks}
                  settings={settings}
                  masters={masters}
                  editable
                  onEdit={(id, data) => updateBlocks(blocks.map((b) => b.id === id ? { ...b, data } : b))}
                />
                {!selected && <p className="muted">Нажмите блок слева, чтобы загрузить в него фото.</p>}
                {selected && blocks.find((b) => b.id === selected)?.type === "hero" && (
                  <label>Цвет баннера
                    <input type="color" value={String(blocks.find((b) => b.id === selected)?.data.bgColor || "#0f766e")} onChange={(e) => {
                      updateBlocks(blocks.map((b) => b.id === selected ? { ...b, data: { ...b.data, bgColor: e.target.value } } : b));
                    }} />
                  </label>
                )}
              </div>
            </div>
          </>
        )}
        {tab === "chrome" && chrome && (
          <div className="card">
            <h2>Меню, подвал, телефон и часы</h2>
            <label>Телефон<input value={chrome.phone} onChange={(e) => setChrome({ ...chrome, phone: e.target.value })} /></label>
            <label>Часы работы<input value={chrome.hours} onChange={(e) => setChrome({ ...chrome, hours: e.target.value })} /></label>
            <h3>Пункты меню</h3>
            {chrome.nav.map((item, i) => (
              <div className="row" key={i}>
                <input aria-label="Название пункта" value={item.label} onChange={(e) => {
                  const nav = chrome.nav.slice(); nav[i] = { ...item, label: e.target.value }; setChrome({ ...chrome, nav });
                }} />
                <input aria-label="Ссылка пункта" value={item.href} onChange={(e) => {
                  const nav = chrome.nav.slice(); nav[i] = { ...item, href: e.target.value }; setChrome({ ...chrome, nav });
                }} />
                <button className="ghost" type="button" onClick={() => setChrome({ ...chrome, nav: chrome.nav.filter((_, j) => j !== i) })}>Удалить</button>
              </div>
            ))}
            <button className="ghost" onClick={() => setChrome({ ...chrome, nav: [...chrome.nav, { label: "Раздел", href: "/" }] })}>Добавить пункт</button>
            <h3>Подвал</h3>
            <label>Подпись<textarea value={chrome.footer.note} onChange={(e) => setChrome({ ...chrome, footer: { ...chrome.footer, note: e.target.value } })} /></label>
            {chrome.footer.columns.map((col, i) => (
              <div key={i} className="card" style={{ marginBottom: 8 }}>
                <div className="row">
                  <input aria-label="Заголовок колонки" value={col.title} onChange={(e) => {
                    const columns = chrome.footer.columns.slice(); columns[i] = { ...col, title: e.target.value }; setChrome({ ...chrome, footer: { ...chrome.footer, columns } });
                  }} />
                  <button className="ghost" type="button" onClick={() => setChrome({ ...chrome, footer: { ...chrome.footer, columns: chrome.footer.columns.filter((_, j) => j !== i) } })}>Удалить колонку</button>
                </div>
                {col.links.map((link, j) => (
                  <div className="row" key={j}>
                    <input aria-label="Текст ссылки" value={link.label} onChange={(e) => {
                      const columns = chrome.footer.columns.slice();
                      const links = col.links.slice(); links[j] = { ...link, label: e.target.value };
                      columns[i] = { ...col, links }; setChrome({ ...chrome, footer: { ...chrome.footer, columns } });
                    }} />
                    <input aria-label="Адрес ссылки" value={link.href} onChange={(e) => {
                      const columns = chrome.footer.columns.slice();
                      const links = col.links.slice(); links[j] = { ...link, href: e.target.value };
                      columns[i] = { ...col, links }; setChrome({ ...chrome, footer: { ...chrome.footer, columns } });
                    }} />
                    <button className="ghost" type="button" onClick={() => {
                      const columns = chrome.footer.columns.slice();
                      columns[i] = { ...col, links: col.links.filter((_, k) => k !== j) };
                      setChrome({ ...chrome, footer: { ...chrome.footer, columns } });
                    }}>Удалить</button>
                  </div>
                ))}
                <button className="ghost" type="button" onClick={() => {
                  const columns = chrome.footer.columns.slice();
                  columns[i] = { ...col, links: [...col.links, { label: "Ссылка", href: "/" }] };
                  setChrome({ ...chrome, footer: { ...chrome.footer, columns } });
                }}>Добавить ссылку</button>
              </div>
            ))}
            <button className="ghost" type="button" onClick={() => setChrome({ ...chrome, footer: { ...chrome.footer, columns: [...chrome.footer.columns, { title: "Раздел", links: [{ label: "Ссылка", href: "/" }] }] } })}>Добавить колонку</button>
            <div className="row">
              <button className="ghost" onClick={() => saveChrome(false)}>Сохранить</button>
              <button className="btn" onClick={() => saveChrome(true)}>Опубликовать</button>
            </div>
          </div>
        )}
        {tab === "chats" && <StaffInbox staff={props.staff} embedded />}
      </main>
    </div>
  );
}

function PhotoPick(props: { onPick: (file: File) => Promise<void> }) {
  return (
    <label>Загрузить фото
      <input type="file" accept="image/png,image/jpeg,image/webp" onChange={(e) => {
        const file = e.target.files?.[0];
        if (file) props.onPick(file).catch(() => {});
      }} />
    </label>
  );
}

export function StaffInbox(props: { staff: Staff; embedded?: boolean }) {
  const [chats, setChats] = useState<SupportChat[]>([]);
  const [id, setId] = useState("");
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const [error, setError] = useState("");

  async function load() {
    const list = await send("/api/shop/support");
    setChats(list || []);
    setId((cur) => cur || list[0]?.id || "");
  }

  useEffect(() => {
    load().catch((e) => setError(e.message));
    const timer = window.setInterval(() => { load().catch(() => {}); }, 5000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!id) return;
    let stop = false;
    const pull = () => send("/api/shop/support/" + id + "/messages").then((list) => { if (!stop) setMessages(list); }).catch((e) => { if (!stop) setError(e.message); });
    pull();
    const timer = window.setInterval(pull, 5000);
    return () => { stop = true; window.clearInterval(timer); };
  }, [id]);

  return (
    <div className={props.embedded ? "" : "wrap"}>
      {!props.embedded && <h1>Чаты поддержки</h1>}
      <p className="lead">{props.staff.role === "admin" ? "Видны все чаты." : "Видны чаты ваших заказов и назначенные вам."}</p>
      {error && <p className="error">{error}</p>}
      <div className="grid">
        <div className="list">
          {chats.map((c) => (
            <button key={c.id} className="order" onClick={() => setId(c.id)}>
              <span>
                <strong>{c.visitorName}</strong>
                <span className="muted">{c.orderNumber ? "#" + c.orderNumber : "без заказа"} · {c.lastBody || "нет сообщений"}</span>
              </span>
            </button>
          ))}
        </div>
        <div className="card">
          <div className="chat">
            {messages.map((m) => (
              <div key={m.id} className={`bubble ${m.author}`}>{m.body}<small>{m.authorName || m.author}</small></div>
            ))}
          </div>
          <form className="row" onSubmit={async (e) => {
            e.preventDefault();
            if (!id || !text.trim()) return;
            await send("/api/shop/support/" + id + "/messages", { body: text });
            setText("");
            setMessages(await send("/api/shop/support/" + id + "/messages"));
          }}>
            <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Ответ клиенту" />
            <button className="btn">Отправить</button>
          </form>
        </div>
      </div>
    </div>
  );
}
