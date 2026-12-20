import { useEffect, useState, type FormEvent } from "react";
import { formatPhone, go, money, send } from "./api";
import { FLOW, type Message, type Order } from "./types";

const PHONE_KEY = "potok-phone";
const LOOKUP_KEY = "darts-last-lookup";

export function StatusPage(props: { onError: (s: string) => void }) {
  const [tab, setTab] = useState<"number" | "phone">("number");
  const [phone, setPhone] = useState(localStorage.getItem(PHONE_KEY) || "");
  const [number, setNumber] = useState(localStorage.getItem(LOOKUP_KEY) || "");
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const saved = localStorage.getItem(PHONE_KEY);
    if (!saved) return;
    send("/api/client/orders").then((data) => {
      setOrders(data.orders || []);
      setPhone(saved);
    }).catch(() => {});
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    props.onError("");
    try {
      if (tab === "phone") {
        const data = await send("/api/client/by-phone", { phone });
        localStorage.setItem(PHONE_KEY, phone);
        if (data.error) {
          setOrders([]);
          props.onError(data.error);
        } else {
          setOrders(data.orders || []);
        }
      } else {
        localStorage.setItem(LOOKUP_KEY, number);
        const found = await send("/api/client/by-number", { number });
        go("/order/" + found.id);
      }
    } catch (err) {
      props.onError(err instanceof Error ? err.message : "не получилось");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section>
      <h1>Статус заказа</h1>
      <p className="lead">Введите номер с квитанции или телефон, который называли в мастерской. Пароля нет.</p>
      <div className="card" style={{ maxWidth: 520 }}>
        <div className="tabs">
          <button className={tab === "number" ? "on" : ""} type="button" onClick={() => { setTab("number"); props.onError(""); }}>По номеру заказа</button>
          <button className={tab === "phone" ? "on" : ""} type="button" onClick={() => { setTab("phone"); props.onError(""); }}>По телефону</button>
        </div>
        <form onSubmit={submit}>
          {tab === "phone" ? (
            <label>Телефон<input value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+7 900 123-45-67" required /></label>
          ) : (
            <label>Номер заказа<input value={number} onChange={(e) => setNumber(e.target.value)} placeholder="104821 или #104821" required /></label>
          )}
          <button className="btn" disabled={busy}>{busy ? "Ищу…" : "Показать заказ"}</button>
        </form>
      </div>
      {orders && (
        <div style={{ marginTop: 22 }}>
          <h2>Мои заказы</h2>
          <p className="lead">Телефон {formatPhone(phone)}. Статус обновляется сам.</p>
          {orders.length === 0 ? <p className="card">Заказов с этим телефоном нет</p> : (
            <div className="list">
              {orders.map((item) => (
                <button key={item.id} className="order" onClick={() => go("/order/" + item.id)}>
                  <span>
                    <strong>#{item.number} · {item.model}</strong>
                    <span className="muted">{item.phrase || "Ещё в работе."} · {money(item.total)}</span>
                  </span>
                  <span className={`badge st-${item.status}`}>{item.status}</span>
                </button>
              ))}
            </div>
          )}
        </div>
      )}
    </section>
  );
}

export function OrderPage(props: { id: string; address: string; onError: (s: string) => void }) {
  const [order, setOrder] = useState<Order | null>(null);
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const current = order ? FLOW.indexOf(order.status) : -1;

  async function refresh() {
    const [list, fresh] = await Promise.all([
      send(`/api/client/orders/${props.id}/messages`),
      send(`/api/client/orders/${props.id}`),
    ]);
    setMessages(list || []);
    setOrder(fresh);
  }

  useEffect(() => {
    refresh().catch((e) => props.onError(e.message));
    const timer = setInterval(() => refresh().catch(() => {}), 5000);
    return () => clearInterval(timer);
  }, [props.id]);

  if (!order) return <p className="lead">Открываю заказ…</p>;
  const canDecide = order.status === "Диагностика" && !order.priceConfirmed;
  const mapHref = props.address ? `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(props.address)}` : "";

  return (
    <section className={order.status === "Готов" ? "ready" : ""}>
      <button className="ghost" onClick={() => go("/status")}>К поиску</button>
      <h1 style={{ marginTop: 14 }}>Заказ #{order.number}</h1>
      <p className="lead">{order.model}. {order.phrase || "Ещё в работе."}</p>
      <div className="grid">
        <div className="card">
          <p className="muted">Ваш заказ</p>
          <h2>{order.model}</h2>
          {order.status === "Отменён" ? <p className="badge">Заказ отменён</p> : (
            <div className="steps">
              {FLOW.map((st, i) => <span key={st} className={`step ${i === current ? "on" : ""} ${i < current ? "done" : ""}`}>{st === "В ремонте" ? "Ремонт" : st}</span>)}
            </div>
          )}
          {(order.photos?.length ? order.photos : order.photoUrl ? [{ url: order.photoUrl }] : []).map((photo) => (
            <img key={photo.url} className="cover" src={photo.url} alt="Устройство" />
          ))}
          <p>Диагностика {money(order.diagnosisAmount)} · ремонт {money(order.repairAmount)}</p>
          <h2>{money(order.total)}</h2>
          <p className="muted">{order.priceConfirmed ? "Цена подтверждена." : "Это ориентир, пока цена не подтверждена."}</p>
          {canDecide && (
            <div className="row">
              <button className="btn" onClick={async () => {
                try { setOrder(await send(`/api/client/orders/${order.id}/confirm`)); }
                catch (e) { props.onError(e instanceof Error ? e.message : "не получилось"); }
              }}>Подтвердить цену</button>
              <button className="ghost" onClick={async () => {
                try { setOrder(await send(`/api/client/orders/${order.id}/reject`)); }
                catch (e) { props.onError(e instanceof Error ? e.message : "не получилось"); }
              }}>Отказаться от ремонта</button>
            </div>
          )}
          <div className="chat-head">
            <h2>Чат по заказу</h2>
            <p className="muted">Пишите мастеру, который ведёт этот ремонт.</p>
          </div>
          <div className="chat">
            {messages.map((m) => (
              <div key={m.id} className={`bubble ${m.author}`}>
                {m.body}
                <small>{m.author === "client" ? "Вы" : m.author === "system" ? "Мастерская" : "Мастер"}</small>
              </div>
            ))}
          </div>
          <form className="row" onSubmit={async (e) => {
            e.preventDefault();
            if (!text.trim()) return;
            try {
              await send(`/api/client/orders/${order.id}/messages`, { body: text });
              setText("");
              setMessages(await send(`/api/client/orders/${order.id}/messages`));
            } catch (err) {
              props.onError(err instanceof Error ? err.message : "не получилось");
            }
          }}>
            <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Напишите сообщение..." />
            <button className="btn">Отправить</button>
          </form>
        </div>
        <a className="card map address" href={mapHref || undefined} target={mapHref ? "_blank" : undefined} rel="noreferrer">
          <strong>Где забрать</strong>
          <p>{props.address || "Адрес ещё не указан"}</p>
          {mapHref && <span className="muted">Открыть на Google Картах</span>}
        </a>
      </div>
    </section>
  );
}
