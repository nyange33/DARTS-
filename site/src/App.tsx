import { useEffect, useState } from "react";
import { go, send } from "./api";
import { BlocksView } from "./Blocks";
import { SupportWidget } from "./Chat";
import { OrderPage, StatusPage } from "./Order";
import { AdminApp } from "./Admin";
import type { Chrome, Page, PublicMaster, Review, Settings, SiteImage } from "./types";

function pathNow() {
  return window.location.pathname.replace(/\/+$/, "") || "/";
}

export default function App() {
  const [path, setPath] = useState(pathNow());
  const [settings, setSettings] = useState<Settings>({ name: "DARTS", color: "#0f766e", address: "" });
  const [chrome, setChrome] = useState<Chrome | null>(null);
  const [images, setImages] = useState<SiteImage[]>([]);
  const [reviews, setReviews] = useState<Review[]>([]);
  const [masters, setMasters] = useState<PublicMaster[]>([]);
  const [page, setPage] = useState<Page | null>(null);
  const [error, setError] = useState("");
  const [menu, setMenu] = useState(false);

  useEffect(() => {
    const onPop = () => setPath(pathNow());
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  useEffect(() => {
    document.documentElement.style.setProperty("--accent", settings.color || "#0f766e");
    document.title = settings.name || "DARTS";
  }, [settings]);

  useEffect(() => {
    Promise.all([
      send("/api/public/settings"),
      send("/api/public/chrome"),
      send("/api/public/images"),
      send("/api/public/reviews"),
      send("/api/public/masters"),
    ]).then(([st, ch, imgs, revs, tops]) => {
      setSettings(st);
      setChrome(ch);
      setImages(imgs || []);
      setReviews(revs || []);
      setMasters(tops || []);
    }).catch((e) => setError(e.message));
  }, []);

  const slug = path === "/" ? "home" : path === "/about" ? "about" : path === "/prices" ? "prices" : path.startsWith("/p/") ? path.slice(3) : "";

  useEffect(() => {
    if (!slug) { setPage(null); return; }
    send("/api/public/pages/" + slug).then(setPage).catch((e) => setError(e.message));
  }, [slug]);

  if (path === "/admin" || path.startsWith("/admin/")) return <AdminApp />;

  const gallery = images.filter((i) => i.kind === "gallery" || i.kind === "cover").map((i) => ({ url: i.url, label: i.label }));
  const orderId = path.startsWith("/order/") ? path.slice(7) : "";

  return (
    <div className="site">
      <header className="top">
        <div className="top-inner">
          <a className="brand" href="/" onClick={(e) => { e.preventDefault(); go("/"); }}>
            <span className="mark">{settings.logoUrl ? <img src={settings.logoUrl} alt="" /> : (settings.name || "DARTS").slice(0, 1)}</span>
            {settings.name}
          </a>
          <button className="menu-btn" onClick={() => setMenu((v) => !v)}>Меню</button>
          <nav className={menu ? "nav open" : "nav"}>
            {(chrome?.nav || []).map((item) => (
              <a key={item.href + item.label} href={item.href} className={path === item.href || (item.href === "/" && path === "/") ? "on" : ""} onClick={(e) => {
                if (item.href.startsWith("http")) return;
                e.preventDefault();
                setMenu(false);
                go(item.href);
              }}>{item.label}</a>
            ))}
          </nav>
          <div className="top-actions">
            <button className="btn" onClick={() => go("/status")}>Статус заказа</button>
          </div>
        </div>
      </header>
      <main className="wrap">
        {error && <p className="error">{error}</p>}
        {path === "/status" && <StatusPage onError={setError} />}
        {orderId && <OrderPage id={orderId} address={settings.address} onError={setError} />}
        {slug && page && (
          <>
            <BlocksView blocks={page.blocks || []} settings={settings} hours={chrome?.hours} phone={chrome?.phone} galleryFallback={gallery} masters={masters} />
            {path === "/" && reviews.length > 0 && (
              <section className="block">
                <h2>Отзывы</h2>
                <div className="services">
                  {reviews.map((r) => (
                    <article className="service" key={r.id}>
                      <strong>{r.name}</strong> <span className="stars">{"★".repeat(r.stars)}</span>
                      {r.masterName && <p className="muted">Мастер: {r.masterName}</p>}
                      <p>{r.body}</p>
                    </article>
                  ))}
                </div>
              </section>
            )}
            {path === "/" && chrome && (
              <section className="block card home-contacts">
                <h2>Как нас найти</h2>
                <p><strong>Адрес:</strong> {settings.address || "Адрес ещё не указан"}</p>
                <p><strong>Часы работы:</strong> {chrome.hours || "Часы работы уточняйте по телефону"}</p>
                {chrome.phone && <p><strong>Телефон:</strong> {chrome.phone}</p>}
              </section>
            )}
          </>
        )}
      </main>
      <footer className="foot">
        <div className="foot-inner foot-grid">
          <div>
            <h3>{settings.name}</h3>
            <p>{chrome?.footer.note}</p>
            <p>{settings.address}</p>
            <p>{chrome?.hours}</p>
            <p>{chrome?.phone}</p>
          </div>
          {(chrome?.footer.columns || []).map((col) => (
            <div key={col.title}>
              <h3>{col.title}</h3>
              <ul>
                {col.links.map((link) => (
                  <li key={link.label}><a href={link.href} onClick={(e) => {
                    if (link.href.startsWith("http")) return;
                    e.preventDefault();
                    go(link.href);
                  }}>{link.label}</a></li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </footer>
      <SupportWidget orderId={orderId || undefined} />
    </div>
  );
}
