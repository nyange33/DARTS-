const jsonHeaders = { "Content-Type": "application/json" };

async function send(path: string, init?: RequestInit) {
  const res = await fetch(path, { credentials: "same-origin", ...init });
  if (res.status === 204) return {};
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "не получилось");
  return data;
}

function fileFromBase64(filename: string, contentBase64: string) {
  const raw = contentBase64.includes(",") ? contentBase64.slice(contentBase64.indexOf(",") + 1) : contentBase64;
  const bin = atob(raw);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return new File([bytes], filename || "photo.jpg");
}

async function upload(path: string, filename: string, contentBase64: string) {
  const body = new FormData();
  body.append("file", fileFromBase64(filename, contentBase64));
  const res = await fetch(path, { method: "POST", credentials: "same-origin", body });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "не получилось");
  return data;
}

export function installBrowserAPI() {
  if (window.go?.main?.App) return;
  const origin = window.location.origin;
  const App = {
    AssetBase: async () => origin,
    ServerURL: async () => origin,
    ConnectionStatus: async () => {
      try {
        const res = await fetch("/api/health");
        const data = await res.json().catch(() => ({}));
        if (!res.ok || data.db === "down") return { ok: false, reason: "нет связи с базой" };
        return { ok: true, reason: "" };
      } catch {
        return { ok: false, reason: "сервер не отвечает" };
      }
    },
    RetryConnection: async () => App.ConnectionStatus(),
    ConnectionSettings: async () => ({ host: "127.0.0.1", port: "5432", user: "darts", password: "", name: "darts", serverUrl: origin }),
    SaveConnectionSettings: async () => { throw new Error("настройки подключения меняются в окне мастера"); },
    AdminStatus: () => send("/api/admin/status"),
    AdminSetup: (password: string) => send("/api/admin/setup", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ password }) }),
    AdminLogin: (password: string) => send("/api/admin/login", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ password }) }),
    Login: (login: string, password: string) => send("/api/admin/login", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ login, password }) }),
    AdminLogout: () => send("/api/admin/logout", { method: "POST" }),
    ListOrders: (query: string, status: string, assignee: string, limit: number, offset: number) =>
      App.ListOrdersSorted(query, status, assignee, "", "", limit, offset),
    ListOrdersSorted: (query: string, status: string, assignee: string, sort: string, dir: string, limit: number, offset: number) => {
      const q = new URLSearchParams({ q: query, status, assignee, sort, dir, limit: String(limit), offset: String(offset) });
      return send("/api/shop/orders?" + q.toString());
    },
    ListChats: (query: string, assignee: string, limit: number, offset: number) => {
      const q = new URLSearchParams({ q: query, assignee, limit: String(limit), offset: String(offset) });
      return send("/api/shop/chats?" + q.toString());
    },
    MarkChatRead: (id: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/read", { method: "POST" }),
    DeleteOrderPhoto: (id: string, photoId: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/photos/" + encodeURIComponent(photoId), { method: "DELETE" }),
    CreateOrder: async (input: unknown, filename: string, contentBase64: string) => {
      const order = await send("/api/shop/orders", { method: "POST", headers: jsonHeaders, body: JSON.stringify(input) });
      if (!contentBase64) return order;
      try {
        return await upload("/api/shop/orders/" + encodeURIComponent(order.id) + "/photo", filename, contentBase64);
      } catch {
        return order;
      }
    },
    GetOrder: (id: string) => send("/api/shop/orders/" + encodeURIComponent(id)),
    SetStatus: (id: string, status: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/status", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ status }) }),
    UndoStatus: (id: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/undo-status", { method: "POST", headers: jsonHeaders, body: JSON.stringify({}) }),
    SetPrice: (id: string, diagnosis: number, repair: number) => send("/api/shop/orders/" + encodeURIComponent(id) + "/price", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ diagnosisAmount: diagnosis, repairAmount: repair }) }),
    ConfirmInPerson: (id: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/confirm", { method: "POST", headers: jsonHeaders, body: JSON.stringify({}) }),
    AssignOrder: (id: string, userId: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/assign", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ userId }) }),
    Messages: (id: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/messages"),
    PostMessage: (id: string, body: string) => send("/api/shop/orders/" + encodeURIComponent(id) + "/messages", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ body }) }),
    SupportChats: () => send("/api/shop/support"),
    SupportMessages: (id: string) => send("/api/shop/support/" + encodeURIComponent(id) + "/messages"),
    PostSupportMessage: (id: string, body: string) => send("/api/shop/support/" + encodeURIComponent(id) + "/messages", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ body }) }),
    Settings: () => send("/api/shop/settings"),
    SaveSettings: (name: string, color: string, address: string) => send("/api/shop/settings", { method: "PUT", headers: jsonHeaders, body: JSON.stringify({ name, color, address }) }),
    Reviews: () => send("/api/shop/reviews"),
    AddReview: (name: string, body: string, stars: number, orderId: string) => send("/api/shop/reviews", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ name, body, stars, orderId }) }),
    LinkReview: (id: string, orderId: string) => send("/api/shop/reviews/" + encodeURIComponent(id) + "/order", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ orderId }) }),
    PublishReview: (id: string, published: boolean) => send("/api/shop/reviews/" + encodeURIComponent(id) + "/publish", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ published }) }),
    MasterStats: (from: string, to: string) => send("/api/admin/stats?from=" + encodeURIComponent(from) + "&to=" + encodeURIComponent(to)),
    Images: () => send("/api/shop/images"),
    Workers: () => send("/api/admin/workers"),
    CreateWorker: (login: string, name: string, password: string) => send("/api/admin/workers", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ login, name, password }) }),
    UpdateWorker: (id: string, login: string, name: string, blocked: boolean) => send("/api/admin/workers/" + encodeURIComponent(id), { method: "POST", headers: jsonHeaders, body: JSON.stringify({ login, name, blocked }) }),
    ResetWorkerPassword: (id: string, password: string) => send("/api/admin/workers/" + encodeURIComponent(id) + "/password", { method: "POST", headers: jsonHeaders, body: JSON.stringify({ password }) }),
    DeleteWorker: (id: string) => send("/api/admin/workers/" + encodeURIComponent(id), { method: "DELETE" }),
    UploadOrderPhoto: (id: string, filename: string, contentBase64: string) => upload("/api/shop/orders/" + encodeURIComponent(id) + "/photo", filename, contentBase64),
    UploadLogo: (filename: string, contentBase64: string) => upload("/api/shop/logo", filename, contentBase64),
    PickAndUploadLogo: async () => { throw new Error("выбор знака открывается в окне мастера"); },
    CreateDatabase: async () => ({ ok: false, reason: "создание базы доступно в окне мастера" }),
    ResetLogo: () => send("/api/shop/logo/reset", { method: "POST", headers: jsonHeaders, body: JSON.stringify({}) }),
    UploadSiteImage: (kind: string, label: string, filename: string, contentBase64: string) =>
      upload("/api/shop/images?kind=" + encodeURIComponent(kind) + "&label=" + encodeURIComponent(label), filename, contentBase64),
    DeleteImage: (id: string) => send("/api/shop/images/" + encodeURIComponent(id), { method: "DELETE" }),
  };
  window.go = { main: { App } };
}
