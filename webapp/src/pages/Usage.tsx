import { useCallback, useEffect, useId, useState } from "react";
import { RefreshCw, BarChart3, Zap, Coins, Database, Gauge } from "lucide-react";
import { api } from "../api";
import { type PushFn } from "../components";
import { t } from "../i18n";

const RANGES = [1, 7, 30, 90];
const PAGE_SIZE = 15;

export function fmtTok(n: number | undefined): string {
  const v = n ?? 0;
  if (v >= 1e6) return (v / 1e6).toFixed(1) + "M";
  if (v >= 1e3) return (v / 1e3).toFixed(1) + "K";
  return String(v);
}

function BarList({
  title,
  rows,
  valueKey,
  tone = "",
}: {
  title: string;
  rows: any[];
  valueKey: "tokens" | "requests";
  tone?: "" | "green" | "orange" | "purple";
}) {
  const top = [...(rows ?? [])].sort((a, b) => (b[valueKey] ?? 0) - (a[valueKey] ?? 0)).slice(0, 8);
  const max = Math.max(1, ...top.map((r) => r[valueKey] ?? 0));
  return (
    <div className="card">
      <div className="card-head">
        <span className="card-title">{t(title)}</span>
      </div>
      <div className="card-body">
        {top.length === 0 ? (
          <div className="empty">{t("No data")}</div>
        ) : (
          <div className="bar-list">
            {top.map((r, i) => {
              const label = r.name ?? r.endpoint ?? r.api_key_prefix ?? "-";
              const val = r[valueKey] ?? 0;
              return (
                <div className="bar-item" key={i}>
                  <div className="bar-meta">
                    <span className="bar-name">{String(label)}</span>
                    <span className="bar-val">{fmtTok(val)}</span>
                  </div>
                  <div className="bar-track">
                    <div className={`bar-fill ${tone}`.trim()} style={{ width: `${Math.max(4, (val / max) * 100)}%` }} />
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}

function TrendChart({ trend }: { trend: any[] }) {
  const gradId = useId();
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const pts = trend ?? [];

  if (pts.length === 0) {
    return (
      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("Token usage trend")}</span>
        </div>
        <div className="card-body">
          <div className="empty">{t("No data")}</div>
        </div>
      </div>
    );
  }

  const max = Math.max(1, ...pts.map((p) => p.tokens ?? 0));
  const w = 320;
  const h = 110;
  const padX = 6;
  const padTop = 10;
  const padBot = 6;
  const usableW = w - padX * 2;
  const usableH = h - padTop - padBot;

  const coords = pts.map((p, i) => {
    const x = pts.length > 1 ? padX + (i / (pts.length - 1)) * usableW : padX + usableW / 2;
    const y = padTop + usableH - ((p.tokens ?? 0) / max) * usableH;
    return { x, y, date: String(p.date ?? ""), tokens: Number(p.tokens ?? 0) };
  });

  const linePts = coords.map((c) => `${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(" ");
  const first = coords[0];
  const last = coords[coords.length - 1];
  const areaPath =
    coords.length > 1
      ? `M ${first.x.toFixed(1)},${(h - padBot).toFixed(1)} ` +
        coords.map((c) => `L ${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(" ") +
        ` L ${last.x.toFixed(1)},${(h - padBot).toFixed(1)} Z`
      : "";

  const activePt = hoverIdx !== null && coords[hoverIdx] ? coords[hoverIdx] : last;

  return (
    <div className="card">
      <div className="card-head">
        <span className="card-title">{t("Token usage trend")}</span>
        <span className="trend-tooltip">
          <span>{activePt.date}</span>
          <b>{fmtTok(activePt.tokens)}</b>
        </span>
      </div>
      <div className="card-body trend-wrap">
        <svg viewBox={`0 0 ${w} ${h}`} style={{ width: "100%", height: 140, display: "block" }}>
          <defs>
            <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--accent)" stopOpacity="0.30" />
              <stop offset="100%" stopColor="var(--accent)" stopOpacity="0.01" />
            </linearGradient>
          </defs>
          {[0.25, 0.5, 0.75, 1].map((f) => {
            const gy = padTop + usableH * (1 - f);
            return (
              <line
                key={f}
                x1={padX}
                y1={gy}
                x2={w - padX}
                y2={gy}
                stroke="var(--border)"
                strokeDasharray="3 3"
              />
            );
          })}
          {areaPath ? <path d={areaPath} fill={`url(#${gradId})`} /> : null}
          {coords.length > 1 ? (
            <polyline
              points={linePts}
              fill="none"
              stroke="var(--accent)"
              strokeWidth={2}
              strokeLinejoin="round"
              strokeLinecap="round"
            />
          ) : null}
          {coords.map((c, idx) => (
            <g key={idx}>
              <circle
                cx={c.x}
                cy={c.y}
                r={hoverIdx === idx ? 4 : 2.2}
                fill={hoverIdx === idx ? "var(--accent)" : "var(--surface)"}
                stroke="var(--accent)"
                strokeWidth={1.6}
              />
              <rect
                x={Math.max(0, c.x - usableW / Math.max(2, coords.length * 2))}
                y={0}
                width={Math.max(12, usableW / Math.max(1, coords.length))}
                height={h}
                fill="transparent"
                onMouseEnter={() => setHoverIdx(idx)}
                onMouseLeave={() => setHoverIdx(null)}
              />
            </g>
          ))}
        </svg>
        <div style={{ display: "flex", justifyContent: "space-between", fontSize: 11.5, color: "var(--muted)", marginTop: 6 }}>
          <span>{pts[0]?.date}</span>
          <span>{fmtTok(max)} peak</span>
          <span>{pts[pts.length - 1]?.date}</span>
        </div>
      </div>
    </div>
  );
}

export function UsagePage({ push }: { push: PushFn }) {
  const [days, setDays] = useState(7);
  const [usage, setUsage] = useState<any>(null);
  const [logs, setLogs] = useState<any[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(0);
  const [loading, setLoading] = useState(true);

  const loadUsage = useCallback(async () => {
    try {
      setUsage(await api(`/api/usage?days=${days}`));
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    }
  }, [days, push]);

  const loadLogs = useCallback(async () => {
    setLoading(true);
    try {
      const d = await api(`/api/usage/logs?limit=${PAGE_SIZE}&offset=${page * PAGE_SIZE}`);
      setLogs(d.logs ?? []);
      setTotal(d.total ?? 0);
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    } finally {
      setLoading(false);
    }
  }, [page, push]);

  useEffect(() => { loadUsage(); }, [loadUsage]);
  useEffect(() => { loadLogs(); }, [loadLogs]);

  const s = usage?.stats?.summary ?? {};
  const stats = usage?.stats ?? {};
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  useEffect(() => {
    if (page > 0 && page >= totalPages) setPage(totalPages - 1);
  }, [page, totalPages]);

  const cards = [
    { Icon: Zap, tone: "blue", label: "Total requests", value: fmtTok(s.requests), sub: `${t("Today")} +${fmtTok(s.today_requests)}` },
    { Icon: Coins, tone: "purple", label: "Total tokens", value: fmtTok(s.tokens), sub: `${t("Input")} ${fmtTok(s.input)} · ${t("Output")} ${fmtTok(s.output)}` },
    { Icon: Database, tone: "green", label: "Cached tokens", value: fmtTok(s.cache), sub: "" },
    { Icon: Gauge, tone: "orange", label: "Average latency", value: `${Math.round(s.avg_ms ?? 0)} ms`, sub: "" },
  ];

  return (
    <div className="page-stack">
      <div className="page-head">
        <div>
          <h2 className="page-title">{t("Usage")}</h2>
          <p className="page-sub">{t("Token analytics and request logs")}</p>
        </div>
        <div className="page-actions">
          <div className="seg" role="group">
            {RANGES.map((d) => (
              <button
                key={d}
                type="button"
                className={days === d ? "active" : ""}
                onClick={() => { setDays(d); setPage(0); }}
              >
                {d === 1 ? t("24h") : `${d} ${t("days")}`}
              </button>
            ))}
          </div>
          <button type="button" className="btn btn-sm" onClick={() => { loadUsage(); loadLogs(); }}>
            <RefreshCw size={13} /> {t("Reload")}
          </button>
        </div>
      </div>

      <div className="kpi-grid">
        {cards.map((c) => (
          <div key={c.label} className="kpi-card">
            <div className="kpi-top">
              <span className="kpi-label">{t(c.label)}</span>
              <span className={`kpi-icon ${c.tone}`}><c.Icon size={16} aria-hidden="true" /></span>
            </div>
            <span className="kpi-value">{c.value}</span>
            {c.sub ? <span className="kpi-sub">{c.sub}</span> : null}
          </div>
        ))}
      </div>

      <div className="chart-grid">
        <TrendChart trend={stats.trend ?? []} />
        <BarList title="Model distribution" rows={stats.models ?? []} valueKey="tokens" tone="purple" />
        <BarList title="Endpoint distribution" rows={stats.endpoints ?? []} valueKey="tokens" tone="green" />
        <BarList title="API key usage" rows={stats.keys ?? []} valueKey="requests" tone="orange" />
      </div>

      <div className="card">
        <div className="card-head">
          <span className="card-title" style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
            <BarChart3 size={15} aria-hidden="true" /> {t("Request details")}
          </span>
          <span className="card-head-sub">{t("Page")} {page + 1} / {totalPages} · {total} {t("total")}</span>
        </div>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t("Time")}</th>
                <th>{t("Key")}</th>
                <th>{t("Model")}</th>
                <th>{t("Endpoint")}</th>
                <th>{t("Tokens")}</th>
                <th>{t("Latency")}</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <tr><td colSpan={6} className="empty">{t("Loading")}</td></tr>
              ) : logs.length === 0 ? (
                <tr><td colSpan={6} className="empty">{t("No data")}</td></tr>
              ) : (
                logs.map((l, i) => (
                  <tr key={i}>
                    <td style={{ color: "var(--muted)", fontSize: 12, fontVariantNumeric: "tabular-nums" }}>
                      {l.time ? new Date(l.time).toLocaleString() : "-"}
                    </td>
                    <td><code className="badge mono">{l.api_key_prefix ?? "-"}</code></td>
                    <td><span className="badge accent mono">{l.model ?? "-"}</span></td>
                    <td className="mono" style={{ fontSize: 12, color: "var(--text-secondary)" }}>
                      {String(l.endpoint ?? "-").replace(/^\/v1\//, "")}
                    </td>
                    <td style={{ fontSize: 12, fontVariantNumeric: "tabular-nums" }}>
                      {l.input_tokens ?? 0} / {l.output_tokens ?? 0} / {l.cache_tokens ?? 0}
                    </td>
                    <td style={{ fontVariantNumeric: "tabular-nums" }}>{Math.round(l.duration_ms ?? 0)} ms</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <div className="card-footer">
          <span style={{ fontSize: 12, color: "var(--muted)" }}>{t("Page")} {page + 1} / {totalPages}</span>
          <div style={{ display: "flex", gap: 8 }}>
            <button type="button" className="btn btn-sm" disabled={page <= 0} onClick={() => setPage((p) => Math.max(0, p - 1))}>{t("Previous")}</button>
            <button type="button" className="btn btn-sm" disabled={page + 1 >= totalPages} onClick={() => setPage((p) => p + 1)}>{t("Next")}</button>
          </div>
        </div>
      </div>
    </div>
  );
}
