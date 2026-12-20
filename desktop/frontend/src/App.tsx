import { Fragment, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import * as api from "../wailsjs/go/main/App";
import { UndoStatus } from "./undo";

type Order = {
  id: string;
  number: string;
  clientName: string;
  phone?: string;
  model: string;
  serialNumber?: string;
  kit?: string;
  fault?: string;
  diagnosisAmount: number;
  repairAmount: number;
  total: number;
  priceConfirmed: boolean;
  status: string;
  photoUrl?: string;
  photos?: { id: string; url: string }[];
  assignedTo?: string;
  assigneeName?: string;
  createdAt: string;
  canUndo?: boolean;
  lastBody?: string;
  lastAt?: string;
  unread?: number;
};

type Staff = { needsSetup: boolean; loggedIn: boolean; role: string; login: string; name: string; id: string };
type ConnStatus = { ok: boolean; reason: string; missingDb?: boolean };
type ConnSettings = { host: string; port: string; user: string; password: string; name: string; serverUrl: string };
type Worker = { id: string; login: string; name: string; role: string; blocked: boolean };

type Message = { id: string; author: string; body: string; createdAt: string };
type Settings = { name: string; color: string; address: string; logoUrl?: string };
type Review = { id: string; name: string; body: string; stars: number; published: boolean; orderId?: string; orderNumber?: string; assignedTo?: string; assigneeName?: string };
type MasterStat = { id: string; name: string; login: string; role: string; issuedCount: number; issuedSum: number; avgCheck: number; avgRepairHours: number; reviewCount: number; rating: number };
type Image = { id: string; kind: string; label: string; url: string };
type Tab = "orders" | "chat" | "new" | "settings";

const FLOW = ["Принят", "Диагностика", "В ремонте", "Готов", "Выдан"];
const STATUSES = [...FLOW, "Отменён"];
const PALETTE = ["#2F6FED", "#0F766E", "#0E7490", "#B45309", "#7C3AED", "#667085"];
const KITS = ["Без аксессуаров", "Зарядка", "Коробка", "Полный комплект"];
const PAGE = 20;
const HISTORY_PAGE = 30;
const CHAT_PAGE = 50;
const TEMPLATES_KEY = "darts-reply-templates";
const THEME_KEY = "darts-theme";
const PAGE_KEY = "darts-page-size";
const DEFAULT_TEMPLATES = [
  "Здравствуйте! Диагностика займёт 1–2 рабочих дня.",
  "Цена согласована, берём устройство в работу.",
  "Устройство готово, можно забирать.",
];
const CHAT_FETCH = 100;
const LIST_POLL_MS = 8000;
const CHAT_POLL_MS = 4000;
const MAX_AMOUNT = 2147483647;

function parseAmount(raw: string) {
  const s = raw.trim();
  if (s === "") return 0;
  if (!/^\d+$/.test(s)) throw new Error("сумма должна быть целым числом от 0");
  const n = Number(s);
  if (n > MAX_AMOUNT) throw new Error("сумма слишком большая");
  return n;
}

function money(n: number) {
  return `${Math.round(n).toLocaleString("ru-RU")} ₽`;
}

function textOf(e: unknown) {
  if (typeof e === "string") return e;
  if (e instanceof Error) return e.message;
  return "не получилось";
}

function statusClass(status: string) {
  if (status === "Принят") return "st-new";
  if (status === "Диагностика") return "st-diag";
  if (status === "В ремонте") return "st-repair";
  if (status === "Готов") return "st-ready";
  if (status === "Выдан") return "st-done";
  return "st-cancel";
}

function prettyPhone(raw?: string) {
  const digits = (raw || "").replace(/\D/g, "");
  const ten = digits.length === 11 ? digits.slice(1) : digits;
  if (ten.length !== 10) return raw || "—";
  return `+7 (${ten.slice(0, 3)}) ${ten.slice(3, 6)}-${ten.slice(6, 8)}-${ten.slice(8)}`;
}

function maskPhone(raw: string) {
  let digits = raw.replace(/\D/g, "");
  if (digits.startsWith("8")) digits = "7" + digits.slice(1);
  if (digits.startsWith("7")) digits = digits.slice(1);
  digits = digits.slice(0, 10);
  const a = digits.slice(0, 3);
  const b = digits.slice(3, 6);
  const c = digits.slice(6, 8);
  const d = digits.slice(8, 10);
  if (!digits) return "";
  if (digits.length <= 3) return `+7 (${a}`;
  if (digits.length <= 6) return `+7 (${a}) ${b}`;
  if (digits.length <= 8) return `+7 (${a}) ${b}-${c}`;
  return `+7 (${a}) ${b}-${c}-${d}`;
}

function readTheme() {
  return localStorage.getItem(THEME_KEY) === "dark" ? "dark" : "light";
}

function applyTheme(theme: string) {
  document.documentElement.dataset.theme = theme;
  localStorage.setItem(THEME_KEY, theme);
}

function dateShort(iso: string) {
  return new Date(iso).toLocaleDateString("ru-RU", { day: "numeric", month: "short", year: "numeric" }).replace(" г.", "");
}

function dateLong(iso: string) {
  return new Date(iso).toLocaleDateString("ru-RU", { day: "numeric", month: "long", year: "numeric" }).replace(" г.", "");
}

function weekday(iso: string) {
  return new Date(iso).toLocaleDateString("ru-RU", { weekday: "long" });
}

function clock(iso: string) {
  return new Date(iso).toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" });
}

function daysWord(n: number) {
  const n10 = n % 10;
  const n100 = n % 100;
  if (n10 === 1 && n100 !== 11) return "день";
  if (n10 >= 2 && n10 <= 4 && (n100 < 12 || n100 > 14)) return "дня";
  return "дней";
}

function todayLabel() {
  return dateLong(new Date().toISOString());
}

function fileToBase64(file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result || ""));
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

function checkImage(file: File) {
  const ok = !file.type || ["image/png", "image/jpeg", "image/webp"].includes(file.type);
  if (!ok) throw new Error("Нужна картинка png, jpg или webp");
  if (file.size > 20 * 1024 * 1024) throw new Error("Картинка больше 20 МБ, выберите файл поменьше");
}

async function prepareImage(file: File) {
  checkImage(file);
  if (file.size <= 2 * 1024 * 1024) return { name: file.name, data: await fileToBase64(file) };
  const bitmap = await createImageBitmap(file);
  const scale = Math.min(1, 1600 / Math.max(bitmap.width, bitmap.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(bitmap.width * scale));
  canvas.height = Math.max(1, Math.round(bitmap.height * scale));
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("не удалось сжать картинку");
  ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.85));
  if (!blob) throw new Error("не удалось сжать картинку");
  const name = file.name.replace(/\.[^.]+$/, "") + ".jpg";
  return { name, data: await fileToBase64(new File([blob], name, { type: "image/jpeg" })) };
}

export default function App() {
  const [tab, setTab] = useState<Tab>("orders");
  const [settings, setSettings] = useState<Settings>({ name: "DARTS", color: "#2F6FED", address: "" });
  const [base, setBase] = useState("");
  const [orders, setOrders] = useState<Order[]>([]);
  const [matched, setMatched] = useState(0);
  const [counts, setCounts] = useState({ total: 0, inWork: 0, ready: 0, issued: 0 });
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<Order | null>(null);
  const [chatId, setChatId] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [session, setSession] = useState<Staff | null>(null);
  const [booting, setBooting] = useState(true);
  const [assignee, setAssignee] = useState("");
  const [workers, setWorkers] = useState<Worker[]>([]);
  const [theme, setTheme] = useState(readTheme);
  const [unreadTotal, setUnreadTotal] = useState(0);
  const [toast, setToast] = useState("");
  const [conn, setConn] = useState<ConnStatus>({ ok: false, reason: "" });
  const [connReady, setConnReady] = useState(false);
  const [showConn, setShowConn] = useState(false);
  const listReq = useRef({ q: "", status: "", assignee: "", sort: "", dir: "", limit: PAGE, offset: 0 });
  const listGen = useRef(0);
  const unreadSeen = useRef<number | null>(null);

  useEffect(() => {
    document.documentElement.style.setProperty("--accent", settings.color || "#2F6FED");
  }, [settings.color]);

  useEffect(() => { applyTheme(theme); }, [theme]);

  async function load(q: string, status: string, who: string, limit: number, offset: number, silent = false, sort = "", dir = "") {
    const gen = ++listGen.current;
    listReq.current = { q, status, assignee: who, sort, dir, limit, offset };
    if (!silent) setError("");
    try {
      const [list, origin] = await Promise.all([
        api.ListOrdersSorted(q, status, who, sort, dir, limit, offset),
        api.AssetBase(),
      ]);
      if (gen !== listGen.current) return;
      setOrders(list.orders || []);
      setMatched(list.matched || 0);
      setCounts(list.counts || { total: 0, inWork: 0, ready: 0, issued: 0 });
      setBase(origin);
      try {
        setSettings(await api.Settings());
      } catch {
        /* работник не читает настройки мастерской, оформление остаётся прежним */
      }
    } catch (e) {
      if (gen === listGen.current && !silent) setError(textOf(e));
    } finally {
      if (gen === listGen.current) setLoading(false);
    }
  }

  const loadRef = useRef(load);
  loadRef.current = load;

  useEffect(() => {
    let stop = false;
    async function tick() {
      try {
        const st = await api.ConnectionStatus();
        if (stop) return;
        setConn({ ok: !!st.ok, reason: st.reason || "", missingDb: !!st.missingDb });
        setConnReady(true);
        if (st.ok) {
          try {
            setSession(await api.AdminStatus());
            setError("");
          } catch (e) {
            setError(textOf(e));
            setSession({ needsSetup: false, loggedIn: false, role: "", login: "", name: "", id: "" });
          } finally {
            setBooting(false);
          }
        } else {
          setBooting(false);
          setSession({ needsSetup: false, loggedIn: false, role: "", login: "", name: "", id: "" });
        }
      } catch (e) {
        if (stop) return;
        setConn({ ok: false, reason: textOf(e) });
        setConnReady(true);
        setBooting(false);
      }
    }
    void tick();
    const timer = window.setInterval(() => { void tick(); }, 2000);
    return () => { stop = true; window.clearInterval(timer); };
  }, []);

  useEffect(() => {
    if (session?.role !== "admin") {
      setWorkers([]);
      return;
    }
    api.Workers().then((list) => setWorkers(list || [])).catch((e) => setError(textOf(e)));
  }, [session?.role, session?.id]);

  useEffect(() => {
    if (!session?.loggedIn) return;
    const timer = window.setInterval(() => {
      const c = listReq.current;
      void loadRef.current(c.q, c.status, c.assignee, c.limit, c.offset, true, c.sort, c.dir);
      void api.ListChats("", session.role === "admin" ? "" : session.id, 50, 0).then((res) => {
        const total = ((res.orders || []) as Order[]).reduce((sum, o) => sum + (o.unread || 0), 0);
        setUnreadTotal(total);
        if (unreadSeen.current !== null && total > unreadSeen.current) {
          const added = total - unreadSeen.current;
          setToast(added === 1 ? "Новое сообщение от клиента" : `Новых сообщений: ${added}`);
          if (typeof Notification !== "undefined" && Notification.permission === "granted") {
            new Notification("DARTS", { body: "Новое сообщение в чате" });
          }
        }
        unreadSeen.current = total;
      }).catch(() => {});
    }, LIST_POLL_MS);
    return () => window.clearInterval(timer);
  }, [session?.loggedIn, session?.role, session?.id]);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(""), 4000);
    return () => window.clearTimeout(timer);
  }, [toast]);

  useEffect(() => {
    if (!session?.loggedIn) return;
    if (typeof Notification !== "undefined" && Notification.permission === "default") {
      void Notification.requestPermission();
    }
    function onKey(e: KeyboardEvent) {
      const target = e.target as HTMLElement | null;
      const typing = target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.tagName === "SELECT" || target.isContentEditable);
      if ((e.key === "/" && !typing) || ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k")) {
        e.preventDefault();
        setTab("orders");
        setSelected(null);
        window.setTimeout(() => document.querySelector<HTMLInputElement>(".search")?.focus(), 0);
      }
      if (!typing && (e.key === "n" || e.key === "N" || e.key === "т" || e.key === "Т")) {
        e.preventDefault();
        go("new");
      }
      if (e.key === "Escape") {
        setSelected(null);
        document.querySelectorAll(".filters.open").forEach((el) => el.classList.remove("open"));
      }
      if (!typing && e.key >= "1" && e.key <= "5") {
        const tabs: Tab[] = ["orders", "chat", "new", "settings"];
        const next = tabs[Number(e.key) - 1];
        if (next === "settings" && session?.role !== "admin") return;
        if (next) go(next);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [session?.loggedIn, session?.role]);

  function go(next: Tab) {
    setTab(next);
    setSelected(null);
    setError("");
  }

  function openChat(order: Order) {
    setChatId(order.id);
    setSelected(null);
    setTab("chat");
  }

  const banner = !conn.ok && connReady ? (
    <DbBanner
      reason={conn.reason}
      onRetry={async () => { setConn(await api.RetryConnection()); }}
      onSettings={() => setShowConn(true)}
      onCreate={conn.missingDb ? async () => { setConn(await api.CreateDatabase()); } : undefined}
    />
  ) : null;
  const settingsPane = showConn ? <ConnForm onClose={() => setShowConn(false)} onSaved={(st) => { setConn(st); if (st.ok) setShowConn(false); }} /> : null;

  if (!connReady || ((booting || !session) && conn.ok)) {
    return <div className="shell-offline">{banner}{settingsPane}<p className="empty">Загрузка…</p></div>;
  }
  if (!conn.ok) {
    return (
      <div className="shell-offline">
        {banner}
        {settingsPane}
        <div className="gate">
          <div className="card stack">
            <h1>База данных не подключена</h1>
            <p className="lead">Окно уже открыто. Проверьте PostgreSQL или настройки подключения. Повтор будет сам, примерно раз в 10 секунд.</p>
          </div>
        </div>
      </div>
    );
  }
  if (!session || !session.loggedIn) {
    return <div className="shell-offline">{banner}{settingsPane}<Gate session={session || { needsSetup: false, loggedIn: false, role: "", login: "", name: "", id: "" }} notice={error} onIn={setSession} onSettings={() => setShowConn(true)} /></div>;
  }

  const isAdmin = session.role === "admin";

  return (
    <>
    {banner}
    {settingsPane}
    <Shell
      tab={tab}
      settings={settings}
      base={base}
      crumbs={crumbs(tab, selected)}
      role={session.role}
      userLabel={session.name || session.login || "Сотрудник"}
      unread={unreadTotal}
      theme={theme}
      onTheme={setTheme}
      onLogout={async () => {
        await api.AdminLogout();
        setSession({ ...session, loggedIn: false, role: "", login: "", name: "", id: "" });
        setTab("orders");
        setSelected(null);
      }}
      onTab={go}
    >
      {error && <p className="error">{error}</p>}
      {toast && <p className="toast">{toast}</p>}
      {tab === "orders" && !selected && (
        <Orders
          loading={loading}
          orders={orders}
          matched={matched}
          counts={counts}
          query={query}
          onQuery={setQuery}
          assignee={assignee}
          workers={workers}
          admin={isAdmin}
          selfId={session.id}
          onAssignee={(id) => { setAssignee(id); }}
          onLoad={(status, limit, offset, sort, dir) => { void load(query, status, assignee, limit, offset, false, sort, dir); }}
          onOpen={setSelected}
          onCreate={() => go("new")}
        />
      )}
      {tab === "orders" && selected && (
        <Card
          order={selected}
          base={base}
          address={settings.address}
          onBack={() => setSelected(null)}
          onChange={(order) => {
            setSelected(order);
            const c = listReq.current;
            void load(c.q, c.status, c.assignee, c.limit, c.offset, false, c.sort, c.dir);
          }}
          onChat={() => openChat(selected)}
          onError={setError}
          admin={isAdmin}
          workers={workers}
          selfId={session.id}
        />
      )}
      {tab === "new" && <Create admin={isAdmin} workers={workers} selfId={session.id} onBack={() => go("orders")} onCreated={(order) => { setSelected(order); setTab("orders"); const c = listReq.current; void load(c.q, c.status, c.assignee, c.limit, c.offset, false, c.sort, c.dir); }} onError={setError} />}
      {tab === "chat" && <div className="chat-page">
        <ChatDesk selectedId={chatId} onSelect={setChatId} onError={setError} />
        <SupportDesk onError={setError} />
      </div>}
      {tab === "settings" && isAdmin && <SettingsScreen settings={settings} base={base} workers={workers} theme={theme} onTheme={setTheme} onWorkers={setWorkers} onSaved={setSettings} onError={(msg) => { setError(msg); setToast(msg); }} onLogout={async () => { await api.AdminLogout(); setSession({ ...session, loggedIn: false, role: "", login: "", name: "", id: "" }); }} />}
    </Shell>
    </>
  );
}

function crumbs(tab: Tab, selected: Order | null) {
  const name = tab === "chat" ? "Чат с клиентом" : tab === "new" ? "Добавление заказа" : tab === "settings" ? "Настройки" : "Заказы";
  return selected ? ["Заказы", `#${selected.number}`] : [name];
}

function Shell(props: {
  tab: Tab;
  settings: Settings;
  base: string;
  crumbs: string[];
  role: string;
  userLabel: string;
  unread: number;
  theme: string;
  onTheme: (theme: string) => void;
  onLogout: () => Promise<void>;
  onTab: (tab: Tab) => void;
  children: ReactNode;
}) {
  const items: { id: Tab; label: string; icon: ReactNode }[] = [
    { id: "orders", label: "Заказы", icon: <Clipboard /> },
    { id: "chat", label: "Чат с клиентом", icon: <ChatIcon /> },
    { id: "new", label: "Добавление заказа", icon: <Plus /> },
    { id: "settings", label: "Настройки", icon: <Gear /> },
  ];
  const nav = props.role === "admin" ? items : items.filter((item) => item.id !== "settings");
  return (
    <div className="app">
      <aside className="side">
        <div className="brand">
          <div className="mark">
            {props.settings.logoUrl ? <img src={props.base + props.settings.logoUrl} alt="" /> : <Box />}
          </div>
          <div>
            <strong>{props.settings.name || "DARTS"}</strong>
            <small>Сервисный центр</small>
          </div>
        </div>
        <div className="nav-label">РАБОЧЕЕ ПРОСТРАНСТВО</div>
        <nav className="nav">
          {nav.map((item) => (
            <button key={item.id} className={props.tab === item.id ? "active" : ""} onClick={() => props.onTab(item.id)}>
              {item.icon}
              {item.label}
              {item.id === "chat" && props.unread > 0 && <em className="nav-badge">{props.unread}</em>}
              {props.tab === item.id && <span className="chev">›</span>}
            </button>
          ))}
        </nav>
        <div className="who">
          <div className="who-mark"><Users /></div>
          <div>
            <strong>{props.userLabel}</strong>
            <small>{props.role === "admin" ? "Администратор" : "Работник"}</small>
          </div>
        </div>
      </aside>
      <section className="workspace">
        <header className="top">
          <div className="crumbs">
            <span>Рабочее пространство</span>
            {props.crumbs.map((part) => (
              <span key={part}>› <b>{part}</b></span>
            ))}
          </div>
          <div className="today">
            <span>{props.userLabel}</span>
            <Calendar /> {todayLabel()}
            <button className="btn ghost" type="button" onClick={() => props.onTheme(props.theme === "dark" ? "light" : "dark")}>{props.theme === "dark" ? "Светлая" : "Тёмная"}</button>
            <button className="btn ghost" type="button" onClick={() => { void props.onLogout(); }}>Выйти</button>
          </div>
        </header>
        <div className="content">{props.children}</div>
      </section>
    </div>
  );
}

function Orders(props: {
  loading: boolean;
  orders: Order[];
  matched: number;
  counts: { total: number; inWork: number; ready: number; issued: number };
  query: string;
  assignee: string;
  workers: Worker[];
  admin: boolean;
  selfId: string;
  onAssignee: (id: string) => void;
  onQuery: (q: string) => void;
  onLoad: (status: string, limit: number, offset: number, sort: string, dir: string) => void;
  onOpen: (o: Order) => void;
  onCreate: () => void;
}) {
  const [view, setView] = useState<"all" | "history">("all");
  const [status, setStatus] = useState("");
  const [filters, setFilters] = useState(false);
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState("date");
  const [dir, setDir] = useState("desc");
  const [pageSizePref, setPageSizePref] = useState(() => Number(localStorage.getItem(PAGE_KEY)) === 50 ? 50 : 20);
  const pageSize = view === "history" ? HISTORY_PAGE : pageSizePref;
  const filtered = props.orders;
  const pages = Math.max(1, Math.ceil(props.matched / pageSize));
  const slice = filtered;
  const shownFrom = filtered.length === 0 ? 0 : (page - 1) * pageSize + 1;
  const shownTo = (page - 1) * pageSize + filtered.length;
  const filterBox = useRef<HTMLDivElement>(null);

  useEffect(() => {
    props.onLoad(status, pageSize, (page - 1) * pageSize, sort, dir);
  }, [props.query, props.assignee, status, page, view, sort, dir, pageSize]);

  useEffect(() => {
    if (!props.loading && props.orders.length === 0 && page > 1) setPage(1);
  }, [props.loading, props.orders.length, page]);

  useEffect(() => {
    function close(e: MouseEvent) {
      if (filterBox.current && !filterBox.current.contains(e.target as Node)) setFilters(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setFilters(false);
    }
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", onKey);
    };
  }, []);

  function toggleSort(next: string) {
    setPage(1);
    if (sort === next) setDir((v) => v === "asc" ? "desc" : "asc");
    else {
      setSort(next);
      setDir(next === "date" ? "desc" : "asc");
    }
  }

  const groups = useMemo(() => {
    const map = new Map<string, Order[]>();
    for (const order of filtered) {
      const key = new Date(order.createdAt).toDateString();
      map.set(key, [...(map.get(key) || []), order]);
    }
    return [...map.entries()];
  }, [filtered]);

  return (
    <>
      <div className="page-head">
        <div>
          <h1>{view === "history" ? "История заказов" : "Заказы"}</h1>
          <p className="lead">
            {view === "history" ? "Заказы сервисного центра по дням приёмки." : "Отслеживайте приёмку, ремонт и выдачу устройств."}
          </p>
        </div>
        <button className="btn" onClick={props.onCreate}><Plus /> Добавить заказ</button>
      </div>
      <div className="stats">
        <Stat tone="#e8f1ff" color="#2f6fed" icon={<Clipboard />} label="Всего заказов" value={props.counts.total} />
        <Stat tone="#fff6d8" color="#b54708" icon={<Clock />} label="В работе" value={props.counts.inWork} />
        <Stat tone="#e0f2fe" color="#0369a1" icon={<Check />} label="Готово" value={props.counts.ready} />
        <Stat tone="#dcfae6" color="#067647" icon={<Check />} label="Выдано" value={props.counts.issued} />
      </div>
      <div className="toolbar">
        <div className="tabs">
          <button className={view === "all" ? "on" : ""} onClick={() => { setPage(1); setView("all"); setFilters(false); }}>Все заказы <em>{props.counts.total}</em></button>
          <button className={view === "history" ? "on" : ""} onClick={() => { setPage(1); setView("history"); setFilters(false); }}>История по дням</button>
        </div>
        <input className="search" placeholder="Поиск по заказам" value={props.query} onChange={(e) => { setPage(1); props.onQuery(e.target.value); }} />
        {props.admin && (
          <select className="search" style={{ flex: "0 0 200px" }} value={props.assignee} onChange={(e) => { setPage(1); props.onAssignee(e.target.value); }}>
            <option value="">Все сотрудники</option>
            <option value={props.selfId}>Администратор</option>
            {props.workers.map((w) => <option key={w.id} value={w.id}>{w.name || w.login}</option>)}
          </select>
        )}
        <select className="search page-size" value={pageSizePref} onChange={(e) => { const n = Number(e.target.value) === 50 ? 50 : 20; setPageSizePref(n); localStorage.setItem(PAGE_KEY, String(n)); setPage(1); }}>
          <option value={20}>20 строк</option>
          <option value={50}>50 строк</option>
        </select>
        <div className={filters ? "filters open" : "filters"} ref={filterBox}>
          <button className="btn ghost" onClick={() => setFilters((v) => !v)}>Фильтры{status ? `: ${status}` : ""}</button>
          {filters && (
            <div className="menu">
              <button className={status === "" ? "on" : ""} onClick={() => { setPage(1); setStatus(""); setFilters(false); }}>Все статусы</button>
              {STATUSES.map((item) => (
                <button key={item} className={status === item ? "on" : ""} onClick={() => { setPage(1); setStatus(item); setFilters(false); }}>{item}</button>
              ))}
            </div>
          )}
        </div>
      </div>
      <div className="table-wrap">
        {props.loading ? <p className="empty">Загружаю заказы…</p> : filtered.length === 0 ? <p className="empty">Заказов пока нет</p> : view === "all" ? (
          <table>
            <thead>
              <tr>
                <th onClick={() => toggleSort("number")}><button className="th-sort">№ заказа{sort === "number" ? (dir === "asc" ? " ↑" : " ↓") : ""}</button></th>
                <th onClick={() => toggleSort("client")}><button className="th-sort">Клиент{sort === "client" ? (dir === "asc" ? " ↑" : " ↓") : ""}</button></th>
                <th onClick={() => toggleSort("model")}><button className="th-sort">Устройство{sort === "model" ? (dir === "asc" ? " ↑" : " ↓") : ""}</button></th>
                <th onClick={() => toggleSort("date")}><button className="th-sort">Дата приёмки{sort === "date" ? (dir === "asc" ? " ↑" : " ↓") : ""}</button></th>
                <th onClick={() => toggleSort("status")}><button className="th-sort">Статус{sort === "status" ? (dir === "asc" ? " ↑" : " ↓") : ""}</button></th>
                <th onClick={() => toggleSort("total")}><button className="th-sort">Сумма{sort === "total" ? (dir === "asc" ? " ↑" : " ↓") : ""}</button></th>
                <th />
              </tr>
            </thead>
            <tbody>
              {slice.map((o) => <OrderRow key={o.id} order={o} when={dateShort(o.createdAt)} onOpen={props.onOpen} />)}
            </tbody>
          </table>
        ) : (
          <table>
            <thead>
              <tr>
                <th>№ заказа</th><th>Клиент</th><th>Устройство</th><th>Время приёмки</th><th>Статус</th><th>Сумма</th><th />
              </tr>
            </thead>
            <tbody>
              {groups.map(([key, list]) => (
                <Fragment key={key}>
                  <tr className="day-row"><td colSpan={7}>{dateLong(list[0].createdAt)}, {weekday(list[0].createdAt)} · {list.length}</td></tr>
                  {list.map((o) => <OrderRow key={o.id} order={o} when={clock(o.createdAt)} onOpen={props.onOpen} />)}
                </Fragment>
              ))}
            </tbody>
          </table>
        )}
        {filtered.length > 0 && (
          <div className="pager">
            <span>
              {view === "history"
                ? `${filtered.length} на этой странице · ${groups.length} ${daysWord(groups.length)} · всего ${props.matched}`
                : `Показано ${shownFrom}–${shownTo} из ${props.matched} заказов`}
            </span>
            <div className="pages">
              {pageWindow(page, pages).map((n) => (
                <button key={n} className={page === n ? "on" : ""} onClick={() => setPage(n)}>{n}</button>
              ))}
            </div>
          </div>
        )}
      </div>
    </>
  );
}

function pageWindow(page: number, pages: number) {
  const end = Math.min(pages, Math.max(page + 3, 7));
  const start = Math.max(1, end - 6);
  return Array.from({ length: end - start + 1 }, (_, i) => start + i);
}

function OrderRow(props: { order: Order; when: string; onOpen: (o: Order) => void }) {
  return (
    <tr onClick={() => props.onOpen(props.order)}>
      <td className="num">#{props.order.number}</td>
      <td>{props.order.clientName}{props.order.assigneeName ? <small style={{ display: "block", color: "#667085" }}>{props.order.assigneeName}</small> : null}</td>
      <td>{props.order.model}</td>
      <td>{props.when}</td>
      <td><span className={`pill ${statusClass(props.order.status)}`}>{props.order.status}</span></td>
      <td>{money(props.order.total)}</td>
      <td className="chevron">›</td>
    </tr>
  );
}

function Stat(props: { tone: string; color: string; icon: ReactNode; label: string; value: number }) {
  return (
    <div className="stat">
      <div className="stat-ico" style={{ background: props.tone, color: props.color }}>{props.icon}</div>
      <div><span>{props.label}</span><strong>{props.value}</strong></div>
    </div>
  );
}

function Create(props: { admin: boolean; workers: Worker[]; selfId: string; onBack: () => void; onCreated: (o: Order) => void; onError: (s: string) => void }) {
  const [form, setForm] = useState({ clientName: "", phone: "", model: "", serialNumber: "", kit: KITS[0], fault: "", diagnosisAmount: "900", repairAmount: "0" });
  const [assignedTo, setAssignedTo] = useState(props.selfId);
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState("");
  const [busy, setBusy] = useState(false);
  const [bad, setBad] = useState<Record<string, boolean>>({});
  const total = Number(form.diagnosisAmount || 0) + Number(form.repairAmount || 0);

  function set<K extends keyof typeof form>(key: K, value: (typeof form)[K]) {
    setForm({ ...form, [key]: value });
    setBad((prev) => ({ ...prev, [key]: false }));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const next: Record<string, boolean> = {};
    if (!form.clientName.trim()) next.clientName = true;
    if (form.phone.replace(/\D/g, "").length < 10) next.phone = true;
    if (!form.model.trim()) next.model = true;
    if (!form.fault.trim()) next.fault = true;
    try { parseAmount(form.diagnosisAmount); } catch { next.diagnosisAmount = true; }
    try { parseAmount(form.repairAmount); } catch { next.repairAmount = true; }
    setBad(next);
    if (Object.keys(next).length) {
      props.onError("Заполните обязательные поля");
      return;
    }
    setBusy(true);
    props.onError("");
    try {
      let filename = "";
      let content = "";
      if (file) {
        const prepared = await prepareImage(file);
        filename = prepared.name;
        content = prepared.data;
      }
      const order = await api.CreateOrder({
        clientName: form.clientName,
        phone: form.phone,
        model: form.model,
        serialNumber: form.serialNumber,
        kit: form.kit,
        fault: form.fault,
        diagnosisAmount: parseAmount(form.diagnosisAmount),
        repairAmount: parseAmount(form.repairAmount),
        assignedTo: props.admin ? assignedTo : "",
      }, filename, content);
      props.onCreated(order);
    } catch (err) {
      props.onError(textOf(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="page-head">
        <div>
          <h1>Добавление заказа</h1>
          <p className="lead">Заполните данные клиента и устройства, которое принимаете в ремонт.</p>
        </div>
        <button className="link" onClick={props.onBack}>← К списку заказов</button>
      </div>
      <form className="grid-2" onSubmit={submit} noValidate>
        <div className="stack">
          <section className="card">
            <div className="card-title"><Users /> <h2>Данные клиента</h2></div>
            <div className="fields">
              <label className={bad.clientName ? "field invalid" : "field"}><span className="field-label">Имя клиента <span className="req">*</span></span><input value={form.clientName} onChange={(e) => set("clientName", e.target.value)} /></label>
              <label className={bad.phone ? "field invalid" : "field"}><span className="field-label">Телефон <span className="req">*</span></span><input value={form.phone} placeholder="+7 (900) 123-45-67" onChange={(e) => set("phone", maskPhone(e.target.value))} /></label>
            </div>
          </section>
          <section className="card">
            <div className="card-title"><Phone /> <h2>Устройство</h2></div>
            <div className="fields three">
              <label className={bad.model ? "field invalid" : "field"}><span className="field-label">Модель <span className="req">*</span></span><input value={form.model} onChange={(e) => set("model", e.target.value)} /></label>
              <label className="field">Серийный номер<input value={form.serialNumber} onChange={(e) => set("serialNumber", e.target.value)} /></label>
              <label className="field">Комплектность
                <select value={form.kit} onChange={(e) => set("kit", e.target.value)}>{KITS.map((k) => <option key={k}>{k}</option>)}</select>
              </label>
            </div>
            <label className="drop">
              Фото устройства, необязательно
              <input type="file" accept="image/png,image/jpeg,image/webp" onChange={(e) => {
                const next = e.target.files?.[0] || null;
                setFile(next);
                setPreview(next ? URL.createObjectURL(next) : "");
              }} />
            </label>
            {file && (
              <div className="preview">
                {preview && <img src={preview} alt="" />}
                <span>{file.name}</span>
              </div>
            )}
          </section>
          <section className="card">
            <div className="card-title"><Clipboard /> <h2>Диагностика и ремонт</h2></div>
            <label className={bad.fault ? "field invalid" : "field"}><span className="field-label">Неисправность <span className="req">*</span></span>
              <textarea rows={4} value={form.fault} onChange={(e) => set("fault", e.target.value)} />
            </label>
          </section>
        </div>
        <div className="stack">
          <section className="card">
            <h2>Предварительная оценка</h2>
            <label className={bad.diagnosisAmount ? "field invalid" : "field"}><span className="field-label">Диагностика</span><input inputMode="numeric" value={form.diagnosisAmount} onChange={(e) => set("diagnosisAmount", e.target.value)} /></label>
            <label className={bad.repairAmount ? "field invalid" : "field"}><span className="field-label">Ремонт (оценка)</span><input inputMode="numeric" value={form.repairAmount} onChange={(e) => set("repairAmount", e.target.value)} /></label>
            <div className="estimate total"><span>Ориентир</span><strong>{money(Number.isFinite(total) ? total : 0)}</strong></div>
            {props.admin && (
              <label className="field">Назначить
                <select value={assignedTo} onChange={(e) => setAssignedTo(e.target.value)}>
                  <option value={props.selfId}>Администратор</option>
                  {props.workers.map((w) => <option key={w.id} value={w.id}>{w.name || w.login}</option>)}
                </select>
              </label>
            )}
            <button className="btn" style={{ width: "100%", justifyContent: "center" }} disabled={busy}>{busy ? "Сохраняю…" : "+ Создать заказ"}</button>
          </section>
          <section className="card note">
            <h2>Статус после создания</h2>
            <p>Заказ появится в списке со статусом «Принят». Стоимость уточняется после диагностики.</p>
          </section>
        </div>
      </form>
    </>
  );
}

function Card(props: {
  order: Order;
  base: string;
  address: string;
  onBack: () => void;
  onChange: (o: Order) => void;
  onChat: () => void;
  onError: (s: string) => void;
  admin: boolean;
  workers: Worker[];
  selfId: string;
}) {
  const [diag, setDiag] = useState(String(props.order.diagnosisAmount));
  const [repair, setRepair] = useState(String(props.order.repairAmount));
  const [large, setLarge] = useState("");
  const [undoLeft, setUndoLeft] = useState(0);
  const locked = props.order.status !== "Принят" && props.order.status !== "Диагностика";
  const amountsSame = diag.trim() === String(props.order.diagnosisAmount) && repair.trim() === String(props.order.repairAmount);
  const dirty = !locked && !amountsSame;
  const saveDisabled = locked || (props.order.priceConfirmed && amountsSame);
  const photos = props.order.photos?.length ? props.order.photos : (props.order.photoUrl ? [{ id: "", url: props.order.photoUrl }] : []);

  useEffect(() => {
    setDiag(String(props.order.diagnosisAmount));
    setRepair(String(props.order.repairAmount));
  }, [props.order.id, props.order.diagnosisAmount, props.order.repairAmount]);

  useEffect(() => {
    const timer = window.setInterval(async () => {
      try {
        const fresh = await api.GetOrder(props.order.id) as Order;
        if (fresh.priceConfirmed !== props.order.priceConfirmed || fresh.status !== props.order.status || fresh.photoUrl !== props.order.photoUrl || fresh.canUndo !== props.order.canUndo) {
          props.onChange(fresh);
        }
      } catch {
        /* карточка остаётся, ошибку сети покажет следующее действие */
      }
    }, 3000);
    return () => window.clearInterval(timer);
  }, [props.order.id, props.order.priceConfirmed, props.order.status, props.order.photoUrl, props.order.canUndo]);

  useEffect(() => {
    if (!props.order.canUndo) {
      setUndoLeft(0);
      return;
    }
    setUndoLeft(10);
    const started = Date.now();
    const timer = window.setInterval(() => {
      const left = Math.max(0, 10 - Math.floor((Date.now() - started) / 1000));
      setUndoLeft(left);
      if (left === 0) window.clearInterval(timer);
    }, 250);
    return () => window.clearInterval(timer);
  }, [props.order.id, props.order.status, props.order.canUndo]);

  useEffect(() => {
    if (!dirty) return;
    const timer = window.setTimeout(() => { void savePrice(true); }, 900);
    return () => window.clearTimeout(timer);
  }, [diag, repair, dirty, props.order.id]);

  useEffect(() => {
    function warn(e: BeforeUnloadEvent) {
      if (!dirty) return;
      e.preventDefault();
      e.returnValue = "";
    }
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  async function run(action: () => Promise<Order>) {
    props.onError("");
    try {
      props.onChange(await action());
    } catch (e) {
      props.onError(textOf(e));
    }
  }

  async function savePrice(silent = false) {
    if (!silent) props.onError("");
    let diagnosis: number;
    let repairAmount: number;
    try {
      diagnosis = parseAmount(diag);
      repairAmount = parseAmount(repair);
    } catch (e) {
      if (!silent) props.onError(textOf(e));
      return;
    }
    const changed = diagnosis !== props.order.diagnosisAmount || repairAmount !== props.order.repairAmount;
    if (!changed) return;
    if (props.order.priceConfirmed && changed && !silent) {
      const ok = window.confirm("Сумма изменилась. Клиент подтверждал другую цену, подтверждение будет сброшено. Сохранить?");
      if (!ok) return;
    }
    if (props.order.priceConfirmed && changed && silent) return;
    await run(() => api.SetPrice(props.order.id, diagnosis, repairAmount));
  }

  function leave() {
    if (dirty && !window.confirm("Сумма ещё не сохранена. Уйти со страницы?")) return;
    props.onBack();
  }

  function changeStatus(st: string) {
    if (props.order.status === st) return;
    const from = FLOW.indexOf(props.order.status);
    const to = FLOW.indexOf(st);
    if (st !== "Отменён" && from >= 0 && to >= 0 && to < from) {
      props.onError("Назад можно только кнопкой «Отменить» сразу после смены статуса");
      return;
    }
    if (!window.confirm(`Поставить статус «${st}»?`)) return;
    void run(() => api.SetStatus(props.order.id, st));
  }

  return (
    <>
      <div className="page-head">
        <div className="order-title">
          <h1>#{props.order.number}</h1>
          <strong>{props.order.clientName}</strong>
          <em>{props.order.model}</em>
          {props.order.assigneeName && <em>{props.order.assigneeName}</em>}
        </div>
        <button className="btn ghost" type="button" onClick={() => window.print()}>Печать квитанции</button>
      </div>
      {props.admin && (
        <form key={props.order.assignedTo || props.order.id} className="row no-print" style={{ margin: "8px 0 12px" }} onSubmit={async (e) => {
          e.preventDefault();
          const data = new FormData(e.currentTarget);
          const userId = String(data.get("userId") || "");
          if (!userId) return;
          await run(() => api.AssignOrder(props.order.id, userId));
        }}>
          <select className="search" name="userId" defaultValue={props.order.assignedTo || props.selfId}>
            <option value={props.selfId}>Администратор</option>
            {props.workers.map((w) => <option key={w.id} value={w.id}>{w.name || w.login}</option>)}
          </select>
          <button className="btn ghost">Переназначить</button>
        </form>
      )}
      <button className="link no-print" onClick={leave}>← К списку заказов</button>
      <div className="steps no-print">
        {FLOW.map((st) => (
          <button key={st} className={props.order.status === st ? "on" : ""} onClick={() => changeStatus(st)}>{st}</button>
        ))}
        <button className={props.order.status === "Отменён" ? "on" : "cancel"} onClick={() => changeStatus("Отменён")}>Отменён</button>
        {props.order.canUndo && undoLeft > 0 && (
          <button className="btn ghost" onClick={() => run(() => UndoStatus(props.order.id) as Promise<Order>)}>Отменить · {undoLeft} с</button>
        )}
      </div>
      <div className="print-receipt">
        <h2>Квитанция #{props.order.number}</h2>
        <p>{props.order.clientName} · {prettyPhone(props.order.phone)}</p>
        <p>{props.order.model} · {props.order.fault}</p>
        <p>Статус: {props.order.status}</p>
        <p>Ориентир: {money(props.order.total)}</p>
        {props.address && <p>Забрать: {props.address}</p>}
      </div>
      <div className="grid-2">
        <section className="card">
          <h2>Фото устройства</h2>
          {photos.length === 0 ? <p className="empty">Снимков пока нет</p> : (
            <div className="photo-grid">
              {photos.map((photo) => (
                <button key={photo.id || photo.url} type="button" className="photo-btn" onClick={() => setLarge(props.base + photo.url)}>
                  <img className="photo wide" src={props.base + photo.url} alt="Устройство" />
                </button>
              ))}
            </div>
          )}
          <div className="row no-print">
            <label className="btn ghost">{photos.length ? "Добавить фото" : "Загрузить фото"}
              <input hidden type="file" accept="image/png,image/jpeg,image/webp" onChange={async (e) => {
                const file = e.target.files?.[0];
                if (!file) return;
                try {
                  const prepared = await prepareImage(file);
                  props.onChange(await api.UploadOrderPhoto(props.order.id, prepared.name, prepared.data));
                } catch (err) {
                  props.onError(textOf(err));
                }
              }} />
            </label>
            {photos.filter((p) => p.id).map((photo) => (
              <button key={photo.id} className="btn ghost" type="button" onClick={async () => {
                try { props.onChange(await api.DeleteOrderPhoto(props.order.id, photo.id)); }
                catch (err) { props.onError(textOf(err)); }
              }}>Убрать фото</button>
            ))}
          </div>
          <table className="meta">
            <tbody>
              <tr><td>Телефон</td><td>{prettyPhone(props.order.phone)}</td></tr>
              <tr><td>Модель</td><td>{props.order.model}</td></tr>
              <tr><td>Серийный номер</td><td>{props.order.serialNumber || "—"}</td></tr>
              <tr><td>Комплект</td><td>{props.order.kit || "—"}</td></tr>
              <tr><td>Неисправность</td><td>{props.order.fault || "—"}</td></tr>
            </tbody>
          </table>
        </section>
        <section className="card">
          <h2>Цена</h2>
          <label className="field"><span className="field-label">Диагностика</span><input inputMode="numeric" value={diag} disabled={locked} onChange={(e) => setDiag(e.target.value)} /></label>
          <label className="field"><span className="field-label">Ремонт (оценка)</span><input inputMode="numeric" value={repair} disabled={locked} onChange={(e) => setRepair(e.target.value)} /></label>
          <div className="estimate total"><span>Ориентир</span><strong>{money(Number(diag || 0) + Number(repair || 0))}</strong></div>
          <p className={props.order.priceConfirmed ? "ok" : "hint"}>
            {props.order.priceConfirmed ? "Цена подтверждена" : "Клиент ещё не подтвердил цену"}
          </p>
          {dirty && <p className="hint">Сумма сохраняется сама. Если цена уже подтверждена, нажмите «Сохранить сумму».</p>}
          <div className="row no-print">
            <button className="btn ghost" disabled={saveDisabled} onClick={() => { void savePrice(); }}>Сохранить сумму</button>
            {(props.order.status === "Диагностика" || props.order.status === "В ремонте") && !props.order.priceConfirmed && (
              <button className="btn ghost" onClick={() => run(() => api.ConfirmInPerson(props.order.id))}>Подтвердил на месте</button>
            )}
          </div>
          <button className="btn no-print" style={{ width: "100%", justifyContent: "center", marginTop: 12 }} onClick={props.onChat}>Написать клиенту</button>
          {props.address && <p>Забрать: {props.address}</p>}
        </section>
      </div>
      {large && (
        <div className="lightbox" onClick={() => setLarge("")}>
          <img src={large} alt="Устройство" />
        </div>
      )}
    </>
  );
}

function ChatDesk(props: { selectedId: string; onSelect: (id: string) => void; onError: (s: string) => void }) {
  const [dialogs, setDialogs] = useState<Order[]>([]);
  const [matched, setMatched] = useState(0);
  const [pinned, setPinned] = useState<Order | null>(null);
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const [find, setFind] = useState("");
  const [needle, setNeedle] = useState("");
  const [ready, setReady] = useState(false);
  const [templates] = useState<string[]>(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(TEMPLATES_KEY) || "null");
      return Array.isArray(saved) && saved.length ? saved : DEFAULT_TEMPLATES;
    } catch {
      return DEFAULT_TEMPLATES;
    }
  });
  const dialogsRef = useRef<Order[]>([]);
  const chatGen = useRef(0);
  const needleRef = useRef("");
  needleRef.current = needle;
  const id = props.selectedId || dialogs[0]?.id || "";
  const order = dialogs.find((o) => o.id === id) || (pinned?.id === id ? pinned : undefined);

  useEffect(() => {
    const timer = window.setTimeout(() => setNeedle(find.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [find]);

  function remember(list: Order[]) {
    dialogsRef.current = list;
    setDialogs(list);
  }

  useEffect(() => {
    let stop = false;
    dialogsRef.current = [];
    async function refresh(have: number) {
      const gen = ++chatGen.current;
      const count = Math.max(have, CHAT_PAGE);
      try {
        const jobs = [];
        for (let offset = 0; offset < count; offset += CHAT_FETCH) {
          jobs.push(api.ListChats(needle, "", Math.min(CHAT_FETCH, count - offset), offset));
        }
        const results = await Promise.all(jobs);
        if (stop || gen !== chatGen.current) return;
        const seen = new Set<string>();
        const merged: Order[] = [];
        let total = 0;
        for (const res of results) {
          total = res.matched || 0;
          for (const order of (res.orders || []) as Order[]) {
            if (seen.has(order.id)) continue;
            seen.add(order.id);
            merged.push(order);
          }
        }
        remember(merged);
        setMatched(total);
      } catch (e) {
        if (stop || gen !== chatGen.current) return;
        throw e;
      }
    }
    refresh(CHAT_PAGE).catch((e) => { if (!stop) props.onError(textOf(e)); }).finally(() => { if (!stop) setReady(true); });
    const timer = window.setInterval(() => {
      refresh(Math.max(dialogsRef.current.length, CHAT_PAGE)).catch(() => {});
    }, CHAT_POLL_MS);
    return () => {
      stop = true;
      chatGen.current += 1;
      window.clearInterval(timer);
    };
  }, [needle]);

  useEffect(() => {
    if (!props.selectedId && dialogs[0]) props.onSelect(dialogs[0].id);
  }, [dialogs, props.selectedId]);

  useEffect(() => {
    if (!id || dialogs.some((o) => o.id === id)) {
      setPinned(null);
      return;
    }
    api.GetOrder(id).then((o) => setPinned(o as Order)).catch(() => {});
  }, [id, dialogs]);

  useEffect(() => {
    if (!id) return;
    let stop = false;
    let gen = 0;
    const tick = () => {
      const mine = ++gen;
      return api.Messages(id).then((list) => {
        if (!stop && mine === gen) setMessages(list || []);
      });
    };
    tick().catch((e) => { if (!stop) props.onError(textOf(e)); });
    void api.MarkChatRead(id).catch(() => {});
    const timer = window.setInterval(() => { tick().catch(() => {}); }, CHAT_POLL_MS);
    return () => { stop = true; window.clearInterval(timer); };
  }, [id]);

  async function more() {
    const q = needleRef.current;
    const offset = dialogsRef.current.length;
    const res = await api.ListChats(q, "", CHAT_PAGE, offset);
    if (q !== needleRef.current) return;
    chatGen.current += 1;
    const seen = new Set(dialogsRef.current.map((o) => o.id));
    const extra = ((res.orders || []) as Order[]).filter((o) => !seen.has(o.id));
    remember([...dialogsRef.current, ...extra]);
    setMatched(res.matched || 0);
  }

  return (
    <>
      <div className="page-head">
        <div>
          <h1>Чат с клиентом</h1>
          <p className="lead">Переписка с клиентами о диагностике и ремонте.</p>
        </div>
      </div>
      {!ready ? <p className="empty">Загружаю диалоги…</p> : dialogs.length === 0 && !order ? <p className="empty">Заказов пока нет</p> : (
        <div className="chat-desk">
          <section className="card dialogs">
            <div className="card-title"><h2>Диалоги</h2> <span className="pill st-new">{matched}</span></div>
            <input className="search" placeholder="Поиск по диалогам" value={find} onChange={(e) => setFind(e.target.value)} />
            <div className="dialog-list">
              {pinned && !dialogs.some((o) => o.id === pinned.id) && (
                <button className={pinned.id === id ? "dialog on" : "dialog"} onClick={() => props.onSelect(pinned.id)}>
                  <strong>{pinned.clientName}</strong>
                  <small>#{pinned.number} · {pinned.model}</small>
                </button>
              )}
              {dialogs.map((o) => (
                <button key={o.id} className={o.id === id ? "dialog on" : "dialog"} onClick={() => props.onSelect(o.id)}>
                  <span className="dialog-top">
                    <strong>{o.clientName}</strong>
                    {o.lastAt && <em>{clock(o.lastAt)}</em>}
                    {(o.unread || 0) > 0 && <b className="unread">{o.unread}</b>}
                  </span>
                  <small>{o.lastBody || `#${o.number} · ${o.model}`}</small>
                </button>
              ))}
            </div>
            {dialogs.length < matched && <button className="btn ghost" onClick={() => { void more().catch((e) => props.onError(textOf(e))); }}>Ещё</button>}
          </section>
          <section className="card thread">
            <div className="thread-head">
              <div>
                <strong>{order?.clientName || "Выберите диалог"}</strong>
                <small> Клиент</small>
              </div>
              {order && <span className="pill st-new">#{order.number} · {order.model}</span>}
            </div>
            <div className="bubbles">
              {messages.map((m, i) => {
                const prev = messages[i - 1];
                const showDay = !prev || new Date(prev.createdAt).toDateString() !== new Date(m.createdAt).toDateString();
                return (
                  <span key={m.id} style={{ display: "contents" }}>
                    {showDay && <span className="day-chip">{dateLong(m.createdAt)}</span>}
                    <div className={`bubble ${m.author}`}>
                      {m.body}
                      <small>{clock(m.createdAt)}</small>
                    </div>
                  </span>
                );
              })}
            </div>
            <div className="templates">
              {templates.map((item) => (
                <button key={item} type="button" className="btn ghost" onClick={() => setText(item)}>{item}</button>
              ))}
            </div>
            <form className="composer" onSubmit={async (e) => {
              e.preventDefault();
              if (!id || !text.trim()) return;
              try {
                await api.PostMessage(id, text);
                setText("");
                setMessages((await api.Messages(id)) || []);
                void api.MarkChatRead(id);
              } catch (err) {
                props.onError(textOf(err));
              }
            }}>
              <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Напишите сообщение..." onKeyDown={(e) => {
                if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
                  e.preventDefault();
                  e.currentTarget.form?.requestSubmit();
                }
              }} />
              <button className="btn">Отправить</button>
            </form>
          </section>
        </div>
      )}
    </>
  );
}

type SupportChat = { id: string; visitorName: string; orderNumber?: string; lastBody?: string };
type SupportMessage = { id: string; author: string; authorName?: string; body: string };

function SupportDesk(props: { onError: (s: string) => void }) {
  const [chats, setChats] = useState<SupportChat[]>([]);
  const [id, setId] = useState("");
  const [messages, setMessages] = useState<SupportMessage[]>([]);
  const [text, setText] = useState("");

  async function load() {
    const list = ((await api.SupportChats()) || []) as SupportChat[];
    setChats(list);
    setId((cur) => cur || list[0]?.id || "");
  }

  useEffect(() => {
    load().catch((e) => props.onError(textOf(e)));
    const timer = window.setInterval(() => { load().catch(() => {}); }, CHAT_POLL_MS);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!id) return;
    let stop = false;
    const pull = () => api.SupportMessages(id).then((list) => { if (!stop) setMessages(list || []); }).catch((e) => { if (!stop) props.onError(textOf(e)); });
    pull();
    const timer = window.setInterval(() => { pull(); }, CHAT_POLL_MS);
    return () => { stop = true; window.clearInterval(timer); };
  }, [id]);

  return (
    <details className="card support-desk">
      <summary className="card-title"><h2>Чаты с сайта</h2></summary>
      <p className="lead">Сообщения с сайта без заказа и чаты поддержки. Работник видит только свои.</p>
      <div className="support-grid">
        <div className="dialog-list">
          {chats.length === 0 && <p className="empty">Пока нет чатов с сайта</p>}
          {chats.map((c) => (
            <button key={c.id} className={c.id === id ? "dialog on" : "dialog"} onClick={() => setId(c.id)}>
              <strong>{c.visitorName}</strong>
              <small>{c.orderNumber ? `#${c.orderNumber}` : "без заказа"} · {c.lastBody || "нет сообщений"}</small>
            </button>
          ))}
        </div>
        <div>
          <div className="bubbles">
            {messages.map((m) => (
              <div key={m.id} className={`bubble ${m.author}`}>
                {m.body}
                <small>{m.authorName || (m.author === "client" ? "Клиент" : "Мастер")}</small>
              </div>
            ))}
          </div>
          <form className="composer" onSubmit={async (e) => {
            e.preventDefault();
            if (!id || !text.trim()) return;
            try {
              await api.PostSupportMessage(id, text);
              setText("");
              setMessages((await api.SupportMessages(id)) || []);
            } catch (err) {
              props.onError(textOf(err));
            }
          }}>
            <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Ответ в чат сайта" onKeyDown={(e) => {
              if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                e.currentTarget.form?.requestSubmit();
              }
            }} />
            <button className="btn">Отправить</button>
          </form>
        </div>
      </div>
    </details>
  );
}

function SettingsScreen(props: { settings: Settings; base: string; workers: Worker[]; theme: string; onTheme: (theme: string) => void; onWorkers: (list: Worker[]) => void; onSaved: (s: Settings) => void; onError: (s: string) => void; onLogout: () => Promise<void> }) {
  const [serverURL, setServerURL] = useState("");
  useEffect(() => {
    api.ServerURL().then(setServerURL).catch((e) => props.onError(textOf(e)));
  }, []);
  return <SettingsPanel {...props} serverURL={serverURL} />;
}

function SettingsPanel(props: { settings: Settings; base: string; serverURL: string; workers: Worker[]; theme: string; onTheme: (theme: string) => void; onWorkers: (list: Worker[]) => void; onSaved: (s: Settings) => void; onError: (s: string) => void; onLogout: () => Promise<void> }) {
  const [part, setPart] = useState<"look" | "images" | "reviews" | "address" | "staff" | "stats">("look");
  const [name, setName] = useState(props.settings.name);
  const [color, setColor] = useState(props.settings.color);
  const [address, setAddress] = useState(props.settings.address);
  const [reviews, setReviews] = useState<Review[]>([]);
  const [images, setImages] = useState<Image[]>([]);
  const [draft, setDraft] = useState({ name: "", body: "", stars: 5, orderId: "" });
  const [reviewOrders, setReviewOrders] = useState<Order[]>([]);

  useEffect(() => {
    setName(props.settings.name);
    setColor(props.settings.color);
    setAddress(props.settings.address);
    Promise.all([api.Reviews(), api.Images(), api.ListOrdersSorted("", "", "", "created", "desc", 50, 0)]).then(([r, i, list]) => {
      setReviews(r || []);
      setImages(i || []);
      setReviewOrders((list && list.orders) || []);
    }).catch((e) => props.onError(textOf(e)));
  }, [props.settings]);

  return (
    <>
      <div className="page-head">
        <div>
          <h1>{part === "look" ? "Оформление" : part === "images" ? "Картинки" : part === "reviews" ? "Отзывы" : part === "stats" ? "Статистика" : part === "staff" ? "Сотрудники" : "Адрес"}</h1>
          <p className="lead">{
            part === "look" ? "Название, цвет и знак видны и в окне мастера, и на сайте клиента."
            : part === "images" ? "Обложка и снимки на странице входа."
            : part === "reviews" ? "Отзыв привязан к заказу, мастер берётся из этого заказа."
            : part === "stats" ? "Цифры по каждому мастеру за выбранный период."
            : part === "staff" ? "Логин, имя и доступ работников."
            : "Одна точка, где клиент забирает устройство."
          }</p>
          {props.serverURL && <p className="lead">Сервер: {props.serverURL}</p>}
        </div>
        <button className="btn ghost" type="button" onClick={() => { void props.onLogout().catch((e) => props.onError(textOf(e))); }}>Выйти</button>
      </div>
      <div className="tabs subtabs">
        {([["look", "Оформление"], ["images", "Картинки"], ["reviews", "Отзывы"], ["stats", "Статистика"], ["address", "Адрес"], ["staff", "Сотрудники"]] as const).map(([id, label]) => (
          <button key={id} className={part === id ? "on" : ""} onClick={() => setPart(id)}>{label}</button>
        ))}
      </div>
      {part === "look" && (
        <form className="grid-2" onSubmit={async (e) => {
          e.preventDefault();
          try { props.onSaved(await api.SaveSettings(name, color, address)); }
          catch (err) { props.onError(textOf(err)); }
        }}>
          <section className="card stack">
            <h2>Палитра</h2>
            <div className="swatches">
              {PALETTE.map((c) => <button type="button" key={c} className={color.toUpperCase() === c ? "swatch on" : "swatch"} style={{ background: c }} onClick={() => setColor(c)} />)}
            </div>
            <label className="field">Свой цвет<input value={color} onChange={(e) => setColor(e.target.value)} /></label>
            <label className="field">Название<input value={name} maxLength={24} onChange={(e) => setName(e.target.value)} /></label>
            <div className="row">
              <div className="mark">{props.settings.logoUrl ? <img src={props.base + props.settings.logoUrl} alt="" /> : <Box />}</div>
              <button type="button" className="btn ghost" onClick={async () => {
                try { props.onSaved(await api.PickAndUploadLogo()); }
                catch (err) { props.onError(textOf(err)); }
              }}>Заменить</button>
              <button type="button" className="link" onClick={async () => {
                try { props.onSaved(await api.ResetLogo()); } catch (err) { props.onError(textOf(err)); }
              }}>Вернуть знак DARTS</button>
            </div>
            <label className="field">Тема окна
              <select value={props.theme} onChange={(e) => props.onTheme(e.target.value)}>
                <option value="light">Светлая</option>
                <option value="dark">Тёмная</option>
              </select>
            </label>
            <button className="btn">Сохранить</button>
          </section>
          <section className="card">
            <h2>Как будет на сайте</h2>
            <div className="site-preview">
              <div className="site-preview-top" style={{ borderColor: color }}>
                <span className="mark" style={{ background: color }}>{(name || "D").slice(0, 1)}</span>
                <strong>{name || "DARTS"}</strong>
                <span className="muted">Главная · О нас · Прайс</span>
              </div>
              <div className="site-preview-hero" style={{ background: color }}>
                <strong>Ремонт телефонов и ноутбуков</strong>
                <p>Страница собрана из блоков редактора: баннер, услуги, контакты.</p>
                <span className="btn" style={{ background: "#fff", color }}>Проверить заказ</span>
              </div>
              <p className="lead">{address || "Адрес ещё не указан"}</p>
            </div>
            <p className="lead">Страницы, меню и подвал меняются в редакторе сайта.</p>
            <div className="row">
              <a className="btn" href={(props.serverURL || "http://127.0.0.1:8741") + "/admin"} target="_blank" rel="noreferrer">Открыть редактор сайта</a>
              <a className="btn ghost" href={props.serverURL || "http://127.0.0.1:8741"} target="_blank" rel="noreferrer">Открыть сайт</a>
            </div>
          </section>
        </form>
      )}
      {part === "images" && (
        <section className="card">
          <h2>Картинки на сайте</h2>
          <p className="lead">Обложка и снимки на странице входа.</p>
          <div className="row">
            <label className="btn ghost">Обложка<input hidden type="file" accept="image/png,image/jpeg,image/webp" onChange={async (e) => {
              const file = e.target.files?.[0];
              if (!file) return;
              try { const prepared = await prepareImage(file); setImages(await api.UploadSiteImage("cover", "", prepared.name, prepared.data)); }
              catch (err) { props.onError(textOf(err)); }
            }} /></label>
            <label className="btn ghost">Добавить картинку<input hidden type="file" accept="image/png,image/jpeg,image/webp" onChange={async (e) => {
              const file = e.target.files?.[0];
              if (!file) return;
              try { const prepared = await prepareImage(file); setImages(await api.UploadSiteImage("gallery", prepared.name, prepared.name, prepared.data)); }
              catch (err) { props.onError(textOf(err)); }
            }} /></label>
          </div>
          {images.length === 0 && <p className="empty">Снимков пока нет</p>}
          {images.map((im) => (
            <div className="row" key={im.id} style={{ marginTop: 10 }}>
              <img src={props.base + im.url} alt="" style={{ width: 96, height: 64, objectFit: "cover", borderRadius: 8 }} />
              <span>{im.kind === "cover" ? "обложка" : im.label || "галерея"}</span>
              <button className="btn ghost" onClick={async () => { await api.DeleteImage(im.id); setImages(await api.Images()); }}>Убрать</button>
            </div>
          ))}
        </section>
      )}
      {part === "reviews" && (
        <section className="card">
          <h2>Отзывы</h2>
          <form className="fields" onSubmit={async (e) => {
            e.preventDefault();
            try {
              await api.AddReview(draft.name, draft.body, Number(draft.stars), draft.orderId);
              setDraft({ name: "", body: "", stars: 5, orderId: "" });
              setReviews(await api.Reviews());
            } catch (err) { props.onError(textOf(err)); }
          }}>
            <label className="field">Имя<input value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} required /></label>
            <label className="field">Звёзды<input type="number" min={1} max={5} value={draft.stars} onChange={(e) => setDraft({ ...draft, stars: Number(e.target.value) })} /></label>
            <label className="field">Заказ
              <select value={draft.orderId} onChange={(e) => setDraft({ ...draft, orderId: e.target.value })} required>
                <option value="">Выберите заказ</option>
                {reviewOrders.map((o) => <option key={o.id} value={o.id}>#{o.number} · {o.clientName} · {o.assigneeName || "без мастера"}</option>)}
              </select>
            </label>
            <label className="field wide">Текст<textarea value={draft.body} onChange={(e) => setDraft({ ...draft, body: e.target.value })} required /></label>
            <button className="btn">Добавить отзыв</button>
          </form>
          {reviews.map((r) => (
            <div key={r.id} style={{ marginTop: 14 }}>
              <strong>{r.name}</strong> {"★".repeat(r.stars)}
              <p>{r.body}</p>
              <p className="lead">{r.orderNumber ? `Заказ #${r.orderNumber}` : "Заказ не указан"}{r.assigneeName ? ` · ${r.assigneeName}` : ""}</p>
              {!r.orderId && (
                <label className="field">Привязать к заказу
                  <select defaultValue="" onChange={async (e) => {
                    if (!e.target.value) return;
                    try { await api.LinkReview(r.id, e.target.value); setReviews(await api.Reviews()); }
                    catch (err) { props.onError(textOf(err)); }
                  }}>
                    <option value="">Выберите заказ</option>
                    {reviewOrders.map((o) => <option key={o.id} value={o.id}>#{o.number} · {o.clientName}</option>)}
                  </select>
                </label>
              )}
              <button className="btn ghost" onClick={async () => {
                try { await api.PublishReview(r.id, !r.published); setReviews(await api.Reviews()); }
                catch (err) { props.onError(textOf(err)); }
              }}>{r.published ? "На сайте" : "Скрыт"}</button>
            </div>
          ))}
        </section>
      )}
      {part === "stats" && <StatsPanel onError={props.onError} />}
      {part === "address" && (
        <form className="card stack" onSubmit={async (e) => {
          e.preventDefault();
          try { props.onSaved(await api.SaveSettings(name, color, address)); }
          catch (err) { props.onError(textOf(err)); }
        }}>
          <h2>Адрес выдачи</h2>
          <label className="field">Куда прийти за устройством<input value={address} onChange={(e) => setAddress(e.target.value)} placeholder="ул. Ленина, 12" /></label>
          <button className="btn">Сохранить</button>
        </form>
      )}
      {part === "staff" && <StaffPanel workers={props.workers} onWorkers={props.onWorkers} onError={props.onError} />}
    </>
  );
}

function monthStart() {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-01`;
}

function todayISO() {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function hoursLabel(hours: number) {
  if (!hours) return "—";
  if (hours < 24) return `${hours.toFixed(1)} ч`;
  return `${(hours / 24).toFixed(1)} д`;
}

function StatsPanel(props: { onError: (s: string) => void }) {
  const [from, setFrom] = useState(monthStart);
  const [to, setTo] = useState(todayISO);
  const [rows, setRows] = useState<MasterStat[]>([]);

  async function load(nextFrom = from, nextTo = to) {
    try {
      const res = await api.MasterStats(nextFrom, nextTo);
      setRows((res && res.masters) || []);
    } catch (e) {
      props.onError(textOf(e));
    }
  }

  useEffect(() => { void load(); }, []);

  return (
    <section className="card">
      <h2>Статистика мастеров</h2>
      <p className="lead">Считаются заказы в статусе «Выдан» за выбранный период. Отзыв относится к мастеру через заказ.</p>
      <form className="stats-period" onSubmit={(e) => { e.preventDefault(); void load(); }}>
        <label className="field">С<input type="date" value={from} onChange={(e) => setFrom(e.target.value)} /></label>
        <label className="field">По<input type="date" value={to} onChange={(e) => setTo(e.target.value)} /></label>
        <button className="btn">Показать</button>
      </form>
      <div className="table-wrap solo">
        <table>
          <thead>
            <tr>
              <th>Мастер</th>
              <th>Выдано</th>
              <th>Сумма</th>
              <th>Средний чек</th>
              <th>Средний срок</th>
              <th>Отзывы</th>
              <th>Рейтинг</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.id}>
                <td>{row.name}{row.role === "admin" ? " · админ" : ""}</td>
                <td>{row.issuedCount}</td>
                <td>{money(row.issuedSum)}</td>
                <td>{row.issuedCount ? money(row.avgCheck) : "—"}</td>
                <td>{row.issuedCount ? hoursLabel(row.avgRepairHours) : "—"}</td>
                <td>{row.reviewCount}</td>
                <td>{row.reviewCount ? row.rating.toFixed(1) : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {rows.length === 0 && <p className="empty">Мастеров пока нет</p>}
    </section>
  );
}

function StaffPanel(props: { workers: Worker[]; onWorkers: (list: Worker[]) => void; onError: (s: string) => void }) {
  const [draft, setDraft] = useState({ login: "", name: "", password: "" });
  const [rows, setRows] = useState<Record<string, { login: string; name: string; password: string; blocked: boolean }>>({});

  useEffect(() => {
    const next: typeof rows = {};
    for (const w of props.workers) next[w.id] = { login: w.login, name: w.name, password: "", blocked: w.blocked };
    setRows(next);
  }, [props.workers]);

  async function reload() {
    const list = await api.Workers();
    props.onWorkers(list || []);
  }

  return (
    <section className="card stack">
      <h2>Аккаунты работников</h2>
      <p className="lead">Логин и пароль. Работник видит только заказы, которые на него назначены.</p>
      <form className="fields" onSubmit={async (e) => {
        e.preventDefault();
        try {
          await api.CreateWorker(draft.login, draft.name, draft.password);
          setDraft({ login: "", name: "", password: "" });
          await reload();
        } catch (err) { props.onError(textOf(err)); }
      }}>
        <label className="field">Логин<input value={draft.login} onChange={(e) => setDraft({ ...draft, login: e.target.value })} required /></label>
        <label className="field">Имя<input value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></label>
        <label className="field">Пароль<input type="password" value={draft.password} onChange={(e) => setDraft({ ...draft, password: e.target.value })} autoComplete="new-password" required /></label>
        <button className="btn">Добавить</button>
      </form>
      {props.workers.length === 0 && <p className="empty">Работников пока нет</p>}
      {props.workers.map((w) => {
        const row = rows[w.id] || { login: w.login, name: w.name, password: "", blocked: w.blocked };
        return (
          <form key={w.id} className="fields" onSubmit={async (e) => {
            e.preventDefault();
            try {
              await api.UpdateWorker(w.id, row.login, row.name, row.blocked);
              if (row.password.trim()) await api.ResetWorkerPassword(w.id, row.password);
              await reload();
            } catch (err) { props.onError(textOf(err)); }
          }}>
            <label className="field">Логин<input value={row.login} onChange={(e) => setRows({ ...rows, [w.id]: { ...row, login: e.target.value } })} required /></label>
            <label className="field">Имя<input value={row.name} onChange={(e) => setRows({ ...rows, [w.id]: { ...row, name: e.target.value } })} /></label>
            <label className="field">Новый пароль<input type="password" value={row.password} placeholder="не менять" onChange={(e) => setRows({ ...rows, [w.id]: { ...row, password: e.target.value } })} autoComplete="new-password" /></label>
            <label className="field">Блокировка
              <select value={row.blocked ? "1" : "0"} onChange={(e) => setRows({ ...rows, [w.id]: { ...row, blocked: e.target.value === "1" } })}>
                <option value="0">Работает</option>
                <option value="1">Заблокирован</option>
              </select>
            </label>
            <div className="row">
              <button className="btn">Сохранить</button>
              <button type="button" className="btn ghost" onClick={async () => {
                if (!window.confirm(`Удалить аккаунт ${w.login}? Заказы вернутся администратору.`)) return;
                try { await api.DeleteWorker(w.id); await reload(); }
                catch (err) { props.onError(textOf(err)); }
              }}>Удалить</button>
            </div>
          </form>
        );
      })}
    </section>
  );
}

function DbBanner(props: { reason: string; onRetry: () => void; onSettings: () => void; onCreate?: () => void }) {
  return (
    <div className="db-banner" role="alert">
      <div>
        <strong>База данных не подключена</strong>
        {props.reason && <span>{props.reason}</span>}
      </div>
      <div className="db-banner-actions">
        <button type="button" className="btn" onClick={props.onRetry}>Повторить</button>
        {props.onCreate && <button type="button" className="btn" onClick={props.onCreate}>Создать базу</button>}
        <button type="button" className="btn ghost" onClick={props.onSettings}>Настройки подключения</button>
      </div>
    </div>
  );
}

function ConnForm(props: { onClose: () => void; onSaved: (st: ConnStatus) => void }) {
  const [form, setForm] = useState<ConnSettings>({ host: "127.0.0.1", port: "5432", user: "darts", password: "", name: "darts", serverUrl: "" });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.ConnectionSettings().then((st) => setForm({
      host: st.host || "127.0.0.1",
      port: st.port || "5432",
      user: st.user || "darts",
      password: st.password || "",
      name: st.name || "darts",
      serverUrl: st.serverUrl || "",
    })).catch((e) => setError(textOf(e)));
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const st = await api.SaveConnectionSettings(form.host, form.port, form.user, form.password, form.name, form.serverUrl);
      props.onSaved({ ok: !!st.ok, reason: st.reason || "" });
      if (!st.ok) setError(st.reason || "база данных не подключена");
    } catch (err) {
      setError(textOf(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="conn-overlay">
      <form className="card stack" onSubmit={submit}>
        <h1>Настройки подключения</h1>
        <p className="lead">Значения пишутся в config.env рядом с программой. Перезапуск не нужен.</p>
        <label className="field">Адрес сервера базы (IP)<input value={form.host} onChange={(e) => setForm({ ...form, host: e.target.value })} required /></label>
        <label className="field">Порт<input value={form.port} onChange={(e) => setForm({ ...form, port: e.target.value })} required /></label>
        <label className="field">Пользователь<input value={form.user} onChange={(e) => setForm({ ...form, user: e.target.value })} required /></label>
        <label className="field">Пароль<input type="password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} autoComplete="off" /></label>
        <label className="field">Имя базы<input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required /></label>
        <label className="field">Адрес сервера заказов (SERVER_URL)<input value={form.serverUrl} onChange={(e) => setForm({ ...form, serverUrl: e.target.value })} placeholder="http://127.0.0.1:8741" /></label>
        {error && <p className="error">{error}</p>}
        <div className="row">
          <button className="btn" disabled={busy}>{busy ? "Сохранение…" : "Сохранить и подключиться"}</button>
          <button type="button" className="btn ghost" onClick={props.onClose}>Закрыть</button>
        </div>
      </form>
    </div>
  );
}

function Gate(props: { session: Staff; notice: string; onIn: (s: Staff) => void; onSettings?: () => void }) {
  const [login, setLogin] = useState("admin");
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [serverURL, setServerURL] = useState("");
  const [localError, setLocalError] = useState(props.notice);

  useEffect(() => { api.ServerURL().then(setServerURL).catch(() => {}); }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setLocalError("");
    try {
      if (props.session.needsSetup) {
        if (password !== again) {
          setLocalError("пароли не совпадают");
          return;
        }
        await api.AdminSetup(password);
      } else {
        await api.Login(login, password);
      }
      props.onIn(await api.AdminStatus());
    } catch (err) {
      setLocalError(textOf(err));
    }
  }

  return (
    <div className="gate">
      <form className="card stack" onSubmit={submit}>
        <h1>{props.session.needsSetup ? "Пароль администратора" : "Вход"}</h1>
        <p className="lead">{props.session.needsSetup ? "Пароля ещё нет. Задайте его. Логин администратора будет admin." : "Введите логин и пароль. У администратора логин admin."}</p>
        {serverURL && <p className="lead">Сервер: {serverURL}</p>}
        {!props.session.needsSetup && <label className="field">Логин<input value={login} onChange={(e) => setLogin(e.target.value)} autoComplete="username" required /></label>}
        <label className="field">Пароль<input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete={props.session.needsSetup ? "new-password" : "current-password"} required /></label>
        {props.session.needsSetup && <label className="field">Ещё раз<input type="password" value={again} onChange={(e) => setAgain(e.target.value)} autoComplete="new-password" required /></label>}
        {localError && <p className="error">{localError}</p>}
        <button className="btn">{props.session.needsSetup ? "Сохранить пароль" : "Войти"}</button>
        {props.onSettings && <button type="button" className="link" onClick={props.onSettings}>Настройки подключения</button>}
      </form>
    </div>
  );
}

function Box() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8">
      <path d="M12 3 20 7.5 12 12 4 7.5 12 3Z" />
      <path d="M20 7.5V16.5L12 21 4 16.5V7.5" />
      <path d="M12 12v9" />
    </svg>
  );
}
function Clipboard() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><rect x="6" y="4" width="12" height="16" rx="2" /><path d="M9 4.5h6v2H9z" /></svg>;
}
function ChatIcon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><path d="M5 6h14v9H8l-3 3V6Z" /></svg>;
}
function Plus() {
  return <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><path d="M12 5v14M5 12h14" /></svg>;
}
function Gear() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><circle cx="12" cy="12" r="3" /><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4" /></svg>;
}
function Users() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><circle cx="9" cy="9" r="3" /><path d="M4 18c1-3 3-4 5-4s4 1 5 4" /><circle cx="17" cy="9" r="2" /><path d="M16 14c2 0 4 1 4 3" /></svg>;
}
function Calendar() {
  return <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><rect x="4" y="5" width="16" height="15" rx="2" /><path d="M8 3v4M16 3v4M4 10h16" /></svg>;
}
function Clock() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><circle cx="12" cy="12" r="8" /><path d="M12 8v5l3 2" /></svg>;
}
function Check() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><circle cx="12" cy="12" r="8" /><path d="m8.5 12 2.5 2.5 4.5-5" /></svg>;
}
function Phone() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><rect x="8" y="3" width="8" height="18" rx="2" /><path d="M11 18h2" /></svg>;
}
