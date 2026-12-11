import { useCallback, useEffect, useState } from "react";
import {
  Flame, TrendingUp, Activity, PiggyBank, Plus, Key, Trash2,
  RefreshCw, ArrowRight, Tag, Clock,
} from "lucide-react";
import { api, formatVersion, formatUptime, type VersionInfo } from "../api";
import { type PushFn } from "../components";
import { t } from "../i18n";
import { fmtTok } from "./Usage";

function statusBadgeClass(status?: number | string): string {
  const n = Number(status);
  if (!Number.isNaN(n)) {
    if (n >= 200 && n < 300) return "badge online mono";
    if (n >= 400) return "badge danger mono";
  }
  const s = String(status ?? "").toLowerCase();
  if (s === "ok" || s === "success") return "badge online mono";
  if (s === "error" || s === "fail") return "badge danger mono";
  return "badge mono";
}

export function DashboardPage({
  push,
  nav,
  versionInfo,
  onOpenVersion,
}: {
  push: PushFn;
  nav: (id: "accounts" | "apikeys" | "conversations") => void;
  versionInfo: VersionInfo;
  onOpenVersion: () => void;
}) {
  const [stats, setStats] = useState<any>(null);
  const [day, setDay] = useState<any>(null);
  const [all, setAll] = useState<any>(null);
  const [logs, setLogs] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      const [s, d, a, l] = await Promise.all([
        api("/api/stats"),
        api("/api/usage?days=1"),
        api("/api/usage?days=365"),
        api("/api/usage/logs?limit=6&offset=0"),
      ]);
      setStats(s);
      setDay(d?.stats?.summary ?? {});
      setAll(a?.stats?.summary ?? {});
      setLogs(l?.logs ?? []);
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    load();
    const id = setInterval(load, 20000);
    return () => clearInterval(id);
  }, [load]);

  const cache = stats?.stats ?? {};
  const hitRate = Math.max(0, Math.min(100, Math.round(cache?.hit_rate ?? 0)));

  const overview = [
    {
      Icon: Flame,
      tone: "blue",
      label: t("Last 24 hours"),
      value: fmtTok(day?.tokens),
      sub: `${fmtTok(day?.requests)} ${t("requests")}`,
    },
    {
      Icon: TrendingUp,
      tone: "purple",
      label: t("All-time usage"),
      value: fmtTok(all?.tokens),
      sub: `${fmtTok(all?.requests)} ${t("requests")}`,
    },
    {
      Icon: Activity,
      tone: "green",
      label: t("Request count"),
      value: fmtTok(all?.today_tokens),
      sub: `${fmtTok(all?.today_requests)} ${t("Today")}`,
    },
    {
      Icon: PiggyBank,
      tone: "orange",
      label: t("Cache hits"),
      value: fmtTok(cache?.tokens_saved),
      sub: `${t("Hit rate")} ${hitRate}%`,
    },
  ];

  const cards = [
    { label: "Total sessions", value: stats?.conv_cache?.cached_conversations ?? 0, unit: "total" },
    { label: "Cache hits", value: fmtTok(cache?.cache_hits), unit: "hits" },
    { label: "Hit rate", value: hitRate, unit: "%", progress: hitRate },
    { label: "Tokens saved", value: fmtTok(cache?.tokens_saved), unit: "saved" },
  ];

  return (
    <div className="page-stack">
      <div className="page-head">
        <div>
          <h2 className="page-title">{t("Dashboard")}</h2>
          <p className="page-sub">{t("Overview & real-time telemetry")} · {t("Auto-refreshing every 20s")}</p>
        </div>
        <div className="page-actions">
          <button type="button" className="version-pill" onClick={onOpenVersion} title={t("Build info")}>
            <Tag size={12} aria-hidden="true" />
            <span>{formatVersion(versionInfo.version)}</span>
            {versionInfo.uptimeSeconds !== undefined ? (
              <span style={{ color: "var(--muted)", fontWeight: 500, display: "inline-flex", alignItems: "center", gap: 3 }}>
                · <Clock size={11} aria-hidden="true" /> {formatUptime(versionInfo.uptimeSeconds)}
              </span>
            ) : null}
          </button>
          <button type="button" className="btn btn-sm" onClick={load}>
            <RefreshCw size={13} /> {t("Refresh")}
          </button>
        </div>
      </div>

      <div className="kpi-grid">
        {overview.map((o) => (
          <div className="kpi-card" key={o.label}>
            <div className="kpi-top">
              <span className="kpi-label">{o.label}</span>
              <span className={`kpi-icon ${o.tone}`}><o.Icon size={16} aria-hidden="true" /></span>
            </div>
            <span className="kpi-value">{o.value}</span>
            <span className="kpi-sub">{o.sub}</span>
          </div>
        ))}
      </div>

      <div className="stat-strip">
        {cards.map((c) => (
          <div className="stat-cell" key={c.label}>
            <span className="kpi-label">{t(c.label)}</span>
            <div className="stat-value-row">
              <span className="stat-value">{String(c.value)}</span>
              <span className="stat-unit">{c.unit === "%" ? "%" : t(c.unit)}</span>
            </div>
            {c.progress !== undefined ? (
              <div className="stat-bar" aria-hidden="true">
                <span style={{ width: `${c.progress}%` }} />
              </div>
            ) : null}
          </div>
        ))}
      </div>

      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("Quick actions")}</span>
        </div>
        <div className="card-body">
          <div className="quick-grid">
            <button type="button" className="quick-action" onClick={() => nav("accounts")}>
              <span className="quick-action-icon blue"><Plus size={18} aria-hidden="true" /></span>
              <span className="quick-action-text">
                <h4>{t("Add account")}</h4>
                <p>{t("Sign in via Microsoft OAuth")}</p>
              </span>
              <ArrowRight size={15} className="quick-action-arrow" aria-hidden="true" />
            </button>
            <button type="button" className="quick-action" onClick={() => nav("apikeys")}>
              <span className="quick-action-icon green"><Key size={18} aria-hidden="true" /></span>
              <span className="quick-action-text">
                <h4>{t("Create API key")}</h4>
                <p>{t("Generate a key for API access")}</p>
              </span>
              <ArrowRight size={15} className="quick-action-arrow" aria-hidden="true" />
            </button>
            <button type="button" className="quick-action" onClick={() => nav("conversations")}>
              <span className="quick-action-icon purple"><Trash2 size={18} aria-hidden="true" /></span>
              <span className="quick-action-text">
                <h4>{t("Clean conversations")}</h4>
                <p>{t("Delete conversations you no longer need")}</p>
              </span>
              <ArrowRight size={15} className="quick-action-arrow" aria-hidden="true" />
            </button>
          </div>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("Recent requests")}</span>
          <span className="card-head-sub">{logs.length} {t("total")}</span>
        </div>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t("Time")}</th>
                <th>{t("Model")}</th>
                <th>{t("Endpoint")}</th>
                <th>{t("Tokens")}</th>
                <th>{t("Status")}</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <tr><td colSpan={5} className="empty">{t("Loading")}</td></tr>
              ) : logs.length === 0 ? (
                <tr><td colSpan={5} className="empty">{t("No data")}</td></tr>
              ) : (
                logs.map((l, i) => (
                  <tr key={i}>
                    <td style={{ color: "var(--muted)", fontSize: 12, fontVariantNumeric: "tabular-nums" }}>
                      {l.time ? new Date(l.time).toLocaleTimeString() : "-"}
                    </td>
                    <td><span className="badge mono">{l.model ?? "-"}</span></td>
                    <td className="mono" style={{ fontSize: 12, color: "var(--text-secondary)" }}>
                      {String(l.endpoint ?? "-").replace(/^\/v1\//, "")}
                    </td>
                    <td style={{ fontVariantNumeric: "tabular-nums", fontWeight: 600 }}>
                      {(l.input_tokens ?? 0) + (l.output_tokens ?? 0)}
                    </td>
                    <td><span className={statusBadgeClass(l.status)}>{l.status ?? "-"}</span></td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
