package cp

import "html/template"

var controlPlaneDashboardHTML = template.Must(template.New("control_plane_dashboard").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>indie Control Plane</title>
  <style>
    :root {
      --bg: #edf3f1;
      --bg-2: #f7faf8;
      --panel: rgba(255,255,255,0.94);
      --panel-2: rgba(245,250,248,0.98);
      --line: #d6e0dc;
      --line-strong: #baccc5;
      --text: #173131;
      --muted: #5b7270;
      --accent: #0d7c66;
      --accent-soft: #e6f5f1;
      --accent-2: #0f6fb8;
      --ok: #0f8458;
      --warn: #a96a18;
      --danger: #b4473f;
      --mono: "IBM Plex Mono", "SFMono-Regular", Menlo, Consolas, monospace;
      --sans: "Avenir Next", "Trebuchet MS", "Gill Sans", sans-serif;
      --radius: 16px;
      --shadow: 0 14px 36px rgba(17, 41, 37, 0.08);
    }
    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      min-height: 100%;
      background:
        radial-gradient(900px 380px at 12% -8%, rgba(15,111,184,0.14), transparent 55%),
        radial-gradient(720px 320px at 100% 0%, rgba(13,124,102,0.14), transparent 56%),
        linear-gradient(180deg, #edf3f1 0%, #eef3f1 48%, #e7eeec 100%);
      color: var(--text);
      font-family: var(--sans);
    }
    .app {
      width: min(1680px, 96vw);
      margin: 16px auto 24px;
      display: grid;
      grid-template-columns: 280px minmax(0, 1fr);
      gap: 16px;
      align-items: start;
    }
    .sidebar {
      position: sticky;
      top: 12px;
      display: grid;
      gap: 14px;
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 20px;
      box-shadow: var(--shadow);
      padding: 16px;
      backdrop-filter: blur(14px);
    }
    .brand {
      display: grid;
      gap: 6px;
      padding-bottom: 12px;
      border-bottom: 1px dashed var(--line-strong);
    }
    .brand .eyebrow {
      color: var(--accent-2);
      font-family: var(--mono);
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: .12em;
    }
    .brand h1 {
      margin: 0;
      font-size: 24px;
      line-height: 1;
      letter-spacing: .01em;
    }
    .brand p {
      margin: 0;
      color: var(--muted);
      font-size: 13px;
      line-height: 1.5;
    }
    .menu {
      display: grid;
      gap: 8px;
    }
    .menu button {
      width: 100%;
      text-align: left;
      border: 1px solid var(--line);
      background: linear-gradient(180deg, #f8fbfa, #eff7f4);
      color: #163331;
      border-radius: 12px;
      padding: 10px 12px;
      font: inherit;
      font-size: 13px;
      font-weight: 700;
      cursor: pointer;
      transition: transform .12s ease, box-shadow .12s ease, background .12s ease;
    }
    .menu button:hover {
      transform: translateY(-1px);
      box-shadow: 0 8px 18px rgba(18, 48, 44, 0.12);
      background: linear-gradient(180deg, #f7fcfb, #e6f5f1);
    }
    .menu button.active {
      background: linear-gradient(180deg, #e9f8f4, #dcf0eb);
      border-color: #9ccfbf;
      color: var(--accent);
    }
    .runtime-box, .hint-box {
      display: grid;
      gap: 8px;
      border: 1px solid var(--line);
      border-radius: 14px;
      padding: 12px;
      background: var(--panel-2);
    }
    .runtime-box h3, .hint-box h3 {
      margin: 0;
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: .12em;
      color: var(--muted);
    }
    .runtime-row {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: 10px;
      font-size: 12px;
      font-family: var(--mono);
    }
    .runtime-row .k { color: var(--muted); }
    .runtime-row .v { color: var(--text); text-align: right; }
    .hint-box p {
      margin: 0;
      color: var(--muted);
      font-size: 12px;
      line-height: 1.55;
    }
    .main {
      min-width: 0;
      display: grid;
      gap: 14px;
    }
    .hero, .panel, .card {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 20px;
      box-shadow: var(--shadow);
      backdrop-filter: blur(14px);
    }
    .hero {
      padding: 18px;
      display: grid;
      gap: 14px;
    }
    .hero-head {
      display: flex;
      gap: 12px;
      align-items: baseline;
      justify-content: space-between;
      flex-wrap: wrap;
    }
    .hero-head h2 {
      margin: 0;
      font-size: clamp(30px, 4vw, 52px);
      line-height: .98;
    }
    .hero-head p {
      margin: 0;
      color: var(--muted);
      max-width: 74ch;
      line-height: 1.55;
      font-size: 13px;
    }
    .toolbar {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      align-items: center;
    }
    .toolbar input,
    .toolbar select,
    .toolbar button,
    textarea {
      border: 1px solid var(--line);
      background: #f8fbfa;
      border-radius: 12px;
      color: var(--text);
      font: inherit;
    }
    .toolbar input,
    .toolbar select,
    .toolbar button {
      padding: 9px 11px;
      font-size: 12px;
    }
    .toolbar button {
      cursor: pointer;
      font-weight: 700;
      transition: transform .12s ease, box-shadow .12s ease, background .12s ease;
    }
    .toolbar button:hover {
      transform: translateY(-1px);
      box-shadow: 0 8px 18px rgba(22, 48, 47, 0.12);
    }
    .toolbar .primary { background: var(--accent); color: #fff; border-color: transparent; }
    .toolbar .secondary { background: #f2f6f5; }
    .toolbar .warn { background: #fff3e3; border-color: #f0d1a0; color: var(--warn); }
    .toolbar .danger { background: #fff1ef; border-color: #e8b9b1; color: var(--danger); }
    .status-row {
      display: flex;
      gap: 10px;
      flex-wrap: wrap;
      align-items: center;
      font-size: 12px;
    }
    .status-pill, .chip, .badge {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      border-radius: 999px;
      padding: 6px 10px;
      border: 1px solid var(--line);
      background: #f7faf8;
      font-size: 12px;
    }
    .status-pill { font-family: var(--mono); }
    .status-pill.ok, .badge.allow, .badge.applied, .badge.healthy { color: var(--ok); background: #edf9f3; border-color: #b7e0c8; }
    .status-pill.warn, .badge.approve, .badge.draining, .badge.sent { color: var(--warn); background: #fff5e8; border-color: #f0d8b2; }
    .status-pill.danger, .badge.deny, .badge.failed, .badge.rejected, .badge.stale, .badge.exited { color: var(--danger); background: #fff2f0; border-color: #edc2bc; }
    .badge.connected, .badge.standard { color: var(--accent); background: var(--accent-soft); border-color: #bde4d8; }
    .badge.relaxed, .badge.unknown, .badge.none, .badge.starting { color: var(--muted); background: #f0f5f3; border-color: #d8e2de; }
    .badge.strict, .badge.locked { color: #6a3eb3; background: #f3eefe; border-color: #d9c8fb; }
    .stats {
      display: grid;
      grid-template-columns: repeat(6, minmax(0, 1fr));
      gap: 10px;
    }
    .stat {
      border: 1px solid var(--line);
      background: linear-gradient(180deg, rgba(255,255,255,0.95), rgba(244,249,247,0.98));
      border-radius: 14px;
      padding: 14px;
    }
    .stat .label {
      color: var(--muted);
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: .12em;
    }
    .stat .value {
      margin-top: 10px;
      font-size: 28px;
      font-weight: 800;
      line-height: 1;
    }
    .panel {
      display: none;
      padding: 16px;
    }
    .panel.active { display: block; }
    .panel-head {
      display: flex;
      gap: 10px;
      justify-content: space-between;
      align-items: baseline;
      flex-wrap: wrap;
      margin-bottom: 12px;
    }
    .panel-head h3 {
      margin: 0;
      font-size: 20px;
    }
    .panel-head p {
      margin: 0;
      color: var(--muted);
      font-size: 12px;
    }
    .grid-2, .grid-3, .split {
      display: grid;
      gap: 14px;
    }
    .grid-2 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .grid-3 { grid-template-columns: repeat(3, minmax(0, 1fr)); }
    .split { grid-template-columns: 1.25fr .95fr; }
    .stack { display: grid; gap: 14px; }
    .card {
      padding: 14px;
      min-width: 0;
    }
    .card h4 {
      margin: 0 0 10px;
      font-size: 16px;
    }
    .section-muted {
      color: var(--muted);
      font-size: 12px;
      margin-bottom: 10px;
    }
    table {
      width: 100%;
      border-collapse: collapse;
    }
    th, td {
      text-align: left;
      padding: 9px 8px;
      border-bottom: 1px solid var(--line);
      vertical-align: top;
      font-size: 12px;
    }
    th {
      color: var(--muted);
      text-transform: uppercase;
      letter-spacing: .1em;
      font-size: 11px;
    }
    tbody tr[data-clickable="true"] { cursor: pointer; }
    tbody tr[data-clickable="true"]:hover { background: rgba(13,124,102,0.05); }
    tbody tr.selected { background: rgba(13,124,102,0.08); }
    .muted { color: var(--muted); }
    .mono { font-family: var(--mono); }
    .chips {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
    }
    .keyvals {
      display: grid;
      gap: 8px;
    }
    .keyvals .row {
      display: flex;
      justify-content: space-between;
      gap: 10px;
      padding: 10px 12px;
      border-radius: 12px;
      border: 1px solid var(--line);
      background: #f8fbfa;
      font-size: 12px;
    }
    textarea {
      width: 100%;
      min-height: 280px;
      padding: 12px;
      resize: vertical;
      font-family: var(--mono);
      font-size: 12px;
      line-height: 1.45;
      background: #f8fbfa;
    }
    pre {
      margin: 0;
      padding: 12px;
      border: 1px solid var(--line);
      border-radius: 14px;
      background: #f8fbfa;
      white-space: pre-wrap;
      word-break: break-word;
      overflow: auto;
      font-family: var(--mono);
      font-size: 12px;
      line-height: 1.45;
    }
    .table-wrap { overflow: auto; }
    .empty {
      color: var(--muted);
      padding: 12px;
      border: 1px dashed var(--line-strong);
      border-radius: 12px;
      background: #f9fbfa;
      font-size: 12px;
    }
    .topline {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 10px;
      margin-bottom: 10px;
      flex-wrap: wrap;
    }
    .pillbar {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      margin-bottom: 10px;
    }
    .settings-groups {
      display: grid;
      gap: 14px;
    }
    .settings-group {
      border: 1px solid var(--line);
      border-radius: 16px;
      padding: 14px;
      background: linear-gradient(180deg, rgba(248,251,250,0.98), rgba(241,247,245,0.98));
      display: grid;
      gap: 12px;
    }
    .settings-group h5 {
      margin: 0;
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: .12em;
      color: var(--muted);
    }
    .settings-field-grid {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 12px;
    }
    .settings-field {
      display: grid;
      gap: 6px;
      border: 1px solid var(--line);
      border-radius: 14px;
      padding: 12px;
      background: #fcfefd;
    }
    .settings-field.full {
      grid-column: 1 / -1;
    }
    .settings-field label {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      font-size: 12px;
      font-weight: 700;
    }
    .settings-field input, .settings-field select {
      width: 100%;
      border: 1px solid var(--line);
      background: #f8fbfa;
      border-radius: 12px;
      padding: 10px 11px;
      color: var(--text);
      font: inherit;
      font-size: 12px;
    }
    .settings-field p {
      margin: 0;
      color: var(--muted);
      font-size: 12px;
      line-height: 1.5;
    }
    .settings-actions {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      margin-bottom: 12px;
    }
    .settings-summary {
      display: grid;
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: 12px;
      margin-bottom: 12px;
    }
    .settings-summary .card {
      padding: 14px;
      border-radius: 16px;
    }
    .settings-summary h4 {
      margin: 0 0 4px;
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: .12em;
      color: var(--muted);
    }
    .settings-summary .value {
      font-size: 18px;
      font-weight: 800;
    }
    @media (max-width: 1360px) {
      .settings-field-grid, .settings-summary { grid-template-columns: 1fr; }
    }
    @media (max-width: 1360px) {
      .stats { grid-template-columns: repeat(3, minmax(0, 1fr)); }
      .split, .grid-3 { grid-template-columns: 1fr; }
    }
    @media (max-width: 1100px) {
      .app { grid-template-columns: 1fr; }
      .sidebar { position: static; }
      .grid-2 { grid-template-columns: 1fr; }
    }
    @media (max-width: 720px) {
      .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
      .toolbar input, .toolbar select { min-width: 0; flex: 1 1 140px; }
    }
  </style>
</head>
<body>
  <div class="app">
    <aside class="sidebar">
      <div class="brand">
        <div class="eyebrow">indie control plane</div>
        <h1>Ops Console</h1>
        <p>Unified cluster visibility for sidecars, policy workflows, audit investigations, and recent cost pressure.</p>
      </div>
      <div class="menu">
        <button data-view="overview" class="active">Overview</button>
        <button data-view="contract">Contract</button>
        <button data-view="ha">Control HA</button>
        <button data-view="sidecars">Sidecars</button>
        <button data-view="policies">Policies</button>
        <button data-view="audit">Audit</button>
        <button data-view="settings">Settings</button>
      </div>
      <div class="runtime-box">
        <h3>Runtime</h3>
        <div class="runtime-row"><span class="k">Cluster</span><span class="v" id="runtimeCluster">{{.cluster_id}}</span></div>
        <div class="runtime-row"><span class="k">WS</span><span class="v" id="runtimeWebsocket">{{.websocket_path}}</span></div>
        <div class="runtime-row"><span class="k">Audit ingest</span><span class="v" id="runtimeAuditIngest">{{.audit_ingest_path}}</span></div>
        <div class="runtime-row"><span class="k">Publish ACK</span><span class="v" id="runtimePublishAck">{{.publish_ack_timeout}}s</span></div>
      </div>
      <div class="hint-box">
        <h3>Operator Notes</h3>
        <p>Overview is a 24h rollup. Sidecar detail keeps recent audit and cost context together so the same node can be triaged without switching tools.</p>
      </div>
    </aside>
    <main class="main">
      <section class="hero">
        <div class="hero-head">
          <div>
            <h2>Control Plane Operations</h2>
            <p>Filter registered sidecars, preview built-in policy templates, run validate/test/publish server-side, and query or export audit history across the fleet.</p>
          </div>
          <div class="status-row">
            <span id="refreshStatus" class="status-pill">idle</span>
            <span id="clusterMeta" class="chip mono">cluster={{.cluster_id}}</span>
            <span id="driverMeta" class="chip mono">shared-state=unknown</span>
            <span id="policyMeta" class="chip mono">policy=-</span>
          </div>
        </div>
        <div class="toolbar">
          <input id="clusterId" placeholder="cluster id" value="{{.cluster_id}}">
          <button id="refreshBtn" class="primary">Refresh All</button>
          <button id="auditRefreshBtn" class="secondary">Refresh Audit</button>
          <button id="policyRefreshBtn" class="secondary">Refresh Policies</button>
          <button id="sidecarRefreshBtn" class="secondary">Refresh Sidecars</button>
          <button id="settingsRefreshBtn" class="secondary">Refresh Settings</button>
        </div>
        <div class="stats">
          <div class="stat"><div class="label">Workers</div><div class="value" id="statWorkers">-</div></div>
          <div class="stat"><div class="label">Healthy</div><div class="value" id="statHealthy">-</div></div>
          <div class="stat"><div class="label">Pending Approvals</div><div class="value" id="statApprovals">-</div></div>
          <div class="stat"><div class="label">Templates</div><div class="value" id="statTemplates">-</div></div>
          <div class="stat"><div class="label">Drafts</div><div class="value" id="statDrafts">-</div></div>
          <div class="stat"><div class="label">Recent Cost</div><div class="value" id="statCost">-</div></div>
        </div>
      </section>

      <section id="view-overview" class="panel active">
        <div class="panel-head">
          <div>
            <h3>Overview</h3>
            <p>Cluster health, recent audit pressure, and publish posture in one view.</p>
          </div>
        </div>
        <div class="grid-3">
          <div class="card">
            <div class="topline"><h4>Fleet Posture</h4><span class="muted mono" id="overviewGeneratedAt">-</span></div>
            <div id="overviewFleetMeta" class="keyvals"></div>
            <div class="pillbar" id="overviewHealthChips"></div>
            <div class="pillbar" id="overviewStateChips"></div>
          </div>
          <div class="card">
            <div class="topline"><h4>Recent Audit</h4><span class="muted">last 24h</span></div>
            <div id="overviewAuditMeta" class="keyvals"></div>
            <div class="pillbar" id="overviewAuditDecisionChips"></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Top Node</th><th>Count</th></tr></thead>
                <tbody id="overviewTopNodesBody"><tr><td colspan="2" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
          <div class="card">
            <div class="topline"><h4>Recent Cost</h4><span class="muted">active analytics snapshot</span></div>
            <div id="overviewCostMeta" class="keyvals"></div>
            <div class="pillbar" id="overviewCostChips"></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Top Repo</th><th>USD</th><th>Requests</th></tr></thead>
                <tbody id="overviewTopReposBody"><tr><td colspan="3" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
        </div>
        <div class="grid-2" style="margin-top:14px">
          <div class="card">
            <div class="topline"><h4>Recent Publish Deliveries</h4><span class="muted">latest published version</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Version</th><th>Node</th><th>Status</th><th>Updated</th><th>Reason</th></tr></thead>
                <tbody id="overviewDeliveriesBody"><tr><td colspan="5" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
          <div class="card">
            <div class="topline"><h4>Top Models</h4><span class="muted">recent analytics rollup</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Model</th><th>Provider</th><th>USD</th><th>Requests</th></tr></thead>
                <tbody id="overviewTopModelsBody"><tr><td colspan="4" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
        </div>
      </section>

      <section id="view-contract" class="panel">
        <div class="panel-head">
          <div>
            <h3>Contract</h3>
            <p>Validate whether the current cluster is supported, converged, and safe to operate. This is the same contract consumed by the operator validation script.</p>
          </div>
        </div>
        <div class="grid-3">
          <div class="card">
            <div class="topline"><h4>Summary</h4><span class="muted" id="contractMeta">-</span></div>
            <div id="contractSummaryKVs" class="keyvals"><div class="empty">Loading cluster contract...</div></div>
            <div class="pillbar" id="contractStatusChips"></div>
          </div>
          <div class="card">
            <div class="topline"><h4>Warnings</h4><span class="muted">blocking + rollout drift</span></div>
            <div class="pillbar" id="contractWarnings"><span class="chip muted">Loading...</span></div>
          </div>
          <div class="card">
            <div class="topline"><h4>Rollout</h4><span class="muted">config and policy convergence</span></div>
            <div id="contractRolloutKVs" class="keyvals"><div class="empty">Loading cluster contract...</div></div>
            <div class="pillbar" id="contractRolloutChips"></div>
          </div>
        </div>
        <div class="grid-2" style="margin-top:14px">
          <div class="card">
            <div class="topline"><h4>Shared-State Drivers</h4><span class="muted">active worker inventory</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Driver</th><th>Count</th></tr></thead>
                <tbody id="contractSharedDriversBody"><tr><td colspan="2" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
          <div class="card">
            <div class="topline"><h4>Coordination Drivers</h4><span class="muted">active worker inventory</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Driver</th><th>Count</th></tr></thead>
                <tbody id="contractCoordDriversBody"><tr><td colspan="2" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
        </div>
        <div class="grid-2" style="margin-top:14px">
          <div class="card">
            <div class="topline"><h4>Observed Config Versions</h4><span class="muted">by active worker</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Config</th><th>Count</th></tr></thead>
                <tbody id="contractConfigVersionsBody"><tr><td colspan="2" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
          <div class="card">
            <div class="topline"><h4>Policy Status</h4><span class="muted">target rollout posture</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Status</th><th>Count</th></tr></thead>
                <tbody id="contractPolicyStatusBody"><tr><td colspan="2" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
        </div>
        <div class="card" style="margin-top:14px">
          <div class="topline"><h4>Node Contract</h4><span class="muted" id="contractNodesMeta">-</span></div>
          <div class="table-wrap">
            <table>
              <thead><tr><th>Node</th><th>Health</th><th>Topology</th><th>Config</th><th>Policy</th><th>Warnings</th></tr></thead>
              <tbody id="contractNodesBody"><tr><td colspan="6" class="muted">Loading...</td></tr></tbody>
            </table>
          </div>
        </div>
      </section>

      <section id="view-ha" class="panel">
        <div class="panel-head">
          <div>
            <h3>Control Plane HA</h3>
            <p>Track writable leader state, coordination posture, and cross-instance session ownership.</p>
          </div>
        </div>
        <div class="grid-2">
          <div class="card">
            <div class="topline"><h4>Failover Posture</h4><span class="muted mono" id="haMeta">-</span></div>
            <div id="haSummaryKVs" class="keyvals"><div class="empty">Loading control-plane HA...</div></div>
            <div class="pillbar" id="haStatusChips"><span class="chip muted">Loading...</span></div>
            <div class="pillbar" id="haWarnings"><span class="chip muted">Loading...</span></div>
          </div>
          <div class="card">
            <div class="topline"><h4>Instance Inventory</h4><span class="muted" id="haInstancesMeta">-</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Instance</th><th>Role</th><th>Health</th><th>Sessions</th><th>Heartbeat</th></tr></thead>
                <tbody id="haInstancesBody"><tr><td colspan="5" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
        </div>
      </section>

      <section id="view-sidecars" class="panel">

        <div class="panel-head">
          <div>
            <h3>Sidecars</h3>
            <p>Filter live and recently active workers by health, repo, version, and publish state. Click a row to inspect audit and cost context.</p>
          </div>
        </div>
        <div class="toolbar" style="margin-bottom:12px">
          <input id="sidecarQuery" placeholder="search node / repo / model">
          <select id="sidecarHealth">
            <option value="">All health</option>
            <option value="healthy">healthy</option>
            <option value="draining">draining</option>
            <option value="stale">stale</option>
            <option value="starting">starting</option>
            <option value="exited">exited</option>
          </select>
          <input id="sidecarRepo" placeholder="repo filter">
          <input id="sidecarVersion" placeholder="version filter">
          <select id="sidecarPolicyStatus">
            <option value="">All publish status</option>
            <option value="APPLIED">APPLIED</option>
            <option value="SENT">SENT</option>
            <option value="FAILED">FAILED</option>
            <option value="TIMED_OUT">TIMED_OUT</option>
            <option value="none">none</option>
          </select>
          <select id="sidecarConnected">
            <option value="">All connectivity</option>
            <option value="true">connected</option>
            <option value="false">disconnected</option>
          </select>
          <input id="sidecarHours" type="number" min="1" max="720" value="24" style="width:110px">
          <button id="sidecarApplyBtn" class="primary">Apply Filters</button>
          <button id="sidecarResetBtn" class="secondary">Reset</button>
        </div>
        <div class="split">
          <div class="card">
            <div class="topline"><h4>Inventory</h4><span class="muted" id="sidecarInventoryMeta">-</span></div>
            <div class="pillbar" id="sidecarAggChips"></div>
            <div class="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Node</th>
                    <th>Health</th>
                    <th>Repo</th>
                    <th>Policy</th>
                    <th>Audit</th>
                    <th>Cost</th>
                  </tr>
                </thead>
                <tbody id="sidecarsBody"><tr><td colspan="6" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
          <div class="stack">
            <div class="card">
              <div class="topline"><h4>Selected Sidecar</h4><span class="muted" id="sidecarDetailMeta">No selection</span></div>
              <div id="sidecarDetailKVs" class="keyvals"><div class="empty">Pick a sidecar row to inspect it.</div></div>
            </div>
            <div class="card">
              <div class="topline"><h4>Recent Audit</h4><span class="muted" id="sidecarAuditMeta">-</span></div>
              <div class="pillbar" id="sidecarAuditChips"></div>
              <div class="table-wrap">
                <table>
                  <thead><tr><th>Time</th><th>Decision</th><th>Channel</th><th>Provider</th><th>Reason</th></tr></thead>
                  <tbody id="sidecarAuditBody"><tr><td colspan="5" class="muted">No sidecar selected.</td></tr></tbody>
                </table>
              </div>
            </div>
            <div class="card">
              <div class="topline"><h4>Recent Cost</h4><span class="muted" id="sidecarCostMeta">-</span></div>
              <div id="sidecarCostKVs" class="keyvals"><div class="empty">No sidecar selected.</div></div>
              <div class="table-wrap">
                <table>
                  <thead><tr><th>Session</th><th>Repo</th><th>Model</th><th>USD</th><th>Last Seen</th></tr></thead>
                  <tbody id="sidecarSessionsBody"><tr><td colspan="5" class="muted">No sidecar selected.</td></tr></tbody>
                </table>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section id="view-policies" class="panel">
        <div class="panel-head">
          <div>
            <h3>Policies</h3>
            <p>Preview built-in templates, create or edit drafts, and run validate, test, and publish flows directly from the control plane.</p>
          </div>
        </div>
        <div class="grid-2">
          <div class="card">
            <div class="topline"><h4>Template Catalog</h4><span class="muted" id="templateMeta">-</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Name</th><th>Posture</th><th>Rules</th><th>Category</th></tr></thead>
                <tbody id="templatesBody"><tr><td colspan="4" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
            <div class="pillbar" id="templateTags" style="margin-top:10px"></div>
            <pre id="templatePreview">Select a template to preview its metadata and YAML.</pre>
          </div>
          <div class="card">
            <div class="topline"><h4>Policy Workbench</h4><span class="muted">server-side validate / test / publish</span></div>
            <div class="toolbar" style="margin-bottom:10px">
              <input id="draftIdInput" placeholder="draft id">
              <input id="publishSourceInput" placeholder="publish source" value="control-plane-dashboard">
              <button id="loadTemplateBtn" class="secondary">Load Template</button>
              <button id="createDraftBtn" class="secondary">Draft From Template</button>
              <button id="saveDraftBtn" class="primary">Save Draft</button>
              <button id="validatePolicyBtn" class="secondary">Validate</button>
              <button id="testPolicyBtn" class="secondary">Test</button>
              <button id="publishPolicyBtn" class="warn">Publish</button>
            </div>
            <textarea id="policyEditor" spellcheck="false"></textarea>
            <pre id="policyResult">Policy action results will appear here.</pre>
          </div>
        </div>
        <div class="grid-2" style="margin-top:14px">
          <div class="card">
            <div class="topline"><h4>Drafts</h4><span class="muted" id="draftsMeta">-</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Draft</th><th>Updated</th><th>Hash</th><th>Tests</th></tr></thead>
                <tbody id="draftsBody"><tr><td colspan="4" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
          <div class="card">
            <div class="topline"><h4>Published Versions</h4><span class="muted" id="versionsMeta">-</span></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Version</th><th>Draft</th><th>Published</th><th>Hash</th></tr></thead>
                <tbody id="versionsBody"><tr><td colspan="4" class="muted">Loading...</td></tr></tbody>
              </table>
            </div>
          </div>
        </div>
        <div class="card" style="margin-top:14px">
          <div class="topline"><h4>Publish Deliveries</h4><span class="muted" id="deliveriesMeta">-</span></div>
          <div class="table-wrap">
            <table>
              <thead><tr><th>Version</th><th>Node</th><th>Status</th><th>Updated</th><th>Reason</th></tr></thead>
              <tbody id="deliveriesBody"><tr><td colspan="5" class="muted">Loading...</td></tr></tbody>
            </table>
          </div>
        </div>
      </section>

      <section id="view-audit" class="panel">
        <div class="panel-head">
          <div>
            <h3>Audit</h3>
            <p>Query audit history across sidecars by decision, node, provider, repo, session, and free-text keyword. Export the filtered window when needed.</p>
          </div>
        </div>
        <div class="toolbar" style="margin-bottom:12px">
          <input id="auditKeyword" placeholder="keyword / reason / request id">
          <input id="auditNode" placeholder="node id">
          <input id="auditRepo" placeholder="repo">
          <input id="auditProvider" placeholder="provider">
          <input id="auditProtocol" placeholder="protocol">
          <input id="auditSession" placeholder="session id">
          <select id="auditDecision">
            <option value="">All decisions</option>
            <option value="ALLOW">ALLOW</option>
            <option value="APPROVE">APPROVE</option>
            <option value="DENY">DENY</option>
          </select>
          <select id="auditChannel">
            <option value="">All channels</option>
            <option value="L-IPC">L-IPC</option>
            <option value="L-HTTP">L-HTTP</option>
            <option value="C-HTTPS">C-HTTPS</option>
            <option value="HOST-GUARD">HOST-GUARD</option>
          </select>
          <input id="auditHours" type="number" min="1" max="720" value="24" style="width:110px">
          <button id="runAuditBtn" class="primary">Run Query</button>
          <button id="exportNDJSONBtn" class="secondary">Export NDJSON</button>
          <button id="exportCSVBtn" class="secondary">Export CSV</button>
          <button id="exportJSONBtn" class="secondary">Export JSON</button>
        </div>
        <div class="grid-2">
          <div class="card">
            <div class="topline"><h4>Audit Results</h4><span class="muted" id="auditMeta">-</span></div>
            <div class="pillbar" id="auditSummaryChips"></div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Time</th><th>Node</th><th>Decision</th><th>Channel</th><th>Repo</th><th>Reason</th></tr></thead>
                <tbody id="auditBody"><tr><td colspan="6" class="muted">Run a query to load audit events.</td></tr></tbody>
              </table>
            </div>
          </div>
          <div class="stack">
            <div class="card">
              <div class="topline"><h4>Audit Summary</h4><span class="muted">top dimensions</span></div>
              <div class="table-wrap">
                <table>
                  <thead><tr><th>Provider</th><th>Count</th></tr></thead>
                  <tbody id="auditProvidersBody"><tr><td colspan="2" class="muted">Run a query first.</td></tr></tbody>
                </table>
              </div>
              <div class="table-wrap" style="margin-top:12px">
                <table>
                  <thead><tr><th>Repo</th><th>Count</th></tr></thead>
                  <tbody id="auditReposBody"><tr><td colspan="2" class="muted">Run a query first.</td></tr></tbody>
                </table>
              </div>
            </div>
            <div class="card">
              <div class="topline"><h4>Selected Event</h4><span class="muted" id="auditDetailMeta">No selection</span></div>
              <pre id="auditDetail">Select an audit row to inspect the full event payload.</pre>
            </div>
          </div>
        </div>
      </section>

      <section id="view-settings" class="panel">
        <div class="panel-head">
          <div>
            <h3>Settings</h3>
            <p>Govern control-plane runtime settings with explicit hot-apply vs restart-required classification, version history, and rollback.</p>
          </div>
        </div>
        <div class="settings-actions">
          <button id="settingsSaveBtn" class="primary">Save Settings</button>
          <button id="configVersionRefreshBtn" class="secondary">Refresh Versions</button>
        </div>
        <div class="settings-summary">
          <div class="card">
            <h4>Config Path</h4>
            <div class="value mono" id="settingsConfigPath">-</div>
          </div>
          <div class="card">
            <h4>Latest Version</h4>
            <div class="value mono" id="settingsLatestVersion">-</div>
          </div>
          <div class="card">
            <h4>Hot Mutable</h4>
            <div class="value" id="settingsHotCount">-</div>
          </div>
        </div>
        <div class="grid-2">
          <div class="card">
            <div class="topline"><h4>Runtime Settings</h4><span class="muted" id="settingsMeta">-</span></div>
            <div id="settingsForm" class="settings-groups"><div class="empty">Loading settings...</div></div>
          </div>
          <div class="stack">
            <div class="card">
              <div class="topline"><h4>Apply Result</h4><span class="muted">last action</span></div>
              <pre id="settingsResult">Settings actions will appear here.</pre>
            </div>
            <div class="card">
              <div class="topline"><h4>Field Classification</h4><span class="muted">operator guidance</span></div>
              <div class="pillbar" id="settingsHints"></div>
            </div>
          </div>
        </div>
        <div class="card" style="margin-top:14px">
          <div class="topline"><h4>Config Versions</h4><span class="muted" id="configVersionsMeta">-</span></div>
          <div class="table-wrap">
            <table>
              <thead><tr><th>ID</th><th>Created</th><th>Source</th><th>Changed</th><th>Applied</th><th>Restart</th><th>Action</th></tr></thead>
              <tbody id="configVersionsBody"><tr><td colspan="7" class="muted">Loading config versions...</td></tr></tbody>
            </table>
          </div>
        </div>
      </section>
    </main>
  </div>

  <script>
    let accessToken = {{printf "%q" .token}};
    const state = {
      overview: null,
      sidecars: [],
      selectedSidecarId: '',
      sidecarDetail: null,
      templates: [],
      selectedTemplate: null,
      drafts: [],
      versions: [],
      deliveries: [],
      audit: null,
      selectedAudit: null,
      settings: null,
      configVersions: [],
      clusterContract: null,
      controlPlaneHA: null
    };

    function byId(id) { return document.getElementById(id); }
    function esc(value) {
      return String(value == null ? '' : value)
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;');
    }
    function fmtTime(value) {
      if (!value) return '-';
      const dt = new Date(value);
      if (Number.isNaN(dt.getTime())) return value;
      return dt.toLocaleString();
    }
    function fmtUSD(value) {
      const num = Number(value || 0);
      return '$' + num.toFixed(num >= 100 ? 0 : 2);
    }
    function badge(value) {
      const text = String(value == null ? '' : value);
      const cls = text.toLowerCase().replaceAll(/[^a-z0-9_-]/g, '-');
      return '<span class="badge ' + cls + '">' + esc(text || '-') + '</span>';
    }
    function pill(label, value) {
      return '<span class="chip"><strong>' + esc(label) + '</strong> ' + esc(value == null ? '-' : value) + '</span>';
    }
    function authURL(path, params) {
      const url = new URL(path, window.location.origin);
      if (accessToken) url.searchParams.set('token', accessToken);
      const clusterId = byId('clusterId').value.trim();
      if (clusterId) url.searchParams.set('cluster_id', clusterId);
      if (params) {
        Object.keys(params).forEach(function(key) {
          const value = params[key];
          if (value === undefined || value === null || value === '') return;
          url.searchParams.set(key, value);
        });
      }
      return url.toString();
    }
    async function fetchJSON(path, params, init) {
      const res = await fetch(authURL(path, params), init || {});
      const text = await res.text();
      let data = {};
      try { data = text ? JSON.parse(text) : {}; } catch (err) { throw new Error(text || ('HTTP ' + res.status)); }
      if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
      return data;
    }
    async function postJSON(path, payload) {
      return fetchJSON(path, null, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Access-Token': accessToken },
        body: JSON.stringify(payload || {})
      });
    }
    function setStatus(text, kind) {
      const el = byId('refreshStatus');
      el.textContent = text;
      el.className = 'status-pill' + (kind ? ' ' + kind : '');
    }
    function currentView() {
      const active = document.querySelector('.menu button.active');
      return active ? active.getAttribute('data-view') : 'overview';
    }
    function setView(view) {
      document.querySelectorAll('.menu button').forEach(function(btn) {
        btn.classList.toggle('active', btn.getAttribute('data-view') === view);
      });
      document.querySelectorAll('.panel').forEach(function(panel) {
        panel.classList.toggle('active', panel.id === 'view-' + view);
      });
    }
    function renderCountChips(targetId, items, labelPrefix) {
      const el = byId(targetId);
      if (!items || !items.length) {
        el.innerHTML = '<span class="chip muted">No data</span>';
        return;
      }
      el.innerHTML = items.map(function(item) {
        const label = labelPrefix ? (labelPrefix + ' ' + item.value) : item.value;
        return '<span class="chip">' + esc(label) + ': ' + esc(String(item.count)) + '</span>';
      }).join('');
    }
    function renderKeyvals(targetId, rows) {
      const el = byId(targetId);
      if (!rows || !rows.length) {
        el.innerHTML = '<div class="empty">No data.</div>';
        return;
      }
      el.innerHTML = rows.map(function(row) {
        return '<div class="row"><span class="muted">' + esc(row[0]) + '</span><strong>' + esc(row[1]) + '</strong></div>';
      }).join('');
    }
    function renderSimpleTable(targetId, items, columns, emptyText) {
      const body = byId(targetId);
      if (!items || !items.length) {
        body.innerHTML = '<tr><td colspan="' + columns.length + '" class="muted">' + esc(emptyText) + '</td></tr>';
        return;
      }
      body.innerHTML = items.map(function(item) {
        return '<tr>' + columns.map(function(col) { return '<td>' + col(item) + '</td>'; }).join('') + '</tr>';
      }).join('');
    }

    function settingInputId(key) {
      return 'setting-' + String(key || '').replaceAll(/[^a-z0-9]+/ig, '-');
    }
    function settingsFieldValue(field) {
      const el = byId(settingInputId(field.key));
      if (!el) return null;
      if (field.type === 'int') return Number(el.value || 0);
      return el.value;
    }
    function settingsFieldHTML(field, value) {
      const id = settingInputId(field.key);
      const reload = field.reload || 'restart';
      const cls = (field.type === 'password' || field.key.indexOf('dsn') >= 0) ? ' full' : '';
      const inputValue = value == null ? '' : String(value);
      if ((field.options || []).length) {
        return '<div class="settings-field' + cls + '"><label for="' + esc(id) + '">' + esc(field.label) + badge(reload) + '</label><select id="' + esc(id) + '" data-setting-key="' + esc(field.key) + '" data-setting-type="' + esc(field.type) + '">' + field.options.map(function(option) { return '<option value="' + esc(option) + '"' + (option === inputValue ? ' selected' : '') + '>' + esc(option) + '</option>'; }).join('') + '</select><p>' + esc(field.help || '') + '</p></div>';
      }
      const inputType = field.type === 'int' ? 'number' : (field.type === 'password' ? 'password' : 'text');
      return '<div class="settings-field' + cls + '"><label for="' + esc(id) + '">' + esc(field.label) + badge(reload) + '</label><input id="' + esc(id) + '" type="' + esc(inputType) + '" data-setting-key="' + esc(field.key) + '" data-setting-type="' + esc(field.type) + '" value="' + esc(inputValue) + '"' + (field.placeholder ? ' placeholder="' + esc(field.placeholder) + '"' : '') + '><p>' + esc(field.help || '') + '</p></div>';
    }
    function renderSettings() {
      const data = state.settings;
      if (!data || !data.settings) return;
      const snapshot = data.settings;
      const values = snapshot.values || {};
      const fields = snapshot.fields || [];
      const grouped = {};
      fields.forEach(function(field) {
        const group = field.group || 'General';
        if (!grouped[group]) grouped[group] = [];
        grouped[group].push(field);
      });
      byId('settingsConfigPath').textContent = data.config_path || '-';
      byId('settingsLatestVersion').textContent = data.latest_version && data.latest_version.id ? ('#' + data.latest_version.id) : '-';
      byId('settingsHotCount').textContent = String((snapshot.runtime_mutable || []).length);
      byId('settingsMeta').textContent = 'updated ' + fmtTime(snapshot.updated_at);
      byId('settingsHints').innerHTML = [
        pill('Hot mutable', (snapshot.runtime_mutable || []).length),
        pill('Restart required', (snapshot.restart_required || []).length),
        pill('Provider', snapshot.provider || '-')
      ].join('');
      byId('settingsForm').innerHTML = Object.keys(grouped).map(function(group) {
        const items = grouped[group];
        return '<div class="settings-group"><h5>' + esc(group) + '</h5><div class="settings-field-grid">' + items.map(function(field) { return settingsFieldHTML(field, values[field.key]); }).join('') + '</div></div>';
      }).join('') || '<div class="empty">No settings available.</div>';
      byId('runtimeCluster').textContent = values['deployment.cluster_id'] || '-';
      byId('runtimeWebsocket').textContent = values['control_plane.websocket_path'] || '-';
      byId('runtimeAuditIngest').textContent = values['control_plane.audit_ingest_path'] || '-';
      byId('runtimePublishAck').textContent = String(values['control_plane.publish_ack_timeout_seconds'] || 0) + 's';
      if (values['deployment.cluster_id']) {
        byId('clusterId').value = values['deployment.cluster_id'];
      }
    }
    function renderConfigVersionsError(message) {
      byId('configVersionsMeta').textContent = message || 'unavailable';
      byId('configVersionsBody').innerHTML = '<tr><td colspan="7" class="muted">' + esc(message || 'Config versions unavailable.') + '</td></tr>';
    }
    function renderConfigVersions() {
      const items = state.configVersions || [];
      byId('configVersionsMeta').textContent = 'matched ' + items.length + ' version(s)';
      renderSimpleTable('configVersionsBody', items, [
        function(item) { return '<strong class="mono">#' + esc(String(item.id || '-')) + '</strong>'; },
        function(item) { return esc(fmtTime(item.created_at)); },
        function(item) { return esc(item.source || '-'); },
        function(item) { return esc((item.changed_fields || []).join(', ') || '-'); },
        function(item) { return esc((item.applied_fields || []).join(', ') || '-'); },
        function(item) { return esc((item.restart_fields || []).join(', ') || '-'); },
        function(item) { return '<button class="secondary rollback-config-btn" data-version-id="' + esc(String(item.id || '')) + '">Rollback</button>'; }
      ], 'No config versions recorded yet.');
    }
    async function loadSettings() {
      state.settings = await fetchJSON('/api/v1/settings');
      renderSettings();
    }
    async function loadConfigVersions() {
      const data = await fetchJSON('/api/v1/config/versions', { limit: 20 });
      state.configVersions = data.items || [];
      if (state.settings && !state.settings.latest_version && state.configVersions.length) {
        state.settings.latest_version = state.configVersions[0];
      }
      renderSettings();
      renderConfigVersions();
    }
    async function refreshSettings() {
      await loadSettings();
      try {
        await loadConfigVersions();
      } catch (err) {
        state.configVersions = [];
        renderConfigVersionsError(err.message);
      }
    }
    async function saveSettings() {
      if (!state.settings || !state.settings.settings) {
        throw new Error('settings are not loaded');
      }
      const payload = {};
      (state.settings.settings.fields || []).forEach(function(field) {
        payload[field.key] = settingsFieldValue(field);
      });
      const data = await postJSON('/api/v1/settings', payload);
      byId('settingsResult').textContent = JSON.stringify(data, null, 2);
      if (data.settings && data.settings.values && data.settings.values['control_plane.access_token']) {
        accessToken = data.settings.values['control_plane.access_token'];
      }
      await Promise.all([loadOverview(), loadSidecars(), refreshSettings()]);
    }
    async function rollbackConfigVersion(versionId) {
      const numericId = Number(versionId || 0);
      if (!numericId) throw new Error('invalid version id');
      const data = await postJSON('/api/v1/config/rollback', { version_id: numericId });
      byId('settingsResult').textContent = JSON.stringify(data, null, 2);
      const snapshot = data.settings || null;
      if (snapshot && snapshot.values && snapshot.values['control_plane.access_token']) {
        accessToken = snapshot.values['control_plane.access_token'];
      }
      await Promise.all([loadOverview(), loadSidecars(), refreshSettings()]);
    }

    function renderOverview() {
      const overview = state.overview;
      if (!overview) return;
      byId('statWorkers').textContent = overview.total_nodes || 0;
      byId('statHealthy').textContent = overview.healthy_nodes || 0;
      byId('statApprovals').textContent = overview.pending_approvals || 0;
      byId('statTemplates').textContent = overview.template_count || 0;
      byId('statDrafts').textContent = overview.draft_count || 0;
      byId('statCost').textContent = fmtUSD(overview.recent_cost ? overview.recent_cost.total_usd : 0);
      byId('clusterMeta').textContent = 'cluster=' + (overview.cluster_id || 'default');
      byId('driverMeta').textContent = 'shared-state=' + (overview.shared_state_driver || 'unknown');
      byId('policyMeta').textContent = 'policy=' + (overview.published_policy ? overview.published_policy.version : '-');
      byId('overviewGeneratedAt').textContent = fmtTime(overview.generated_at);
      renderKeyvals('overviewFleetMeta', [
        ['Connected nodes', String(overview.connected_nodes || 0)],
        ['Ready nodes', String(overview.ready_nodes || 0)],
        ['Latest config', overview.latest_config_version || '-'],
        ['Latest policy', overview.published_policy ? overview.published_policy.version : '-']
      ]);
      renderCountChips('overviewHealthChips', Object.keys(overview.node_health_counts || {}).map(function(key) { return { value: key, count: overview.node_health_counts[key] }; }), 'health');
      renderCountChips('overviewStateChips', Object.keys(overview.node_state_counts || {}).map(function(key) { return { value: key, count: overview.node_state_counts[key] }; }), 'state');

      const audit = overview.recent_audit || {};
      renderKeyvals('overviewAuditMeta', [
        ['Events', String(audit.total || 0)],
        ['Latest', fmtTime(audit.latest_at)],
        ['Window start', fmtTime(audit.window_start)],
        ['Window end', fmtTime(audit.window_end)]
      ]);
      renderCountChips('overviewAuditDecisionChips', audit.decisions || [], 'decision');
      renderSimpleTable('overviewTopNodesBody', audit.nodes || [], [
        function(item) { return '<strong>' + esc(item.value) + '</strong>'; },
        function(item) { return esc(String(item.count)); }
      ], 'No recent node activity.');

      const recentCost = overview.recent_cost || {};
      renderKeyvals('overviewCostMeta', [
        ['Active sessions', String(recentCost.active_sessions || 0)],
        ['Active repos', String(recentCost.active_repos || 0)],
        ['Blocked sessions', String(recentCost.blocked_sessions || 0)],
        ['Requests', String(recentCost.requests || 0)]
      ]);
      byId('overviewCostChips').innerHTML = [
        pill('API keys', String(recentCost.active_api_keys || 0)),
        pill('Models', String(recentCost.active_models || 0)),
        pill('Input tokens', String(recentCost.input_tokens || 0)),
        pill('Output tokens', String(recentCost.output_tokens || 0))
      ].join('');
      renderSimpleTable('overviewTopReposBody', recentCost.top_repos || [], [
        function(item) { return '<strong>' + esc(item.label) + '</strong>'; },
        function(item) { return esc(fmtUSD(item.total_usd)); },
        function(item) { return esc(String(item.requests || 0)); }
      ], 'No repo cost data.');
      renderSimpleTable('overviewTopModelsBody', recentCost.top_models || [], [
        function(item) { return '<strong>' + esc(item.label) + '</strong>'; },
        function(item) { return esc(item.provider || '-'); },
        function(item) { return esc(fmtUSD(item.total_usd)); },
        function(item) { return esc(String(item.requests || 0)); }
      ], 'No model cost data.');
      renderSimpleTable('overviewDeliveriesBody', overview.recent_publish_deliveries || [], [
        function(item) { return esc(item.version || '-'); },
        function(item) { return esc(item.node_id || '-'); },
        function(item) { return badge(item.status || 'none'); },
        function(item) { return esc(fmtTime(item.updated_at)); },
        function(item) { return esc(item.reason || '-'); }
      ], 'No publish deliveries recorded.');
    }

    function renderContract() {
      const contract = state.clusterContract;
      if (!contract) return;
      byId('contractMeta').textContent = fmtTime(contract.generated_at) + ' / ' + (contract.status || 'unknown');
      renderKeyvals('contractSummaryKVs', [
        ['Status', contract.status || '-'],
        ['Active workers', String(contract.active_nodes || 0)],
        ['Unsupported', String(contract.unsupported_nodes || 0)],
        ['Stale', String(contract.stale_nodes || 0)],
        ['Draining', String(contract.draining_nodes || 0)],
        ['Pending approvals', String(contract.pending_approvals || 0)]
      ]);
      byId('contractStatusChips').innerHTML = [
        badge(contract.status || 'unknown'),
        pill('Supported', contract.supported ? 'yes' : 'no'),
        pill('Config', contract.config_converged ? 'converged' : ((contract.config_coverage || 0) + '/' + (contract.config_expected_coverage || 0))),
        pill('Policy', contract.policy_managed ? (contract.policy_converged ? 'converged' : 'drift') : 'not-managed')
      ].join('');
      renderKeyvals('contractRolloutKVs', [
        ['Config target', contract.config_target_hash || '-'],
        ['Config coverage', String(contract.config_coverage || 0) + ' / ' + String(contract.config_expected_coverage || 0)],
        ['Policy target', contract.policy_target_version || (contract.policy_managed ? '-' : 'not-managed')],
        ['Nodes', String(contract.node_count || 0)]
      ]);
      byId('contractRolloutChips').innerHTML = [
        pill('Shared drivers', String((contract.shared_state_drivers || []).length)),
        pill('Coordination drivers', String((contract.coordination_drivers || []).length)),
        pill('Warnings', String((contract.warnings || []).length))
      ].join('');
      const warnings = contract.warnings || [];
      byId('contractWarnings').innerHTML = warnings.length ? warnings.map(function(item) {
        return '<span class="chip">' + esc(item) + '</span>';
      }).join('') : '<span class="chip muted">No contract warnings.</span>';
      renderSimpleTable('contractSharedDriversBody', contract.shared_state_drivers || [], [
        function(item) { return '<strong>' + esc(item.value) + '</strong>'; },
        function(item) { return esc(String(item.count)); }
      ], 'No active shared-state driver data.');
      renderSimpleTable('contractCoordDriversBody', contract.coordination_drivers || [], [
        function(item) { return '<strong>' + esc(item.value) + '</strong>'; },
        function(item) { return esc(String(item.count)); }
      ], 'No active coordination driver data.');
      renderSimpleTable('contractConfigVersionsBody', contract.config_versions || [], [
        function(item) { return '<strong>' + esc(item.value) + '</strong>'; },
        function(item) { return esc(String(item.count)); }
      ], 'No config-version coverage recorded.');
      renderSimpleTable('contractPolicyStatusBody', contract.policy_status_counts || [], [
        function(item) { return '<strong>' + esc(item.value) + '</strong>'; },
        function(item) { return esc(String(item.count)); }
      ], contract.policy_managed ? 'No policy rollout data.' : 'Control-plane policy rollout is not active.');
      byId('contractNodesMeta').textContent = 'nodes=' + String((contract.nodes || []).length);
      renderSimpleTable('contractNodesBody', contract.nodes || [], [
        function(item) { return '<strong>' + esc(item.node.node_id) + '</strong>'; },
        function(item) { return badge(item.node.health || 'unknown'); },
        function(item) { return badge(item.supported_topology ? 'supported' : (item.support_known ? 'unsupported' : 'unknown')); },
        function(item) { return esc(item.config_hash || '-'); },
        function(item) { return esc((item.policy_version || '-') + ' / ' + (item.policy_status || '-')); },
        function(item) { return esc((item.warnings || []).slice(0, 2).join('; ') || '-'); }
      ], 'No node contract data.');
      const primaryShared = contract.shared_state_drivers && contract.shared_state_drivers.length ? contract.shared_state_drivers[0].value : (state.overview ? state.overview.shared_state_driver : 'unknown');
      byId('driverMeta').textContent = 'shared-state=' + (primaryShared || 'unknown') + ' / contract=' + (contract.status || 'unknown');
      byId('policyMeta').textContent = 'policy=' + (contract.policy_target_version || (contract.policy_managed ? '-' : 'not-managed'));
    }

function renderHA() {
  const data = state.controlPlaneHA;
  if (!data) return;
  byId('haMeta').textContent = fmtTime(data.generated_at) + ' / ' + (data.coordination_driver || 'unknown');
  renderKeyvals('haSummaryKVs', [
    ['Writable instance', data.writable_instance_id || '-'],
    ['Self instance', data.self_instance_id || '-'],
    ['Instances', String(data.instance_count || 0)],
    ['Sessions', String(data.session_count || 0)],
    ['Shared state', data.shared_state_driver || '-'],
    ['Lease TTL', String(data.write_lease_ttl_seconds || 0) + 's']
  ]);
  byId('haStatusChips').innerHTML = [
    badge(data.writable ? 'leader' : 'standby'),
    pill('Coordination', data.coordination_driver || '-'),
    pill('Session owners', String((data.sessions_by_instance || []).length)),
    pill('Warnings', String((data.warnings || []).length))
  ].join('');
  const warnings = data.warnings || [];
  byId('haWarnings').innerHTML = warnings.length ? warnings.map(function(item) {
    return '<span class="chip">' + esc(item) + '</span>';
  }).join('') : '<span class="chip muted">No failover warnings.</span>';
  byId('haInstancesMeta').textContent = 'instances=' + String((data.instances || []).length);
  renderSimpleTable('haInstancesBody', data.instances || [], [
    function(item) { return '<strong>' + esc(item.instance_id || '-') + '</strong><div class="muted">' + esc(item.listen_addr || '-') + '</div>'; },
    function(item) { return badge(item.role || (item.writable ? 'leader' : 'standby')); },
    function(item) { return badge(item.health || 'unknown'); },
    function(item) { return esc(String(item.session_count || 0)); },
    function(item) { return esc(fmtTime(item.last_heartbeat)); }
  ], 'No control-plane instances reported.');
}

    function sidecarFilters() {
      return {
        query: byId('sidecarQuery').value.trim(),
        health: byId('sidecarHealth').value,
        repo: byId('sidecarRepo').value.trim(),
        version: byId('sidecarVersion').value.trim(),
        policy_status: byId('sidecarPolicyStatus').value,
        connected: byId('sidecarConnected').value,
        hours: byId('sidecarHours').value || '24'
      };
    }

    function renderSidecars() {
      const body = byId('sidecarsBody');
      if (!state.sidecars.length) {
        body.innerHTML = '<tr><td colspan="6" class="muted">No sidecars matched the current filters.</td></tr>';
        return;
      }
      body.innerHTML = state.sidecars.map(function(item) {
        const selected = state.selectedSidecarId === item.node.node_id ? ' class="selected"' : '';
        const repo = item.primary_repo || (item.recent_repos && item.recent_repos[0]) || '-';
        return '<tr data-clickable="true" data-node="' + esc(item.node.node_id) + '"' + selected + '>' +
          '<td><strong>' + esc(item.node.node_id) + '</strong><div class="muted">' + esc(item.node.version || '') + '</div></td>' +
          '<td>' + badge(item.node.health) + '<div class="muted">' + esc(item.node.state || '-') + '</div></td>' +
          '<td>' + esc(repo) + '<div class="muted">' + esc(String(item.recent_sessions || 0)) + ' sessions</div></td>' +
          '<td>' + (item.node.policy_publish_status ? badge(item.node.policy_publish_status) : '<span class="muted">-</span>') + '</td>' +
          '<td>' + esc(String(item.recent_audit_total || 0)) + '<div class="muted">deny ' + esc(String(item.recent_deny || 0)) + '</div></td>' +
          '<td>' + esc(fmtUSD(item.recent_cost_usd)) + '<div class="muted">req ' + esc(String(item.recent_requests || 0)) + '</div></td>' +
          '</tr>';
      }).join('');
      body.querySelectorAll('tr[data-node]').forEach(function(row) {
        row.onclick = function() { loadSidecarDetail(row.getAttribute('data-node')); };
      });
    }

    function renderSidecarAggregates(data) {
      const health = data.aggregates && data.aggregates.health ? data.aggregates.health : [];
      const repos = data.aggregates && data.aggregates.repos ? data.aggregates.repos : [];
      const statuses = data.aggregates && data.aggregates.policy_status ? data.aggregates.policy_status : [];
      byId('sidecarInventoryMeta').textContent = 'matched ' + (data.matched || 0) + ' / total ' + (data.total || 0) + '  window=' + fmtTime(data.window_start) + ' -> ' + fmtTime(data.window_end);
      byId('sidecarAggChips').innerHTML = health.concat(statuses).slice(0, 8).map(function(item) {
        return '<span class="chip">' + esc(item.value) + ': ' + esc(String(item.count)) + '</span>';
      }).join('');
      if (repos.length) {
        byId('sidecarAggChips').innerHTML += repos.slice(0, 3).map(function(item) {
          return '<span class="chip">repo ' + esc(item.value) + ': ' + esc(String(item.count)) + '</span>';
        }).join('');
      }
    }

    function renderSidecarDetail(detail) {
      state.sidecarDetail = detail;
      state.selectedSidecarId = detail.item.node.node_id;
      renderSidecars();
      byId('sidecarDetailMeta').textContent = detail.item.node.node_id + ' / ' + (detail.item.node.health || 'unknown');
      renderKeyvals('sidecarDetailKVs', [
        ['Node', detail.item.node.node_id],
        ['Session', detail.item.node.session_id || '-'],
        ['Version', detail.item.node.version || '-'],
        ['Repo', detail.item.primary_repo || '-'],
        ['Connected', detail.item.node.connected ? 'yes' : 'no'],
        ['Policy', detail.item.node.policy_version ? (detail.item.node.policy_version + ' / ' + (detail.item.node.policy_publish_status || '-')) : '-']
      ]);
      const audit = detail.recent_audit || {};
      byId('sidecarAuditMeta').textContent = 'matched ' + (audit.matched || 0) + ' events';
      renderCountChips('sidecarAuditChips', audit.summary ? audit.summary.decisions : [], 'decision');
      renderSimpleTable('sidecarAuditBody', audit.items || [], [
        function(item) { return esc(fmtTime(item.timestamp)); },
        function(item) { return badge(item.decision); },
        function(item) { return esc(item.channel || '-'); },
        function(item) { return esc(item.provider || '-'); },
        function(item) { return esc(item.reason || '-'); }
      ], 'No recent audit events for this sidecar.');
      const cost = detail.recent_cost || {};
      byId('sidecarCostMeta').textContent = 'sessions ' + (cost.sessions || 0) + ' / repos ' + (cost.repo_count || 0);
      renderKeyvals('sidecarCostKVs', [
        ['Total USD', fmtUSD(cost.total_usd || 0)],
        ['Requests', String(cost.requests || 0)],
        ['Input tokens', String(cost.input_tokens || 0)],
        ['Output tokens', String(cost.output_tokens || 0)]
      ]);
      renderSimpleTable('sidecarSessionsBody', cost.session_items || [], [
        function(item) { return '<strong>' + esc(item.session_id) + '</strong>'; },
        function(item) { return esc(item.repo_path || '-'); },
        function(item) { return esc(item.model || '-'); },
        function(item) { return esc(fmtUSD(item.total_usd)); },
        function(item) { return esc(fmtTime(item.last_seen)); }
      ], 'No recent cost sessions for this sidecar.');
    }

    function renderTemplates() {
      const body = byId('templatesBody');
      if (!state.templates.length) {
        body.innerHTML = '<tr><td colspan="4" class="muted">No templates available.</td></tr>';
        return;
      }
      body.innerHTML = state.templates.map(function(item) {
        const selected = state.selectedTemplate && state.selectedTemplate.id === item.id ? ' class="selected"' : '';
        return '<tr data-clickable="true" data-template="' + esc(item.id) + '"' + selected + '>' +
          '<td><strong>' + esc(item.name) + '</strong><div class="muted">' + esc(item.description || '') + '</div></td>' +
          '<td>' + badge(item.posture || 'standard') + '</td>' +
          '<td>' + esc(String(item.rule_count || 0)) + '</td>' +
          '<td>' + esc(item.category || '-') + '</td>' +
          '</tr>';
      }).join('');
      body.querySelectorAll('tr[data-template]').forEach(function(row) {
        row.onclick = function() { loadTemplateDetail(row.getAttribute('data-template')); };
      });
    }

    function renderTemplateDetail(detail) {
      state.selectedTemplate = detail;
      renderTemplates();
      byId('templateMeta').textContent = detail.name + ' / ' + detail.posture + ' / rules=' + detail.rule_count;
      byId('templateTags').innerHTML = []
        .concat(detail.tags || [])
        .concat(detail.recommended_for || [])
        .map(function(item) { return '<span class="chip">' + esc(item) + '</span>'; })
        .join('');
      byId('templatePreview').textContent = JSON.stringify({
        id: detail.id,
        name: detail.name,
        posture: detail.posture,
        category: detail.category,
        rule_count: detail.rule_count,
        validate_report: detail.validate_report,
        test_report: detail.test_report,
        notes: detail.notes,
        yaml_content: detail.yaml_content
      }, null, 2);
    }

    function renderDrafts() {
      byId('draftsMeta').textContent = 'drafts=' + state.drafts.length;
      renderSimpleTable('draftsBody', state.drafts, [
        function(item) { return '<strong>' + esc(item.draft_id) + '</strong>'; },
        function(item) { return esc(fmtTime(item.updated_at)); },
        function(item) { return '<span class="mono">' + esc((item.policy_hash || '').slice(0, 16)) + '</span>'; },
        function(item) { return esc(String(item.test_report ? item.test_report.passed : 0) + '/' + String(item.test_report ? item.test_report.scenario_count : 0)); }
      ], 'No drafts yet.');
      byId('draftsBody').querySelectorAll('tr').forEach(function(row, index) {
        if (!state.drafts[index]) return;
        row.setAttribute('data-clickable', 'true');
        row.onclick = function() {
          loadDraft(state.drafts[index].draft_id);
        };
      });
    }

    function renderVersions() {
      byId('versionsMeta').textContent = 'versions=' + state.versions.length;
      renderSimpleTable('versionsBody', state.versions, [
        function(item) { return '<strong>' + esc(item.version) + '</strong>'; },
        function(item) { return esc(item.draft_id || '-'); },
        function(item) { return esc(fmtTime(item.published_at)); },
        function(item) { return '<span class="mono">' + esc((item.policy_hash || '').slice(0, 16)) + '</span>'; }
      ], 'No published versions.');
    }

    function renderDeliveries() {
      byId('deliveriesMeta').textContent = 'deliveries=' + state.deliveries.length;
      renderSimpleTable('deliveriesBody', state.deliveries, [
        function(item) { return esc(item.version || '-'); },
        function(item) { return esc(item.node_id || '-'); },
        function(item) { return badge(item.status || 'unknown'); },
        function(item) { return esc(fmtTime(item.updated_at)); },
        function(item) { return esc(item.reason || '-'); }
      ], 'No deliveries recorded.');
    }

    function auditFilters() {
      return {
        keyword: byId('auditKeyword').value.trim(),
        node_id: byId('auditNode').value.trim(),
        repo: byId('auditRepo').value.trim(),
        provider: byId('auditProvider').value.trim(),
        protocol: byId('auditProtocol').value.trim(),
        session_id: byId('auditSession').value.trim(),
        decision: byId('auditDecision').value,
        channel: byId('auditChannel').value,
        hours: byId('auditHours').value || '24'
      };
    }

    function renderAudit() {
      const data = state.audit;
      if (!data) return;
      byId('auditMeta').textContent = 'matched ' + (data.matched || 0) + ' / scanned ' + (data.scanned || 0) + ' events';
      const summary = data.summary || {};
      byId('auditSummaryChips').innerHTML = []
        .concat((summary.decisions || []).slice(0, 4).map(function(item) { return pill(item.value, String(item.count)); }))
        .concat((summary.channels || []).slice(0, 4).map(function(item) { return pill(item.value, String(item.count)); }))
        .join('');
      renderSimpleTable('auditBody', data.items || [], [
        function(item) { return esc(fmtTime(item.timestamp)); },
        function(item) { return esc(item.node_id || '-'); },
        function(item) { return badge(item.decision); },
        function(item) { return esc(item.channel || '-'); },
        function(item) { return esc(item.repo || '-'); },
        function(item) { return esc(item.reason || '-'); }
      ], 'No audit events matched the current query.');
      byId('auditBody').querySelectorAll('tr').forEach(function(row, index) {
        if (!data.items || !data.items[index]) return;
        row.setAttribute('data-clickable', 'true');
        row.onclick = function() {
          state.selectedAudit = data.items[index];
          byId('auditDetailMeta').textContent = data.items[index].request_id || data.items[index].session_id || 'selected event';
          byId('auditDetail').textContent = JSON.stringify(data.items[index], null, 2);
        };
      });
      renderSimpleTable('auditProvidersBody', summary.providers || [], [
        function(item) { return '<strong>' + esc(item.value) + '</strong>'; },
        function(item) { return esc(String(item.count)); }
      ], 'No provider counts.');
      renderSimpleTable('auditReposBody', summary.repos || [], [
        function(item) { return '<strong>' + esc(item.value) + '</strong>'; },
        function(item) { return esc(String(item.count)); }
      ], 'No repo counts.');
    }

    async function loadOverview() {
      state.overview = await fetchJSON('/api/v1/cluster/overview');
      renderOverview();
    }
    async function loadContract() {
      state.clusterContract = await fetchJSON('/api/v1/cluster/contract');
      renderContract();
    }
    async function loadHA() {
      state.controlPlaneHA = await fetchJSON('/api/v1/control-plane/ha');
      renderHA();
    }
    async function loadSidecars() {
      const data = await fetchJSON('/api/v1/sidecars', sidecarFilters());
      state.sidecars = data.items || [];
      renderSidecarAggregates(data);
      renderSidecars();
      if (state.selectedSidecarId) {
        const stillExists = state.sidecars.find(function(item) { return item.node.node_id === state.selectedSidecarId; });
        if (stillExists) {
          await loadSidecarDetail(state.selectedSidecarId);
          return;
        }
      }
      if (state.sidecars.length) {
        await loadSidecarDetail(state.sidecars[0].node.node_id);
      } else {
        byId('sidecarDetailMeta').textContent = 'No selection';
        renderKeyvals('sidecarDetailKVs', []);
        renderSimpleTable('sidecarAuditBody', [], [function() { return ''; }], 'No sidecar selected.');
        renderKeyvals('sidecarCostKVs', []);
        renderSimpleTable('sidecarSessionsBody', [], [function() { return ''; }], 'No sidecar selected.');
      }
    }
    async function loadSidecarDetail(nodeId) {
      state.selectedSidecarId = nodeId;
      const detail = await fetchJSON('/api/v1/sidecars/' + encodeURIComponent(nodeId), { hours: byId('sidecarHours').value || '24' });
      renderSidecarDetail(detail);
    }
    async function loadTemplates() {
      const data = await fetchJSON('/api/v1/policies/templates');
      state.templates = data.items || [];
      renderTemplates();
      if (!state.selectedTemplate && state.templates.length) {
        await loadTemplateDetail(state.templates[0].id);
      }
    }
    async function loadTemplateDetail(templateId) {
      const detail = await fetchJSON('/api/v1/policies/templates/' + encodeURIComponent(templateId));
      renderTemplateDetail(detail);
    }
    async function loadDrafts() {
      const data = await fetchJSON('/api/v1/policies/drafts');
      state.drafts = data.items || [];
      renderDrafts();
    }
    async function loadDraft(draftId) {
      const draft = await fetchJSON('/api/v1/policies/drafts/' + encodeURIComponent(draftId));
      byId('draftIdInput').value = draft.draft_id || '';
      byId('policyEditor').value = draft.yaml_content || '';
      byId('policyResult').textContent = JSON.stringify(draft, null, 2);
    }
    async function loadVersions() {
      const data = await fetchJSON('/api/v1/policies/versions');
      state.versions = data.items || [];
      renderVersions();
    }
    async function loadDeliveries() {
      const data = await fetchJSON('/api/v1/policies/deliveries');
      state.deliveries = data.items || [];
      renderDeliveries();
    }
    async function runAuditQuery() {
      state.audit = await fetchJSON('/api/v1/audits/query', auditFilters());
      renderAudit();
    }
    async function refreshPolicies() {
      await Promise.all([loadTemplates(), loadDrafts(), loadVersions(), loadDeliveries()]);
    }
    async function refreshAll() {
      setStatus('refreshing', 'warn');
      try {
        await Promise.all([loadOverview(), loadContract(), loadHA(), loadSidecars(), refreshPolicies(), runAuditQuery(), refreshSettings()]);
        if (state.clusterContract) renderContract();
        setStatus('ready', 'ok');
      } catch (err) {
        setStatus(err.message, 'danger');
        throw err;
      }
    }


    function policyPayload() {
      return {
        draft_id: byId('draftIdInput').value.trim(),
        yaml_content: byId('policyEditor').value,
        source: byId('publishSourceInput').value.trim() || 'control-plane-dashboard',
        metadata: { origin: 'control-plane-dashboard' }
      };
    }

    async function saveDraft() {
      const payload = policyPayload();
      const data = await postJSON('/api/v1/policies/drafts', { draft_id: payload.draft_id, yaml_content: payload.yaml_content });
      byId('draftIdInput').value = data.draft_id || payload.draft_id;
      byId('policyResult').textContent = JSON.stringify(data, null, 2);
      await loadDrafts();
    }
    async function runPolicyValidate() {
      const data = await postJSON('/api/v1/policies/validate', { yaml_content: byId('policyEditor').value });
      byId('policyResult').textContent = JSON.stringify(data, null, 2);
    }
    async function runPolicyTest() {
      const data = await postJSON('/api/v1/policies/test', { yaml_content: byId('policyEditor').value });
      byId('policyResult').textContent = JSON.stringify(data, null, 2);
    }
    async function publishPolicy() {
      const data = await postJSON('/api/v1/policies/publish', policyPayload());
      byId('policyResult').textContent = JSON.stringify(data, null, 2);
      await Promise.all([loadOverview(), loadContract(), loadVersions(), loadDeliveries(), loadSidecars()]);
      if (state.clusterContract) renderContract();
    }

    async function loadSelectedTemplateIntoEditor() {
      if (!state.selectedTemplate) {
        byId('policyResult').textContent = 'Select a template first.';
        return;
      }
      byId('draftIdInput').value = state.selectedTemplate.id + '-draft';
      byId('policyEditor').value = state.selectedTemplate.yaml_content || '';
      byId('policyResult').textContent = 'Loaded template ' + state.selectedTemplate.id + ' into the workbench.';
    }
    async function createDraftFromTemplate() {
      if (!state.selectedTemplate) {
        byId('policyResult').textContent = 'Select a template first.';
        return;
      }
      const requestedDraftId = byId('draftIdInput').value.trim();
      const data = await postJSON('/api/v1/policies/templates/' + encodeURIComponent(state.selectedTemplate.id) + '/drafts', requestedDraftId ? { draft_id: requestedDraftId } : {});
      byId('draftIdInput').value = data.draft.draft_id || requestedDraftId;
      byId('policyEditor').value = data.draft.yaml_content || '';
      byId('policyResult').textContent = JSON.stringify(data, null, 2);
      await loadDrafts();
    }

    function exportAudit(format) {
      window.open(authURL('/api/v1/audits/export', Object.assign({ format: format }, auditFilters())), '_blank');
    }

    document.querySelectorAll('.menu button').forEach(function(btn) {
      btn.onclick = function() { setView(btn.getAttribute('data-view')); };
    });
    byId('refreshBtn').onclick = function() { refreshAll().catch(function(err) { byId('policyResult').textContent = err.message; byId('settingsResult').textContent = err.message; }); };
    byId('auditRefreshBtn').onclick = function() { runAuditQuery().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('policyRefreshBtn').onclick = function() { refreshPolicies().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('sidecarRefreshBtn').onclick = function() { loadSidecars().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('settingsRefreshBtn').onclick = function() { refreshSettings().catch(function(err) { setStatus(err.message, 'danger'); byId('settingsResult').textContent = err.message; }); };
    byId('sidecarApplyBtn').onclick = function() { loadSidecars().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('sidecarResetBtn').onclick = function() {
      byId('sidecarQuery').value = '';
      byId('sidecarHealth').value = '';
      byId('sidecarRepo').value = '';
      byId('sidecarVersion').value = '';
      byId('sidecarPolicyStatus').value = '';
      byId('sidecarConnected').value = '';
      byId('sidecarHours').value = '24';
      loadSidecars().catch(function(err) { setStatus(err.message, 'danger'); });
    };
    byId('loadTemplateBtn').onclick = function() { loadSelectedTemplateIntoEditor().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('createDraftBtn').onclick = function() { createDraftFromTemplate().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('saveDraftBtn').onclick = function() { saveDraft().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('validatePolicyBtn').onclick = function() { runPolicyValidate().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('testPolicyBtn').onclick = function() { runPolicyTest().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('publishPolicyBtn').onclick = function() { publishPolicy().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('settingsSaveBtn').onclick = function() { saveSettings().catch(function(err) { setStatus(err.message, 'danger'); byId('settingsResult').textContent = err.message; }); };
    byId('configVersionRefreshBtn').onclick = function() { loadConfigVersions().catch(function(err) { setStatus(err.message, 'danger'); renderConfigVersionsError(err.message); }); };
    byId('configVersionsBody').onclick = function(event) {
      const btn = event.target.closest('.rollback-config-btn');
      if (!btn) return;
      const versionId = btn.getAttribute('data-version-id');
      if (!window.confirm('Rollback control-plane config to version #' + versionId + '?')) return;
      rollbackConfigVersion(versionId).catch(function(err) { setStatus(err.message, 'danger'); byId('settingsResult').textContent = err.message; });
    };
    byId('runAuditBtn').onclick = function() { runAuditQuery().catch(function(err) { setStatus(err.message, 'danger'); }); };
    byId('exportNDJSONBtn').onclick = function() { exportAudit('ndjson'); };
    byId('exportCSVBtn').onclick = function() { exportAudit('csv'); };
    byId('exportJSONBtn').onclick = function() { exportAudit('json'); };

    refreshAll().catch(function(err) {
      setStatus(err.message, 'danger');
      byId('policyResult').textContent = err.message;
    });
  </script>
</body>
</html>`))
