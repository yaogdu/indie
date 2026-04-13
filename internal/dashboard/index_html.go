package dashboard

const indexHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8"/>
  <meta name="viewport" content="width=device-width, initial-scale=1"/>
  <title>indie dashboard</title>
  <style>
    :root {
      --bg: #eef3f6;
      --bg-soft: #f7fafc;
      --panel: #ffffff;
      --panel-2: #f6f9fb;
      --line: #d4dde5;
      --line-strong: #b8c7d3;
      --text: #162236;
      --muted: #5d6f82;
      --accent: #0f6fb8;
      --accent-soft: #e9f4ff;
      --ok: #0f8458;
      --warn: #a25d08;
      --danger: #b42333;
      --radius: 12px;
      --shadow: 0 8px 20px rgba(21, 46, 74, 0.08);
      --mono: "IBM Plex Mono", "SFMono-Regular", Menlo, Consolas, monospace;
      --sans: "Space Grotesk", "IBM Plex Sans", "Segoe UI", sans-serif;
    }

    * { box-sizing: border-box; }

    html, body {
      margin: 0;
      padding: 0;
      min-height: 100%;
      background:
        radial-gradient(1100px 380px at 18% -8%, #d1e8f9 0%, transparent 55%),
        radial-gradient(900px 300px at 95% 0%, #dceee3 0%, transparent 60%),
        linear-gradient(180deg, #eef3f6, #e8edf2 65%, #e5ebf1);
      color: var(--text);
      font-family: var(--sans);
    }

    .app {
      width: min(1600px, 96vw);
      margin: 16px auto 24px auto;
      display: grid;
      grid-template-columns: 280px minmax(0, 1fr);
      gap: 14px;
      align-items: start;
    }

    .sidebar {
      position: sticky;
      top: 10px;
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 14px;
      box-shadow: var(--shadow);
      padding: 14px;
      display: grid;
      gap: 14px;
    }

    .brand {
      display: grid;
      gap: 6px;
      border-bottom: 1px dashed var(--line);
      padding-bottom: 12px;
    }

    .brand .title {
      margin: 0;
      font-size: 18px;
      letter-spacing: 0.02em;
      font-weight: 700;
      color: #10243c;
    }

    .brand .subtitle {
      margin: 0;
      font-size: 12px;
      color: var(--muted);
    }

    .menu {
      display: grid;
      gap: 6px;
    }

    .menu button {
      width: 100%;
      text-align: left;
      border: 1px solid var(--line);
      background: #f4f8fb;
      color: #17304b;
      border-radius: 10px;
      padding: 9px 10px;
      font: inherit;
      font-size: 13px;
      font-weight: 600;
      cursor: pointer;
      transition: background .12s ease, transform .12s ease, box-shadow .12s ease;
    }

    .menu button:hover {
      background: #eaf2f8;
      transform: translateY(-1px);
      box-shadow: 0 6px 12px rgba(23, 56, 83, 0.12);
    }

    .menu button.active {
      background: var(--accent-soft);
      border-color: #9fc7e8;
      color: #0e4f81;
    }

    .runtime-box {
      display: grid;
      gap: 8px;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 10px;
      background: var(--panel-2);
      font-family: var(--mono);
      font-size: 12px;
    }

    .runtime-box h4 {
      margin: 0;
      color: #1f4261;
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: 0.08em;
    }

    .runtime-row {
      display: flex;
      justify-content: space-between;
      gap: 10px;
      align-items: baseline;
    }

    .runtime-row .k { color: var(--muted); }
    .runtime-row .v {
      color: #102338;
      font-weight: 600;
      text-align: right;
    }

    .main {
      min-width: 0;
      display: grid;
      gap: 12px;
    }

    .hero {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 14px;
      box-shadow: var(--shadow);
      padding: 14px;
      display: grid;
      gap: 12px;
    }

    .hero-head {
      display: flex;
      gap: 10px;
      justify-content: space-between;
      align-items: baseline;
      flex-wrap: wrap;
    }

    .hero h1 {
      margin: 0;
      font-size: clamp(26px, 4vw, 52px);
      line-height: 1;
      letter-spacing: .015em;
      color: #10243c;
      font-weight: 700;
    }

    .hero .sub {
      color: var(--muted);
      font-size: 12px;
      max-width: 72ch;
    }

    .toolbar {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      align-items: center;
    }

    .toolbar button,
    .toolbar select,
    .toolbar input {
      font: inherit;
      font-size: 12px;
      border: 1px solid var(--line);
      background: #f5f9fb;
      border-radius: 10px;
      color: var(--text);
      padding: 8px 10px;
    }

    .toolbar button {
      cursor: pointer;
      font-weight: 600;
      transition: transform .12s ease, box-shadow .12s ease, background .12s ease;
    }

    .toolbar button:hover {
      background: #eaf3f9;
      transform: translateY(-1px);
      box-shadow: 0 6px 12px rgba(23, 56, 83, 0.12);
    }

    .toolbar .ok {
      background: #edf9f3;
      border-color: #a5d6bc;
      color: #0a6a46;
    }

    .toolbar .danger {
      background: #fff3f5;
      border-color: #e6b4bd;
      color: #9a1c2b;
    }

    .status-row {
      display: flex;
      gap: 12px;
      flex-wrap: wrap;
      align-items: center;
      font-size: 12px;
    }

    .status-row .status {
      color: var(--muted);
      font-family: var(--mono);
    }

    .status-row .ok { color: var(--ok); }
    .status-row .warn { color: var(--warn); }

    .panel {
      display: none;
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 14px;
      box-shadow: var(--shadow);
      padding: 12px;
      min-width: 0;
    }

    .panel.active { display: block; }

    .panel-head {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: 10px;
      flex-wrap: wrap;
      margin-bottom: 10px;
    }

    .panel-head h2 {
      margin: 0;
      font-size: 18px;
      color: #16304b;
    }

    .panel-head .hint {
      margin: 0;
      font-size: 12px;
      color: var(--muted);
    }

    .cards {
      display: grid;
      grid-template-columns: repeat(6, minmax(120px, 1fr));
      gap: 10px;
    }

    .card {
      background: #fdfefe;
      border: 1px solid var(--line);
      border-radius: 12px;
      padding: 10px;
      min-height: 90px;
      box-shadow: 0 2px 8px rgba(20, 48, 74, 0.06);
    }

    .card .k {
      color: var(--muted);
      font-size: 12px;
      letter-spacing: .01em;
    }

    .card .v {
      margin-top: 8px;
      font-size: clamp(20px, 3.4vw, 42px);
      line-height: 1;
      font-weight: 700;
      color: #152742;
      font-family: var(--mono);
    }

    .table-section {
      margin-top: 10px;
      background: #fff;
      border: 1px solid var(--line);
      border-radius: 12px;
      overflow: hidden;
    }

    .ops-grid {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 10px;
    }

    .ops-card {
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #fcfeff;
      overflow: hidden;
    }

    .ops-card h3 {
      margin: 0;
      padding: 9px 11px;
      font-size: 13px;
      color: #1e3b59;
      border-bottom: 1px solid var(--line);
      background: #f3f8fb;
    }

    .ops-card .ops-body {
      padding: 10px;
      font-family: var(--mono);
      font-size: 12px;
      color: #1a334d;
      display: grid;
      gap: 6px;
      max-height: 260px;
      overflow: auto;
    }

    .ops-row {
      display: flex;
      justify-content: space-between;
      gap: 10px;
      align-items: baseline;
    }

    .ops-row .k {
      color: var(--muted);
    }

    .ops-row .v {
      text-align: right;
      color: #102338;
      font-weight: 700;
      word-break: break-all;
    }

    .table-section .table-title {
      margin: 0;
      padding: 10px 12px;
      font-size: 14px;
      color: #1e3b59;
      background: #f3f8fb;
      border-bottom: 1px solid var(--line);
    }

    .table-wrap {
      overflow: auto;
      max-width: 100%;
    }

    table {
      width: 100%;
      min-width: 760px;
      border-collapse: collapse;
      background: #fff;
      font-family: var(--mono);
    }

    th, td {
      text-align: left;
      border-bottom: 1px solid #e8eef3;
      padding: 8px 10px;
      font-size: 12px;
      white-space: nowrap;
      vertical-align: top;
    }

    th {
      position: sticky;
      top: 0;
      z-index: 1;
      background: #f6fafc;
      color: #2b465f;
      font-weight: 700;
    }

    .badge {
      display: inline-block;
      border-radius: 999px;
      border: 1px solid var(--line);
      padding: 2px 8px;
      font-size: 11px;
      font-weight: 700;
      background: #f5f9fc;
      font-family: var(--mono);
    }

    .badge.allow { color: var(--ok); border-color: #a9d9c1; background: #f2fcf6; }
    .badge.deny { color: var(--danger); border-color: #e4b1bb; background: #fff3f5; }
    .badge.approve { color: var(--warn); border-color: #edcfaa; background: #fff8ef; }
    .badge.hot { color: #0b5f9d; border-color: #a8cce8; background: #eef7ff; }
    .badge.restart { color: #975707; border-color: #efce9f; background: #fff8ef; }

    .action-row {
      display: flex;
      gap: 6px;
      align-items: center;
    }

    .btn-small {
      font: inherit;
      font-size: 11px;
      border: 1px solid var(--line);
      background: #f6fbff;
      border-radius: 8px;
      padding: 4px 8px;
      cursor: pointer;
      font-weight: 600;
    }

    .btn-small.allow {
      border-color: #a9d9c1;
      background: #f0fdf6;
      color: #0a7047;
    }

    .btn-small.deny {
      border-color: #e4b1bb;
      background: #fff2f5;
      color: #a11f2d;
    }

    .settings-toolbar {
      display: flex;
      gap: 8px;
      align-items: center;
      flex-wrap: wrap;
      margin-bottom: 10px;
    }

    .settings-toolbar button {
      font: inherit;
      font-size: 12px;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 8px 10px;
      background: #f5f9fb;
      cursor: pointer;
      font-weight: 600;
    }

    .settings-toolbar .save {
      background: #ecf8f1;
      border-color: #a3d3b9;
      color: #0a6f49;
    }

    .settings-toolbar .discard {
      background: #fdf5ef;
      border-color: #e9ceb3;
      color: #9a5a11;
    }

    .settings-grid {
      display: grid;
      gap: 12px;
    }

    .settings-group {
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #fcfefe;
      padding: 12px;
      display: grid;
      gap: 10px;
    }

    .settings-group h3 {
      margin: 0;
      color: #1d3b57;
      font-size: 14px;
      letter-spacing: .01em;
    }

    .settings-field {
      border: 1px solid #e3ecf2;
      border-radius: 10px;
      background: #fff;
      padding: 10px;
      display: grid;
      gap: 8px;
    }

    .settings-meta {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 10px;
      flex-wrap: wrap;
    }

    .settings-label {
      font-size: 13px;
      color: #16304c;
      font-weight: 700;
    }

    .settings-help {
      margin: 0;
      font-size: 12px;
      color: var(--muted);
      line-height: 1.45;
    }

    .settings-input,
    .settings-select,
    .settings-textarea {
      width: 100%;
      font: inherit;
      font-family: var(--mono);
      font-size: 12px;
      border: 1px solid var(--line-strong);
      background: #f9fcff;
      border-radius: 10px;
      padding: 8px 10px;
      color: #16263e;
    }

    .settings-textarea {
      min-height: 74px;
      resize: vertical;
    }

    .settings-bool {
      display: flex;
      align-items: center;
      gap: 8px;
      color: #17304b;
      font-size: 12px;
      font-family: var(--mono);
    }

    .settings-result {
      border: 1px dashed var(--line-strong);
      border-radius: 10px;
      padding: 8px 10px;
      background: #f8fcff;
      font-family: var(--mono);
      font-size: 12px;
      color: #1d3852;
      display: grid;
      gap: 6px;
    }

    .settings-result .warn {
      color: var(--warn);
      font-weight: 700;
    }

    .settings-result .ok {
      color: var(--ok);
      font-weight: 700;
    }

    .login-gate {
      position: fixed;
      inset: 0;
      background: rgba(12, 22, 34, 0.44);
      backdrop-filter: blur(2px);
      display: none;
      align-items: center;
      justify-content: center;
      z-index: 99;
    }

    .login-card {
      width: min(520px, 92vw);
      border: 1px solid var(--line);
      border-radius: 14px;
      background: var(--panel);
      box-shadow: 0 22px 36px rgba(17, 36, 56, 0.24);
      padding: 18px;
      display: grid;
      gap: 10px;
    }

    .login-card h3 {
      margin: 0;
      color: #18314c;
      font-size: 18px;
    }

    .login-row {
      display: grid;
      grid-template-columns: 1fr auto;
      gap: 8px;
    }

    .login-row input,
    .login-row button {
      font: inherit;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 10px 12px;
      background: #f7fbfd;
    }

    .login-row button {
      background: #e9f4fa;
      cursor: pointer;
      font-weight: 700;
      color: #184462;
    }

    .login-msg {
      min-height: 18px;
      color: var(--warn);
      font-size: 12px;
    }

    @media (max-width: 1260px) {
      .cards { grid-template-columns: repeat(3, minmax(120px, 1fr)); }
    }

    @media (max-width: 920px) {
      .app {
        grid-template-columns: 1fr;
        width: 94vw;
      }
      .sidebar {
        position: static;
      }
      .cards { grid-template-columns: repeat(2, minmax(120px, 1fr)); }
      .toolbar {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
      .toolbar button,
      .toolbar select,
      .toolbar input {
        width: 100%;
      }
      .ops-grid {
        grid-template-columns: 1fr;
      }
      .login-row {
        grid-template-columns: 1fr;
      }
    }
  </style>
  <script>
    const state = {
      schema: null,
      overview: {},
      settings: {values: {}, fields: []},
      autoRefreshMs: 2000,
      timer: null,
      paused: false,
      filterDecision: 'ALL',
      filterKeyword: '',
      approvalHistoryStatus: 'ALL',
      approvalHistoryWindow: '24h',
      activePanel: 'overview',
      authRequired: false,
      controlsBound: false,
      loginControlsBound: false,
      settingsDirty: false,
      settingsSaving: false,
      fieldMap: {}
    };

    function esc(v) {
      return String(v == null ? '' : v)
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;')
        .replaceAll("'", '&#39;');
    }

    function shortReason(v) {
      const s = String(v == null ? '' : v);
      return s.length > 120 ? s.slice(0, 117) + '...' : s;
    }

    function getPath(obj, path) {
      if (!path) return obj;
      const parts = String(path).split('.');
      let cur = obj;
      for (const key of parts) {
        if (cur == null || typeof cur !== 'object' || !(key in cur)) {
          return undefined;
        }
        cur = cur[key];
      }
      return cur;
    }

    function formatValue(value, format) {
      const n = Number(value == null ? 0 : value);
      const parts = String(format || '').split(':');
      const kind = parts[0];
      const precision = Number(parts[1] || '0');
      if (kind === 'int') return String(Math.trunc(Number.isFinite(n) ? n : 0));
      if (kind === 'number') return (Number.isFinite(n) ? n : 0).toFixed(precision);
      if (kind === 'percent') return (Number.isFinite(n) ? n : 0).toFixed(precision) + '%';
      if (kind === 'duration_s') return (Number.isFinite(n) ? n : 0).toFixed(precision) + 's';
      return String(value == null ? '' : value);
    }

    async function fetchJSON(url, opts) {
      const res = await fetch(url, opts || {});
      const text = await res.text();
      let data = {};
      try { data = text ? JSON.parse(text) : {}; } catch (_) {}
      if (!res.ok) {
        const msg = data.error || ('HTTP ' + res.status);
        const err = new Error(msg);
        err.status = res.status;
        throw err;
      }
      return data;
    }

    function buildURLWithQuery(base, query) {
      const params = new URLSearchParams(query || {});
      const raw = params.toString();
      if (!raw) return base;
      return base + (String(base).includes('?') ? '&' : '?') + raw;
    }

    function renderStatus(msg, level) {
      const el = document.getElementById('status');
      const cls = (level === 'warn' || level === 'error') ? 'warn' : 'ok';
      const time = new Date().toLocaleTimeString();
      el.innerHTML = '<span class="' + cls + '">[' + time + '] ' + esc(msg) + '</span>';
    }

    function showLogin(message) {
      state.authRequired = true;
      const gate = document.getElementById('login_gate');
      if (gate) gate.style.display = 'flex';
      const msg = document.getElementById('login_message');
      if (msg) msg.textContent = message || '';
      const input = document.getElementById('login_token');
      if (input) input.focus();
    }

    function hideLogin() {
      state.authRequired = false;
      const gate = document.getElementById('login_gate');
      if (gate) gate.style.display = 'none';
      const msg = document.getElementById('login_message');
      if (msg) msg.textContent = '';
      const input = document.getElementById('login_token');
      if (input) input.value = '';
    }

    async function submitLogin() {
      const token = String((document.getElementById('login_token').value || '')).trim();
      if (!token) {
        showLogin('Please input access token');
        return;
      }
      try {
        await fetchJSON('/api/auth/login', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({token: token})
        });
        hideLogin();
        renderStatus('Login success');
        await boot();
      } catch (err) {
        showLogin('Login failed: ' + (err && err.message ? err.message : err));
      }
    }

    function bindLoginControls() {
      if (state.loginControlsBound) return;
      state.loginControlsBound = true;
      const btn = document.getElementById('btn_login');
      if (btn) btn.onclick = submitLogin;
      const input = document.getElementById('login_token');
      if (input) {
        input.onkeydown = function(e) {
          if (e.key === 'Enter') submitLogin();
        };
      }
    }

    function buildCards(cards) {
      const root = document.getElementById('cards');
      root.innerHTML = (cards || []).map(function(card) {
        return '<article class="card">' +
          '<div class="k">' + esc(card.label) + '</div>' +
          '<div class="v" id="card_' + esc(card.id) + '">0</div>' +
          '</article>';
      }).join('');
    }

    function updateCards() {
      const cards = (state.schema && state.schema.cards) || [];
      for (const card of cards) {
        const el = document.getElementById('card_' + card.id);
        if (!el) continue;
        const value = getPath(state.overview, card.path);
        el.innerText = formatValue(value, card.format);
      }
    }

    function panelForTable(tableID) {
      if (tableID === 'audits') return 'panel_audits_tables';
      if (tableID === 'approvals') return 'panel_approvals_tables';
      if (tableID === 'semantic') return 'panel_semantic_tables';
      if (tableID === 'approvals_history') return 'panel_history_tables';
      return 'panel_overview_tables';
    }

    function buildTables(tables) {
      const roots = ['panel_overview_tables', 'panel_audits_tables', 'panel_approvals_tables', 'panel_semantic_tables', 'panel_history_tables'];
      for (const id of roots) {
        const node = document.getElementById(id);
        if (node) node.innerHTML = '';
      }
      for (const table of (tables || [])) {
        const target = document.getElementById(panelForTable(table.id));
        if (!target) continue;
        const head = (table.columns || []).map(function(col) {
          return '<th>' + esc(col.label) + '</th>';
        }).join('');
        const section = document.createElement('section');
        section.className = 'table-section';
        section.innerHTML =
          '<h3 class="table-title">' + esc(table.title) + '</h3>' +
          '<div class="table-wrap"><table>' +
          '<thead><tr>' + head + '</tr></thead>' +
          '<tbody id="tbody_' + esc(table.id) + '"></tbody>' +
          '</table></div>';
        target.appendChild(section);
      }
    }

    function buildMenu() {
      const root = document.getElementById('menu_nav');
      const items = [
        {id: 'overview', label: 'Overview'},
        {id: 'operations', label: 'Operations'},
        {id: 'approvals', label: 'Pending Approvals'},
        {id: 'audits', label: 'Audit Timeline'},
        {id: 'semantic', label: 'Semantic Alerts'},
        {id: 'history', label: 'Approval History'},
        {id: 'settings', label: 'Settings'}
      ];
      root.innerHTML = items.map(function(item) {
        const cls = item.id === state.activePanel ? 'active' : '';
        return '<button data-panel="' + esc(item.id) + '" class="' + cls + '">' + esc(item.label) + '</button>';
      }).join('');
    }

    function showPanel(panelID) {
      state.activePanel = panelID;
      for (const el of document.querySelectorAll('.panel')) {
        el.classList.toggle('active', el.id === 'panel_' + panelID);
      }
      for (const btn of document.querySelectorAll('.menu button[data-panel]')) {
        btn.classList.toggle('active', btn.getAttribute('data-panel') === panelID);
      }
    }

    function filterAudits(items) {
      const keyword = state.filterKeyword.trim().toLowerCase();
      let out = items.slice();
      if (state.filterDecision !== 'ALL') {
        out = out.filter(function(x) {
          return String(x.decision || '').toUpperCase() === state.filterDecision;
        });
      }
      if (keyword) {
        out = out.filter(function(x) {
          return String(x.request_id || '').toLowerCase().includes(keyword) ||
            String(x.tool_name || '').toLowerCase().includes(keyword) ||
            String(x.reason || '').toLowerCase().includes(keyword);
        });
      }
      return out;
    }

    function decisionBadge(value) {
      const d = String(value || '').toUpperCase();
      const denySet = new Set(['DENY', 'DENIED', 'EXPIRED']);
      const allowSet = new Set(['ALLOW', 'APPROVED']);
      const cls = denySet.has(d) ? 'deny' : (allowSet.has(d) ? 'allow' : 'approve');
      return '<span class="badge ' + cls + '">' + esc(d || '-') + '</span>';
    }

    function renderCell(item, col, tableID) {
      const value = getPath(item, col.key);
      const kind = String(col.type || 'text');
      if (kind === 'decision_badge') return decisionBadge(value);
      if (kind === 'reason_short') return '<span title="' + esc(value) + '">' + esc(shortReason(value)) + '</span>';
      if (kind === 'approval_actions') {
        const requestID = String(item.request_id || '');
        const nonce = String(item.nonce || '');
        if (!requestID || !nonce) return '-';
        return '<div class="action-row">' +
          '<button class="btn-small allow" data-approval-request="' + encodeURIComponent(requestID) + '" data-approval-nonce="' + encodeURIComponent(nonce) + '" data-approval-decision="ALLOW">ALLOW</button>' +
          '<button class="btn-small deny" data-approval-request="' + encodeURIComponent(requestID) + '" data-approval-nonce="' + encodeURIComponent(nonce) + '" data-approval-decision="DENY">DENY</button>' +
          '</div>';
      }
      if (kind === 'json') return esc(JSON.stringify(value));
      return esc(value);
    }

    function renderTable(table) {
      const tbody = document.getElementById('tbody_' + table.id);
      if (!tbody) return;
      let items = getPath(state.overview, table.item_path);
      if (!Array.isArray(items)) items = [];
      if (table.id === 'audits') {
        items = filterAudits(items);
        items = items.slice().sort(function(a, b) {
          return new Date(b.timestamp || 0).getTime() - new Date(a.timestamp || 0).getTime();
        });
      }
      if (table.id === 'approvals') {
        items = items.slice().sort(function(a, b) {
          return new Date(b.created_at || 0).getTime() - new Date(a.created_at || 0).getTime();
        });
      }
      if (table.id === 'semantic') {
        items = items.slice().sort(function(a, b) {
          return new Date(b.timestamp || 0).getTime() - new Date(a.timestamp || 0).getTime();
        });
      }
      if (table.id === 'approvals_history') {
        items = items.slice().sort(function(a, b) {
          return new Date(b.updated_at || 0).getTime() - new Date(a.updated_at || 0).getTime();
        });
      }

      if (items.length === 0) {
        let msg = 'No data';
        if (table.id === 'approvals') msg = 'No pending approvals. Trigger a shell_exec call to enter APPROVE flow.';
        if (table.id === 'semantic') msg = 'No semantic alerts yet. Alerts appear after drift threshold is exceeded.';
        if (table.id === 'approvals_history') msg = 'No approval history yet.';
        tbody.innerHTML = '<tr><td colspan="' + String((table.columns || []).length || 1) + '" style="color:#607186;">' + esc(msg) + '</td></tr>';
        return;
      }

      tbody.innerHTML = items.map(function(item) {
        const cols = (table.columns || []).map(function(col) {
          return '<td>' + renderCell(item, col, table.id) + '</td>';
        }).join('');
        return '<tr>' + cols + '</tr>';
      }).join('');
    }

    function renderTables() {
      const tables = (state.schema && state.schema.tables) || [];
      for (const table of tables) renderTable(table);
    }

    function renderFreshness() {
      const el = document.getElementById('freshness');
      if (!el) return;
      const items = getPath(state.overview, 'audits.items');
      if (!Array.isArray(items) || items.length === 0) {
        el.innerHTML = '<span class="warn">No audit events yet</span>';
        return;
      }
      const latest = items[items.length - 1];
      const ts = new Date(latest.timestamp || 0);
      if (Number.isNaN(ts.getTime())) {
        el.innerHTML = '<span class="warn">Audit timestamp unavailable</span>';
        return;
      }
      const ageSec = Math.max(0, Math.floor((Date.now() - ts.getTime()) / 1000));
      const cls = ageSec > 300 ? 'warn' : 'ok';
      el.innerHTML = '<span class="' + cls + '">Latest audit: ' + esc(ts.toLocaleString()) + ' (' + ageSec + 's ago)</span>';
    }

    function renderRuntimeSnapshot() {
      const values = (state.settings && state.settings.values) || {};
      const box = document.getElementById('runtime_snapshot');
      if (!box) return;
      const rows = [
        ['Mode', values['mode']],
        ['Fail Strategy', values['fail_strategy']],
        ['Protocol', values['protocol']],
        ['L-IPC', values['channels.l_ipc.enabled']],
        ['L-HTTP', values['channels.l_http.enabled']],
        ['C-HTTPS', values['channels.c_https.enabled']],
        ['MITM', values['channels.c_https.mitm_enabled']],
        ['Cost Guard', values['cost.enabled']],
        ['Semantic', values['semantic.enabled']]
      ];
      box.innerHTML = '<h4>Runtime Snapshot</h4>' + rows.map(function(row) {
        return '<div class="runtime-row"><span class="k">' + esc(row[0]) + '</span><span class="v">' + esc(String(row[1])) + '</span></div>';
      }).join('');
    }

    function fmtTime(v) {
      const s = String(v == null ? '' : v).trim();
      if (!s) return '-';
      const d = new Date(s);
      if (Number.isNaN(d.getTime())) return s;
      return d.toLocaleString();
    }

    function renderOpsRows(targetID, rows, trailingHTML) {
      const root = document.getElementById(targetID);
      if (!root) return;
      const body = (rows || []).map(function(row) {
        return '<div class="ops-row"><span class="k">' + esc(row[0]) + '</span><span class="v">' + esc(String(row[1])) + '</span></div>';
      }).join('');
      root.innerHTML = body + (trailingHTML || '');
    }

    function settingBool(key, fallback) {
      const values = (state.settings && state.settings.values) || {};
      if (!Object.prototype.hasOwnProperty.call(values, key)) return !!fallback;
      return !!values[key];
    }

    function channelSnapshot(name) {
      return getPath(state.overview, 'metrics.channels.' + name) || {};
    }

    function toggleButton(key, value, label) {
      const next = value ? 'false' : 'true';
      const action = value ? 'Disable' : 'Enable';
      return '<button class="btn-small" data-toggle-setting-key="' + esc(key) + '" data-toggle-next="' + esc(next) + '" data-toggle-label="' + esc(label) + '">' + esc(action) + '</button>';
    }

    function renderChannelOperations() {
      const lipcEnabled = settingBool('channels.l_ipc.enabled', true);
      const lhttpEnabled = settingBool('channels.l_http.enabled', false);
      const chttpsEnabled = settingBool('channels.c_https.enabled', false);
      const mitmEnabled = settingBool('channels.c_https.mitm_enabled', false);

      const lipc = channelSnapshot('L-IPC');
      const lhttp = channelSnapshot('L-HTTP');
      const chttps = channelSnapshot('C-HTTPS');
      const tail =
        '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;display:grid;gap:6px;">' +
          '<div class="ops-row"><span class="k">L-IPC Control</span><span class="v">' + toggleButton('channels.l_ipc.enabled', lipcEnabled, 'L-IPC') + '</span></div>' +
          '<div class="ops-row"><span class="k">L-HTTP Control</span><span class="v">' + toggleButton('channels.l_http.enabled', lhttpEnabled, 'L-HTTP') + '</span></div>' +
          '<div class="ops-row"><span class="k">C-HTTPS Control</span><span class="v">' + toggleButton('channels.c_https.enabled', chttpsEnabled, 'C-HTTPS') + '</span></div>' +
          '<div class="ops-row"><span class="k">MITM Control</span><span class="v">' + toggleButton('channels.c_https.mitm_enabled', mitmEnabled, 'MITM') + '</span></div>' +
          '<div style="color:var(--warn);font-size:11px;">gateway channel changes are restart-required</div>' +
        '</div>';
      renderOpsRows('ops_channels', [
        ['L-IPC enabled', lipcEnabled],
        ['L-IPC qps', formatValue(lipc.qps || 0, 'number:2')],
        ['L-IPC deny_rate', formatValue(lipc.deny_rate || 0, 'percent:2')],
        ['L-IPC processed_24h', formatValue(lipc.processed_24h || 0, 'int')],
        ['L-HTTP enabled', lhttpEnabled],
        ['L-HTTP qps', formatValue(lhttp.qps || 0, 'number:2')],
        ['L-HTTP deny_rate', formatValue(lhttp.deny_rate || 0, 'percent:2')],
        ['L-HTTP processed_24h', formatValue(lhttp.processed_24h || 0, 'int')],
        ['C-HTTPS enabled', chttpsEnabled],
        ['C-HTTPS qps', formatValue(chttps.qps || 0, 'number:2')],
        ['C-HTTPS deny_rate', formatValue(chttps.deny_rate || 0, 'percent:2')],
        ['C-HTTPS processed_24h', formatValue(chttps.processed_24h || 0, 'int')],
        ['MITM enabled', mitmEnabled]
      ], tail);
    }

    async function quickToggleSetting(key, nextValue, label) {
      const patch = {};
      patch[key] = nextValue;
      try {
        const result = await fetchJSON('/api/settings', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({changes: patch})
        });
        state.settings = (result && result.settings) ? result.settings : await fetchJSON('/api/settings');
        state.settingsDirty = false;
        renderSettingsForm();
        renderRuntimeSnapshot();
        renderSettingsResult(result);
        await refreshAll(true);
        renderStatus(label + ' set to ' + String(nextValue) + '. Restart required to take effect.');
      } catch (err) {
        renderStatus('Toggle failed for ' + label + ': ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    function renderOperations() {
      renderChannelOperations();
      const cost = (state.overview && state.overview.cost) || {};
      const costSessions = Array.isArray(cost.sessions) ? cost.sessions.slice() : [];
      costSessions.sort(function(a, b) {
        const x = Number(a && a.total_usd ? a.total_usd : 0);
        const y = Number(b && b.total_usd ? b.total_usd : 0);
        if (x === y) {
          return String(b && b.last_seen || '').localeCompare(String(a && a.last_seen || ''));
        }
        return y - x;
      });
      const costTail = costSessions.length
        ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;">' +
            costSessions.slice(0, 30).map(function(item) {
              const sid = String(item && item.session_id || '-');
              const proto = String(item && item.protocol || 'other');
              const blocked = !!(item && item.blocked);
              const input = Number(item && item.input_tokens || 0);
              const output = Number(item && item.output_tokens || 0);
              const total = Number(item && item.total_usd || 0);
              const model = String(item && item.model || '-');
              const stateLabel = blocked ? ' BLOCKED' : '';
              const left = sid + ' [' + proto + ']' + stateLabel;
              const right = '$' + total.toFixed(4) + ' in:' + Math.trunc(input) + ' out:' + Math.trunc(output) + ' model:' + model;
              return '<div class="ops-row"><span class="k">' + esc(left) + '</span><span class="v">' + esc(right) + '</span></div>';
            }).join('') +
            (costSessions.length > 30 ? '<div style="color:var(--muted);">... showing top 30 sessions by cost</div>' : '') +
          '</div>'
        : '<div style="margin-top:6px;color:var(--muted);">no session cost records yet</div>';
      renderOpsRows('ops_cost_sessions', [
        ['enabled', cost.enabled],
        ['budget_usd', formatValue(cost.budget_usd || 0, 'number:4')],
        ['total_usd', formatValue(cost.total_usd || 0, 'number:4')],
        ['active_sessions', cost.active_sessions || 0],
        ['blocked_sessions', cost.blocked_sessions || 0]
      ], costTail);

      const system = (state.overview && state.overview.system) || {};
      const pricing = system.pricing || {};
      renderOpsRows('ops_pricing', [
        ['remote_enabled', pricing.remote_enabled],
        ['source', pricing.source || '-'],
        ['stale', pricing.stale],
        ['last_updated', fmtTime(pricing.last_updated)],
        ['last_sync_at', fmtTime(pricing.last_sync_at)],
        ['model_count', pricing.model_count || 0],
        ['warning_count', pricing.warning_count || 0],
        ['last_warning', pricing.last_warning || '-']
      ], '');

      const egress = system.egress || {};
      const egressSnap = egress.snapshot || {};
      const egressEntries = Array.isArray(egressSnap.temporary_entries) ? egressSnap.temporary_entries : [];
      const egressTail = egressEntries.length
        ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;">' +
            egressEntries.map(function(item) {
              return '<div class="ops-row"><span class="k">' + esc(item.host) + '</span><span class="v">' + esc(String(item.ttl_remaining_sec)) + 's</span></div>';
            }).join('') +
          '</div>'
        : '';
      renderOpsRows('ops_egress', [
        ['enabled', egress.enabled],
        ['allowlist_yaml', egressSnap.allowlist_yaml || '-'],
        ['static_count', egressSnap.static_count || 0],
        ['persistent_count', egressSnap.persistent_count || 0],
        ['temporary_count', egressSnap.temporary_count || 0],
        ['last_reload_at', fmtTime(egressSnap.last_reload_at)]
      ], egressTail);

      const symSQL = system.symbol_maps_sqlite || {};
      const symMemRoot = system.symbol_maps_memory || {};
      const symMem = symMemRoot.snapshot || {};
      renderOpsRows('ops_symbols', [
        ['sqlite_rows', symSQL.row_count || 0],
        ['sqlite_max_rows', symSQL.max_rows || 0],
        ['retention_days', symSQL.retention_days || 0],
        ['sqlite_oldest', fmtTime(symSQL.oldest_updated)],
        ['sqlite_newest', fmtTime(symSQL.newest_updated)],
        ['memory_enabled', symMemRoot.enabled],
        ['memory_entries', symMem.entry_count || 0],
        ['memory_scopes', symMem.scope_count || 0],
        ['memory_max_entries', symMem.max_entries || 0]
      ], symSQL.error ? '<div style="margin-top:6px;color:var(--warn);">error: ' + esc(symSQL.error) + '</div>' : '');

      const process = system.process || {};
      const reloads = Array.isArray(process.reload_events) ? process.reload_events : [];
      const reloadTail = reloads.length
        ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;">' +
            reloads.slice(-8).reverse().map(function(ev) {
              const ok = ev.success ? 'OK' : 'ERR';
              const note = ev.error ? (' ' + ev.error) : '';
              return '<div class="ops-row"><span class="k">' + esc(fmtTime(ev.timestamp) + ' ' + ev.source) + '</span><span class="v">' + esc(ok + note) + '</span></div>';
            }).join('') +
          '</div>'
        : '';
      renderOpsRows('ops_process', [
        ['started_at', fmtTime(process.started_at)],
        ['child_pid', process.child_pid || 0],
        ['child_started_at', fmtTime(process.child_started_at)],
        ['child_exited', process.child_exited],
        ['child_exited_at', fmtTime(process.child_exited_at)],
        ['child_exit_error', process.child_exit_error || '-'],
        ['reload_count', process.reload_count || 0],
        ['last_reload_at', fmtTime(process.last_reload_at)]
      ], reloadTail);

      const sse = system.sse || {};
      renderOpsRows('ops_sse', [
        ['enabled', sse.enabled],
        ['fail_strategy', sse.fail_strategy || '-'],
        ['rule_count', sse.rule_count || 0],
        ['queue_depth', sse.queue_depth || 0],
        ['queue_capacity', sse.queue_capacity || 0],
        ['active_sessions', sse.active_sessions || 0],
        ['processed_total', sse.processed_total || 0],
        ['alert_total', sse.alert_total || 0],
        ['deny_total', sse.deny_total || 0],
        ['timeout_total', sse.timeout_total || 0],
        ['dropped_jobs', sse.dropped_jobs || 0],
        ['last_result_at', fmtTime(sse.last_result_at)],
        ['last_result_action', sse.last_result_action || '-'],
        ['last_result_reason', sse.last_result_reason || '-']
      ], '');
    }

    function inputIDForKey(key) {
      return 'setting_' + String(key).replaceAll('.', '_').replaceAll('-', '_');
    }

    function normalizeList(value) {
      if (Array.isArray(value)) {
        return value.map(function(x) { return String(x || '').trim(); }).filter(Boolean);
      }
      const text = String(value == null ? '' : value);
      return text.split(/[,\n;]/).map(function(x) { return x.trim(); }).filter(Boolean);
    }

    function valueForField(field, values) {
      return Object.prototype.hasOwnProperty.call(values || {}, field.key) ? values[field.key] : '';
    }

    function inputHTMLForField(field, value) {
      const id = inputIDForKey(field.key);
      const type = String(field.type || 'string');
      if (type === 'bool') {
        return '<label class="settings-bool">' +
          '<input type="checkbox" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '" ' + (value ? 'checked' : '') + ' />' +
          '<span>Enabled</span>' +
          '</label>';
      }
      if (type === 'select') {
        const options = Array.isArray(field.options) ? field.options : [];
        return '<select class="settings-select" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '">' +
          options.map(function(opt) {
            const selected = String(opt) === String(value) ? 'selected' : '';
            return '<option value="' + esc(opt) + '" ' + selected + '>' + esc(opt) + '</option>';
          }).join('') +
          '</select>';
      }
      if (type === 'string_list') {
        return '<textarea class="settings-textarea" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '" placeholder="one item per line">' + esc(normalizeList(value).join('\n')) + '</textarea>';
      }
      const inputType = (type === 'password') ? 'password' : ((type === 'int' || type === 'int64' || type === 'float') ? 'number' : 'text');
      const step = type === 'float' ? 'any' : '1';
      return '<input class="settings-input" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '" type="' + esc(inputType) + '" step="' + esc(step) + '" placeholder="' + esc(field.placeholder || '') + '" value="' + esc(value) + '" />';
    }

    function renderSettingsForm() {
      const root = document.getElementById('settings_form');
      if (!root) return;
      const fields = Array.isArray(state.settings.fields) ? state.settings.fields : [];
      const values = state.settings.values || {};
      if (fields.length === 0) {
        root.innerHTML = '<div class="settings-result">Settings schema unavailable.</div>';
        return;
      }

      const groups = {};
      for (const field of fields) {
        const group = String(field.group || 'General');
        if (!groups[group]) groups[group] = [];
        groups[group].push(field);
      }

      const parts = [];
      for (const group of Object.keys(groups)) {
        parts.push('<section class="settings-group"><h3>' + esc(group) + '</h3>');
        for (const field of groups[group]) {
          const reloadBadge = String(field.reload || '').toLowerCase() === 'hot'
            ? '<span class="badge hot">live</span>'
            : '<span class="badge restart">restart</span>';
          const val = valueForField(field, values);
          parts.push(
            '<div class="settings-field">' +
              '<div class="settings-meta">' +
                '<div class="settings-label">' + esc(field.label || field.key) + '</div>' +
                reloadBadge +
              '</div>' +
              '<p class="settings-help">' + esc(field.help || '') + '</p>' +
              inputHTMLForField(field, val) +
            '</div>'
          );
        }
        parts.push('</section>');
      }
      root.innerHTML = parts.join('');
      bindSettingsInputs();
      updateSettingsDirtyUI();
    }

    function bindSettingsInputs() {
      for (const node of document.querySelectorAll('[data-setting-key]')) {
        node.oninput = function() {
          state.settingsDirty = true;
          updateSettingsDirtyUI();
        };
        node.onchange = function() {
          state.settingsDirty = true;
          updateSettingsDirtyUI();
        };
      }
    }

    function updateSettingsDirtyUI() {
      const dirty = state.settingsDirty;
      const dot = document.getElementById('settings_dirty');
      if (dot) dot.innerHTML = dirty ? '<span class="warn">Unsaved changes</span>' : '<span class="ok">All changes saved</span>';
      const saveBtn = document.getElementById('btn_save_settings');
      if (saveBtn) saveBtn.disabled = (!dirty || state.settingsSaving);
      const discardBtn = document.getElementById('btn_discard_settings');
      if (discardBtn) discardBtn.disabled = (!dirty || state.settingsSaving);
    }

    function parseInputValue(field, node) {
      const type = String(field.type || 'string');
      if (type === 'bool') return !!node.checked;
      const raw = String(node.value == null ? '' : node.value);
      if (type === 'int' || type === 'int64') {
        if (raw.trim() === '') throw new Error(field.label + ' is required');
        const n = Number.parseInt(raw, 10);
        if (!Number.isFinite(n)) throw new Error(field.label + ' must be an integer');
        return n;
      }
      if (type === 'float') {
        if (raw.trim() === '') throw new Error(field.label + ' is required');
        const n = Number.parseFloat(raw);
        if (!Number.isFinite(n)) throw new Error(field.label + ' must be a number');
        return n;
      }
      if (type === 'string_list') {
        return normalizeList(raw);
      }
      return raw;
    }

    function valuesEqual(a, b) {
      if (Array.isArray(a) || Array.isArray(b)) {
        return JSON.stringify(normalizeList(a)) === JSON.stringify(normalizeList(b));
      }
      return String(a == null ? '' : a) === String(b == null ? '' : b);
    }

    function collectSettingsChanges() {
      const fields = Array.isArray(state.settings.fields) ? state.settings.fields : [];
      const current = state.settings.values || {};
      const changes = {};
      for (const field of fields) {
        const node = document.getElementById(inputIDForKey(field.key));
        if (!node) continue;
        const nextValue = parseInputValue(field, node);
        const oldValue = valueForField(field, current);
        if (!valuesEqual(oldValue, nextValue)) {
          changes[field.key] = nextValue;
        }
      }
      return changes;
    }

    function renderSettingsResult(payload) {
      const el = document.getElementById('settings_result');
      if (!el) return;
      if (!payload) {
        el.innerHTML = '';
        return;
      }
      const applied = Array.isArray(payload.applied_runtime_fields) ? payload.applied_runtime_fields : [];
      const restart = Array.isArray(payload.restart_required_fields) ? payload.restart_required_fields : [];
      const unchanged = Array.isArray(payload.unchanged_fields) ? payload.unchanged_fields : [];
      const ignored = Array.isArray(payload.ignored_fields) ? payload.ignored_fields : [];
      el.innerHTML =
        '<div><span class="ok">Applied live:</span> ' + esc(String(applied.length)) + '</div>' +
        '<div><span class="warn">Need restart:</span> ' + esc(String(restart.length)) + '</div>' +
        (applied.length ? '<div>live => ' + esc(applied.join(', ')) + '</div>' : '') +
        (restart.length ? '<div>restart => ' + esc(restart.join(', ')) + '</div>' : '') +
        (unchanged.length ? '<div>unchanged => ' + esc(unchanged.join(', ')) + '</div>' : '') +
        (ignored.length ? '<div>ignored_by_whitelist => ' + esc(ignored.join(', ')) + '</div>' : '');
    }

    async function saveSettings() {
      if (state.settingsSaving) return;
      let changes = {};
      try {
        changes = collectSettingsChanges();
      } catch (err) {
        renderStatus('Settings validation failed: ' + (err && err.message ? err.message : err), 'warn');
        return;
      }
      if (Object.keys(changes).length === 0) {
        state.settingsDirty = false;
        updateSettingsDirtyUI();
        renderStatus('No settings changes detected');
        return;
      }

      state.settingsSaving = true;
      updateSettingsDirtyUI();
      try {
        const result = await fetchJSON('/api/settings', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({changes: changes})
        });
        state.settings = (result && result.settings) ? result.settings : await fetchJSON('/api/settings');
        state.settingsDirty = false;
        renderSettingsForm();
        renderRuntimeSnapshot();
        renderSettingsResult(result);
        renderStatus('Settings saved. Live=' + String((result.applied_runtime_fields || []).length) + ', restart=' + String((result.restart_required_fields || []).length));
        await refreshAll(true);
      } catch (err) {
        renderStatus('Settings save failed: ' + (err && err.message ? err.message : err), 'warn');
      } finally {
        state.settingsSaving = false;
        updateSettingsDirtyUI();
      }
    }

    function discardSettingsEdits() {
      state.settingsDirty = false;
      renderSettingsForm();
      renderStatus('Discarded local edits');
    }

    async function resolveApproval(requestID, nonce, decision) {
      try {
        await fetchJSON(state.schema.endpoints.resolve_approval, {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({request_id: requestID, nonce: nonce, decision: decision})
        });
        renderStatus('Approval ' + decision + ' applied');
        await refreshAll(true);
      } catch (err) {
        renderStatus('Approval failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    async function rotateToken() {
      try {
        const res = await fetchJSON(state.schema.endpoints.rotate_token, {method: 'POST'});
        renderStatus('Token rotated: ' + String(res.access_token || '').slice(0, 10) + '...');
      } catch (err) {
        renderStatus('Rotate token failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    async function restartService() {
      if (!window.confirm('Restart indie service now? This will briefly interrupt current sessions.')) {
        return;
      }
      try {
        await fetchJSON(state.schema.endpoints.restart_service || '/api/restart', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({reason: 'dashboard_manual_restart'})
        });
        renderStatus('Restart scheduled. Dashboard will reconnect shortly.');
      } catch (err) {
        renderStatus('Restart failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    function exportAudits() {
      window.location.href = state.schema.endpoints.export_audits;
    }

    function exportApprovalHistory() {
      const endpoint = state.schema.endpoints.export_approvals_history || '/api/approvals/history/export?limit=50000';
      const query = {};
      if (state.approvalHistoryStatus && state.approvalHistoryStatus !== 'ALL') query.status = state.approvalHistoryStatus;
      if (state.approvalHistoryWindow && state.approvalHistoryWindow !== 'all') query.window = state.approvalHistoryWindow;
      window.location.href = buildURLWithQuery(endpoint, query);
    }

    async function verifyChain() {
      try {
        const res = await fetchJSON(state.schema.endpoints.verify_chain);
        if (res.ok) {
          renderStatus('Audit chain verified: checked=' + res.checked + ', anchor=' + res.anchor_id);
        } else {
          renderStatus('Audit chain broken at id=' + res.broken_id, 'warn');
        }
      } catch (err) {
        renderStatus('Chain verify failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    function setRefreshInterval(ms) {
      state.autoRefreshMs = ms;
      if (state.timer) clearInterval(state.timer);
      state.timer = setInterval(function() { refreshAll(false); }, state.autoRefreshMs);
      renderStatus('Auto refresh set to ' + (state.autoRefreshMs / 1000) + 's');
    }

    function togglePause() {
      state.paused = !state.paused;
      const btn = document.getElementById('btn_pause');
      if (btn) btn.innerText = state.paused ? 'Resume' : 'Pause';
      renderStatus(state.paused ? 'Auto refresh paused' : 'Auto refresh resumed');
    }

    function bindControls() {
      if (state.controlsBound) return;
      state.controlsBound = true;
      document.getElementById('btn_rotate').onclick = rotateToken;
      document.getElementById('btn_restart').onclick = restartService;
      document.getElementById('btn_verify').onclick = verifyChain;
      document.getElementById('btn_export').onclick = exportAudits;
      document.getElementById('btn_export_approvals').onclick = exportApprovalHistory;
      document.getElementById('btn_refresh').onclick = function() { refreshAll(true); };
      document.getElementById('btn_pause').onclick = togglePause;
      document.getElementById('btn_save_settings').onclick = saveSettings;
      document.getElementById('btn_discard_settings').onclick = discardSettingsEdits;

      document.getElementById('refresh_select').onchange = function(e) {
        setRefreshInterval(Number(e.target.value));
      };
      document.getElementById('filter_decision').onchange = function(e) {
        state.filterDecision = e.target.value || 'ALL';
        renderTables();
      };
      document.getElementById('filter_keyword').oninput = function(e) {
        state.filterKeyword = e.target.value || '';
        renderTables();
      };
      document.getElementById('history_status').onchange = function(e) {
        state.approvalHistoryStatus = e.target.value || 'ALL';
        refreshAll(true);
      };
      document.getElementById('history_window').onchange = function(e) {
        state.approvalHistoryWindow = e.target.value || 'all';
        refreshAll(true);
      };

      document.addEventListener('click', function(evt) {
        const menu = evt.target.closest('button[data-panel]');
        if (menu) {
          showPanel(String(menu.getAttribute('data-panel') || 'overview'));
          return;
        }
        const toggleBtn = evt.target.closest('button[data-toggle-setting-key]');
        if (toggleBtn) {
          const key = String(toggleBtn.getAttribute('data-toggle-setting-key') || '');
          if (!key) return;
          const nextRaw = String(toggleBtn.getAttribute('data-toggle-next') || '').toLowerCase();
          const nextValue = nextRaw === 'true';
          const label = String(toggleBtn.getAttribute('data-toggle-label') || key);
          quickToggleSetting(key, nextValue, label);
          return;
        }
        const btn = evt.target.closest('button[data-approval-request]');
        if (!btn) return;
        const requestID = decodeURIComponent(btn.getAttribute('data-approval-request') || '');
        const nonce = decodeURIComponent(btn.getAttribute('data-approval-nonce') || '');
        const decision = String(btn.getAttribute('data-approval-decision') || 'DENY');
        if (!requestID || !nonce) return;
        resolveApproval(requestID, nonce, decision);
      });
    }

    function applySchema(schema) {
      document.getElementById('title').innerText = schema.title || 'indie dashboard';
      document.getElementById('subtitle').innerText = schema.subtitle || '';
      buildMenu();
      buildCards(schema.cards || []);
      buildTables(schema.tables || []);

      const select = document.getElementById('refresh_select');
      const opts = Array.isArray(schema.refresh_options_ms) && schema.refresh_options_ms.length > 0
        ? schema.refresh_options_ms
        : [1000, 2000, 5000, 10000];
      select.innerHTML = opts.map(function(ms) {
        const sec = Number(ms) / 1000;
        return '<option value="' + esc(ms) + '">' + esc(sec) + 's refresh</option>';
      }).join('');
      state.autoRefreshMs = Number(opts[0]) || 2000;
      select.value = String(state.autoRefreshMs);

      showPanel(state.activePanel || 'overview');
    }

    async function refreshAll(force) {
      if ((!force && state.paused) || !state.schema) return;
      try {
        const query = {};
        if (state.approvalHistoryStatus && state.approvalHistoryStatus !== 'ALL') query.approvals_history_status = state.approvalHistoryStatus;
        if (state.approvalHistoryWindow && state.approvalHistoryWindow !== 'all') query.approvals_history_window = state.approvalHistoryWindow;

        const overviewURL = buildURLWithQuery(state.schema.endpoints.overview, query);
        const [overview, settings] = await Promise.all([
          fetchJSON(overviewURL),
          fetchJSON(state.schema.endpoints.settings || '/api/settings')
        ]);

        state.overview = overview || {};
        if (!state.settingsDirty || force) {
          state.settings = settings || {values: {}, fields: []};
          renderSettingsForm();
          renderRuntimeSnapshot();
        }

        updateCards();
        renderTables();
        renderOperations();
        renderFreshness();
        renderStatus('Live data updated');
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus('Refresh failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    async function boot() {
      try {
        state.schema = await fetchJSON('/api/ui/schema');
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Dashboard token required');
          return;
        }
        renderStatus('Schema load failed: ' + (err && err.message ? err.message : err), 'warn');
        return;
      }
      hideLogin();
      applySchema(state.schema);
      bindControls();
      setRefreshInterval(state.autoRefreshMs);
      try {
        await fetchJSON(state.schema.endpoints.readyz);
      } catch (_) {}
      await refreshAll(true);
    }

    window.onload = function() {
      bindLoginControls();
      boot();
    };
  </script>
</head>
<body>
  <div class="app">
    <aside class="sidebar">
      <section class="brand">
        <h2 class="title">indie command center</h2>
        <p class="subtitle">Local-first policy gateway for Agent traffic governance</p>
      </section>
      <nav id="menu_nav" class="menu"></nav>
      <section id="runtime_snapshot" class="runtime-box"></section>
    </aside>

    <main class="main">
      <section class="hero">
        <div class="hero-head">
          <h1 id="title">indie dashboard</h1>
          <div class="sub" id="subtitle">P0 Console / Local Zero-Trust / Extensible UI</div>
        </div>

        <div class="toolbar">
          <button id="btn_rotate" class="danger">Rotate Access Token</button>
          <button id="btn_restart" class="danger">Restart Service</button>
          <button id="btn_verify">Verify Audit Chain</button>
          <button id="btn_export">Export Audits</button>
          <button id="btn_export_approvals">Export Approval History</button>
          <button id="btn_refresh" class="ok">Refresh Now</button>
          <button id="btn_pause">Pause</button>
          <select id="refresh_select"></select>
          <select id="filter_decision">
            <option value="ALL" selected>Decision: ALL</option>
            <option value="ALLOW">ALLOW</option>
            <option value="DENY">DENY</option>
            <option value="APPROVE">APPROVE</option>
          </select>
          <select id="history_status">
            <option value="ALL" selected>History: ALL</option>
            <option value="APPROVED">APPROVED</option>
            <option value="DENIED">DENIED</option>
            <option value="EXPIRED">EXPIRED</option>
          </select>
          <select id="history_window">
            <option value="all">Window: ALL</option>
            <option value="1h">Window: 1h</option>
            <option value="24h" selected>Window: 24h</option>
            <option value="7d">Window: 7d</option>
          </select>
          <input id="filter_keyword" placeholder="Search request/tool/reason..." />
        </div>

        <div class="status-row">
          <div id="status" class="status">Initializing dashboard...</div>
          <div id="freshness" class="status"></div>
        </div>
      </section>

      <section id="panel_overview" class="panel active">
        <div class="panel-head">
          <h2>Overview</h2>
          <p class="hint">Live metric cards + default tables from schema.</p>
        </div>
        <div id="cards" class="cards"></div>
        <div id="panel_overview_tables"></div>
      </section>

      <section id="panel_approvals" class="panel">
        <div class="panel-head">
          <h2>Pending Approvals</h2>
          <p class="hint">Approve or deny requests in real time.</p>
        </div>
        <div id="panel_approvals_tables"></div>
      </section>

      <section id="panel_audits" class="panel">
        <div class="panel-head">
          <h2>Audit Timeline</h2>
          <p class="hint">Filter by decision/keyword from the top toolbar.</p>
        </div>
        <div id="panel_audits_tables"></div>
      </section>

      <section id="panel_semantic" class="panel">
        <div class="panel-head">
          <h2>Semantic Alerts</h2>
          <p class="hint">Async drift findings from heuristic + optional local model.</p>
        </div>
        <div id="panel_semantic_tables"></div>
      </section>

      <section id="panel_history" class="panel">
        <div class="panel-head">
          <h2>Approval History</h2>
          <p class="hint">Filter by status/window from the top toolbar.</p>
        </div>
        <div id="panel_history_tables"></div>
      </section>

      <section id="panel_operations" class="panel">
        <div class="panel-head">
          <h2>Operations</h2>
          <p class="hint">Runtime internals + channel gateway controls: proxy/reverse-proxy open/close, pricing, egress, symbol maps, process/reload, SSE analyzer.</p>
        </div>
        <div class="ops-grid">
          <section class="ops-card">
            <h3>Gateway Channels</h3>
            <div class="ops-body" id="ops_channels"></div>
          </section>
          <section class="ops-card">
            <h3>Cost Sessions</h3>
            <div class="ops-body" id="ops_cost_sessions"></div>
          </section>
          <section class="ops-card">
            <h3>Pricing Sync</h3>
            <div class="ops-body" id="ops_pricing"></div>
          </section>
          <section class="ops-card">
            <h3>Egress Trust Store</h3>
            <div class="ops-body" id="ops_egress"></div>
          </section>
          <section class="ops-card">
            <h3>Symbol Maps</h3>
            <div class="ops-body" id="ops_symbols"></div>
          </section>
          <section class="ops-card">
            <h3>Process & Reload</h3>
            <div class="ops-body" id="ops_process"></div>
          </section>
          <section class="ops-card" style="grid-column: 1 / -1;">
            <h3>SSE Analyzer</h3>
            <div class="ops-body" id="ops_sse"></div>
          </section>
        </div>
      </section>

      <section id="panel_settings" class="panel">
        <div class="panel-head">
          <h2>Settings</h2>
          <p class="hint">Edit config, save to YAML, and apply hot-reloadable fields instantly.</p>
        </div>
        <div class="settings-toolbar">
          <button id="btn_save_settings" class="save">Save Settings</button>
          <button id="btn_discard_settings" class="discard">Discard Edits</button>
          <div id="settings_dirty" class="status"></div>
        </div>
        <div id="settings_result" class="settings-result"></div>
        <div id="settings_form" class="settings-grid"></div>
      </section>
    </main>
  </div>

  <div id="login_gate" class="login-gate">
    <div class="login-card">
      <h3>Dashboard Login</h3>
      <div>Input access token to continue.</div>
      <div class="login-row">
        <input id="login_token" type="password" placeholder="Access token" autocomplete="off" />
        <button id="btn_login">Login</button>
      </div>
      <div id="login_message" class="login-msg"></div>
    </div>
  </div>
</body>
</html>`
