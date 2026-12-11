import { useCallback, useEffect, useState } from "react";
import { Save, RefreshCw, Plus, Copy, Check, ExternalLink } from "lucide-react";
import {
  api, type VersionInfo, formatVersion, formatBuildTime, formatUptime, isCommitSha,
} from "../api";
import { ToggleSwitch, type PushFn } from "../components";
import { t, LOCALES, type Locale } from "../i18n";

const FLAGS: [string, string][] = [
  ["enableMemoryV2", "Memory V2"],
  ["enableDeepWork", "Deep Work"],
  ["enableComputerUse", "Computer Use"],
  ["enableRealtimeVoice", "Realtime Voice"],
  ["enableSystemPromptOverride", "System Prompt Override"],
  ["disableCodeInterpreter", "Disable Code Interpreter"],
  ["enableDesignerImageGen4o", "Designer Image 4o"],
  ["enableCodeCanvas", "Code Canvas"],
  ["enableSydneyReconnect", "Sydney Reconnect"],
];

const NUM_FIELDS: { key: string; id: string; label: string }[] = [
  { key: "chatTimeoutSeconds", id: "fChatTimeout", label: "Chat timeout (5-3600s)" },
  { key: "imageTimeoutSeconds", id: "fImageTimeout", label: "Image timeout (5-3600s)" },
  { key: "contextWindow", id: "fContextWindow", label: "Context window" },
  { key: "maxOutputTokens", id: "fMaxOutput", label: "Max output tokens" },
  { key: "maxToolCallsPerTurn", id: "fMaxToolCalls", label: "Max tool calls/turn (1-64)" },
  { key: "maxToolRounds", id: "fMaxToolRounds", label: "Max tool rounds (1-512)" },
  { key: "maxConversationMessages", id: "fMaxConv", label: "Max conversation messages" },
  { key: "accountConcurrencyLimit", id: "fAcctConc", label: "Account concurrency (1-64)" },
  { key: "rateLimitCooldownSeconds", id: "fCooldown", label: "Rate limit cooldown (5-3600s)" },
  { key: "transientThrottledCooldownSeconds", id: "fTransient", label: "Transient throttle cooldown (5-600s)" },
  { key: "dailyLimitCooldownHours", id: "fDailyCooldown", label: "Daily chat limit cooldown (1-48h)" },
];

type Mapping = {
  publicModel: string;
  upstreamTone: string;
  displayName?: string;
  defaultReasoningLevel?: string;
};

export function SettingsPage({
  push,
  versionInfo,
  onRefreshVersion,
  locale,
  onLocaleChange,
}: {
  push: PushFn;
  versionInfo: VersionInfo;
  onRefreshVersion: () => Promise<void>;
  locale: Locale;
  onLocaleChange: (l: Locale) => void;
}) {
  const [v, setV] = useState<Record<string, any>>({});
  const [mappings, setMappings] = useState<Mapping[]>([]);
  const [tones, setTones] = useState<string[]>([]);
  const [autoStart, setAutoStart] = useState(false);
  const [autoStartSupported, setAutoStartSupported] = useState(true);
  const [saving, setSaving] = useState(false);
  const [copiedVer, setCopiedVer] = useState(false);
  const [newModel, setNewModel] = useState<Mapping>({
    publicModel: "",
    upstreamTone: "",
    displayName: "",
    defaultReasoningLevel: "medium",
  });

  const load = useCallback(async () => {
    try {
      const d = await api("/api/admin/settings");
      const s = d.settings ?? {};
      const nextTones: string[] = d.upstreamTones ?? [];
      setV(s);
      setMappings(s.modelMappings ?? []);
      setTones(nextTones);
      setAutoStartSupported(d.autoStartSupported !== false);
      setAutoStart(!!d.autoStart);
      setNewModel((prev) => ({
        ...prev,
        upstreamTone: prev.upstreamTone || nextTones[0] || "Magic",
      }));
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    }
  }, [push]);

  useEffect(() => {
    load();
  }, [load]);

  const setNum = (key: string, raw: string) => {
    if (raw === "") {
      setV((prev) => ({ ...prev, [key]: "" }));
      return;
    }
    const n = parseInt(raw, 10);
    setV((prev) => ({ ...prev, [key]: Number.isNaN(n) ? raw : n }));
  };

  const save = async () => {
    setSaving(true);
    try {
      const body: Record<string, unknown> = {
        modelMappings: mappings,
        scenario: v.scenario || "OfficeWebIncludedCopilot",
        licenseType: v.licenseType || "Starter",
        logLevel: v.logLevel || "info",
      };
      for (const f of NUM_FIELDS) {
        const raw = v[f.key];
        const n = typeof raw === "number" ? raw : parseInt(String(raw ?? "").trim(), 10);
        if (!Number.isNaN(n) && n > 0) body[f.key] = n;
      }
      const listen = String(v.listenAddress ?? "").trim();
      if (listen) body.listenAddress = listen;
      for (const [key] of FLAGS) {
        body[key] = !!v[key];
      }
      if (autoStartSupported) body.autoStart = autoStart;
      const resp = await api("/api/admin/settings", { method: "PUT", body: JSON.stringify(body) });
      push(t("Settings saved"), "success");
      if (resp?.autoStartError) push(String(resp.autoStartError), "error");
      else if (resp?.autoStartApplied === true) push(t("Auto start enabled"), "success");
      else if (resp?.autoStartApplied === false && resp?.autoStart === false) push(t("Auto start disabled"), "info");
    } catch (e: any) {
      push(String(e?.message ?? e), "error");
    } finally {
      setSaving(false);
    }
  };

  const addMapping = () => {
    const id = newModel.publicModel.trim();
    if (!id) {
      push(t("Enter public model id"), "error");
      return;
    }
    if (!/^[A-Za-z0-9._-]{1,128}$/.test(id)) {
      push(t("Invalid model id"), "error");
      return;
    }
    if (mappings.some((m) => m.publicModel.toLowerCase() === id.toLowerCase())) {
      push(t("Mapping already exists"), "error");
      return;
    }
    const tone = newModel.upstreamTone || tones[0] || "Magic";
    setMappings([
      ...mappings,
      {
        ...newModel,
        publicModel: id,
        upstreamTone: tone,
        displayName: newModel.displayName?.trim() || id,
      },
    ]);
    setNewModel({
      publicModel: "",
      upstreamTone: tone,
      displayName: "",
      defaultReasoningLevel: "medium",
    });
  };

  const copyVersion = async () => {
    const ver = formatVersion(versionInfo.version);
    const commit = versionInfo.commit && versionInfo.commit !== "unknown" ? versionInfo.commit : "-";
    const lines = [
      `M365 Copilot2API ${ver}`,
      `Commit: ${commit}`,
      `Build Time: ${formatBuildTime(versionInfo.buildTime)}`,
      `Runtime: ${versionInfo.go || "-"}`,
      `Uptime: ${formatUptime(versionInfo.uptimeSeconds)}`,
    ].join("\n");
    try {
      await navigator.clipboard.writeText(lines);
      setCopiedVer(true);
      push(t("Copied"), "success");
      setTimeout(() => setCopiedVer(false), 1800);
    } catch {
      push(t("Copy failed"), "error");
    }
  };

  const gr = (k: string) => v[k] ?? "";
  const commit = versionInfo.commit && versionInfo.commit !== "unknown" ? versionInfo.commit : "-";

  return (
    <div className="page-stack">
      <div className="page-head">
        <div>
          <h2 className="page-title">{t("Settings")}</h2>
          <p className="page-sub">{t("Gateway configuration and build info")}</p>
        </div>
        <div className="page-actions">
          <button type="button" className="btn btn-sm" onClick={() => { load(); onRefreshVersion(); }}>
            <RefreshCw size={13} /> {t("Reload")}
          </button>
          <button type="button" className="btn primary" disabled={saving} onClick={save}>
            <Save size={14} /> {saving ? "…" : t("Save settings")}
          </button>
        </div>
      </div>

      {/* Requests & models */}
      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("Requests & models")}</span>
        </div>
        <div className="card-body form-grid">
          {NUM_FIELDS.slice(0, 7).map((f) => (
            <div className="form-group" style={{ margin: 0 }} key={f.id}>
              <label className="form-label" htmlFor={f.id}>{t(f.label)}</label>
              <input
                className="form-input"
                id={f.id}
                type="number"
                value={gr(f.key)}
                onChange={(e) => setNum(f.key, e.target.value)}
              />
            </div>
          ))}
        </div>
      </div>

      {/* Accounts & limits */}
      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("Accounts & limits")}</span>
        </div>
        <div className="card-body form-grid">
          {NUM_FIELDS.slice(7).map((f) => (
            <div className="form-group" style={{ margin: 0 }} key={f.id}>
              <label className="form-label" htmlFor={f.id}>{t(f.label)}</label>
              <input
                className="form-input"
                id={f.id}
                type="number"
                value={gr(f.key)}
                onChange={(e) => setNum(f.key, e.target.value)}
              />
            </div>
          ))}
          <div className="form-group" style={{ margin: 0 }}>
            <label className="form-label" htmlFor="fScenario">{t("Scenario")}</label>
            <select
              className="form-input"
              id="fScenario"
              value={String(v.scenario ?? "OfficeWebIncludedCopilot")}
              onChange={(e) => setV((prev) => ({ ...prev, scenario: e.target.value }))}
            >
              {["OfficeWebIncludedCopilot", "Bizchat", "CopilotConsumer", "Chathub"].map((s) => (
                <option key={s} value={s}>{s}</option>
              ))}
            </select>
          </div>
          <div className="form-group" style={{ margin: 0 }}>
            <label className="form-label" htmlFor="fLicense">{t("License")}</label>
            <select
              className="form-input"
              id="fLicense"
              value={String(v.licenseType ?? "Starter")}
              onChange={(e) => setV((prev) => ({ ...prev, licenseType: e.target.value }))}
            >
              {["Starter", "Premium", "Free", "BCAIS", "BCSWW", "BCWAF", "BCWBF"].map((s) => (
                <option key={s} value={s}>{s}</option>
              ))}
            </select>
          </div>
          <div className="form-group" style={{ margin: 0 }}>
            <label className="form-label" htmlFor="fLogLevel">{t("Log level")}</label>
            <select
              className="form-input"
              id="fLogLevel"
              value={String(v.logLevel ?? "info")}
              onChange={(e) => setV((prev) => ({ ...prev, logLevel: e.target.value }))}
            >
              {["silent", "error", "warn", "info", "debug"].map((s) => (
                <option key={s} value={s}>{s}</option>
              ))}
            </select>
          </div>
        </div>
      </div>

      {/* Feature flags */}
      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("Feature flags")}</span>
        </div>
        <div className="card-body switch-grid">
          {FLAGS.map(([key, label]) => (
            <ToggleSwitch
              key={key}
              checked={!!v[key]}
              onChange={(next) => setV((prev) => ({ ...prev, [key]: next }))}
              label={t(label)}
            />
          ))}
        </div>
      </div>

      {/* Model mappings */}
      <div className="card">
        <div className="card-head">
          <div className="card-title-group">
            <span className="card-title">{t("Model mappings")}</span>
            <span className="badge mono">{mappings.length}</span>
          </div>
        </div>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t("Public model")}</th>
                <th>{t("Upstream tone")}</th>
                <th>{t("Display name")}</th>
                <th>{t("Reasoning")}</th>
                <th style={{ textAlign: "right" }}>{t("Actions")}</th>
              </tr>
            </thead>
            <tbody>
              {mappings.length === 0 ? (
                <tr><td colSpan={5} className="empty">{t("No custom mappings configured yet")}</td></tr>
              ) : (
                mappings.map((m, i) => (
                  <tr key={`${m.publicModel}-${i}`}>
                    <td><span className="badge accent mono">{m.publicModel}</span></td>
                    <td className="mono" style={{ fontSize: 12 }}>{m.upstreamTone}</td>
                    <td style={{ fontSize: 13 }}>{m.displayName}</td>
                    <td><span className="badge mono">{m.defaultReasoningLevel}</span></td>
                    <td style={{ textAlign: "right" }}>
                      <button
                        type="button"
                        className="btn btn-sm danger"
                        onClick={() => setMappings(mappings.filter((_, j) => j !== i))}
                      >
                        {t("Delete")}
                      </button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <div className="card-footer" style={{ alignItems: "flex-end", justifyContent: "flex-start" }}>
          <div className="form-group" style={{ margin: 0, width: 170 }}>
            <label className="form-label">{t("Public model")}</label>
            <input
              className="form-input"
              style={{ minHeight: 32, padding: "5px 9px", fontSize: 12 }}
              value={newModel.publicModel}
              onChange={(e) => setNewModel({ ...newModel, publicModel: e.target.value })}
              placeholder="gpt-6-sol"
            />
          </div>
          <div className="form-group" style={{ margin: 0, width: 195 }}>
            <label className="form-label">{t("Upstream tone")}</label>
            <select
              className="form-input"
              style={{ minHeight: 32, padding: "5px 9px", fontSize: 12 }}
              value={newModel.upstreamTone}
              onChange={(e) => setNewModel({ ...newModel, upstreamTone: e.target.value })}
            >
              {tones.map((s) => (<option key={s} value={s}>{s}</option>))}
            </select>
          </div>
          <div className="form-group" style={{ margin: 0, width: 140 }}>
            <label className="form-label">{t("Display name")}</label>
            <input
              className="form-input"
              style={{ minHeight: 32, padding: "5px 9px", fontSize: 12 }}
              value={newModel.displayName}
              onChange={(e) => setNewModel({ ...newModel, displayName: e.target.value })}
              placeholder="GPT-6 Sol"
            />
          </div>
          <div className="form-group" style={{ margin: 0, width: 115 }}>
            <label className="form-label">{t("Reasoning")}</label>
            <select
              className="form-input"
              style={{ minHeight: 32, padding: "5px 9px", fontSize: 12 }}
              value={newModel.defaultReasoningLevel}
              onChange={(e) => setNewModel({ ...newModel, defaultReasoningLevel: e.target.value })}
            >
              {["none", "minimal", "low", "medium", "high", "xhigh"].map((s) => (<option key={s} value={s}>{s}</option>))}
            </select>
          </div>
          <button type="button" className="btn btn-sm primary" style={{ minHeight: 32 }} onClick={addMapping}>
            <Plus size={13} /> {t("Add")}
          </button>
        </div>
      </div>

      {/* System & General */}
      <div className="card">
        <div className="card-head">
          <span className="card-title">{t("System")}</span>
        </div>
        <div className="card-body form-grid" style={{ alignItems: "end" }}>
          <ToggleSwitch
            checked={autoStart}
            onChange={setAutoStart}
            disabled={!autoStartSupported}
            label={t("Auto start")}
          />
          <div className="form-group" style={{ margin: 0 }}>
            <label className="form-label">{t("Log location")}</label>
            <input
              className="form-input mono"
              readOnly
              value={gr("debugLogPath") ? String(gr("debugLogPath")) : "stdout / stderr (M365_DEBUG_LOG)"}
              style={{ fontSize: 12 }}
            />
          </div>
          <div className="form-group" style={{ margin: 0 }}>
            <label className="form-label" htmlFor="fListen">{t("Listen address (restart required)")}</label>
            <input
              className="form-input mono"
              id="fListen"
              value={String(v.listenAddress ?? "")}
              onChange={(e) => setV((prev) => ({ ...prev, listenAddress: e.target.value }))}
              placeholder="127.0.0.1:4141"
            />
          </div>
          <div className="form-group" style={{ margin: 0 }}>
            <label className="form-label" htmlFor="fLocale">{t("Language")}</label>
            <select
              className="form-input"
              id="fLocale"
              value={locale}
              onChange={(e) => onLocaleChange(e.target.value as Locale)}
            >
              {LOCALES.map((l) => (<option key={l.id} value={l.id}>{l.label}</option>))}
            </select>
          </div>
        </div>
        <div className="card-footer">
          <button type="button" className="btn" onClick={load}>
            <RefreshCw size={13} /> {t("Reload")}
          </button>
          <button type="button" className="btn primary" disabled={saving} onClick={save}>
            <Save size={14} /> {saving ? "…" : t("Save settings")}
          </button>
        </div>
      </div>

      {/* About & Build Info */}
      <div className="card">
        <div className="card-head">
          <div className="card-title-group">
            <span className="card-title">{t("About")}</span>
            <span className="badge accent mono">{formatVersion(versionInfo.version)}</span>
          </div>
          <div className="page-actions">
            <button type="button" className="btn btn-sm" onClick={() => onRefreshVersion()}>
              <RefreshCw size={12} /> {t("Refresh")}
            </button>
            <button type="button" className="btn btn-sm" onClick={copyVersion}>
              {copiedVer ? <Check size={12} /> : <Copy size={12} />} {t(copiedVer ? "Copied" : "Copy build info")}
            </button>
          </div>
        </div>
        <div className="card-body">
          <div className="kv-grid">
            <div className="kv-item">
              <div className="kv-key">{t("Version")}</div>
              <div className="kv-val"><span className="badge accent mono">{formatVersion(versionInfo.version)}</span></div>
            </div>
            <div className="kv-item">
              <div className="kv-key">{t("Commit")}</div>
              <div className="kv-val">
                <code className="mono">{commit}</code>
                {isCommitSha(versionInfo.commit) ? (
                  <a
                    className="kv-link"
                    href={`https://github.com/ekinsun1/M365-Copilot2API/commit/${versionInfo.commit!.trim()}`}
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
              <div className="kv-val">{formatBuildTime(versionInfo.buildTime)}</div>
            </div>
            <div className="kv-item">
              <div className="kv-key">{t("Runtime")}</div>
              <div className="kv-val mono">{versionInfo.go || "-"}</div>
            </div>
            <div className="kv-item">
              <div className="kv-key">{t("Uptime")}</div>
              <div className="kv-val">{formatUptime(versionInfo.uptimeSeconds)}</div>
            </div>
            <div className="kv-item">
              <div className="kv-key">{t("Active accounts")}</div>
              <div className="kv-val">
                {versionInfo.accounts ?? "-"}
                {versionInfo.proxyPool !== undefined ? (
                  <span className="badge">{versionInfo.proxyPool} {t("Proxy nodes")}</span>
                ) : null}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
