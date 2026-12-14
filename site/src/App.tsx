import { useEffect, useState, type FormEvent } from "react";

type Settings = { name: string; color: string; address: string; logoUrl?: string };
type Order = {
  id: string;
  number: string;
  clientName: string;
  model: string;
  diagnosisAmount: number;
  repairAmount: number;
  total: number;
  priceConfirmed: boolean;
  status: string;
  phrase?: string;
  photoUrl?: string;
};
type Message = { id: string; author: string; body: string };
type Review = { id: string; name: string; body: string; stars: number };
type Image = { id: string; kind: string; label: string; url: string };

const FLOW = ["Принят", "Диагностика", "В ремонте", "Готов", "Выдан"];
const PHONE_KEY = "potok-phone";

async function send(path: string, body?: unknown, method = body ? "POST" : "GET") {
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "не получилось");
  return data;
}

function money(n: number) {
  return `${n.toLocaleString("ru-RU")} ₽`;
}

export default function App() {
  const [settings, setSettings] = useState<Settings>({ name: "DARTS", color: "#2F6FED", address: "" });
  const [images, setImages] = useState<Image[]>([]);
  const [reviews, setReviews] = useState<Review[]>([]);
  const [phone, setPhone] = useState(localStorage.getItem(PHONE_KEY) || "");
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [order, setOrder] = useState<Order | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    document.documentElement.style.setProperty("--accent", settings.color);
    document.title = settings.name || "DARTS";
  }, [settings]);

  useEffect(() => {
    Promise.all([
      send("/api/public/settings"),
      send("/api/public/images"),
      send("/api/public/reviews"),
    ]).then(([st, imgs, revs]) => {
      setSettings(st);
      setImages(imgs || []);
      setReviews(revs || []);
    }).catch((e) => setError(e.message)).finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    const saved = localStorage.getItem(PHONE_KEY);
    if (saved) loginPhone(saved);
  }, []);

  async function loginPhone(value: string) {
    setError("");
    const data = await send("/api/client/by-phone", { phone: value });
    localStorage.setItem(PHONE_KEY, value);
    setPhone(value);
    setOrder(null);
    if (data.error) {
      setOrders([]);
      setError("");
      return;
    }
    localStorage.setItem(PHONE_KEY, value);
    setPhone(value);
    setOrders(data.orders || []);
    setOrder(null);
  }

  function logout() {
    void send("/api/client/logout", {});
    localStorage.removeItem(PHONE_KEY);
    setPhone("");
    setOrders(null);
    setOrder(null);
    setError("");
  }

  const cover = images.find((i) => i.kind === "cover");
  const gallery = images.filter((i) => i.kind === "gallery");
  const showingList = orders !== null && !order;

  useEffect(() => {
    if (!showingList) return;
    const timer = window.setInterval(() => {
      send("/api/client/orders")
        .then((data) => setOrders(data.orders || []))
        .catch(() => {});
    }, 8000);
    return () => window.clearInterval(timer);
  }, [showingList]);

  return (
    <div className="shell">
      <header>
        <div className="brand">
          <div className="mark">{settings.logoUrl ? <img src={settings.logoUrl} alt="" /> : (settings.name || "DARTS").slice(0, 1)}</div>
          {settings.name}
        </div>
        {orders && <button className="ghost" onClick={logout}>Выйти</button>}
      </header>
      {error && <p className="error">{error}</p>}
      {loading && <p className="lead">Открываю мастерскую…</p>}
      {!loading && !orders && !order && (
        <Login
          settings={settings}
          cover={cover?.url}
          gallery={gallery}
          reviews={reviews}
          onPhone={async (value) => { try { await loginPhone(value); } catch (e) { setError(e instanceof Error ? e.message : "не получилось"); } }}
          onNumber={async (number) => {
            setError("");
            try {
              const found = await send("/api/client/by-number", { number });
              setOrder(found);
              setOrders(null);
            } catch (e) {
              setError(e instanceof Error ? e.message : "Заказ не найден");
            }
          }}
        />
      )}
      {orders && !order && (
        <section>
          <h1>Мои заказы</h1>
          <p className="lead">Телефон {phone}. Статус обновляется сам.</p>
          {orders.length === 0 ? <p className="card">Заказов с этим телефоном нет</p> : (
            <div className="list">
              {orders.map((item) => (
                <button key={item.id} className="order" onClick={() => setOrder(item)}>
                  <strong>#{item.number} · {item.model}</strong>
                  <span className="muted">{item.phrase || "Ещё в работе."}</span>
                </button>
              ))}
            </div>
          )}
        </section>
      )}
      {order && (
        <OrderPage
          order={order}
          address={settings.address}
          onBack={() => { setOrder(null); if (!orders && phone) loginPhone(phone); }}
          onChange={setOrder}
          onError={setError}
        />
      )}
    </div>
  );
}

function Login(props: {
  settings: Settings;
  cover?: string;
  gallery: Image[];
  reviews: Review[];
  onPhone: (phone: string) => Promise<void>;
  onNumber: (number: string) => Promise<void>;
}) {
  const [tab, setTab] = useState<"phone" | "number">("phone");
  const [phone, setPhone] = useState("");
  const [number, setNumber] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      if (tab === "phone") await props.onPhone(phone);
      else await props.onNumber(number);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid">
      <section className="card">
        {props.cover && <img className="cover" src={props.cover} alt="" />}
        {props.gallery.length > 0 && (
          <div className="gallery">
            {props.gallery.map((im) => <img key={im.id} src={im.url} alt={im.label || ""} />)}
          </div>
        )}
        <h1>{props.settings.name}</h1>
        <p className="lead">Посмотрите, готов ли ремонт. Вход по телефону, который называли в мастерской, или по номеру заказа.</p>
        <div className="tabs">
          <button className={tab === "phone" ? "on" : ""} type="button" onClick={() => setTab("phone")}>По телефону</button>
          <button className={tab === "number" ? "on" : ""} type="button" onClick={() => setTab("number")}>По номеру заказа</button>
        </div>
        <form onSubmit={submit}>
          {tab === "phone" ? (
            <label>Телефон<input value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+7 900 123-45-67" required /></label>
          ) : (
            <label>Номер заказа<input value={number} onChange={(e) => setNumber(e.target.value)} placeholder="104821 или #104821" required /></label>
          )}
          <button className="btn" disabled={busy}>{busy ? "Ищу…" : "Показать заказ"}</button>
        </form>
      </section>
      <section>
        {props.reviews.length === 0 ? <p className="lead">Отзывы появятся, когда мастерская их опубликует.</p> : props.reviews.map((r) => (
          <article className="card" key={r.id} style={{ marginBottom: 10 }}>
            <strong>{r.name}</strong> <span className="stars">{"★".repeat(r.stars)}</span>
            <p>{r.body}</p>
          </article>
        ))}
      </section>
    </div>
  );
}

function OrderPage(props: {
  order: Order;
  address: string;
  onBack: () => void;
  onChange: (o: Order) => void;
  onError: (s: string) => void;
}) {
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const current = FLOW.indexOf(props.order.status);

  async function refresh() {
    const [list, fresh] = await Promise.all([
      send(`/api/client/orders/${props.order.id}/messages`),
      send(`/api/client/orders/${props.order.id}`),
    ]);
    setMessages(list || []);
    props.onChange(fresh);
  }

  useEffect(() => {
    refresh().catch((e) => props.onError(e.message));
    const timer = setInterval(() => refresh().catch(() => {}), 5000);
    return () => clearInterval(timer);
  }, [props.order.id]);

  const canDecide = props.order.status === "Диагностика" && !props.order.priceConfirmed;
  const mapHref = props.address
    ? `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(props.address)}`
    : "";

  return (
    <section className={props.order.status === "Готов" ? "ready" : ""}>
      <button className="ghost" onClick={props.onBack}>Назад</button>
      <h1 style={{ marginTop: 14 }}>#{props.order.number}</h1>
      <p className="lead">{props.order.model}. {props.order.phrase || "Ещё в работе."}</p>
      <div className="grid">
        <div className="card">
          {props.order.status === "Отменён" ? <p>Заказ отменён.</p> : (
            <div className="steps">
              {FLOW.map((st, i) => <span key={st} className={`step ${i === current ? "on" : ""} ${i < current ? "done" : ""}`}>{st === "В ремонте" ? "Ремонт" : st}</span>)}
            </div>
          )}
          {props.order.photoUrl && <img className="cover" src={props.order.photoUrl} alt="Устройство" />}
          <p>Диагностика {money(props.order.diagnosisAmount)} · ремонт {money(props.order.repairAmount)}</p>
          <h2 style={{ margin: "8px 0" }}>{money(props.order.total)}</h2>
          <p className="muted">{props.order.priceConfirmed ? "Цена подтверждена." : "Это ориентир, пока цена не подтверждена."}</p>
          {canDecide && (
            <div className="row">
              <button className="btn" onClick={async () => {
                try { props.onChange(await send(`/api/client/orders/${props.order.id}/confirm`)); }
                catch (e) { props.onError(e instanceof Error ? e.message : "не получилось"); }
              }}>Подтвердить цену</button>
              <button className="ghost" onClick={async () => {
                try { props.onChange(await send(`/api/client/orders/${props.order.id}/reject`)); }
                catch (e) { props.onError(e instanceof Error ? e.message : "не получилось"); }
              }}>Отказаться</button>
            </div>
          )}
          <div className="chat">
            {messages.map((m) => <div key={m.id} className={`bubble ${m.author}`}>{m.body}</div>)}
          </div>
          <form className="row" onSubmit={async (e) => {
            e.preventDefault();
            if (!text.trim()) return;
            try {
              await send(`/api/client/orders/${props.order.id}/messages`, { body: text });
              setText("");
              setMessages(await send(`/api/client/orders/${props.order.id}/messages`));
            } catch (err) {
              props.onError(err instanceof Error ? err.message : "не получилось");
            }
          }}>
            <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Написать в мастерскую" />
            <button className="btn">Отправить</button>
          </form>
        </div>
        <a className="card map address" href={mapHref || undefined} target={mapHref ? "_blank" : undefined} rel="noreferrer">
          <strong>Забрать</strong>
          <p>{props.address || "Адрес ещё не указан"}</p>
          {mapHref && <span className="muted">Открыть на Google Картах</span>}
        </a>
      </div>
    </section>
  );
}
