import { motion, AnimatePresence } from "motion/react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  X, CheckCircle2, AlertCircle, Info, Sun, Moon, Monitor,
  Copy, Check, RefreshCw, ExternalLink,
} from "lucide-react";
import {
  type ThemeMode, type VersionInfo,
  formatVersion, formatBuildTime, formatUptime, isCommitSha,
} from "./api";
import { t } from "./i18n";

export type ToastItem = { id: number; message: string; kind: "success" | "error" | "info" };
export type PushFn = (m: string, k?: "success" | "error" | "info") => void;

export function Toast({
  message,
  kind,
  onClose,
}: {
  message: string;
  kind: "success" | "error" | "info";
  onClose: () => void;
}) {
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  useLayoutEffect(() => {
    const id = setTimeout(() => onCloseRef.current(), 2800);
    return () => clearTimeout(id);
  }, [message]);

  const Icon = kind === "success" ? CheckCircle2 : kind === "error" ? AlertCircle : Info;
  return (
    <motion.div
      layout
      initial={{ opacity: 0, y: 10, scale: 0.96 }}
      animate={{ opacity: 1, y: 0, scale: 1 }}
      exit={{ opacity: 0, y: 6, scale: 0.96 }}
      transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
      className={`toast ${kind}`}
      role="status"
    >
      <Icon size={16} className="toast-icon" aria-hidden="true" style={{ flexShrink: 0 }} />
      <span>{message}</span>
    </motion.div>
  );
}

export function ToastHost({
  toasts,
  dismiss,
}: {
  toasts: ToastItem[];
  dismiss: (id: number) => void;
}) {
  return (
    <div className="toast-stack" aria-live="polite">
      <AnimatePresence>
        {toasts.map((item) => (
          <Toast key={item.id} message={item.message} kind={item.kind} onClose={() => dismiss(item.id)} />
        ))}
      </AnimatePresence>
    </div>
  );
}

export function useToasts() {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const push: PushFn = (message, kind = "info") => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev.slice(-3), { id, message, kind }]);
  };
  const dismiss = (id: number) => setToasts((prev) => prev.filter((item) => item.id !== id));
  return { toasts, push, dismiss };
}

export function Modal({
  title,
  subtitle,
  children,
  onClose,
  width = 500,
}: {
  title: string;
  subtitle?: string;
  children: React.ReactNode;
  onClose: () => void;
  width?: number;
}) {
  const boxRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null;
    boxRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onCloseRef.current();
        return;
      }
      if (e.key !== "Tab" || !boxRef.current) return;
      const focusables = boxRef.current.querySelectorAll<HTMLElement>(
        'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
      );
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const onContainer = document.activeElement === boxRef.current;
      if (e.shiftKey && (document.activeElement === first || onContainer)) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
      previous?.focus?.();
    };
  }, []);

  return (
    <motion.div
      className="modal-overlay"
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.14 }}
      onClick={onClose}
    >
      <motion.div
        ref={boxRef}
        tabIndex={-1}
        className="modal"
        style={{ width: `min(${width}px, calc(100vw - 32px))` }}
        initial={{ opacity: 0, scale: 0.96, y: 8 }}
        animate={{ opacity: 1, scale: 1, y: 0 }}
        exit={{ opacity: 0, scale: 0.97, y: 6 }}
        transition={{ duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label={title}
      >
        <div className="modal-head">
          <div>
            <h3>{title}</h3>
            {subtitle ? <div className="subtitle">{subtitle}</div> : null}
          </div>
          <button type="button" className="modal-close" onClick={onClose} aria-label={t("Close")}>
            <X size={16} />
          </button>
        </div>
        {children}
      </motion.div>
    </motion.div>
  );
}

export function ToggleSwitch({
  checked,
  onChange,
  disabled,
  label,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  label: string;
}) {
  return (
    <label className={`switch-row${disabled ? " disabled" : ""}`}>
      <span className="switch-label">{label}</span>
      <span className="switch-control">
        <input
          type="checkbox"
          checked={checked}
          disabled={disabled}
          onChange={(e) => onChange(e.target.checked)}
        />
        <span className="switch-track">
          <span className="switch-thumb" />
        </span>
      </span>
    </label>
  );
}

export function ThemeSwitch({
  theme,
  onChange,
}: {
  theme: ThemeMode;
  onChange: (next: ThemeMode) => void;
}) {
  const options: { id: ThemeMode; label: string; Icon: typeof Monitor }[] = [
    { id: "system", label: t("System"), Icon: Monitor },
    { id: "light", label: t("Light"), Icon: Sun },
    { id: "dark", label: t("Dark"), Icon: Moon },
  ];
  return (
    <div className="theme-switch" role="group" aria-label={t("Theme")}>
      {options.map(({ id, label, Icon }) => (
        <button
          key={id}
          type="button"
          className={`theme-btn${theme === id ? " active" : ""}`}
          onClick={() => onChange(id)}
          title={`${t("Theme")}: ${label}`}
          aria-label={label}
          aria-pressed={theme === id}
        >
          <Icon size={14} />
        </button>
      ))}
    </div>
  );
}

export function VersionModal({
  info,
  onClose,
  onRefresh,
  push,
}: {
  info: VersionInfo;
  onClose: () => void;
  onRefresh?: () => Promise<void>;
  push: PushFn;
}) {
  const [copied, setCopied] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  const ver = formatVersion(info.version);
  const commit = info.commit && info.commit !== "unknown" ? info.commit : "-";
  const buildTime = formatBuildTime(info.buildTime);
  const goVer = info.go || "-";
  const uptime = formatUptime(info.uptimeSeconds);

  const copyInfo = async () => {
    const lines = [
      `M365 Copilot2API ${ver}`,
      `Commit: ${commit}`,
      `Build Time: ${buildTime}`,
      `Runtime: ${goVer}`,
      `Uptime: ${uptime}`,
    ].join("\n");
    try {
      await navigator.clipboard.writeText(lines);
      setCopied(true);
      push(t("Copied"), "success");
      setTimeout(() => setCopied(false), 1800);
    } catch {
      push(t("Copy failed"), "error");
    }
  };

  const refresh = async () => {
    if (!onRefresh) return;
    setRefreshing(true);
    try {
      await onRefresh();
    } finally {
      setRefreshing(false);
    }
  };

  return (
    <Modal title={t("Build info")} subtitle="M365 Copilot2API" onClose={onClose} width={540}>
      <div className="kv-grid">
        <div className="kv-item">
          <div className="kv-key">{t("Version")}</div>
          <div className="kv-val">
            <span className="badge accent mono">{ver}</span>
          </div>
        </div>
        <div className="kv-item">
          <div className="kv-key">{t("Commit")}</div>
          <div className="kv-val">
            <code className="mono">{commit}</code>
            {isCommitSha(info.commit) ? (
              <a
                className="kv-link"
                href={`https://github.com/ekinsun1/M365-Copilot2API/commit/${info.commit!.trim()}`}
                target="_blank"
                rel="noreferrer"
              >
                {t("View commit")} <ExternalLink size={12} />
              </a>
            ) : null}
          </div>
        </div>
        <div className="kv-item">
          <div className="kv-key">{t("Build time")}</div>
          <div className="kv-val">{buildTime}</div>
        </div>
        <div className="kv-item">
          <div className="kv-key">{t("Runtime")}</div>
          <div className="kv-val mono">{goVer}</div>
        </div>
        <div className="kv-item">
          <div className="kv-key">{t("Uptime")}</div>
          <div className="kv-val">{uptime}</div>
        </div>
        {info.accounts !== undefined ? (
          <div className="kv-item">
            <div className="kv-key">{t("Active accounts")}</div>
            <div className="kv-val">
              {info.accounts}
              {info.proxyPool !== undefined ? (
                <span className="badge">{info.proxyPool} {t("Proxy nodes")}</span>
              ) : null}
            </div>
          </div>
        ) : null}
      </div>
      <div className="modal-actions">
        {onRefresh ? (
          <button type="button" className="btn" disabled={refreshing} onClick={refresh}>
            <RefreshCw size={14} /> {t("Refresh")}
          </button>
        ) : null}
        <button type="button" className="btn" onClick={copyInfo}>
          {copied ? <><Check size={14} /> {t("Copied")}</> : <><Copy size={14} /> {t("Copy build info")}</>}
        </button>
        <button type="button" className="btn primary" onClick={onClose}>
          {t("Close")}
        </button>
      </div>
    </Modal>
  );
}
