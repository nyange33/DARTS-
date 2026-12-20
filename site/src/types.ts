export type Settings = { name: string; color: string; address: string; logoUrl?: string };
export type Review = { id: string; name: string; body: string; stars: number; createdAt?: string; masterName?: string };
export type PublicMaster = { id: string; name: string; rating: number; reviews: number };
export type SiteImage = { id: string; kind: string; label: string; url: string };
export type NavItem = { label: string; href: string };
export type FooterLink = { label: string; href: string };
export type FooterColumn = { title: string; links: FooterLink[] };
export type Chrome = {
  nav: NavItem[];
  footer: { columns: FooterColumn[]; note: string };
  phone: string;
  hours: string;
};
export type Block = { id: string; type: string; data: Record<string, unknown> };
export type Page = { slug: string; title: string; blocks: Block[] };
export type AdminPage = {
  slug: string;
  title: string;
  draft: Block[];
  published: Block[];
  publishedAt?: string;
  updatedAt: string;
};
export type Order = {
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
  photos?: { id?: string; url: string }[];
};
export type Message = { id: string; author: string; body: string; createdAt?: string; authorName?: string };
export type SupportChat = {
  id: string;
  visitorName: string;
  orderId?: string;
  orderNumber?: string;
  assignedTo?: string;
  assigneeName?: string;
  lastBody?: string;
};
export type Staff = { needsSetup: boolean; loggedIn: boolean; role: string; login: string; name: string; id: string };

export const FLOW = ["Принят", "Диагностика", "В ремонте", "Готов", "Выдан"];
export const BLOCK_TYPES: { type: string; label: string }[] = [
  { type: "hero", label: "Баннер" },
  { type: "text", label: "Текст" },
  { type: "image", label: "Фото" },
  { type: "gallery", label: "Галерея" },
  { type: "pricelist", label: "Прайс" },
  { type: "contacts", label: "Контакты" },
  { type: "faq", label: "Вопросы" },
  { type: "services", label: "Услуги" },
  { type: "masters", label: "Лучшие мастера" },
];
