import { useEffect, useState, type FormEvent } from "react";
import * as api from "../wailsjs/go/main/App";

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
  phrase?: string;
  photoUrl?: string;
  createdAt: string;
  issuedAt?: string;
};

type Message = { id: string; author: string; body: string; createdAt: string };
type Settings = { name: string; color: string; address: string; logoUrl?: string };
type Review = { id: string; name: string; body: string; stars: number; published: boolean };
type Image = { id: string; kind: string; label: string; url: string };

const FLOW = ["Принят", "Диагностика", "В ремонте", "Готов", "Выдан"];
const PALETTE = ["#2F6FED", "#0F766E", "#7C3AED", "#B45309", "#BE123C", "#111827"];

function money(n: number) {
  return `${n.toLocaleString("ru-RU")} ₽`;
}

function textOf(e: unknown) {
  if (typeof e === "string") return e;
  if (e instanceof Error) return e.message;
  return "не получилось";
}

function fileToBase64(file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result || ""));
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

export default function App() {
  const [tab, setTab] = useState<"orders" | "chat" | "new" | "history" | "settings">("orders");
  const [settings, setSettings] = useState<Settings>({ name: "Поток", color: "#2F6FED", address: "" });
  const [base, setBase] = useState("");
  const [orders, setOrders] = useState<Order[]>([]);
  const [counts, setCounts] = useState({ total: 0, inWork: 0, ready: 0, issued: 0 });
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<Order | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    document.documentElement.style.setProperty("--accent", settings.color);
  }, [settings.color]);

  async function load(q = query) {
    setError("");
    try {
      const [list, st, origin] = await Promise.all([api.ListOrders(q), api.Settings(), api.AssetBase()]);
      setOrders(list.orders || []);
      setCounts(list.counts);
      setSettings(st);
      setBase(origin);
    } catch (e) {
      setError(textOf(e));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    load("");
  }, []);

  function open(order: Order) {
    setSelected(order);
    setTab("orders");
  }

  return (
    <div className="app">
      <aside className="side">
        <div className="brand">
          <div className="mark">
            {settings.logoUrl ? <img src={base + settings.logoUrl} alt="" /> : settings.name.slice(0, 1)}
          </div>
          <div>
            <strong>{settings.name}</strong>
            <small>Сервисный центр</small>
          </div>
        </div>
        <nav className="nav">
          {([
            ["orders", "Заказы"],
            ["chat", "Чат с клиентом"],
            ["new", "Добавление заказа"],
            ["history", "История"],
            ["settings", "Настройки"],
          ] as const).map(([id, label]) => (
            <button key={id} className={tab === id ? "active" : ""} onClick={() => { setTab(id); setSelected(null); }}>
              {label}
            </button>
          ))}
        </nav>
      </aside>
      <main className="main">
        {error && <p className="error">{error}</p>}
        {tab === "orders" && !selected && (
          <Orders
            loading={loading}
            orders={orders}
            counts={counts}
            query={query}
            onQuery={(value) => { setQuery(value); load(value); }}
            onOpen={open}
          />
        )}
        {tab === "orders" && selected && (
          <Card
            order={selected}
            base={base}
            onBack={() => setSelected(null)}
            onChange={(order) => { setSelected(order); load(); }}
            onError={setError}
          />
        )}
        {tab === "new" && <Create onCreated={(order) => { setSelected(order); setTab("orders"); load(); }} onError={setError} />}
        {tab === "chat" && <ChatDesk orders={orders} onError={setError} />}
        {tab === "history" && <History orders={orders} onOpen={open} />}
        {tab === "settings" && (
          <SettingsScreen settings={settings} base={base} onSaved={(st) => { setSettings(st); }} onError={setError} />
        )}
      </main>
    </div>
  );
}

function Orders(props: {
  loading: boolean;
  orders: Order[];
  counts: { total: number; inWork: number; ready: number; issued: number };
  query: string;
  onQuery: (q: string) => void;
  onOpen: (o: Order) => void;
}) {
  return (
    <>
      <h1>Заказы</h1>
      <p className="lead">Новый заказ появляется со статусом «Принят».</p>
      <input className="search" placeholder="Имя, модель, номер или телефон" value={props.query} onChange={(e) => props.onQuery(e.target.value)} />
      <div className="counters">
        <div className="counter"><span>всего</span><strong>{props.counts.total}</strong></div>
        <div className="counter"><span>в работе</span><strong>{props.counts.inWork}</strong></div>
        <div className="counter"><span>готово</span><strong>{props.counts.ready}</strong></div>
        <div className="counter"><span>выдано</span><strong>{props.counts.issued}</strong></div>
      </div>
      {props.loading ? <p className="empty">Загружаю заказы…</p> : props.orders.length === 0 ? (
        <p className="empty">Заказов пока нет</p>
      ) : (
        <table>
          <thead>
            <tr><th>Номер</th><th>Клиент</th><th>Устройство</th><th>Телефон</th><th>Статус</th><th>Сумма</th></tr>
          </thead>
          <tbody>
            {props.orders.map((o) => (
              <tr key={o.id} onClick={() => props.onOpen(o)}>
                <td>#{o.number}</td>
                <td>{o.clientName}</td>
                <td>{o.model}</td>
                <td>{o.phone}</td>
                <td><span className="pill">{o.status}</span></td>
                <td>{money(o.total)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}

function Create(props: { onCreated: (o: Order) => void; onError: (s: string) => void }) {
  const [form, setForm] = useState({ clientName: "", phone: "", model: "", serialNumber: "", kit: "", fault: "", diagnosisAmount: "0", repairAmount: "0" });
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    props.onError("");
    try {
      let filename = "";
      let content = "";
      if (file) {
        if (file.size > 2 * 1024 * 1024) throw new Error("нужна картинка png, jpg или webp до 2 МБ");
        filename = file.name;
        content = await fileToBase64(file);
      }
      const order = await api.CreateOrder({
        clientName: form.clientName,
        phone: form.phone,
        model: form.model,
        serialNumber: form.serialNumber,
        kit: form.kit,
        fault: form.fault,
        diagnosisAmount: Number(form.diagnosisAmount || 0),
        repairAmount: Number(form.repairAmount || 0),
      }, filename, content);
      props.onCreated(order);
    } catch (err) {
      props.onError(textOf(err));
    } finally {
      setBusy(false);
    }
  }

  const total = Number(form.diagnosisAmount || 0) + Number(form.repairAmount || 0);
  return (
    <>
      <h1>Новый заказ</h1>
      <p className="lead">После сохранения статус будет «Принят». Ориентир считается сам: диагностика плюс ремонт.</p>
      <form className="form" onSubmit={submit}>
        <label>Имя<input value={form.clientName} onChange={(e) => setForm({ ...form, clientName: e.target.value })} required /></label>
        <label>Телефон<input value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} placeholder="+7 (900) 123-45-67" required /></label>
        <label>Модель<input value={form.model} onChange={(e) => setForm({ ...form, model: e.target.value })} required /></label>
        <label>Серийный номер<input value={form.serialNumber} onChange={(e) => setForm({ ...form, serialNumber: e.target.value })} /></label>
        <label>Комплект<input value={form.kit} onChange={(e) => setForm({ ...form, kit: e.target.value })} /></label>
        <label>Неисправность<textarea value={form.fault} onChange={(e) => setForm({ ...form, fault: e.target.value })} required /></label>
        <div className="row">
          <label>Диагностика, ₽<input type="number" min={0} value={form.diagnosisAmount} onChange={(e) => setForm({ ...form, diagnosisAmount: e.target.value })} /></label>
          <label>Ремонт, ₽<input type="number" min={0} value={form.repairAmount} onChange={(e) => setForm({ ...form, repairAmount: e.target.value })} /></label>
        </div>
        <p>Ориентир {money(Number.isFinite(total) ? total : 0)}</p>
        <label>Фото устройства<input type="file" accept="image/png,image/jpeg,image/webp" onChange={(e) => setFile(e.target.files?.[0] || null)} /></label>
        <button className="btn" disabled={busy}>{busy ? "Сохраняю…" : "Создать заказ"}</button>
      </form>
    </>
  );
}

function Card(props: { order: Order; base: string; onBack: () => void; onChange: (o: Order) => void; onError: (s: string) => void }) {
  const [diag, setDiag] = useState(String(props.order.diagnosisAmount));
  const [repair, setRepair] = useState(String(props.order.repairAmount));
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const locked = props.order.status !== "Принят" && props.order.status !== "Диагностика";

  useEffect(() => {
    setDiag(String(props.order.diagnosisAmount));
    setRepair(String(props.order.repairAmount));
    api.Messages(props.order.id).then(setMessages).catch((e) => props.onError(textOf(e)));
  }, [props.order.id, props.order.status, props.order.priceConfirmed]);

  async function run(action: () => Promise<Order>) {
    props.onError("");
    try {
      props.onChange(await action());
    } catch (e) {
      props.onError(textOf(e));
    }
  }

  return (
    <>
      <button className="btn ghost" onClick={props.onBack}>К списку</button>
      <h1 style={{ marginTop: 16 }}>#{props.order.number} · {props.order.clientName}</h1>
      <p className="lead">{props.order.model} · {props.order.phone}</p>
      <div className="split">
        <section className="card">
          <div className="steps">
            {FLOW.map((st) => (
              <button key={st} className={props.order.status === st ? "on" : ""} onClick={() => run(() => api.SetStatus(props.order.id, st))}>{st}</button>
            ))}
            {props.order.status !== "Отменён" && props.order.status !== "Выдан" && (
              <button onClick={() => run(() => api.SetStatus(props.order.id, "Отменён"))}>Отменить</button>
            )}
          </div>
          <p>{props.order.fault}</p>
          {props.order.serialNumber && <p>Серийный: {props.order.serialNumber}</p>}
          {props.order.kit && <p>Комплект: {props.order.kit}</p>}
          <div className="row">
            <label>Диагностика<input type="number" min={0} value={diag} disabled={locked} onChange={(e) => setDiag(e.target.value)} /></label>
            <label>Ремонт<input type="number" min={0} value={repair} disabled={locked} onChange={(e) => setRepair(e.target.value)} /></label>
          </div>
          <p>Ориентир {money(Number(diag || 0) + Number(repair || 0))} {props.order.priceConfirmed ? "· цена подтверждена" : ""}</p>
          <div className="row">
            <button className="btn ghost" disabled={locked} onClick={() => run(() => api.SetPrice(props.order.id, Number(diag || 0), Number(repair || 0)))}>Сохранить сумму</button>
            {props.order.status === "Диагностика" && !props.order.priceConfirmed && (
              <button className="btn" onClick={() => run(() => api.ConfirmInPerson(props.order.id))}>Подтвердил на месте</button>
            )}
          </div>
        </section>
        <section className="card">
          {props.order.photoUrl ? <img className="photo" src={props.base + props.order.photoUrl} alt="Устройство" /> : <p className="empty">Фото нет</p>}
          <label>Заменить фото
            <input type="file" accept="image/png,image/jpeg,image/webp" onChange={async (e) => {
              const file = e.target.files?.[0];
              if (!file) return;
              try {
                props.onChange(await api.UploadOrderPhoto(props.order.id, file.name, await fileToBase64(file)));
              } catch (err) {
                props.onError(textOf(err));
              }
            }} />
          </label>
          <div className="chat">
            {messages.map((m) => (
              <div key={m.id} className={`bubble ${m.author}`}>
                <small>{m.author === "worker" ? "Мастер" : m.author === "system" ? "Поток" : "Клиент"}</small>
                {m.body}
              </div>
            ))}
          </div>
          <form className="row" onSubmit={async (e) => {
            e.preventDefault();
            if (!text.trim()) return;
            try {
              await api.PostMessage(props.order.id, text);
              setText("");
              setMessages(await api.Messages(props.order.id));
            } catch (err) {
              props.onError(textOf(err));
            }
          }}>
            <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Ответ клиенту" />
            <button className="btn">Отправить</button>
          </form>
        </section>
      </div>
    </>
  );
}

function ChatDesk(props: { orders: Order[]; onError: (s: string) => void }) {
  const [id, setId] = useState(props.orders[0]?.id || "");
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const order = props.orders.find((o) => o.id === id);

  useEffect(() => {
    if (!id) return;
    api.Messages(id).then(setMessages).catch((e) => props.onError(textOf(e)));
  }, [id]);

  return (
    <>
      <h1>Чат с клиентом</h1>
      <p className="lead">Переписка по выбранному заказу. Пустое сообщение не уходит.</p>
      {props.orders.length === 0 ? <p className="empty">Заказов пока нет</p> : (
        <div className="split">
          <div className="card">
            {props.orders.map((o) => (
              <button key={o.id} className="btn ghost" style={{ width: "100%", marginBottom: 8, textAlign: "left" }} onClick={() => setId(o.id)}>
                #{o.number} {o.clientName}
              </button>
            ))}
          </div>
          <div className="card">
            <strong>{order ? `${order.clientName}, ${order.model}` : "Выберите заказ"}</strong>
            <div className="chat" style={{ marginTop: 12 }}>
              {messages.map((m) => <div key={m.id} className={`bubble ${m.author}`}>{m.body}</div>)}
            </div>
            <form className="row" onSubmit={async (e) => {
              e.preventDefault();
              if (!id || !text.trim()) return;
              try {
                await api.PostMessage(id, text);
                setText("");
                setMessages(await api.Messages(id));
              } catch (err) {
                props.onError(textOf(err));
              }
            }}>
              <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Сообщение" />
              <button className="btn">Отправить</button>
            </form>
          </div>
        </div>
      )}
    </>
  );
}

function History(props: { orders: Order[]; onOpen: (o: Order) => void }) {
  const groups = new Map<string, Order[]>();
  for (const o of props.orders) {
    const day = new Date(o.createdAt).toLocaleDateString("ru-RU", { day: "numeric", month: "long" });
    groups.set(day, [...(groups.get(day) || []), o]);
  }
  return (
    <>
      <h1>История</h1>
      <p className="lead">Заказы по дням, как они пришли в мастерскую.</p>
      {props.orders.length === 0 && <p className="empty">Заказов пока нет</p>}
      {[...groups.entries()].map(([day, list]) => (
        <section key={day}>
          <div className="day">{day}</div>
          {list.map((o) => (
            <button key={o.id} className="btn ghost" style={{ width: "100%", marginTop: 8, textAlign: "left" }} onClick={() => props.onOpen(o)}>
              #{o.number} {o.clientName} · {o.model} · {o.status}
            </button>
          ))}
        </section>
      ))}
    </>
  );
}

function SettingsScreen(props: { settings: Settings; base: string; onSaved: (s: Settings) => void; onError: (s: string) => void }) {
  const [name, setName] = useState(props.settings.name);
  const [color, setColor] = useState(props.settings.color);
  const [address, setAddress] = useState(props.settings.address);
  const [reviews, setReviews] = useState<Review[]>([]);
  const [images, setImages] = useState<Image[]>([]);
  const [draft, setDraft] = useState({ name: "", body: "", stars: 5 });

  useEffect(() => {
    setName(props.settings.name);
    setColor(props.settings.color);
    setAddress(props.settings.address);
    Promise.all([api.Reviews(), api.Images()]).then(([r, i]) => { setReviews(r || []); setImages(i || []); }).catch((e) => props.onError(textOf(e)));
  }, [props.settings]);

  return (
    <>
      <h1>Настройки</h1>
      <p className="lead">Название, цвет и знак видны и в окне мастера, и на сайте клиента. Смена применяется после сохранения.</p>
      <form className="form" onSubmit={async (e) => {
        e.preventDefault();
        try { props.onSaved(await api.SaveSettings(name, color, address)); }
        catch (err) { props.onError(textOf(err)); }
      }}>
        <label>Название<input value={name} maxLength={24} onChange={(e) => setName(e.target.value)} /></label>
        <div className="swatches">
          {PALETTE.map((c) => <button type="button" key={c} className={color.toUpperCase() === c ? "swatch on" : "swatch"} style={{ background: c }} onClick={() => setColor(c)} />)}
        </div>
        <label>Свой цвет<input value={color} onChange={(e) => setColor(e.target.value)} /></label>
        <div className="card" style={{ background: color, color: "white" }}>Так будет кнопка на сайте</div>
        <label>Адрес выдачи<input value={address} onChange={(e) => setAddress(e.target.value)} placeholder="ул. Ленина, 12" /></label>
        <button className="btn">Сохранить</button>
      </form>
      <section className="card" style={{ marginTop: 16 }}>
        <strong>Знак</strong>
        <div className="mark" style={{ margin: "12px 0" }}>
          {props.settings.logoUrl ? <img src={props.base + props.settings.logoUrl} alt="" /> : name.slice(0, 1) || "П"}
        </div>
        <div className="row">
          <label>Заменить<input type="file" accept="image/png,image/jpeg,image/webp" onChange={async (e) => {
            const file = e.target.files?.[0];
            if (!file) return;
            try { props.onSaved(await api.UploadLogo(file.name, await fileToBase64(file))); }
            catch (err) { props.onError(textOf(err)); }
          }} /></label>
          <button className="btn ghost" onClick={async () => {
            try { props.onSaved(await api.ResetLogo()); } catch (err) { props.onError(textOf(err)); }
          }}>Вернуть знак Потока</button>
        </div>
      </section>
      <section className="card" style={{ marginTop: 16 }}>
        <strong>Картинки сайта</strong>
        <div className="row" style={{ marginTop: 8 }}>
          <label>Обложка<input type="file" accept="image/png,image/jpeg,image/webp" onChange={async (e) => {
            const file = e.target.files?.[0];
            if (!file) return;
            try { setImages(await api.UploadSiteImage("cover", "", file.name, await fileToBase64(file))); }
            catch (err) { props.onError(textOf(err)); }
          }} /></label>
          <label>Галерея<input type="file" accept="image/png,image/jpeg,image/webp" onChange={async (e) => {
            const file = e.target.files?.[0];
            if (!file) return;
            try { setImages(await api.UploadSiteImage("gallery", "", file.name, await fileToBase64(file))); }
            catch (err) { props.onError(textOf(err)); }
          }} /></label>
        </div>
        {images.map((im) => (
          <div className="row" key={im.id} style={{ marginTop: 8 }}>
            <img src={props.base + im.url} alt="" style={{ width: 72, height: 48, objectFit: "cover", borderRadius: 8 }} />
            <span>{im.kind === "cover" ? "обложка" : "галерея"}</span>
            <button className="btn ghost" onClick={async () => {
              await api.DeleteImage(im.id);
              setImages(await api.Images());
            }}>Убрать</button>
          </div>
        ))}
      </section>
      <section className="card" style={{ marginTop: 16 }}>
        <strong>Отзывы</strong>
        <form className="form" onSubmit={async (e) => {
          e.preventDefault();
          try {
            await api.AddReview(draft.name, draft.body, Number(draft.stars));
            setDraft({ name: "", body: "", stars: 5 });
            setReviews(await api.Reviews());
          } catch (err) { props.onError(textOf(err)); }
        }}>
          <label>Имя<input value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></label>
          <label>Текст<textarea value={draft.body} onChange={(e) => setDraft({ ...draft, body: e.target.value })} /></label>
          <label>Звёзды<input type="number" min={1} max={5} value={draft.stars} onChange={(e) => setDraft({ ...draft, stars: Number(e.target.value) })} /></label>
          <button className="btn">Добавить отзыв</button>
        </form>
        {reviews.map((r) => (
          <div key={r.id} style={{ marginTop: 12 }}>
            <strong>{r.name}</strong> {"★".repeat(r.stars)}
            <p>{r.body}</p>
            <button className="btn ghost" onClick={async () => {
              try { await api.PublishReview(r.id, !r.published); setReviews(await api.Reviews()); }
              catch (err) { props.onError(textOf(err)); }
            }}>{r.published ? "Скрыть" : "Показать на сайте"}</button>
          </div>
        ))}
      </section>
    </>
  );
}
