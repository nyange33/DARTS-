import { go } from "./api";
import type { Block, PublicMaster, Settings } from "./types";

function text(data: Record<string, unknown>, key: string) {
  const v = data[key];
  return typeof v === "string" ? v : "";
}

export function BlocksView(props: {
  blocks: Block[];
  settings: Settings;
  hours?: string;
  phone?: string;
  galleryFallback?: { url: string; label: string }[];
  masters?: PublicMaster[];
  editable?: boolean;
  onEdit?: (id: string, data: Record<string, unknown>) => void;
}) {
  return (
    <>
      {props.blocks.map((block) => (
        <BlockView
          key={block.id}
          block={block}
          settings={props.settings}
          hours={props.hours}
          phone={props.phone}
          galleryFallback={props.galleryFallback}
          masters={props.masters}
          editable={props.editable}
          onEdit={props.onEdit}
        />
      ))}
    </>
  );
}

function BlockView(props: {
  block: Block;
  settings: Settings;
  hours?: string;
  phone?: string;
  galleryFallback?: { url: string; label: string }[];
  masters?: PublicMaster[];
  editable?: boolean;
  onEdit?: (id: string, data: Record<string, unknown>) => void;
}) {
  const d = props.block.data || {};
  const set = (patch: Record<string, unknown>) => props.onEdit?.(props.block.id, { ...d, ...patch });
  const edit = props.editable;

  if (props.block.type === "hero") {
    const bg = text(d, "bgColor") || props.settings.color || "#0f766e";
    return (
      <section className="hero" style={{ background: bg }}>
        <div>
          {edit ? <input value={text(d, "title")} onChange={(e) => set({ title: e.target.value })} /> : <h1>{text(d, "title")}</h1>}
          {edit ? <textarea value={text(d, "subtitle")} onChange={(e) => set({ subtitle: e.target.value })} /> : <p>{text(d, "subtitle")}</p>}
          {text(d, "buttonText") && (
            <button className="btn" style={{ background: "#fff", color: bg }} onClick={() => !edit && go(text(d, "buttonHref") || "/status")}>
              {edit ? <input value={text(d, "buttonText")} onChange={(e) => set({ buttonText: e.target.value })} /> : text(d, "buttonText")}
            </button>
          )}
        </div>
        {text(d, "imageUrl") ? <img src={text(d, "imageUrl")} alt="" /> : edit ? <p>Фото баннера загружается кнопкой над предпросмотром.</p> : null}
      </section>
    );
  }

  if (props.block.type === "text") {
    return (
      <section className="block card">
        {edit ? <input value={text(d, "title")} onChange={(e) => set({ title: e.target.value })} /> : text(d, "title") ? <h2>{text(d, "title")}</h2> : null}
        {edit ? <textarea rows={5} value={text(d, "body")} onChange={(e) => set({ body: e.target.value })} /> : <p>{text(d, "body")}</p>}
      </section>
    );
  }

  if (props.block.type === "image") {
    return (
      <section className="block photo card">
        {text(d, "url") ? <img src={text(d, "url")} alt={text(d, "alt")} /> : <p className="muted">Фото ещё не загружено</p>}
        {text(d, "caption") && <p className="muted">{text(d, "caption")}</p>}
      </section>
    );
  }

  if (props.block.type === "gallery") {
    const images = Array.isArray(d.images) ? (d.images as { url: string; alt?: string; caption?: string }[]) : [];
    const fallback = images.length === 0 ? props.galleryFallback || [] : [];
    return (
      <section className="block">
        {text(d, "title") && <h2>{text(d, "title")}</h2>}
        <div className="gallery-grid">
          {images.map((im, i) => (
            <figure key={im.url + i} className="card" style={{ padding: 8 }}>
              <img src={im.url} alt={im.alt || ""} />
              {im.caption && <figcaption className="muted">{im.caption}</figcaption>}
            </figure>
          ))}
          {fallback.map((im) => (
            <figure key={im.url} className="card" style={{ padding: 8 }}>
              <img src={im.url} alt={im.label} />
            </figure>
          ))}
        </div>
        {images.length === 0 && fallback.length === 0 && <p className="muted">Снимки появятся, когда мастерская их загрузит.</p>}
      </section>
    );
  }

  if (props.block.type === "pricelist") {
    const rows = Array.isArray(d.rows) ? (d.rows as { name: string; price: string; note?: string }[]) : [];
    return (
      <section className="block card">
        {edit ? <input value={text(d, "title")} onChange={(e) => set({ title: e.target.value })} /> : <h2>{text(d, "title")}</h2>}
        <table className="price">
          <thead><tr><th>Услуга</th><th>Цена</th><th>Примечание</th></tr></thead>
          <tbody>
            {rows.map((row, i) => (
              <tr key={i}>
                <td>{edit ? <input value={row.name} onChange={(e) => {
                  const next = rows.slice(); next[i] = { ...row, name: e.target.value }; set({ rows: next });
                }} /> : row.name}</td>
                <td>{edit ? <input value={row.price} onChange={(e) => {
                  const next = rows.slice(); next[i] = { ...row, price: e.target.value }; set({ rows: next });
                }} /> : row.price}</td>
                <td>{edit ? <input value={row.note || ""} onChange={(e) => {
                  const next = rows.slice(); next[i] = { ...row, note: e.target.value }; set({ rows: next });
                }} /> : row.note}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {edit && <button className="ghost" type="button" onClick={() => set({ rows: [...rows, { name: "Новая услуга", price: "0 ₽", note: "" }] })}>Добавить строку</button>}
      </section>
    );
  }

  if (props.block.type === "faq") {
    const items = Array.isArray(d.items) ? (d.items as { q: string; a: string }[]) : [];
    return (
      <section className="block" id="faq">
        {text(d, "title") && <h2>{text(d, "title")}</h2>}
        <div className="list">
          {items.map((it, i) => (
            <details className="faq-item" key={i} open={edit}>
              <summary>{edit ? <input value={it.q} onChange={(e) => {
                const next = items.slice(); next[i] = { ...it, q: e.target.value }; set({ items: next });
              }} /> : it.q}</summary>
              {edit ? <textarea value={it.a} onChange={(e) => {
                const next = items.slice(); next[i] = { ...it, a: e.target.value }; set({ items: next });
              }} /> : <p>{it.a}</p>}
            </details>
          ))}
        </div>
        {edit && <button className="ghost" type="button" onClick={() => set({ items: [...items, { q: "Новый вопрос", a: "Ответ" }] })}>Добавить вопрос</button>}
      </section>
    );
  }

  if (props.block.type === "contacts") {
    const address = text(d, "address") || props.settings.address;
    const phone = props.phone || text(d, "phone") || "";
    const hours = props.hours || text(d, "hours") || "";
    const map = address ? `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(address)}` : "";
    return (
      <section className="block" id="contacts">
        {text(d, "title") && <h2>{text(d, "title")}</h2>}
        <div className="contacts">
          <div className="card">
            {edit ? <input value={text(d, "address")} placeholder="Адрес" onChange={(e) => set({ address: e.target.value })} /> : <p><strong>Адрес:</strong> {address || "Адрес ещё не указан"}</p>}
            {edit ? <input value={text(d, "phone")} placeholder="Телефон" onChange={(e) => set({ phone: e.target.value })} /> : phone ? <p><strong>Телефон:</strong> {phone}</p> : null}
            {edit ? <input value={text(d, "hours")} placeholder="Часы работы" onChange={(e) => set({ hours: e.target.value })} /> : hours ? <p><strong>Часы работы:</strong> {hours}</p> : null}
          </div>
          {d.showMap !== false && (
            <a className="map" href={map || undefined} target={map ? "_blank" : undefined} rel="noreferrer">
              <strong>Где забрать</strong>
              <p>{address || "Адрес ещё не указан"}</p>
              <span className="muted">Одна точка мастерской. Маршрут не строим.</span>
            </a>
          )}
        </div>
      </section>
    );
  }

  if (props.block.type === "services") {
    const items = Array.isArray(d.items) ? (d.items as { title: string; text: string }[]) : [];
    return (
      <section className="block">
        {text(d, "title") && <h2>{text(d, "title")}</h2>}
        <div className="services">
          {items.map((it, i) => (
            <article className="service" key={i}>
              {edit ? <input value={it.title} onChange={(e) => {
                const next = items.slice(); next[i] = { ...it, title: e.target.value }; set({ items: next });
              }} /> : <strong>{it.title}</strong>}
              {edit ? <textarea value={it.text} onChange={(e) => {
                const next = items.slice(); next[i] = { ...it, text: e.target.value }; set({ items: next });
              }} /> : <p className="muted">{it.text}</p>}
            </article>
          ))}
        </div>
      </section>
    );
  }

  if (props.block.type === "masters") {
    const enabled = d.enabled !== false;
    if (!enabled && !edit) return null;
    const limit = typeof d.limit === "number" && d.limit > 0 ? d.limit : 5;
    const list = (props.masters || []).slice(0, limit);
    return (
      <section className="block">
        {edit ? <input value={text(d, "title")} onChange={(e) => set({ title: e.target.value })} /> : text(d, "title") ? <h2>{text(d, "title")}</h2> : <h2>Лучшие мастера</h2>}
        {edit && (
          <label className="masters-toggle">
            <input type="checkbox" checked={enabled} onChange={(e) => set({ enabled: e.target.checked })} />
            Показывать на сайте
          </label>
        )}
        {!enabled && edit && <p className="muted">Блок скрыт. Включите показ, чтобы клиент его увидел.</p>}
        <div className="services">
          {list.map((m) => (
            <article className="service" key={m.id}>
              <strong>{m.name}</strong>
              <p className="muted">{m.rating.toFixed(1)} · отзывов: {m.reviews}</p>
            </article>
          ))}
        </div>
        {list.length === 0 && <p className="muted">Пока нет опубликованных отзывов о мастерах.</p>}
      </section>
    );
  }

  return null;
}

export function emptyBlock(type: string): Block {
  const id = crypto.randomUUID();
  const data: Record<string, unknown> = {};
  if (type === "hero") Object.assign(data, { title: "Новый баннер", subtitle: "", buttonText: "Подробнее", buttonHref: "/status", bgColor: "#0F766E" });
  if (type === "text") Object.assign(data, { title: "Заголовок", body: "Текст блока" });
  if (type === "image") Object.assign(data, { url: "", alt: "", caption: "" });
  if (type === "gallery") Object.assign(data, { title: "Галерея", images: [] });
  if (type === "pricelist") Object.assign(data, { title: "Прайс", rows: [{ name: "Услуга", price: "0 ₽", note: "" }] });
  if (type === "contacts") Object.assign(data, { title: "Контакты", address: "", phone: "", hours: "", showMap: true });
  if (type === "faq") Object.assign(data, { title: "Вопросы", items: [{ q: "Вопрос", a: "Ответ" }] });
  if (type === "services") Object.assign(data, { title: "Услуги", items: [{ title: "Услуга", text: "" }] });
  if (type === "masters") Object.assign(data, { title: "Лучшие мастера", limit: 5, enabled: true });
  return { id, type, data };
}
