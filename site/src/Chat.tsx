import { useEffect, useState, type FormEvent } from "react";
import { send } from "./api";
import type { Message, SupportChat } from "./types";

export function SupportWidget(props: { orderId?: string }) {
  const [open, setOpen] = useState(false);
  const [chat, setChat] = useState<SupportChat | null>(null);
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState("");

  async function load() {
    try {
      const current = await send("/api/client/support");
      setChat(current);
      setMessages(await send("/api/client/support/messages"));
    } catch {
      setChat(null);
    }
  }

  useEffect(() => {
    if (!open) return;
    load();
    const timer = window.setInterval(() => { if (chat) load(); }, 5000);
    return () => window.clearInterval(timer);
  }, [open, chat?.id]);

  async function start(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      let created;
      try {
        created = await send("/api/client/support", { name, orderId: props.orderId || "" });
      } catch {
        created = await send("/api/client/support", { name });
      }
      setChat(created);
      setMessages([]);
    } catch (err) {
      setError(err instanceof Error ? err.message : "не получилось");
    }
  }

  return (
    <>
      <button className="chat-fab" id="chat" onClick={() => setOpen((v) => !v)}>{open ? "Закрыть чат" : "Чат с мастером"}</button>
      {open && (
        <div className="chat-panel">
          <strong>Чат поддержки</strong>
          <p className="muted">Напишите мастерской. Если заказ уже открыт, сообщение увидит ваш мастер.</p>
          {error && <p className="error">{error}</p>}
          {!chat ? (
            <form onSubmit={start}>
              <label>Как к вам обращаться<input value={name} onChange={(e) => setName(e.target.value)} placeholder="Имя" /></label>
              <button className="btn">Начать чат</button>
            </form>
          ) : (
            <>
              <div className="chat">
                {messages.map((m) => (
                  <div key={m.id} className={`bubble ${m.author}`}>
                    {m.body}
                    <small>{m.author === "client" ? "Вы" : m.authorName || "Мастер"}</small>
                  </div>
                ))}
              </div>
              <form className="row" onSubmit={async (e) => {
                e.preventDefault();
                if (!text.trim()) return;
                try {
                  await send("/api/client/support/messages", { body: text });
                  setText("");
                  setMessages(await send("/api/client/support/messages"));
                } catch (err) {
                  setError(err instanceof Error ? err.message : "не получилось");
                }
              }}>
                <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Напишите сообщение..." />
                <button className="btn">Отправить</button>
              </form>
            </>
          )}
        </div>
      )}
    </>
  );
}
