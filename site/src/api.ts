export async function send(path: string, body?: unknown, method = body ? "POST" : "GET") {
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return {};
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "не получилось");
  return data;
}

export async function upload(path: string, file: File) {
  const body = new FormData();
  body.append("file", file);
  const res = await fetch(path, { method: "POST", credentials: "same-origin", body });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "не получилось");
  return data as { url: string };
}

export function money(n: number) {
  return `${n.toLocaleString("ru-RU")} ₽`;
}

export function formatPhone(raw: string) {
  const d = raw.replace(/\D/g, "");
  const ten = d.length >= 10 ? d.slice(-10) : d;
  if (ten.length !== 10) return raw;
  return `+7 ${ten.slice(0, 3)} ${ten.slice(3, 6)}-${ten.slice(6, 8)}-${ten.slice(8)}`;
}

export function go(href: string) {
  if (href.startsWith("http")) {
    window.open(href, "_blank", "noreferrer");
    return;
  }
  window.history.pushState({}, "", href);
  window.dispatchEvent(new PopStateEvent("popstate"));
}

export function newId() {
  return crypto.randomUUID();
}
