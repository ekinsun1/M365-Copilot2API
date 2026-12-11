import { useCallback, useEffect, useRef, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import {
  LayoutDashboard, ChartLine, Users, KeyRound, MessageSquare,
  Globe, Settings, LogOut, Menu, Tag, Info, Eye, EyeOff, Lock,
} from "lucide-react";
import {
  api, isLoggedIn, login, wantsRemember, setRemember as setRememberPref,
  type ThemeMode, type VersionInfo, getStoredTheme, applyTheme, formatVersion,
} from "./api";
import { t, setLocale, getLocale, detectLocale, LOCALES, type Locale } from "./i18n";
import { ToastHost, useToasts, ThemeSwitch, VersionModal, type ToastItem, type PushFn } from "./components";
import { DashboardPage } from "./pages/Dashboard";
import { UsagePage } from "./pages/Usage";
import { AccountsPage } from "./pages/Accounts";
import { ApiKeysPage } from "./pages/ApiKeys";
import { ConversationsPage } from "./pages/Conversations";
import { ProxiesPage } from "./pages/Proxies";
import { SettingsPage } from "./pages/Settings";

const NAV = [
  { id: "dashboard", icon: LayoutDashboard, label: "Dashboard" },
  { id: "usage", icon: ChartLine, label: "Usage" },
  { id: "accounts", icon: Users, label: "Accounts" },
  { id: "apikeys", icon: KeyRound, label: "API Keys" },
  { id: "conversations", icon: MessageSquare, label: "Conversations" },
  { id: "proxies", icon: Globe, label: "Proxy Pool" },
  { id: "settings", icon: Settings, label: "Settings" },
] as const;

type PageId = (typeof NAV)[number]["id"];

export default function App() {
  const [authed, setAuthed] = useState<boolean>(() => isLoggedIn());
  const [page, setPage] = useState<PageId>("dashboard");
  const [mobileNav, setMobileNav] = useState(false);
  const { toasts, push, dismiss } = useToasts();
  const [locale, setLocaleState] = useState<Locale>(getLocale());
  const [theme, setTheme] = useState<ThemeMode>(() => getStoredTheme());
  const [versionInfo, setVersionInfo] = useState<VersionInfo>({ version: "dev" });
  const [versionOpen, setVersionOpen] = useState(false);

  const handleTheme = (next: ThemeMode) => {
    setTheme(next);
    applyTheme(next);
  };

  const handleLocale = (next: Locale) => {
    setLocale(next);
    setLocaleState(next);
  };

  useEffect(() => {
    applyTheme(getStoredTheme());
    const l = detectLocale();
    setLocale(l);
    setLocaleState(l);
  }, []);

  useEffect(() => {
    fetch("/api/admin/session", { credentials: "same-origin" })
      .then((r) => r.json())
      .then((d) => {
        setAuthed(!!d.authenticated);
        if (d.version || d.commit || d.buildTime) {
          setVersionInfo((prev) => ({
            ...prev,
            version: d.version || prev.version,
            commit: d.commit ?? prev.commit,
            buildTime: d.buildTime ?? prev.buildTime,
          }));
        }
      })
      .catch(() => setAuthed(false));
  }, []);

  const refreshVersion = useCallback(async () => {
    try {
      const v = await api("/api/version");
      if (v && typeof v === "object") {
        setVersionInfo(v as VersionInfo);
      }
    } catch {}
  }, []);

  useEffect(() => {
    if (authed) refreshVersion();
  }, [authed, refreshVersion]);

  if (!authed) {
    return (
      <LoginScreen
        onSuccess={() => setAuthed(true)}
        push={push}
        toasts={toasts}
        dismiss={dismiss}
        locale={locale}
        onLocale={handleLocale}
        theme={theme}
        onTheme={handleTheme}
        versionInfo={versionInfo}
      />
    );
  }

  const activeNav = NAV.find((n) => n.id === page) ?? NAV[0];
  const verDisplay = formatVersion(versionInfo.version);
  const subVersion =
    versionInfo.commit && versionInfo.commit !== "unknown"
      ? `${versionInfo.commit}${versionInfo.go ? ` · ${versionInfo.go}` : ""}`
      : versionInfo.go || t("Build info");

  return (
    <div className="app">
      <div
        className={`sidebar-backdrop${mobileNav ? " open" : ""}`}
        onClick={() => setMobileNav(false)}
        aria-hidden="true"
      />
      <aside className={`sidebar${mobileNav ? " open" : ""}`}>
        <div className="logo">
          <span className="logo-mark" aria-hidden="true"><span /><span /><span /><span /></span>
          <div className="logo-meta">
            <span className="logo-title">M365 Copilot2API</span>
            <span className="logo-sub">{t("Gateway Console")}</span>
          </div>
        </div>

        <div className="nav-label">{t("Navigation")}</div>
        <nav className="nav" aria-label={t("Navigation")}>
          {NAV.map((n) => (
            <button
              key={n.id}
              type="button"
              className={page === n.id ? "active" : ""}
              onClick={() => {
                setPage(n.id);
                setMobileNav(false);
              }}
              aria-current={page === n.id ? "page" : undefined}
              title={t(n.label)}
            >
              <n.icon size={16} strokeWidth={2} aria-hidden="true" />
              <span>{t(n.label)}</span>
            </button>
          ))}
        </nav>

        <div className="sidebar-foot">
          <button
            type="button"
            className="version-card"
            id="sidebarVersion"
            onClick={() => setVersionOpen(true)}
            title={t("Build info")}
          >
            <div className="version-card-main">
              <span className="version-card-top">
                <Tag size={12} aria-hidden="true" />
                <span>{verDisplay}</span>
              </span>
              <span className="version-card-sub">{subVersion}</span>
            </div>
            <span className="version-card-icon">
              <Info size={14} aria-hidden="true" />
            </span>
          </button>
        </div>
      </aside>

      <div className="main">
        <header className="topbar">
          <div className="topbar-left">
            <button
              type="button"
              className="mobile-menu-btn"
              onClick={() => setMobileNav((v) => !v)}
              aria-label={t("Open menu")}
            >
              <Menu size={17} />
            </button>
            <h1>{t(activeNav.label)}</h1>
          </div>
          <div className="topbar-right">
            <span className="status-pill">
              <span className="status-dot" />
              {t("Running")}
            </span>
            <button
              type="button"
              className="version-pill"
              onClick={() => setVersionOpen(true)}
              title={t("Build info")}
            >
              <Tag size={12} aria-hidden="true" />
              <span>{verDisplay}</span>
            </button>
            <ThemeSwitch theme={theme} onChange={handleTheme} />
            <select
              className="locale-select"
              value={locale}
              onChange={(e) => handleLocale(e.target.value as Locale)}
              aria-label={t("Language")}
            >
              {LOCALES.map((l) => (<option key={l.id} value={l.id}>{l.label}</option>))}
            </select>
            <button
              type="button"
              className="btn btn-sm"
              onClick={async () => {
                await api("/api/admin/logout", { method: "POST" }).catch(() => {});
                try { sessionStorage.clear(); } catch {}
                setAuthed(false);
              }}
            >
              <LogOut size={13} /> {t("Log out")}
            </button>
          </div>
        </header>

        <main className="content">
          <AnimatePresence mode="wait">
            <motion.div
              key={page}
              initial={{ opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -4 }}
              transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            >
              {page === "dashboard" && (
                <DashboardPage
                  push={push}
                  nav={setPage}
                  versionInfo={versionInfo}
                  onOpenVersion={() => setVersionOpen(true)}
                />
              )}
              {page === "usage" && <UsagePage push={push} />}
              {page === "accounts" && <AccountsPage push={push} />}
              {page === "apikeys" && <ApiKeysPage push={push} />}
              {page === "conversations" && <ConversationsPage push={push} />}
              {page === "proxies" && <ProxiesPage push={push} />}
              {page === "settings" && (
                <SettingsPage
                  push={push}
                  versionInfo={versionInfo}
                  onRefreshVersion={refreshVersion}
                  onLocaleChange={handleLocale}
                  locale={locale}
                />
              )}
            </motion.div>
          </AnimatePresence>
        </main>
      </div>

      <AnimatePresence>
        {versionOpen && (
          <VersionModal
            info={versionInfo}
            onClose={() => setVersionOpen(false)}
            onRefresh={refreshVersion}
            push={push}
          />
        )}
      </AnimatePresence>

      <ToastHost toasts={toasts} dismiss={dismiss} />
    </div>
  );
}

function LoginScreen({
  onSuccess,
  push,
  toasts,
  dismiss,
  locale,
  onLocale,
  theme,
  onTheme,
  versionInfo,
}: {
  onSuccess: () => void;
  push: PushFn;
  toasts: ToastItem[];
  dismiss: (id: number) => void;
  locale: Locale;
  onLocale: (l: Locale) => void;
  theme: ThemeMode;
  onTheme: (next: ThemeMode) => void;
  versionInfo: VersionInfo;
}) {
  const [pwd, setPwd] = useState("");
  const [showPwd, setShowPwd] = useState(false);
  const [busy, setBusy] = useState(false);
  const [remember, setRemember] = useState(wantsRemember());
  const pwdRef = useRef<HTMLInputElement>(null);

  const verText = formatVersion(versionInfo.version);
  const commitSuffix =
    versionInfo.commit && versionInfo.commit !== "unknown"
      ? ` · ${versionInfo.commit}`
      : "";

  return (
    <div className="login-shell">
      <motion.div
        initial={{ opacity: 0, y: 12, scale: 0.98 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
        className="login-card"
      >
        <div className="login-top-tools">
          <ThemeSwitch theme={theme} onChange={onTheme} />
          <select
            className="locale-select"
            style={{ display: "inline-block", height: 30 }}
            value={locale}
            onChange={(e) => onLocale(e.target.value as Locale)}
            aria-label={t("Language")}
          >
            {LOCALES.map((l) => (<option key={l.id} value={l.id}>{l.label}</option>))}
          </select>
        </div>

        <div className="login-brand">
          <span className="logo-mark" aria-hidden="true"><span /><span /><span /><span /></span>
          <span className="login-brand-name">M365 Copilot2API</span>
        </div>
        <p className="login-sub">{t("Administrator Login")}</p>

        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy(true);
            try {
              setRememberPref(remember);
              await login(pwd);
              onSuccess();
              push(t("Login successful"), "success");
            } catch (err: any) {
              push(
                err?.message === "admin_login_locked"
                  ? t("Too many failed attempts, try again later")
                  : String(err?.message ?? err),
                "error"
              );
            } finally {
              setBusy(false);
            }
          }}
        >
          <div className="pwd-wrap">
            <div className="input-icon-wrap">
              <Lock size={15} className="input-icon" aria-hidden="true" />
              <input
                ref={pwdRef}
                type={showPwd ? "text" : "password"}
                value={pwd}
                onChange={(e) => setPwd(e.target.value)}
                onAnimationStart={(e) => {
                  if (e.animationName === "onAutoFillStart") setPwd(pwdRef.current?.value ?? "");
                }}
                placeholder={t("Password")}
                autoFocus
                required
                autoComplete="current-password"
                className="form-input"
              />
            </div>
            <button
              type="button"
              className="pwd-toggle"
              onClick={() => setShowPwd((v) => !v)}
              aria-label={t(showPwd ? "Hide password" : "Show password")}
              title={t(showPwd ? "Hide password" : "Show password")}
            >
              {showPwd ? <EyeOff size={15} /> : <Eye size={15} />}
            </button>
          </div>

          <label className="login-remember">
            <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            <span>{t("Remember me for 30 days")}</span>
          </label>

          <button type="submit" className="login-submit" disabled={busy || !pwd}>
            {busy ? "…" : <><KeyRound size={15} /> {t("Sign in")}</>}
          </button>
        </form>

        <div className="login-foot">
          <span>{t("Gateway Console")}</span>
          <span className="badge accent mono">
            <Tag size={11} aria-hidden="true" />
            {verText}{commitSuffix}
          </span>
        </div>
      </motion.div>
      <ToastHost toasts={toasts} dismiss={dismiss} />
    </div>
  );
}
