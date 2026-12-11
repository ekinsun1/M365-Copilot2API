import { useCallback, useEffect, useState } from "react";
import { RefreshCw, Trash2, AlertTriangle, ExternalLink } from "lucide-react";
import { api } from "../api";
import { type PushFn } from "../components";
import { t } from "../i18n";

type Conv = {
  conversationId: string;
  chatName?: string;
  accountEmail?: string;
  accountId?: string;
  messageCount?: number;
  createTimeUtc?: number;
  updateTimeUtc?: number;
  source?: string;
};

function fmtTime(ms?: number): string {
  if (!ms) return "-";
  return new Date(ms).toLocaleString();
}

export function ConversationsPage({ push }: { push: PushFn }) {
  const [rows, setRows] = useState<Conv[]>([]);
  const [warning, setWarning] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const d = await api("/api/m365/conversations");
      setRows(d.data ?? []);
      setWarning(d.warning ?? "");
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => { load(); }, [load]);

  const remove = async (c: Conv) => {
    if (!confirm(`${t("Delete")} "${c.chatName || t("Untitled")}"?`)) return;
    try {
      await api("/api/m365/conversations/delete", { method: "POST", body: JSON.stringify({ conversation_id: c.conversationId }) });
      push(t("Deleted"), "success");
      await load();
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    }
  };

  const cleanup = async () => {
    if (!confirm(t("Clean up old conversations on the server?"))) return;
    setBusy(true);
    try {
      const d = await api("/api/m365/conversations/cleanup", { method: "POST", body: JSON.stringify({}) });
      push(`${t("Cleaned")}: ${d.deleted ?? 0}`, "success");
      await load();
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page-stack">
      <div className="page-head">
        <div>
          <h2 className="page-title">{t("Conversations")}</h2>
          <p className="page-sub">{t("Manage cloud conversations")}</p>
        </div>
        <div className="page-actions">
          <span className="badge mono">{rows.length} {t("total")}</span>
          <button type="button" className="btn btn-sm" onClick={load}>
            <RefreshCw size={13} /> {t("Reload")}
          </button>
          <button type="button" className="btn btn-sm danger" disabled={busy} onClick={cleanup}>
            <Trash2 size={13} /> {busy ? "…" : t("Clean up all")}
          </button>
        </div>
      </div>

      {warning ? (
        <div className="callout warning">
          <AlertTriangle size={16} />
          <div className="callout-body"><p>{warning}</p></div>
        </div>
      ) : null}

      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("Conversations")}</span>
        </div>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t("Name")}</th>
                <th>{t("Messages")}</th>
                <th>{t("Account")}</th>
                <th>{t("Last updated")}</th>
                <th>{t("Actions")}</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <tr><td colSpan={5} className="empty">{t("Loading")}</td></tr>
              ) : rows.length === 0 ? (
                <tr><td colSpan={5} className="empty">{t("No data")}</td></tr>
              ) : (
                rows.map((c) => (
                  <tr key={c.conversationId}>
                    <td>
                      <b>{c.chatName || t("Untitled")}</b>
                      <div className="mono" style={{ fontSize: 11, color: "var(--muted)", marginTop: 2 }}>{c.conversationId}</div>
                    </td>
                    <td><span className="badge mono">{c.messageCount ?? 0}</span></td>
                    <td style={{ fontSize: 12.5 }}>{c.accountEmail || c.accountId || "-"}</td>
                    <td style={{ color: "var(--muted)", fontSize: 12 }}>{fmtTime(c.updateTimeUtc || c.createTimeUtc)}</td>
                    <td>
                      <span style={{ display: "inline-flex", gap: 6, flexWrap: "wrap" }}>
                        <a className="btn btn-sm" href={`/conversation?id=${encodeURIComponent(c.conversationId)}`} target="_blank" rel="noreferrer">
                          <ExternalLink size={12} /> {t("View")}
                        </a>
                        <button type="button" className="btn btn-sm danger" onClick={() => remove(c)}>{t("Delete")}</button>
                      </span>
                    </td>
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
