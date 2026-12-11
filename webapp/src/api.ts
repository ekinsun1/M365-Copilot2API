const AUTH_KEY = "m365_admin_session";
const THEME_KEY = "m365_theme";

export interface VersionInfo {
  version: string;
  commit?: string;
  buildTime?: string;
  go?: string;
  uptimeSeconds?: number;
  accounts?: number;
  proxyPool?: number;
}

export type ThemeMode = "system" | "light" | "dark";

export function getStoredTheme(): ThemeMode {
  try {
    const v = localStorage.getItem(THEME_KEY);
    if (v === "light" || v === "dark" || v === "system") return v;
  } catch {}
  return "system";
}

export function applyTheme(mode: ThemeMode) {
  try {
    localStorage.setItem(THEME_KEY, mode);
  } catch {}
  if (typeof document !== "undefined") {
    if (mode === "system") {
      document.documentElement.removeAttribute("data-theme");
    } else {
      document.documentElement.setAttribute("data-theme", mode);
    }
  }
}

export function formatVersion(v?: string): string {
  const s = (v ?? "").trim();
  if (!s) return "dev";
  return /^\d/.test(s) ? `v${s}` : s;
}

export function isCommitSha(c?: string): boolean {
  return !!c && /^[0-9a-f]{7,40}$/i.test(c.trim());
}

export function formatBuildTime(iso?: string): string {
  const s = (iso ?? "").trim();
  if (!s || s === "unknown") return "-";
  const d = new Date(s);
  return Number.isNaN(d.getTime()) ? s : d.toLocaleString();
}

export function formatUptime(sec?: number): string {
  if (sec === undefined || sec === null || Number.isNaN(sec) || sec < 0) return "-";
  const total = Math.floor(sec);
  const d = Math.floor(total / 86400);
  const h = Math.floor((total % 86400) / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

export async function api(path: string, opts: { method?: string; body?: string } = {}): Promise<any> {
  const res = await fetch(path, {
    method: opts.method ?? "GET",
    headers: opts.body ? { "Content-Type": "application/json" } : undefined,
    body: opts.body,
    credentials: "same-origin",
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const msg =
      data?.error?.message ??
      data?.message ??
      `HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data;
}

export async function login(password: string): Promise<{ must_change_password?: boolean }> {
  const res = await fetch("/api/admin/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ password }),
    credentials: "same-origin",
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data?.error?.code === "admin_login_locked" ? "admin_login_locked" : data?.error?.message ?? "login failed");
  }
  try {
    if (localStorage.getItem("m365_remember") === "1") {
      sessionStorage.setItem(AUTH_KEY, "1");
    }
  } catch {}
  return data;
}

export function isLoggedIn(): boolean {
  try {
    return sessionStorage.getItem(AUTH_KEY) === "1";
  } catch {
    return false;
  }
}

export function setRemember(on: boolean) {
  try {
    if (on) localStorage.setItem("m365_remember", "1");
    else localStorage.removeItem("m365_remember");
  } catch {}
}

export function wantsRemember(): boolean {
  try {
    return localStorage.getItem("m365_remember") === "1";
  } catch {
    return false;
  }
}
