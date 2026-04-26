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
      align-items: flex-start;
      flex-wrap: wrap;
    }

    .hero-meta {
      display: grid;
      gap: 8px;
      justify-items: end;
      max-width: 100%;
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
      text-align: right;
    }

    .lang-switch {
      display: inline-flex;
      gap: 6px;
      align-items: center;
      padding: 4px;
      border: 1px solid var(--line);
      border-radius: 999px;
      background: #f5f9fb;
      box-shadow: inset 0 1px 0 rgba(255,255,255,0.9);
    }

    .lang-chip {
      border: none;
      border-radius: 999px;
      background: transparent;
      color: var(--muted);
      padding: 7px 12px;
      font: inherit;
      font-size: 12px;
      font-weight: 700;
      letter-spacing: 0.02em;
      cursor: pointer;
      transition: background .12s ease, color .12s ease, transform .12s ease, box-shadow .12s ease;
    }

    .lang-chip:hover {
      color: var(--text);
      background: #eaf3f9;
      transform: translateY(-1px);
    }

    .lang-chip.active {
      background: linear-gradient(180deg, #0f6fb8, #0a5b97);
      color: #ffffff;
      box-shadow: 0 8px 16px rgba(15, 111, 184, 0.24);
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

    .traffic-hotspots-grid {
      grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
      align-items: start;
      margin-top: 8px;
    }

    .traffic-hot-card {
      border: 1px solid var(--line);
      border-radius: 12px;
      background: linear-gradient(180deg, #ffffff 0%, #f7fbff 100%);
      padding: 14px;
      box-shadow: 0 8px 24px rgba(16, 35, 56, 0.05);
      min-height: 168px;
    }

    .traffic-hot-card h4 {
      margin: 0 0 8px;
      font-size: 14px;
      color: #1e3b59;
    }

    .traffic-hot-card .hint {
      color: var(--muted);
      font-size: 12px;
    }

    .traffic-hot-card .ops-row {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: 4px;
      align-items: start;
      padding: 9px 0;
      border-top: 1px dashed #d7e3ec;
    }

    .traffic-hot-card .ops-row:first-of-type {
      border-top: 0;
      padding-top: 0;
    }

    .traffic-hot-card .ops-row .k {
      min-width: 0;
      display: grid;
      gap: 2px;
    }

    .traffic-hot-card .ops-row .k-main,
    .traffic-hot-card .ops-row .k-extra {
      display: block;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .traffic-hot-card .ops-row .k-main {
      color: #294765;
      font-weight: 700;
      font-size: 13px;
    }

    .traffic-hot-card .ops-row .k-extra {
      color: var(--muted);
      font-size: 12px;
    }

    .traffic-hot-card .ops-row .v {
      display: flex;
      justify-content: space-between;
      align-items: baseline;
      gap: 8px 12px;
      flex-wrap: wrap;
      text-align: left;
    }

    .traffic-hot-card .ops-row .v .count {
      color: #102338;
      font-weight: 700;
      font-size: 13px;
      white-space: nowrap;
    }

    .traffic-hot-card .ops-row .v .time {
      color: var(--muted);
      font-size: 12px;
      white-space: nowrap;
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
      flex-wrap: wrap;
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

    .btn-small.warn {
      border-color: #e3c39a;
      background: #fff6ea;
      color: #a25d08;
    }

    .btn-small[disabled] {
      opacity: 0.58;
      cursor: not-allowed;
    }

    .btn-primary {
      font: inherit;
      font-size: 12px;
      border: 1px solid var(--line);
      background: #f6fbff;
      border-radius: 10px;
      padding: 9px 12px;
      cursor: pointer;
      font-weight: 700;
      color: #16304c;
    }

    .btn-primary.allow {
      border-color: #9ed1b5;
      background: #ecf9f1;
      color: #0a7047;
    }

    .btn-primary.warn {
      border-color: #e0c08d;
      background: #fff4e3;
      color: #995a06;
    }

    .btn-primary.deny {
      border-color: #d9acb5;
      background: #fff1f4;
      color: #a11f2d;
    }

    .modal-backdrop {
      position: fixed;
      inset: 0;
      background: rgba(10, 20, 32, 0.45);
      display: none;
      align-items: center;
      justify-content: center;
      padding: 24px;
      z-index: 1000;
    }

    .modal-backdrop.open {
      display: flex;
    }

    .modal-card {
      width: min(980px, 92vw);
      max-height: 86vh;
      overflow: auto;
      background: #fff;
      border: 1px solid var(--line);
      border-radius: 14px;
      box-shadow: var(--shadow);
      padding: 16px;
      display: grid;
      gap: 14px;
    }

    .modal-head {
      display: flex;
      justify-content: space-between;
      gap: 12px;
      align-items: center;
    }

    .modal-head h3 {
      margin: 0;
      font-size: 16px;
      color: #16304c;
    }

    .detail-grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
      gap: 10px;
    }

    .detail-item {
      border: 1px solid var(--line);
      border-radius: 10px;
      background: #f9fcff;
      padding: 10px;
      display: grid;
      gap: 6px;
    }

    .detail-item .k {
      font-size: 11px;
      color: var(--muted);
      text-transform: uppercase;
      letter-spacing: .04em;
    }

    .detail-item .v {
      font-family: var(--mono);
      font-size: 12px;
      color: #16263e;
      word-break: break-word;
    }

    .detail-pre {
      border: 1px solid var(--line);
      border-radius: 10px;
      background: #f8fbfd;
      padding: 10px;
      font-family: var(--mono);
      font-size: 12px;
      line-height: 1.5;
      white-space: pre-wrap;
      word-break: break-word;
    }

    .traffic-toolbar,
    .audit-toolbar {
      display: grid;
      grid-template-columns: repeat(4, minmax(0, 1fr));
      gap: 8px;
      margin-bottom: 10px;
    }

    .traffic-toolbar select,
    .traffic-toolbar input,
    .traffic-toolbar button,
    .audit-toolbar select,
    .audit-toolbar input,
    .audit-toolbar button {
      font: inherit;
      font-size: 12px;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 8px 10px;
      background: #f7fbfd;
      color: #18324d;
      min-width: 0;
    }

    .traffic-toolbar button,
    .audit-toolbar button {
      cursor: pointer;
      font-weight: 700;
      background: #ecf5fb;
    }

    .traffic-summary {
      display: flex;
      gap: 10px;
      flex-wrap: wrap;
      align-items: center;
      margin-bottom: 8px;
      font-size: 12px;
      color: var(--muted);
      font-family: var(--mono);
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

    .settings-tabbar {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      align-items: stretch;
    }

    .settings-tab {
      min-width: 170px;
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #f6fafc;
      padding: 10px 12px;
      cursor: pointer;
      display: grid;
      gap: 4px;
      text-align: left;
      transition: transform .12s ease, box-shadow .12s ease, border-color .12s ease, background .12s ease;
    }

    .settings-tab:hover {
      transform: translateY(-1px);
      box-shadow: 0 8px 18px rgba(18, 46, 74, 0.08);
      border-color: #b8cedf;
      background: #fafdff;
    }

    .settings-tab.active {
      border-color: #92bcdf;
      background: linear-gradient(180deg, #eef7ff, #f8fbff);
      box-shadow: 0 10px 22px rgba(15, 111, 184, 0.12);
    }

    .settings-tab-title {
      display: flex;
      justify-content: space-between;
      gap: 8px;
      align-items: center;
      color: #17304b;
      font-size: 13px;
      font-weight: 700;
    }

    .settings-tab-copy {
      color: var(--muted);
      font-size: 11px;
      line-height: 1.45;
    }

    .settings-tab-count {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      min-width: 22px;
      padding: 2px 7px;
      border-radius: 999px;
      background: #ffffff;
      border: 1px solid #c8d8e5;
      color: #255072;
      font-size: 11px;
      font-family: var(--mono);
    }

    .settings-tab-pane {
      display: none;
    }

    .settings-tab-pane.active {
      display: grid;
      gap: 12px;
    }

    .settings-tab-groups {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: 12px;
      align-items: start;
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

    .baseline-panel {
      margin-bottom: 12px;
    }

    .baseline-summary {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
      gap: 10px;
    }

    .baseline-card {
      border: 1px solid #e3ecf2;
      border-radius: 10px;
      background: #fff;
      padding: 10px;
      display: grid;
      gap: 6px;
    }

    .baseline-card h4 {
      margin: 0;
      color: #17304b;
      font-size: 12px;
      letter-spacing: .02em;
      text-transform: uppercase;
    }

    .baseline-toolbar {
      display: flex;
      gap: 8px;
      align-items: center;
      flex-wrap: wrap;
    }

    .baseline-toolbar button,
    .baseline-toolbar select {
      font: inherit;
      font-size: 12px;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 8px 10px;
      background: #f5f9fb;
      cursor: pointer;
      font-weight: 600;
    }

    .baseline-toolbar button:hover {
      background: #eaf3f9;
    }

    .baseline-preview {
      min-height: 240px;
      resize: vertical;
      white-space: pre;
    }

    .baseline-meta {
      font-size: 11px;
      color: var(--muted);
      font-family: var(--mono);
      line-height: 1.45;
    }

    .access-shell {
      display: grid;
      grid-template-columns: minmax(0, 1.4fr) minmax(300px, 0.86fr);
      gap: 12px;
      align-items: start;
    }

    .access-main,
    .access-side {
      display: grid;
      gap: 12px;
      align-content: start;
    }

    .access-side {
      position: sticky;
      top: 10px;
    }

    .access-card {
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #fcfeff;
      padding: 12px;
      display: grid;
      gap: 10px;
    }

    .access-card h3 {
      margin: 0;
      color: #1d3b57;
      font-size: 14px;
      letter-spacing: .01em;
    }

    .access-card-head {
      display: flex;
      justify-content: space-between;
      gap: 8px;
      align-items: center;
      flex-wrap: wrap;
    }

    .access-count {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      min-width: 24px;
      padding: 2px 8px;
      border-radius: 999px;
      border: 1px solid #c7d9e7;
      background: #f4f9fd;
      color: #204566;
      font-size: 11px;
      font-family: var(--mono);
      font-weight: 700;
    }

    .access-note {
      margin: 0;
      color: var(--muted);
      font-size: 12px;
      line-height: 1.5;
    }

    .access-banner {
      border: 1px solid #ecd197;
      border-radius: 10px;
      background: #fff8e6;
      color: #8c5b00;
      padding: 10px 12px;
      font-size: 12px;
      line-height: 1.5;
    }

    .access-form-grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
      gap: 8px;
    }

    .access-field {
      display: grid;
      gap: 6px;
      font-size: 12px;
      color: #18324d;
      font-family: var(--mono);
    }

    .access-field span {
      color: var(--muted);
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: .04em;
    }

    .access-field input,
    .access-field select {
      width: 100%;
      font: inherit;
      font-size: 12px;
      border: 1px solid var(--line-strong);
      border-radius: 10px;
      padding: 8px 10px;
      background: #f9fcff;
      color: #16263e;
    }

    .access-actions {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      align-items: center;
    }

    .access-actions button {
      font: inherit;
      font-size: 12px;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 8px 10px;
      background: #f5f9fb;
      cursor: pointer;
      font-weight: 600;
      color: #18324d;
    }

    .access-actions button.warn {
      background: #fdf5ef;
      border-color: #e9ceb3;
      color: #9a5a11;
    }

    .access-actions button.save {
      background: #ecf8f1;
      border-color: #a3d3b9;
      color: #0a6f49;
    }

    .access-empty {
      color: var(--muted);
      font-size: 12px;
      font-family: var(--mono);
    }

    .access-table-wrap {
      overflow: auto;
      max-width: 100%;
      border: 1px solid #e4edf3;
      border-radius: 10px;
      background: #ffffff;
    }

    .access-table {
      min-width: 900px;
    }

    .access-pill {
      display: inline-block;
      padding: 2px 8px;
      border-radius: 999px;
      border: 1px solid var(--line);
      background: #f4f8fb;
      font-size: 11px;
      font-weight: 700;
      color: #1d3b57;
    }

    .policy-toolbar {
      display: grid;
      grid-template-columns: minmax(220px, auto) minmax(0, 1fr);
      gap: 12px;
      align-items: center;
      padding: 12px 14px;
      border: 1px solid #d9e7f1;
      border-radius: 18px;
      background: linear-gradient(135deg, #fcfeff 0%, #f1f7fc 100%);
      box-shadow: 0 14px 28px rgba(17, 36, 56, 0.05);
      margin: 10px 0 16px;
    }

    .policy-toolbar-copy {
      display: grid;
      gap: 4px;
    }

    .policy-toolbar-copy .title {
      color: #15314d;
      font-size: 15px;
      font-weight: 700;
    }

    .policy-toolbar-copy .hint {
      color: var(--muted);
      font-size: 12px;
      line-height: 1.45;
    }

    .policy-toolbar-controls {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      align-items: center;
      justify-content: flex-end;
    }

    .policy-shell {
      display: grid;
      grid-template-columns: minmax(290px, 320px) minmax(0, 1fr);
      gap: 16px;
      margin-bottom: 12px;
      align-items: start;
    }

    .policy-queue-column {
      position: sticky;
      top: 10px;
      display: grid;
      gap: 12px;
      align-content: start;
    }

    .policy-main-column {
      display: grid;
      gap: 14px;
      min-width: 0;
    }

    .policy-surface {
      border: 1px solid #dbe8f2;
      border-radius: 18px;
      background: linear-gradient(180deg, #ffffff 0%, #fbfdff 100%);
      box-shadow: 0 14px 32px rgba(17, 36, 56, 0.05);
      overflow: hidden;
    }

    .policy-surface-head {
      padding: 14px 16px;
      border-bottom: 1px solid #e5eef5;
      background: linear-gradient(180deg, #fbfdff 0%, #f3f8fc 100%);
      display: flex;
      justify-content: space-between;
      gap: 12px;
      align-items: start;
    }

    .policy-surface-title {
      color: #16304c;
      font-size: 15px;
      font-weight: 700;
    }

    .policy-surface-copy {
      margin-top: 4px;
      color: var(--muted);
      font-size: 12px;
      line-height: 1.5;
      max-width: 64ch;
    }

    .policy-list {
      padding: 12px;
      display: grid;
      gap: 10px;
      max-height: calc(100vh - 270px);
      overflow: auto;
    }

    .policy-item {
      position: relative;
      border: 1px solid #ddeaf3;
      border-radius: 16px;
      background: linear-gradient(180deg, #ffffff 0%, #f8fbfe 100%);
      padding: 12px;
      display: grid;
      gap: 8px;
      cursor: pointer;
      transition: border-color .12s ease, box-shadow .12s ease, transform .12s ease, background .12s ease;
      box-shadow: 0 8px 18px rgba(16, 35, 56, 0.04);
    }

    .policy-item::before {
      content: "";
      position: absolute;
      left: 0;
      top: 10px;
      bottom: 10px;
      width: 4px;
      border-radius: 999px;
      background: transparent;
      transition: background .12s ease;
    }

    .policy-item:hover {
      transform: translateY(-1px);
      box-shadow: 0 14px 24px rgba(18, 38, 58, 0.08);
      border-color: #b6ccdf;
    }

    .policy-item.active {
      border-color: #8fbcdc;
      background: linear-gradient(180deg, #f6fbff 0%, #edf6ff 100%);
      box-shadow: 0 18px 28px rgba(15, 111, 184, 0.12);
    }

    .policy-item.active::before {
      background: linear-gradient(180deg, #5da0d7 0%, #1f7ac5 100%);
    }

    .policy-item-top,
    .policy-item-foot {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
    }

    .policy-item-time {
      color: var(--muted);
      font-size: 11px;
      font-family: var(--mono);
      white-space: nowrap;
    }

    .policy-item-pills {
      display: flex;
      gap: 6px;
      flex-wrap: wrap;
      align-items: center;
    }

    .policy-item-pill {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 2px 8px;
      border-radius: 999px;
      border: 1px solid #d8e5ee;
      background: #f8fbfd;
      color: #496579;
      font-size: 11px;
      font-family: var(--mono);
    }

    .policy-item .title {
      font-size: 14px;
      font-weight: 700;
      color: #14304d;
      line-height: 1.35;
    }

    .policy-item .summary {
      font-size: 12px;
      color: #31485f;
      line-height: 1.55;
    }

    .policy-editor {
      padding: 16px;
      display: grid;
      gap: 16px;
      background:
        radial-gradient(circle at top right, rgba(133, 187, 230, 0.10), transparent 30%),
        linear-gradient(180deg, #fbfdff 0%, #f8fbfe 100%);
    }

    .policy-editor-shell {
      display: grid;
      grid-template-columns: minmax(0, 1.25fr) minmax(300px, 0.9fr);
      gap: 12px;
      align-items: start;
    }

    .policy-editor-main,
    .policy-editor-side {
      display: grid;
      gap: 12px;
      align-content: start;
    }

    .policy-editor-card {
      border: 1px solid #ddeaf3;
      border-radius: 16px;
      background: linear-gradient(180deg, #ffffff 0%, #fbfdff 100%);
      padding: 14px;
      display: grid;
      gap: 10px;
      box-shadow: 0 10px 22px rgba(16, 35, 56, 0.04);
    }

    .policy-editor-card.soft {
      background: linear-gradient(180deg, #f8fbfe 0%, #f3f8fc 100%);
    }

    .policy-editor-head {
      display: flex;
      justify-content: space-between;
      gap: 12px;
      align-items: start;
      flex-wrap: wrap;
    }

    .policy-editor-title {
      display: grid;
      gap: 4px;
    }

    .policy-editor-title .title {
      font-size: 14px;
      font-weight: 700;
      color: #14304d;
    }

    .policy-editor-copy {
      color: var(--muted);
      font-size: 12px;
      line-height: 1.45;
    }

    .policy-badge-row {
      display: flex;
      gap: 6px;
      flex-wrap: wrap;
      align-items: center;
    }

    .policy-guide-grid {
      display: grid;
      grid-template-columns: minmax(0, 1.2fr) minmax(300px, 0.88fr);
      gap: 14px;
    }

    .policy-guide-card,
    .policy-next-card {
      border: 1px solid #ddeaf3;
      border-radius: 18px;
      padding: 14px;
      display: grid;
      gap: 12px;
      box-shadow: 0 12px 24px rgba(16, 35, 56, 0.04);
    }

    .policy-guide-card {
      background: linear-gradient(180deg, #ffffff 0%, #fbfdff 100%);
    }

    .policy-next-card {
      background: linear-gradient(180deg, #f8fbff 0%, #edf6ff 100%);
      border-color: #bfd6e8;
    }

    .policy-next-kicker {
      color: #486987;
      font-size: 11px;
      font-family: var(--mono);
      text-transform: uppercase;
      letter-spacing: .05em;
    }

    .policy-next-title {
      color: #14304d;
      font-size: 16px;
      font-weight: 700;
    }

    .policy-next-copy {
      color: #35506a;
      font-size: 12px;
      line-height: 1.55;
    }

    .policy-action-stack {
      display: grid;
      gap: 8px;
    }

    .policy-action-note {
      color: var(--muted);
      font-size: 11px;
      line-height: 1.45;
    }

    .policy-workflow-list {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(148px, 1fr));
      gap: 10px;
    }

    .policy-workflow-step {
      display: grid;
      grid-template-columns: 1fr;
      gap: 8px;
      align-items: start;
      padding: 12px;
      border: 1px solid #ddeaf3;
      border-radius: 14px;
      background: linear-gradient(180deg, #ffffff 0%, #f8fbfe 100%);
      min-height: 150px;
    }

    .policy-workflow-step.done {
      border-color: #b9dcc8;
      background: #f3fbf6;
    }

    .policy-workflow-step.current {
      border-color: #95bedf;
      background: linear-gradient(180deg, #f5fbff 0%, #eaf4ff 100%);
      box-shadow: 0 8px 20px rgba(15, 111, 184, 0.08);
    }

    .policy-workflow-index {
      width: 24px;
      height: 24px;
      border-radius: 999px;
      border: 1px solid #c6d8e7;
      background: #ffffff;
      color: #285272;
      font-size: 11px;
      font-family: var(--mono);
      font-weight: 700;
      display: inline-flex;
      align-items: center;
      justify-content: center;
    }

    .policy-workflow-step.done .policy-workflow-index {
      border-color: #9fd0b2;
      background: #ebf8f0;
      color: #0a7047;
    }

    .policy-workflow-step.current .policy-workflow-index {
      border-color: #95bedf;
      background: #ffffff;
      color: #0b5f9d;
    }

    .policy-workflow-body {
      display: grid;
      gap: 4px;
      align-content: start;
    }

    .policy-workflow-title {
      color: #14304d;
      font-size: 13px;
      font-weight: 700;
    }

    .policy-workflow-copy {
      color: var(--muted);
      font-size: 12px;
      line-height: 1.5;
    }

    .policy-queue-next {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 3px 9px;
      border-radius: 999px;
      border: 1px solid #bcd6e8;
      background: linear-gradient(180deg, #f7fbff 0%, #edf6ff 100%);
      color: #204566;
      font-size: 11px;
      font-family: var(--mono);
      font-weight: 700;
    }

    .policy-empty {
      padding: 18px;
      color: var(--muted);
      font-size: 13px;
    }

    .policy-summary-row {
      display: flex;
      gap: 6px;
      flex-wrap: wrap;
      align-items: center;
    }

    .policy-meta-grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
      gap: 8px;
    }

    .policy-kv {
      border: 1px solid var(--line);
      border-radius: 10px;
      background: #f9fcff;
      padding: 8px;
      display: grid;
      gap: 4px;
    }

    .policy-kv .k {
      color: var(--muted);
      font-size: 11px;
      font-family: var(--mono);
      text-transform: uppercase;
      letter-spacing: 0.04em;
    }

    .policy-kv .v {
      color: #17304b;
      font-size: 12px;
      font-family: var(--mono);
      word-break: break-word;
    }

    .policy-field {
      display: grid;
      gap: 6px;
    }

    .policy-field label {
      font-size: 12px;
      font-weight: 700;
      color: #17304b;
    }

    .policy-input,
    .policy-textarea,
    .policy-select {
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

    .policy-textarea {
      min-height: 74px;
      resize: vertical;
    }

    .policy-textarea.code {
      min-height: 260px;
    }

    .policy-report {
      border: 1px dashed var(--line-strong);
      border-radius: 10px;
      background: #f8fcff;
      padding: 10px;
      font-family: var(--mono);
      font-size: 12px;
      color: #1d3852;
      white-space: pre-wrap;
      word-break: break-word;
    }

    .version-workspace {
      display: grid;
      gap: 12px;
      margin-top: 10px;
    }

    .version-overview {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
      gap: 8px;
    }

    .version-metric {
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #fcfeff;
      padding: 10px 12px;
      display: grid;
      gap: 5px;
    }

    .version-metric .k {
      color: var(--muted);
      font-size: 11px;
      font-family: var(--mono);
      text-transform: uppercase;
      letter-spacing: .04em;
    }

    .version-metric .v {
      color: #14304d;
      font-size: 14px;
      font-weight: 700;
    }

    .version-tabbar {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      align-items: stretch;
    }

    .version-tab {
      min-width: 200px;
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #f6fafc;
      padding: 10px 12px;
      cursor: pointer;
      display: grid;
      gap: 4px;
      text-align: left;
      transition: transform .12s ease, box-shadow .12s ease, border-color .12s ease, background .12s ease;
    }

    .version-tab:hover {
      transform: translateY(-1px);
      box-shadow: 0 8px 18px rgba(18, 46, 74, 0.08);
      border-color: #b8cedf;
      background: #fafdff;
    }

    .version-tab.active {
      border-color: #92bcdf;
      background: linear-gradient(180deg, #eef7ff, #f8fbff);
      box-shadow: 0 10px 22px rgba(15, 111, 184, 0.12);
    }

    .version-tab-head {
      display: flex;
      justify-content: space-between;
      gap: 8px;
      align-items: center;
      color: #17304b;
      font-size: 13px;
      font-weight: 700;
    }

    .version-tab-copy {
      color: var(--muted);
      font-size: 11px;
      line-height: 1.45;
    }

    .version-pane {
      display: none;
    }

    .version-pane.active {
      display: grid;
      gap: 10px;
    }

    .version-card {
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #ffffff;
      overflow: hidden;
    }

    .version-card-head {
      padding: 12px;
      display: flex;
      justify-content: space-between;
      gap: 10px;
      align-items: start;
      flex-wrap: wrap;
      border-bottom: 1px solid var(--line);
      background: #f8fbfe;
    }

    .version-card-title {
      display: grid;
      gap: 4px;
    }

    .version-card-title .title {
      font-size: 14px;
      font-weight: 700;
      color: #14304d;
    }

    .version-card-copy {
      color: var(--muted);
      font-size: 12px;
      line-height: 1.45;
    }

    .version-table {
      min-width: 960px;
    }

    .version-table td {
      white-space: normal;
    }

    .version-primary {
      color: #17304b;
      font-weight: 700;
    }

    .version-secondary {
      margin-top: 4px;
      color: var(--muted);
      font-size: 11px;
      word-break: break-word;
    }

    .version-fields {
      display: grid;
      gap: 8px;
      min-width: 260px;
    }

    .version-field-line {
      display: grid;
      gap: 4px;
    }

    .version-field-line .list {
      color: #17304b;
      font-size: 11px;
      font-family: var(--mono);
      line-height: 1.45;
      word-break: break-word;
    }

    .version-action-cell {
      white-space: nowrap;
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

    .login-stack {
      display: grid;
      gap: 8px;
    }

    .login-stack input,
    .login-stack button,
    .login-row input,
    .login-row button {
      font: inherit;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 10px 12px;
      background: #f7fbfd;
    }

    .login-stack button,
    .login-row button {
      background: #e9f4fa;
      cursor: pointer;
      font-weight: 700;
      color: #184462;
    }

    .login-compat {
      border-top: 1px dashed var(--line);
      padding-top: 10px;
      display: grid;
      gap: 8px;
    }

    .login-compat summary {
      cursor: pointer;
      color: #1b4767;
      font-size: 12px;
      font-weight: 700;
      list-style: none;
    }

    .login-compat summary::-webkit-details-marker {
      display: none;
    }

    .login-row {
      display: grid;
      grid-template-columns: 1fr auto;
      gap: 8px;
    }

    .login-msg {
      min-height: 18px;
      color: var(--warn);
      font-size: 12px;
    }

    @media (max-width: 1260px) {
      .cards { grid-template-columns: repeat(3, minmax(120px, 1fr)); }
      .policy-shell,
      .policy-guide-grid,
      .policy-editor-shell,
      .access-shell { grid-template-columns: 1fr; }
      .policy-queue-column { position: static; }
      .access-side { position: static; }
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
      .hero-head {
        align-items: stretch;
      }
      .hero-meta {
        width: 100%;
        justify-items: stretch;
      }
      .hero .sub {
        text-align: left;
        max-width: none;
      }
      .lang-switch {
        width: 100%;
        justify-content: stretch;
      }
      .lang-chip {
        flex: 1 1 0;
      }
      .toolbar {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
      .toolbar button,
      .toolbar select,
      .toolbar input {
        width: 100%;
      }
      .traffic-toolbar,
      .audit-toolbar {
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
      .traffic-toolbar button,
      .audit-toolbar button {
        width: 100%;
      }
      .ops-grid {
        grid-template-columns: 1fr;
      }
      .policy-toolbar {
        grid-template-columns: 1fr;
      }
      .policy-toolbar-controls {
        justify-content: stretch;
      }
      .policy-toolbar-controls button,
      .policy-toolbar-controls select,
      .policy-toolbar-controls .status {
        width: 100%;
      }
      .settings-tabbar {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
      .version-tabbar {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
      .settings-tab {
        min-width: 0;
      }
      .version-tab {
        min-width: 0;
      }
      .policy-workflow-list,
      .settings-tab-groups,
      .access-form-grid {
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
      runtimeBaseline: null,
      runtimeBaselineView: 'current_bundle',
      upstreamGovernance: null,
      upstreamGovernanceText: '',
      upstreamGovernanceDirty: false,
      autoRefreshMs: 2000,
      timer: null,
      paused: false,
      filterDecision: 'ALL',
      filterKeyword: '',
      trafficWindow: '24h',
      trafficDecision: 'ALL',
      trafficChannel: 'ALL',
      trafficProtocol: 'ALL',
      trafficProvider: 'ALL',
      trafficModel: 'ALL',
      trafficNode: 'ALL',
      trafficDeploymentMode: 'ALL',
      trafficRepo: 'ALL',
      trafficIngressMode: 'ALL',
      trafficUpstreamProfile: 'ALL',
      trafficRouteSource: 'ALL',
      trafficOriginalTarget: '',
      trafficSession: '',
      trafficAPIKey: '',
      trafficRequest: '',
      trafficKeyword: '',
      trafficItems: [],
      trafficPage: 1,
      trafficPageSize: 100,
      costWindow: '24h',
      costAPIKey: '',
      costRepo: '',
      costNode: '',
      costDeploymentMode: 'ALL',
      costIngressMode: 'ALL',
      auditItems: [],
      auditWindow: '24h',
      auditDecision: 'ALL',
      auditChannel: 'ALL',
      auditProtocol: 'ALL',
      auditProvider: 'ALL',
      auditNode: 'ALL',
      auditDeploymentMode: 'ALL',
      auditRepo: 'ALL',
      auditIngressMode: 'ALL',
      auditUpstreamProfile: 'ALL',
      auditRouteSource: 'ALL',
      auditOriginalTarget: '',
      auditSession: '',
      auditAPIKey: '',
      auditRequest: '',
      auditKeyword: '',
      auditPage: 1,
      auditPageSize: 50,
      approvalHistoryStatus: 'ALL',
      approvalHistoryWindow: '24h',
      activePanel: 'overview',
      authRequired: false,
      auth: null,
      accessUsers: [],
      accessCredentials: [],
      accessGovernance: null,
      accessLoaded: false,
      accessLoading: false,
      accessError: '',
      languageMode: 'auto',
      resolvedLanguage: 'en',
      loginMessage: '',
      lastStatusMessage: 'Initializing dashboard...',
      lastStatusLevel: '',
      trafficDetailRequestID: '',
      controlsBound: false,
      loginControlsBound: false,
      settingsDirty: false,
      settingsSaving: false,
      settingsTab: 'core',
      policySuggestions: [],
      policySuggestionStatus: 'ALL',
      selectedPolicySuggestionID: 0,
      policyVersionTab: 'config',
      policyVersions: [],
      configVersions: [],
      policyBusy: false,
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

    function shortPreview(v) {
      const s = String(v == null ? '' : v).trim();
      return s.length > 56 ? s.slice(0, 53) + '...' : s;
    }

    const LANGUAGE_STORAGE_KEY = 'indie.dashboard.language';

    function normalizeLanguageMode(v) {
      const s = String(v == null ? '' : v).trim().toLowerCase();
      if (s === 'zh' || s === 'en' || s === 'auto') return s;
      return '';
    }

    function detectBrowserLanguage() {
      try {
        const candidates = Array.isArray(navigator.languages) && navigator.languages.length
          ? navigator.languages
          : [navigator.language || ''];
        for (const candidate of candidates) {
          if (/^zh\b/i.test(String(candidate || '').trim())) return 'zh';
        }
      } catch (_) {}
      return 'en';
    }

    function currentLanguage() {
      const mode = normalizeLanguageMode(state.languageMode) || 'auto';
      return mode === 'auto' ? detectBrowserLanguage() : mode;
    }

    function updateResolvedLanguage() {
      state.resolvedLanguage = currentLanguage();
      const root = document.documentElement;
      if (root) root.lang = state.resolvedLanguage === 'zh' ? 'zh-CN' : 'en';
    }

    function readInitialLanguageMode() {
      try {
        const params = new URLSearchParams(window.location.search || '');
        const queryMode = normalizeLanguageMode(params.get('lang'));
        if (queryMode) return queryMode;
      } catch (_) {}
      try {
        const stored = normalizeLanguageMode(window.localStorage.getItem(LANGUAGE_STORAGE_KEY));
        if (stored) return stored;
      } catch (_) {}
      return 'auto';
    }

    function bi(en, zh) {
      const left = String(en == null ? '' : en).trim();
      const right = String(zh == null ? '' : zh).trim();
      if (currentLanguage() === 'zh') return right || left;
      return left || right;
    }

    const bilingualText = {
      'indie dashboard': 'indie 控制台',
      'indie command center': 'indie 指挥台',
      'Local-first policy gateway for Agent traffic governance': '面向 Agent 流量治理的本地优先策略网关',
      'P0 Console / Local Zero-Trust / Extensible UI': 'P0 控制台 / 本地零信任 / 可扩展界面',
      'Overview': '总览',
      'Operations': '运维',
      'Cost Analytics': '成本分析',
      'Pending Approvals': '待审批',
      'Audit Timeline': '审计时间线',
      'Traffic Logs': '流量日志',
      'Semantic Alerts': '语义告警',
      'Approval History': '审批历史',
      'Policy Ops': '策略运维',
      'Access Control': '访问控制',
      'Settings': '设置',
      'Manage console accounts, credentials, and ingress admission governance.': '管理控制台账号、凭证与入口准入治理。',
      'Runtime Baseline': '运行时基线',
      'Upstream Governance': '上游路由治理',
      'Manage DB-backed api_key + model routing profiles.': '管理 DB 驱动的 api_key + model 路由档案。',
      'Loading upstream governance...': '正在加载上游路由治理...',
      'Upstream governance unavailable.': '上游路由治理不可用。',
      'Refresh Governance': '刷新治理配置',
      'Save Governance': '保存治理配置',
      'Copy JSON': '复制 JSON',
      'Document JSON': '文档 JSON',
      'Governance saved.': '治理配置已保存。',
      'Governance validation failed: ': '治理配置校验失败：',
      'Governance save failed: ': '治理配置保存失败：',
      'Inspect and export DB-backed runtime baseline bundles for team reuse.': '查看并导出 DB 驱动的运行时基线 bundle，便于团队复用。',
      'Current Bundle SQL': '当前 Bundle SQL',
      'Default Bundle SQL': '默认 Bundle SQL',
      'Current Documents JSON': '当前文档 JSON',
      'Default Documents JSON': '默认文档 JSON',
      'Refresh Baseline': '刷新基线',
      'Copy Preview': '复制预览',
      'Download Preview': '下载预览',
      'Baseline preview': '基线预览',
      'Current source': '当前来源',
      'Default source': '默认来源',
      'Generated': '生成时间',
      'Runtime baseline unavailable.': '运行时基线不可用。',
      'Loading runtime baseline...': '正在加载运行时基线...',
      'Export current SQL after dashboard edits to seed another cluster or teammate environment.': '在 Dashboard 调整完成后，可导出当前 SQL 作为另一套集群或同事环境的初始化基线。',
      'Current version ids': '当前版本 ID',
      'Rotate Access Token': '轮换访问令牌',
      'Restart Service': '重启服务',
      'Verify Audit Chain': '校验审计链',
      'Export Audits': '导出审计',
      'Export Approval History': '导出审批历史',
      'Refresh Now': '立即刷新',
      'Pause': '暂停',
      'Resume': '继续',
      'Prev': '上一页',
      'Next': '下一页',
      'Save Settings': '保存设置',
      'Discard Edits': '放弃改动',
      'SAVE': '保存',
      'VALIDATE': '校验',
      'RUN TESTS': '运行测试',
      'APPLY': '应用',
      'DISMISS': '忽略',
      'Draft Rule YAML': '规则 YAML 草稿',
      'Decision: ALL': '决策：全部',
      'History: ALL': '历史：全部',
      'Window: ALL': '时间窗口：全部',
      'Window: 24h': '时间窗口：24h',
      'Window: 1h': '时间窗口：1h',
      'Window: 15m': '时间窗口：15m',
      'Window: 5m': '时间窗口：5m',
      'Window: 7d': '时间窗口：7d',
      'Channel: ALL': '通道：全部',
      'Protocol: ALL': '协议：全部',
      'Provider: ALL': '提供方：全部',
      'Model: ALL': '模型：全部',
      'Node: ALL': '节点：全部',
      'Deployment: ALL': '部署：全部',
      'Repo: ALL': '仓库：全部',
      'Status: ALL': '状态：全部',
      'Audit Page Size: 20': '审计分页：20',
      'Audit Page Size: 50': '审计分页：50',
      'Audit Page Size: 100': '审计分页：100',
      'Audit Page Size: 200': '审计分页：200',
      'Traffic Page Size: 50': '流量分页：50',
      'Traffic Page Size: 100': '流量分页：100',
      'Traffic Page Size: 200': '流量分页：200',
      'Traffic Page Size: 500': '流量分页：500',
      'Search request/tool/reason...': '搜索请求/工具/原因...',
      'Session contains...': '按会话过滤...',
      'Session ID contains...': '按会话 ID 过滤...',
      'API key contains...': '按 API Key 过滤...',
      'Request ID contains...': '按请求 ID 过滤...',
      'Keyword (tool/reason/method)...': '关键词（工具/原因/方法）...',
      'Keyword: tool/reason/method...': '关键词：工具/原因/方法...',
      'Repo contains...': '按仓库过滤...',
      'Node contains...': '按节点过滤...',
      'Clear Filters': '清空筛选',
      'Initializing dashboard...': '正在初始化控制台...',
      'Live metric cards + default tables from schema.': '实时指标卡片与 schema 默认表格。',
      'Approve or deny requests in real time.': '实时审批或拒绝请求。',
      'Decision/channel/session/repo/time-range filters for policy decision timeline.': '按决策/通道/会话/仓库/时间窗口筛选策略决策时间线。',
      'Session/provider/api key/channel filters for runtime traffic records.': '按会话/提供方/API Key/通道筛选运行时流量记录。',
      'Async drift findings from heuristic + optional local model.': '启发式规则与可选本地模型生成的异步漂移发现。',
      'Filter by status/window from the top toolbar.': '通过顶部工具栏按状态/时间窗口筛选。',
      'Runtime internals + channel gateway controls: proxy/reverse-proxy open/close, pricing, egress, symbol maps, process/reload, SSE analyzer.': '运行时内部状态与通道网关控制：代理/反向代理开关、定价、外连、符号映射、进程/重载、SSE 分析器。',
      'Aggregated cost view by repo and API key. Only traffic that actually traversed indie is counted here.': '按仓库与 API Key 聚合的成本视图。这里只统计真正经过 indie 的流量。',
      'Evidence-driven policy suggestions with validate, test, apply, dismiss, and rollback controls.': '基于证据的策略建议，支持校验、测试、应用、忽略与回滚。',
      'Review evidence, edit draft, validate, test, then apply or dismiss.': '先审查证据，再编辑草稿、校验、测试，最后应用或忽略。',
      'Edit config, save to YAML, and apply hot-reloadable fields instantly.': '编辑配置、保存到 YAML，并即时应用支持热更新的字段。',
      'Gateway Channels': '网关通道',
      'Cost Sessions': '成本会话',
      'Cost API Keys': '成本 API Key',
      'Cost Repos': '成本仓库',
      'Pricing Sync': '定价同步',
      'Egress Trust Store': '外连信任库',
      'Symbol Maps': '符号映射',
      'Process & Reload': '进程与重载',
      'Cluster Support': '集群支持',
      'Cluster Coordination': '集群协调',
      'SSE Analyzer': 'SSE 分析器',
      'By API Key': '按 API Key',
      'By Repo': '按仓库',
      'By Model': '按模型',
      'Suggestions': '建议列表',
      'Draft Editor': '草稿编辑器',
      'Evidence Queue': '证据队列',
      'Review Workflow': '审核工作流',
      'Config Versions': '配置版本',
      'Policy Versions': '策略版本',
      'Dashboard Login': '控制台登录',
      'Input access token to continue.': '请输入访问令牌后继续。',
      'Access token': '访问令牌',
      'Login': '登录',
      'Tool Calls QPS': '工具调用 QPS',
      'Deny Rate (60s)': '拒绝率（60s）',
      'Pending Queue': '待处理队列',
      'MTTA (15m)': '平均审批耗时（15m）',
      'Processed (24h)': '已处理（24h）',
      'Cost Blocked Sessions': '成本阻断会话',
      'Drift Blocked Sessions': '漂移阻断会话',
      'Timestamp': '时间',
      'Request ID': '请求 ID',
      'Session': '会话',
      'Session ID': '会话 ID',
      'Provider': '提供方',
      'Node': '节点',
      'Deployment': '部署',
      'API Key': 'API Key',
      'Action': '动作',
      'Tool': '工具',
      'Channel': '通道',
      'Direction': '方向',
      'Decision': '决策',
      'Mask': '脱敏',
      'Unmask': '解敏',
      'Reason': '原因',
      'Policy': '策略',
      'Created': '创建时间',
      'Updated': '更新时间',
      'Blocked At': '阻断时间',
      'Score': '分数',
      'Status': '状态',
      'Target': '目标',
      'Path': '路径',
      'Request Preview': '请求预览',
      'Response Preview': '响应预览',
      'Model': '模型',
      'Details': '详情',
      'Source': '来源',
      'Summary': '摘要',
      'Changed': '变更项',
      'Applied': '已应用',
      'Restart': '重启',
      'Models': '模型',
      'Nodes': '节点',
      'Repos': '仓库',
      'API Keys': 'API Key',
      'Sessions': '会话',
      'Blocked Sessions': '阻断会话',
      'Input': '输入',
      'Output': '输出',
      'Requests': '请求数',
      'Total USD': '总美元成本',
      'Last Seen': '最后出现',
      'No data': '暂无数据',
      'No data in current window.': '当前时间窗口暂无数据。',
      'No traffic logs matched current filters.': '当前筛选条件下没有命中的流量日志。',
      'No pending approvals. Trigger a shell_exec call to enter APPROVE flow.': '当前没有待审批项。触发一次 shell_exec 调用即可进入 APPROVE 流程。',
      'No semantic alerts yet. Alerts appear after drift threshold is exceeded.': '当前没有语义告警。超过漂移阈值后会显示在这里。',
      'No blocked sessions. Blocked semantic sessions can be unblocked here.': '当前没有阻断会话。被语义阻断的会话可以在这里解封。',
      'No approval history yet.': '当前没有审批历史。',
      'No audit events yet': '当前没有审计事件',
      'Audit timestamp unavailable': '审计时间不可用',
      'Active Sessions': '活跃会话',
      'Active Repos': '活跃仓库',
      'Active API Keys': '活跃 API Key',
      'Active Nodes': '活跃节点',
      'Active Models': '活跃模型',
      'matched': '匹配',
      'showing': '显示',
      'source': '源数据',
      'page': '页码',
      'Page': '页',
      'Runtime Snapshot': '运行快照',
      'Mode': '模式',
      'Fail Strategy': '失败策略',
      'Protocol': '协议',
      'L-IPC': 'L-IPC',
      'L-HTTP': 'L-HTTP',
      'C-HTTPS': 'C-HTTPS',
      'MITM': 'MITM',
      'Host Guard': '主机安全校验',
      'Host Mode': '主机模式',
      'Cost Guard': '成本守卫',
      'Semantic': '语义守卫',
      'Enable': '启用',
      'Disable': '停用',
      'Enabled': '已启用',
      'one item per line': '每行一项',
      'Settings schema unavailable.': '设置 schema 不可用。',
      'live': '热更新',
      'restart': '需重启',
      'Unsaved changes': '有未保存改动',
      'All changes saved': '所有改动已保存',
      'Applied live:': '已热更新：',
      'Need restart:': '需要重启：',
      'Runtime Guard': '核心运行时',
      'Deployment': '部署',
      'Cost Guard': '分析与成本',
      'Semantic Engine': '语义分析',
      'Streaming Analyzer': '流式分析',
      'Protocol & Gateway': '入口与网关',
      'Storage & Console': '存储与控制台',
      'Pricing Feed': '定价源',
      'strict': '严格拦截',
      'observation': '观察模式',
      'manual_approval': '人工审批',
      'single-node': '单机',
      'clustered-active-active': '双活集群',
      'fail_closed': '失败即关闭',
      'fail_open': '失败即放行',
      'auto': '自动',
      'openai_compatible': 'OpenAI 兼容',
      'claude_code': 'Claude Code',
      'enforce': '强制执行',
      'observe_only': '仅观察',
      'tier_a': 'A 级',
      'tier_b': 'B 级',
      'sqlite': 'SQLite',
      'postgres': 'Postgres',
      'memory': '内存',
      'redis': 'Redis',
      'worker-a': 'worker-a',
      'Mode': '运行模式',
      'strict blocks by policy, observation only audits, manual_approval prefers HITL.': 'strict 按策略直接拦截，observation 仅审计不拦截，manual_approval 更偏向人工介入审批。',
      'Deployment Mode': '部署模式',
      'single-node keeps local semantics; clustered-active-active enables cluster runtime contracts.': 'single-node 保持本地单机语义；clustered-active-active 启用集群运行时协同约束。',
      'Node ID': '节点 ID',
      'Stable worker identity; defaults to hostname when empty.': '稳定的工作节点标识；留空时默认使用主机名。',
      'Cluster ID': '集群 ID',
      'Cluster identifier required for clustered-active-active mode.': '启用 clustered-active-active 模式时必须配置的集群标识。',
      'Fail Strategy': '失败策略',
      'fail_closed is safer; fail_open prioritizes availability.': 'fail_closed 更安全；fail_open 更侧重可用性。',
      'Approval Timeout (s)': '审批超时（秒）',
      'How long HITL requests can wait before timeout.': 'HITL 审批请求在超时前允许等待的时长。',
      'Approval Feishu Webhook URL': '审批飞书 Webhook URL',
      'When set, pending HITL approvals trigger Feishu webhook notifications.': '设置后，待处理的 HITL 审批会触发飞书 Webhook 通知。',
      'Webhook Timeout (s)': 'Webhook 超时（秒）',
      'Timeout for approval webhook delivery requests.': '审批 Webhook 投递请求的超时时间。',
      'Policy File': '策略文件',
      'Bootstrap fallback/import source used when no runtime policy document exists.': '当运行时策略文档不存在时使用的引导回退/导入源。',
      'Enable Cost Breaker': '启用成本断路器',
      'Enable per-task cost breaker.': '为每个任务启用成本断路保护。',
      'Task Budget (USD)': '任务预算（USD）',
      'Budget limit per task/session chain.': '单个任务/会话链的预算上限。',
      'Terminate Child On Exceed': '超预算终止子进程',
      'Terminate downstream process when over budget.': '当超过预算时终止下游进程。',
      'Input Cost / 1K': '输入成本 / 1K',
      'Fallback input token rate if pricing feed fails.': '当定价源失败时使用的输入 token 默认费率。',
      'Output Cost / 1K': '输出成本 / 1K',
      'Fallback output token rate if pricing feed fails.': '当定价源失败时使用的输出 token 默认费率。',
      'Enable Semantic Drift': '启用语义漂移检测',
      'Enable async semantic drift detection.': '启用异步语义漂移检测。',
      'Semantic Queue Size': '语义队列大小',
      'Buffered queue size for semantic analyzer jobs.': '语义分析任务的缓冲队列大小。',
      'Semantic Workers': '语义工作线程数',
      'Worker pool size for semantic analyzer processing.': '语义分析处理的工作线程池大小。',
      'Risk Window (s)': '风险窗口（秒）',
      'Sliding window for semantic risk accumulation.': '用于累计语义风险的滑动时间窗口。',
      'Risk Threshold': '风险阈值',
      'Block session when cumulative semantic score exceeds threshold.': '当累计语义风险分数超过阈值时阻断会话。',
      'Risky Burst': '风险突发阈值',
      'Burst count threshold for quick escalation.': '用于快速升级处理的突发次数阈值。',
      'Enable Local SLM/LLM Assist': '启用本地 SLM/LLM 辅助',
      'Use local model endpoint to enrich semantic judgement.': '使用本地模型端点增强语义判断。',
      'SLM Endpoint': 'SLM 端点',
      'Endpoint for semantic LLM scoring.': '用于语义评分的 LLM 服务端点。',
      'SLM Model': 'SLM 模型',
      'Model name passed to local LLM endpoint.': '传递给本地 LLM 端点的模型名称。',
      'SLM API Key': 'SLM API Key',
      'Optional API key used for semantic LLM scoring.': '用于语义 LLM 评分的可选 API Key。',
      'SLM Timeout (ms)': 'SLM 超时（毫秒）',
      'Timeout for semantic model request.': '语义模型请求的超时时间。',
      'LLM Trigger Min Score': 'LLM 触发最低分',
      'Only call LLM when heuristic score reaches this value.': '只有当启发式分数达到该值时才调用 LLM。',
      'LLM Score Weight': 'LLM 分数权重',
      'Weight multiplier for model-provided score.': '模型返回分数的权重倍数。',
      'Enable SSE Analyzer': '启用 SSE 分析器',
      'Analyze streaming responses for risky patterns.': '分析流式响应中的风险模式。',
      'SSE Queue Size': 'SSE 队列大小',
      'Buffered queue size for streaming analyzer jobs.': '流式分析任务的缓冲队列大小。',
      'SSE Workers': 'SSE 工作线程数',
      'Worker pool size for streaming analyzer processing.': '流式分析处理的工作线程池大小。',
      'SSE Threshold Bytes': 'SSE 触发字节阈值',
      'Chunk threshold before analyzer triggers.': '分析器开始处理前需要累计的分片字节阈值。',
      'SSE Max Buffer Bytes': 'SSE 最大缓冲字节数',
      'Upper buffer cap for analyzer.': '分析器允许使用的最大缓冲区上限。',
      'SSE Analyzer Timeout (ms)': 'SSE 分析超时（毫秒）',
      'Timeout for SSE analyzer loop.': 'SSE 分析循环的超时时间。',
      'SSE Fail Strategy': 'SSE 失败策略',
      'Behavior when analyzer fails.': '分析器失败时的处理方式。',
      'Wire Protocol': '线协议',
      'auto supports mixed OpenAI-compatible and Claude Code stdio payloads in one instance.': 'auto 模式支持在同一个实例中同时处理 OpenAI 兼容和 Claude Code 的 stdio 负载。',
      'Enable L-IPC (MCP stdio)': '启用 L-IPC（MCP stdio）',
      'Enable local stdio MCP interception path.': '启用本地 stdio MCP 拦截路径。',
      'L-IPC Fail Strategy': 'L-IPC 失败策略',
      'Fail behavior for MCP stdio decode/eval failures.': 'MCP stdio 解码/评估失败时的处理方式。',
      'Enable L-HTTP': '启用 L-HTTP',
      'Expose HTTP ingress for intercepted tool calls.': '为拦截到的工具调用暴露 HTTP 入口。',
      'L-HTTP Fail Strategy': 'L-HTTP 失败策略',
      'Fail behavior for L-HTTP decode/eval failures.': 'L-HTTP 解码/评估失败时的处理方式。',
      'L-HTTP Listen': 'L-HTTP 监听地址',
      'Bind address for L-HTTP ingress.': 'L-HTTP 入口的监听地址。',
      'L-HTTP Max Body': 'L-HTTP 最大请求体',
      'Maximum HTTP body bytes for ingress parser.': '入口解析器允许的最大 HTTP 请求体字节数。',
      'Enable Single Entry Auto Routing': '启用单入口自动路由',
      'Use L-HTTP as a single-entry reverse gateway with protocol auto classification.': '将 L-HTTP 用作带协议自动识别的单入口反向网关。',
      'Single Entry Max Body': '单入口最大请求体',
      'Maximum request body bytes used for classification/proxy.': '用于分类和代理的最大请求体字节数。',
      'Single Entry OpenAI Upstream': '单入口 OpenAI 上游',
      'Upstream base URL for openai_compatible traffic.': 'openai_compatible 流量使用的上游基础 URL。',
      'Single Entry Claude Upstream': '单入口 Claude 上游',
      'Upstream base URL for claude_code traffic.': 'claude_code 流量使用的上游基础 URL。',
      'Single Entry Default Upstream': '单入口默认上游',
      'Fallback upstream base URL when protocol route is missing.': '当协议路由缺失时使用的默认上游基础 URL。',
      'Single Entry Provider Aliases': '单入口提供方别名',
      'Alias-to-provider mappings applied before upstream routing. Use one alias=provider pair per line.': '在上游路由前应用的别名到提供方映射。每行使用一个 alias=provider。',
      'Single Entry Model Aliases': '单入口模型别名',
      'Model-name aliases mapped to a provider. Use one alias=provider pair per line.': '映射到提供方的模型名称别名。每行使用一个 alias=provider。',
      'Enable C-HTTPS': '启用 C-HTTPS',
      'Expose CONNECT interception gateway.': '暴露 CONNECT 拦截网关。',
      'C-HTTPS Listen': 'C-HTTPS 监听地址',
      'Bind address for C-HTTPS ingress.': 'C-HTTPS 入口的监听地址。',
      'Enable MITM Body Inspection': '启用 MITM 包体检查',
      'Decrypt HTTPS body for policy/DLP evaluation.': '解密 HTTPS 包体以进行策略/DLP 检查。',
      'Skip Upstream TLS Verify': '跳过上游 TLS 校验',
      'Development-only; bypass upstream cert verification.': '仅用于开发环境；跳过上游证书校验。',
      'C-HTTPS Max Body': 'C-HTTPS 最大请求体',
      'Maximum decrypted HTTP body bytes inspected by MITM.': 'MITM 检查时允许解密的最大 HTTP 请求体字节数。',
      'C-HTTPS Allowlist': 'C-HTTPS 允许列表',
      'Allowed destination hosts for outbound CONNECT.': '允许出站 CONNECT 访问的目标主机列表。',
      'C-HTTPS Allowlist YAML': 'C-HTTPS 允许列表 YAML',
      'Optional external allowlist file path.': '可选的外部允许列表文件路径。',
      'MITM CA Cert Path': 'MITM CA 证书路径',
      'Root certificate path used for CONNECT MITM.': 'CONNECT MITM 使用的根证书路径。',
      'MITM CA Key Path': 'MITM CA 私钥路径',
      'Private key path used for CONNECT MITM leaf certs.': 'CONNECT MITM 叶子证书使用的私钥路径。',
      'MITM Leaf TTL (s)': 'MITM 叶子证书 TTL（秒）',
      'Generated leaf certificate TTL.': '生成叶子证书的有效期。',
      'Enable Host Guard': '启用主机防护',
      'Enable host-level local operation interception channel.': '启用主机级本地操作拦截通道。',
      'Host Guard Listen': '主机防护监听地址',
      'Bind address for host guard event ingress.': '主机防护事件入口的监听地址。',
      'Host Guard Mode': '主机防护模式',
      'enforce returns block decisions; observe_only focuses on telemetry.': 'enforce 会返回阻断决策；observe_only 仅关注遥测数据。',
      'Host Guard Tier': '主机防护层级',
      'auto/tier_a/tier_b collector mode selection.': '选择 auto/tier_a/tier_b 采集模式。',
      'Host Guard Probe Backend': '主机防护探测后端',
      'Tier-B backend hint (e.g. auditd/ebpf/noop).': 'Tier-B 后端提示（例如 auditd/ebpf/noop）。',
      'Host Guard Poll Interval (s)': '主机防护轮询间隔（秒）',
      'Polling interval for user-space collector loops.': '用户态采集循环的轮询间隔。',
      'Host Guard Fail Strategy': '主机防护失败策略',
      'Fail behavior for host-guard parse/eval failures.': '主机防护解析/评估失败时的处理方式。',
      'Audit SQLite Path': '审计 SQLite 路径',
      'Local SQLite path for audit ledger.': '用于审计账本的本地 SQLite 路径。',
      'Audit Retention (days)': '审计保留时长（天）',
      'Retention window for audit data.': '审计数据的保留时间窗口。',
      'Audit Max Size (GB)': '审计最大容量（GB）',
      'Storage cap before pruning.': '在开始清理前允许的存储上限。',
      'Audit Async Buffer': '审计异步缓冲区',
      'Buffered channel size for async audit writer.': '异步审计写入器的缓冲通道大小。',
      'Shared State Driver': '共享状态驱动',
      'Choose sqlite for local persistence or postgres for cluster-authoritative shared state.': '选择 sqlite 用于本地持久化，或选择 postgres 作为集群权威共享状态后端。',
      'Shared State SQLite Path': '共享状态 SQLite 路径',
      'Optional dedicated SQLite file for shared-state foundations; falls back to audit.sqlite_path when empty.': '可选的独立 SQLite 文件路径；留空时回退到 audit.sqlite_path。',
      'Shared State Postgres DSN': '共享状态 Postgres DSN',
      'Cluster-authoritative Postgres connection string used when shared-state driver=postgres.': '当共享状态驱动为 postgres 时使用的集群权威 Postgres 连接串。',
      'Coordination Driver': '协调驱动',
      'memory keeps single-node coordination local; redis enables shared cluster fanout and locks.': 'memory 保持单机本地协调；redis 启用集群共享广播和锁。',
      'Coordination Redis URL': '协调 Redis URL',
      'Redis connection string used when coordination driver=redis.': '当协调驱动为 redis 时使用的 Redis 连接串。',
      'Coordination Prefix': '协调前缀',
      'Redis key/pubsub prefix for cluster coordination primitives.': '集群协调原语使用的 Redis key/pubsub 前缀。',
      'Coordination Lock TTL (s)': '协调锁 TTL（秒）',
      'Default TTL for short-lived distributed locks.': '短期分布式锁的默认 TTL。',
      'Dashboard Listen': '控制台监听地址',
      'Dashboard bind address.': '控制台服务监听地址。',
      'Dashboard Token': '控制台令牌',
      'Access token for dashboard login (stored in config).': '用于控制台登录的访问令牌（保存在配置中）。',
      'Auto Generate Token': '自动生成令牌',
      'Generate token automatically when empty.': '留空时自动生成令牌。',
      'No policy suggestions yet. Use GUARD or RELAX from Audit Timeline or Traffic Logs to create one.': '当前没有策略建议。可在 Audit Timeline 或 Traffic Logs 中使用 GUARD 或 RELAX 创建。',
      'No validation report yet.': '当前没有校验报告。',
      'No test report yet.': '当前没有测试报告。',
      'Validation Report': '校验报告',
      'Test Report': '测试报告',
      'ALLOW': '通过',
      'DENY': '拒绝',
      'APPROVE': '待审批',
      'GUARD': '收紧',
      'RELAX': '放宽',
      'UNBLOCK': '解封',
      'config': '配置',
      'policy': '策略',
      'api_keys': 'API Key',
      'repos': '仓库',
      'models': '模型',
      'source_sessions': '源会话',
      'window': '窗口',
      'budget_usd': '预算 USD',
      'total_usd': '总 USD',
      'enabled': '已启用',
      'SAVE': '保存',
      'N/A (not observable)': '不可观测 / N/A',
      'Login success': '登录成功',
      'Please input access token': '请输入访问令牌',
      'Dashboard token required': '需要提供控制台令牌',
      'Session expired. Please login again.': '会话已过期，请重新登录。',
      'Language': '语言',
      'Live data updated': '实时数据已更新',
      'Refresh': '刷新',
      'BLOCKED': '已阻断',
      'Recent config versions': '最近配置版本',
      'Recent approvals': '最近审批记录',
      'L-IPC Control': 'L-IPC 控制',
      'L-HTTP Control': 'L-HTTP 控制',
      'C-HTTPS Control': 'C-HTTPS 控制',
      'MITM Control': 'MITM 控制',
      'Host Guard Control': '主机安全校验控制',
      'channel toggles are applied live when runtime whitelist allows it': '当运行时白名单允许时，通道开关会立即生效。',
      'No session cost records yet': '当前没有会话成本记录。',
      'No repo cost records yet': '当前没有仓库成本记录。',
      'No api key cost records yet': '当前没有 API Key 成本记录。',
      '... showing top 30 sessions by cost': '... 仅显示成本最高的前 30 个会话',
      '... showing top 20 repos by cost': '... 仅显示成本最高的前 20 个仓库',
      '... showing top 30 api keys by cost': '... 仅显示成本最高的前 30 个 API Key',
      'Select a suggestion to edit and validate it.': '请选择一条建议进行编辑和校验。',
      'validate ok': '校验通过',
      'validate pending': '待校验',
      'tests ok': '测试通过',
      'tests pending': '待测试',
      'Evidence': '证据',
      'Request': '请求',
      'Repo': '仓库',
      'Title': '标题',
      'Insert Before Rule': '插入到规则前',
      'Review Note': '审核备注',
      'Dismiss Reason': '忽略原因',
      'required for dismiss': '忽略时必填',
      'Traffic Details': '流量详情',
      'Close': '关闭',
      'Status: pending_review': '状态：待评审',
      'Status: validated': '状态：已校验',
      'Status: tested': '状态：已测试',
      'Status: applied': '状态：已应用',
      'Status: dismissed': '状态：已忽略',
      'pending_review': '待评审',
      'validated': '已校验',
      'tested': '已测试',
      'applied': '已应用',
      'dismissed': '已忽略',
      'exception': '例外',
      'guardrail': '护栏',
      'No policy suggestion selected': '未选择策略建议',
      'Policy suggestion created from evidence': '已根据证据生成策略建议',
      'Dismiss reason is required': '忽略原因不能为空',
      'No settings changes detected': '未检测到设置变更',
      'Discarded local edits': '已放弃本地改动',
      'Restart scheduled. Dashboard will reconnect shortly.': '已安排重启，控制台将很快自动重连。',
      'Auto refresh paused': '自动刷新已暂停',
      'Auto refresh resumed': '自动刷新已恢复'
    };

    function bilingualLabel(v) {
      const s = String(v == null ? '' : v).trim();
      if (!s) return '';
      if (s.includes(' / ')) {
        const parts = s.split(' / ');
        if (parts.length === 2) return bi(parts[0], parts[1]);
      }
      const zh = bilingualText[s];
      if (currentLanguage() === 'zh') return zh || s;
      return s;
    }

    function languageOptionLabel(mode) {
      const labels = currentLanguage() === 'zh'
        ? {auto: '语言：自动', en: '语言：英文', zh: '语言：中文'}
        : {auto: 'Language: Auto', en: 'Language: English', zh: 'Language: Chinese'};
      return labels[mode] || mode;
    }

    function setNodeText(id, value) {
      const node = document.getElementById(id);
      if (node) node.textContent = value;
    }

    function setPlaceholder(id, value) {
      const node = document.getElementById(id);
      if (node) node.setAttribute('placeholder', value);
    }

    function translateSelectOptions(id) {
      const node = document.getElementById(id);
      if (!node) return;
      for (const opt of Array.from(node.options || [])) {
        if (!opt.dataset.i18nBase) opt.dataset.i18nBase = String(opt.text || '');
        opt.text = bilingualLabel(opt.dataset.i18nBase);
      }
    }

    function setPanelHead(panelID, title, hint) {
      const panel = document.getElementById(panelID);
      if (!panel) return;
      const titleNode = panel.querySelector('.panel-head h2');
      if (titleNode) titleNode.textContent = bilingualLabel(title);
      const hintNode = panel.querySelector('.panel-head .hint');
      if (hintNode) hintNode.textContent = bilingualLabel(hint);
    }

    function setSequentialText(selector, values) {
      const nodes = document.querySelectorAll(selector);
      nodes.forEach(function(node, idx) {
        if (idx < values.length) node.textContent = bilingualLabel(values[idx]);
      });
    }

    function translateTableHeaders(selector) {
      for (const node of document.querySelectorAll(selector)) {
        if (!node.dataset.i18nBase) node.dataset.i18nBase = String(node.textContent || '');
        node.textContent = bilingualLabel(node.dataset.i18nBase);
      }
    }

    function applyLanguageControl() {
      const node = document.getElementById('language_switch');
      const modes = ['auto', 'en', 'zh'];
      if (node) {
        node.innerHTML = modes.map(function(mode) {
          const active = (normalizeLanguageMode(state.languageMode) || 'auto') === mode ? ' active' : '';
          return '<button type="button" class="lang-chip' + active + '" data-language-mode="' + esc(mode) + '">' + esc(languageOptionLabel(mode)) + '</button>';
        }).join('');
        node.setAttribute('aria-label', bilingualLabel('Language'));
        node.title = bilingualLabel('Language');
      }
    }

    function bilingualRefreshLabel(seconds) {
      return bi(String(seconds) + 's refresh', '每 ' + String(seconds) + ' 秒刷新');
    }

    function applyBilingualChrome() {
      updateResolvedLanguage();
      document.title = bilingualLabel('indie dashboard');
      const brandTitle = document.querySelector('.brand .title');
      if (brandTitle) brandTitle.textContent = bilingualLabel('indie command center');
      const brandSubtitle = document.querySelector('.brand .subtitle');
      if (brandSubtitle) brandSubtitle.textContent = bilingualLabel('Local-first policy gateway for Agent traffic governance');
      setNodeText('title', bilingualLabel('indie dashboard'));
      setNodeText('subtitle', bilingualLabel('P0 Console / Local Zero-Trust / Extensible UI'));
      setNodeText('btn_rotate', bilingualLabel('Rotate Access Token'));
      setNodeText('btn_restart', bilingualLabel('Restart Service'));
      setNodeText('btn_verify', bilingualLabel('Verify Audit Chain'));
      setNodeText('btn_export', bilingualLabel('Export Audits'));
      setNodeText('btn_export_approvals', bilingualLabel('Export Approval History'));
      setNodeText('btn_refresh', bilingualLabel('Refresh Now'));
      setNodeText('btn_pause', bilingualLabel(state.paused ? 'Resume' : 'Pause'));
      applyLanguageControl();
      setPlaceholder('filter_keyword', bilingualLabel('Search request/tool/reason...'));
      setPlaceholder('audit_session', bilingualLabel('Session contains...'));
      setPlaceholder('audit_api_key', bilingualLabel('API key contains...'));
      setPlaceholder('audit_request', bilingualLabel('Request ID contains...'));
      setPlaceholder('audit_original_target', bilingualLabel('Original target contains...'));
      setPlaceholder('audit_keyword', bilingualLabel('Keyword (tool/reason/method)...'));
      setPlaceholder('traffic_session', bilingualLabel('Session ID contains...'));
      setPlaceholder('traffic_api_key', bilingualLabel('API key contains...'));
      setPlaceholder('traffic_request', bilingualLabel('Request ID contains...'));
      setPlaceholder('traffic_original_target', bilingualLabel('Original target contains...'));
      setPlaceholder('traffic_keyword', bilingualLabel('Keyword: tool/reason/method...'));
      setPlaceholder('cost_api_key', bilingualLabel('API key contains...'));
      setPlaceholder('cost_repo', bilingualLabel('Repo contains...'));
      setPlaceholder('cost_node', bilingualLabel('Node contains...'));
      setPlaceholder('login_username', bi('Username', '用户名'));
      setPlaceholder('login_password', bi('Password', '密码'));
      setPlaceholder('login_token', bilingualLabel('Access token'));
      setNodeText('btn_audit_clear', bilingualLabel('Clear Filters'));
      setNodeText('btn_traffic_clear', bilingualLabel('Clear Filters'));
      setNodeText('btn_cost_clear', bilingualLabel('Clear Filters'));
      setNodeText('btn_audit_prev', bilingualLabel('Prev'));
      setNodeText('btn_audit_next', bilingualLabel('Next'));
      setNodeText('btn_traffic_prev', bilingualLabel('Prev'));
      setNodeText('btn_traffic_next', bilingualLabel('Next'));
      setNodeText('btn_policy_refresh', bilingualLabel('Refresh Now'));
      setNodeText('btn_save_settings', bilingualLabel('Save Settings'));
      setNodeText('btn_discard_settings', bilingualLabel('Discard Edits'));
      setNodeText('policy_toolbar_title', bi('Operator Queue', '操作队列'));
      setNodeText('policy_toolbar_copy', bi('Pick one suggestion and follow the recommended next step.', '选一条建议，然后按推荐下一步处理。'));
      setNodeText('policy_queue_title', bi('Evidence Queue', '证据队列'));
      setNodeText('policy_queue_copy', bi('Suggestions created from traffic and audit evidence.', '这里汇总来自流量与审计证据的建议。'));
      setNodeText('policy_review_title', bi('Review Workflow', '审核工作流'));
      setNodeText('policy_review_copy', bi('Edit the draft, then follow validation, test, and apply in order.', '先编辑草稿，再按校验、测试、应用的顺序执行。'));
      setNodeText('btn_login', bi('Sign In', '登录'));
      setNodeText('btn_login_token', bi('Legacy Token Login', '兼容 Token 登录'));
      setNodeText('login_token_summary', bi('Use legacy access token', '使用兼容访问令牌'));
      const loginTitle = document.querySelector('#login_gate .login-card h3');
      if (loginTitle) loginTitle.textContent = bi('Console Login', '控制台登录');
      const loginHint = document.getElementById('login_hint');
      if (loginHint) loginHint.textContent = bi('Sign in with a local console account. Legacy token mode remains available for compatibility.', '请使用本地控制台账号登录。兼容 Token 模式仍可用于旧流程。');
      setNodeText('traffic_details_title', bilingualLabel('Traffic Details'));
      const modalClose = document.querySelector('[data-close-traffic-details]');
      if (modalClose) modalClose.textContent = bilingualLabel('Close');
      setSequentialText('#traffic_details_modal .policy-field label', ['Request Preview', 'Response Preview', 'Reason']);
      const statusNode = document.getElementById('status');
      if (statusNode && String(statusNode.textContent || '').trim() === 'Initializing dashboard...') {
        statusNode.textContent = bilingualLabel('Initializing dashboard...');
      }
      translateSelectOptions('filter_decision');
      translateSelectOptions('history_status');
      translateSelectOptions('history_window');
      translateSelectOptions('audit_window');
      translateSelectOptions('audit_decision');
      translateSelectOptions('audit_channel');
      translateSelectOptions('audit_protocol');
      translateSelectOptions('audit_provider');
      translateSelectOptions('audit_node');
      translateSelectOptions('audit_deployment_mode');
      translateSelectOptions('audit_repo');
      translateSelectOptions('audit_ingress_mode');
      translateSelectOptions('audit_upstream_profile');
      translateSelectOptions('audit_route_source');
      translateSelectOptions('audit_page_size');
      translateSelectOptions('traffic_window');
      translateSelectOptions('traffic_decision');
      translateSelectOptions('traffic_channel');
      translateSelectOptions('traffic_protocol');
      translateSelectOptions('traffic_provider');
      translateSelectOptions('traffic_model');
      translateSelectOptions('traffic_node');
      translateSelectOptions('traffic_deployment_mode');
      translateSelectOptions('traffic_repo');
      translateSelectOptions('traffic_ingress_mode');
      translateSelectOptions('traffic_upstream_profile');
      translateSelectOptions('traffic_route_source');
      translateSelectOptions('traffic_page_size');
      translateSelectOptions('cost_window');
      translateSelectOptions('cost_deployment_mode');
      translateSelectOptions('cost_ingress_mode');
      translateSelectOptions('policy_status');
      setPanelHead('panel_overview', 'Overview', 'Live metric cards + default tables from schema.');
      setPanelHead('panel_approvals', 'Pending Approvals', 'Approve or deny requests in real time.');
      setPanelHead('panel_audits', 'Audit Timeline', 'Decision/channel/session/repo/time-range filters for policy decision timeline.');
      setPanelHead('panel_traffic', 'Traffic Logs', 'Session/provider/api key/channel filters for runtime traffic records.');
      setPanelHead('panel_semantic', 'Semantic Alerts', 'Async drift findings from heuristic + optional local model.');
      setPanelHead('panel_history', 'Approval History', 'Filter by status/window from the top toolbar.');
      setPanelHead('panel_operations', 'Operations', 'Runtime internals + channel gateway controls: proxy/reverse-proxy open/close, pricing, egress, symbol maps, process/reload, SSE analyzer.');
      setPanelHead('panel_cost', 'Cost Analytics', 'Aggregated cost view by repo and API key. Only traffic that actually traversed indie is counted here.');
      setPanelHead('panel_policy', 'Policy Ops', 'Review evidence, edit draft, validate, test, then apply or dismiss.');
      setPanelHead('panel_upstream', 'Upstream Governance', 'Manage DB-backed api_key + model routing profiles.');
      setPanelHead('panel_access', 'Access Control', 'Manage console accounts, credentials, and ingress admission governance.');
      setPanelHead('panel_settings', 'Settings', 'Edit config, save to YAML, and apply hot-reloadable fields instantly.');
      setSequentialText('#panel_operations .ops-card h3', [
        'Gateway Channels', 'Cost Sessions', 'Cost API Keys', 'Cost Repos', 'Pricing Sync',
        'Egress Trust Store', 'Symbol Maps', 'Process & Reload', 'Cluster Support', 'Cluster Coordination', 'SSE Analyzer'
      ]);
      setSequentialText('#panel_cost .table-title', ['By API Key', 'By Repo', 'By Model']);
      translateTableHeaders('#panel_traffic thead th');
      translateTableHeaders('#panel_cost thead th');
      translateTableHeaders('#panel_policy thead th');
      renderAccessPanel();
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
      const req = Object.assign({cache: 'no-store'}, opts || {});
      const res = await fetch(url, req);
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

    async function fetchOptionalJSON(url, opts) {
      if (!url) return null;
      try {
        return await fetchJSON(url, opts);
      } catch (err) {
        const status = Number(err && err.status);
        if (status === 404 || status === 501) {
          return {unavailable: true, error: err.message || 'not available'};
        }
        throw err;
      }
    }

    function buildURLWithQuery(base, query) {
      const params = new URLSearchParams(query || {});
      const raw = params.toString();
      if (!raw) return base;
      return base + (String(base).includes('?') ? '&' : '?') + raw;
    }

    function bilingualRuntimeMessage(msg) {
      const s = String(msg == null ? '' : msg).trim();
      if (!s) return '';
      const direct = bilingualText[s];
      if (direct) return bi(s, direct);
      const prefixRules = [
        ['Login failed: ', '登录失败：'],
        ['Toggle failed for ', '开关切换失败：'],
        ['Policy suggestion create failed: ', '创建策略建议失败：'],
        ['Policy action failed: ', '策略操作失败：'],
        ['Rollback failed: ', '回滚失败：'],
        ['Settings validation failed: ', '设置校验失败：'],
        ['Settings save failed: ', '设置保存失败：'],
        ['Approval failed: ', '审批失败：'],
        ['Rotate token failed: ', '轮换令牌失败：'],
        ['Restart failed: ', '重启失败：'],
        ['Chain verify failed: ', '审计链校验失败：'],
        ['Semantic session unblocked: ', '语义会话已解封：'],
        ['Refresh failed: ', '刷新失败：'],
        ['Schema load failed: ', '加载 schema 失败：'],
        ['Token rotated: ', '访问令牌已轮换：'],
        ['Audit chain broken at id=', '审计链在以下 ID 处断裂：'],
        ['Audit chain verified: checked=', '审计链校验通过：checked='],
        ['Auto refresh set to ', '自动刷新已设置为 ']
      ];
      for (const rule of prefixRules) {
        if (s.startsWith(rule[0])) return bi(s, rule[1] + s.slice(rule[0].length));
      }
      if (s.startsWith('Policy action ') && s.endsWith(' completed')) {
        const action = s.slice('Policy action '.length, -' completed'.length);
        return bi(s, '策略操作 ' + action + ' 已完成');
      }
      if (s.startsWith('Rollback applied for version ')) {
        const version = s.slice('Rollback applied for version '.length);
        return bi(s, '已对版本 ' + version + ' 执行回滚');
      }
      if (s.startsWith('Approval ') && s.endsWith(' applied')) {
        const decision = s.slice('Approval '.length, -' applied'.length);
        return bi(s, '审批动作 ' + decision + ' 已执行');
      }
      if (s.startsWith('Settings saved. Live=')) {
        const rest = s.slice('Settings saved. '.length);
        return bi(s, '设置已保存。' + rest.replace(', restart=', '，restart='));
      }
      return bilingualLabel(s);
    }

    function renderStatus(msg, level) {
      state.lastStatusMessage = String(msg == null ? '' : msg);
      state.lastStatusLevel = String(level == null ? '' : level);
      const el = document.getElementById('status');
      const cls = (level === 'warn' || level === 'error') ? 'warn' : 'ok';
      const time = new Date().toLocaleTimeString();
      el.innerHTML = '<span class="' + cls + '">[' + time + '] ' + esc(bilingualRuntimeMessage(msg)) + '</span>';
    }

    function showLogin(message) {
      state.authRequired = true;
      state.loginMessage = String(message || '');
      const gate = document.getElementById('login_gate');
      if (gate) gate.style.display = 'flex';
      const msg = document.getElementById('login_message');
      if (msg) msg.textContent = bilingualRuntimeMessage(message || '');
      const input = document.getElementById('login_username');
      if (input) input.focus();
    }

    function hideLogin() {
      state.authRequired = false;
      state.loginMessage = '';
      const gate = document.getElementById('login_gate');
      if (gate) gate.style.display = 'none';
      const msg = document.getElementById('login_message');
      if (msg) msg.textContent = '';
      ['login_username', 'login_password', 'login_token'].forEach(function(id) {
        const input = document.getElementById(id);
        if (input) input.value = '';
      });
    }

    async function submitAccountLogin() {
      const username = String((document.getElementById('login_username').value || '')).trim();
      const password = String((document.getElementById('login_password').value || '')).trim();
      if (!username || !password) {
        showLogin('Please input username and password');
        return;
      }
      try {
        await fetchJSON('/api/auth/login', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({username: username, password: password})
        });
        hideLogin();
        renderStatus(bi('Login success.', '登录成功。'));
        await boot();
      } catch (err) {
        showLogin('Login failed: ' + (err && err.message ? err.message : err));
      }
    }

    async function submitTokenLogin() {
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
        renderStatus(bi('Legacy token login success.', '兼容 Token 登录成功。'));
        await boot();
      } catch (err) {
        showLogin('Login failed: ' + (err && err.message ? err.message : err));
      }
    }

    function bindLoginControls() {
      if (state.loginControlsBound) return;
      state.loginControlsBound = true;
      const btn = document.getElementById('btn_login');
      if (btn) btn.onclick = submitAccountLogin;
      const tokenBtn = document.getElementById('btn_login_token');
      if (tokenBtn) tokenBtn.onclick = submitTokenLogin;
      const username = document.getElementById('login_username');
      if (username) {
        username.onkeydown = function(e) {
          if (e.key === 'Enter') submitAccountLogin();
        };
      }
      const password = document.getElementById('login_password');
      if (password) {
        password.onkeydown = function(e) {
          if (e.key === 'Enter') submitAccountLogin();
        };
      }
      const token = document.getElementById('login_token');
      if (token) {
        token.onkeydown = function(e) {
          if (e.key === 'Enter') submitTokenLogin();
        };
      }
    }

    function buildCards(cards) {
      const root = document.getElementById('cards');
      root.innerHTML = (cards || []).map(function(card) {
        return '<article class="card">' +
          '<div class="k">' + esc(bilingualLabel(card.label)) + '</div>' +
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
      if (tableID === 'semantic' || tableID === 'semantic_blocked') return 'panel_semantic_tables';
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
          return '<th>' + esc(bilingualLabel(col.label)) + '</th>';
        }).join('');
        const section = document.createElement('section');
        section.className = 'table-section';
        section.innerHTML =
          '<h3 class="table-title">' + esc(bilingualLabel(table.title)) + '</h3>' +
          '<div class="table-wrap"><table>' +
          '<thead><tr>' + head + '</tr></thead>' +
          '<tbody id="tbody_' + esc(table.id) + '"></tbody>' +
          '</table></div>';
        target.appendChild(section);
      }
    }

    function availablePanelIDs() {
      if (authIsAdmin()) {
        return ['overview', 'operations', 'cost', 'approvals', 'audits', 'traffic', 'access', 'semantic', 'history', 'policy', 'upstream', 'settings'];
      }
      return ['overview', 'cost', 'audits', 'traffic', 'access'];
    }

    function buildMenu() {
      const root = document.getElementById('menu_nav');
      const all = {
        overview: bilingualLabel('Overview'),
        operations: bilingualLabel('Operations'),
        cost: bilingualLabel('Cost Analytics'),
        approvals: bilingualLabel('Pending Approvals'),
        audits: bilingualLabel('Audit Timeline'),
        traffic: bilingualLabel('Traffic Logs'),
        access: bilingualLabel('Access Control'),
        semantic: bilingualLabel('Semantic Alerts'),
        history: bilingualLabel('Approval History'),
        policy: bilingualLabel('Policy Ops'),
        upstream: bilingualLabel('Upstream Governance'),
        settings: bilingualLabel('Settings')
      };
      const items = availablePanelIDs().map(function(id) {
        return {id: id, label: all[id] || id};
      });
      root.innerHTML = items.map(function(item) {
        const cls = item.id === state.activePanel ? 'active' : '';
        return '<button data-panel="' + esc(item.id) + '" class="' + cls + '">' + esc(item.label) + '</button>';
      }).join('');
    }

    function showPanel(panelID) {
      const panels = availablePanelIDs();
      const nextPanel = panels.includes(panelID) ? panelID : (panels[0] || 'overview');
      state.activePanel = nextPanel;
      for (const el of document.querySelectorAll('.panel')) {
        el.classList.toggle('active', el.id === 'panel_' + nextPanel);
      }
      for (const btn of document.querySelectorAll('.menu button[data-panel]')) {
        btn.classList.toggle('active', btn.getAttribute('data-panel') === nextPanel);
      }
      if (nextPanel === 'access') {
        refreshAccessControlData(false);
      }
    }

    function setNodeVisible(id, visible) {
      const node = document.getElementById(id);
      if (node) node.style.display = visible ? '' : 'none';
    }

    function authUser() {
      return state.auth && state.auth.user ? state.auth.user : null;
    }

    function authRole() {
      const payload = state.auth || {};
      return String(payload.role || (payload.user && payload.user.role) || '').trim().toLowerCase();
    }

    function authMode() {
      const payload = state.auth || {};
      return String(payload.mode || '').trim().toLowerCase();
    }

    function authIsAdmin() {
      return authRole() === 'admin';
    }

    function authIsLegacyToken() {
      return !!(state.auth && state.auth.legacy_token);
    }

    function applyRoleChrome() {
      const admin = authIsAdmin();
      buildMenu();
      if (!availablePanelIDs().includes(state.activePanel)) {
        state.activePanel = admin ? 'overview' : 'access';
      }
      showPanel(state.activePanel || (admin ? 'overview' : 'access'));
      setNodeVisible('btn_rotate', admin);
      setNodeVisible('btn_restart', admin);
      setNodeVisible('btn_export_approvals', admin);
      setNodeVisible('history_status', admin);
      setNodeVisible('history_window', admin);
    }

    function applyAuditStateToControls() {
      const map = {
        audit_window: state.auditWindow,
        audit_decision: state.auditDecision,
        audit_channel: state.auditChannel,
        audit_protocol: state.auditProtocol,
        audit_provider: state.auditProvider,
        audit_node: state.auditNode,
        audit_deployment_mode: state.auditDeploymentMode,
        audit_repo: state.auditRepo,
        audit_ingress_mode: state.auditIngressMode,
        audit_upstream_profile: state.auditUpstreamProfile,
        audit_route_source: state.auditRouteSource,
        audit_original_target: state.auditOriginalTarget,
        audit_session: state.auditSession,
        audit_api_key: state.auditAPIKey,
        audit_request: state.auditRequest,
        audit_keyword: state.auditKeyword,
      };
      for (const key of Object.keys(map)) {
        const node = document.getElementById(key);
        if (!node) continue;
        node.value = String(map[key] || '');
      }
    }

    function syncAuditStateFromControls() {
      const pick = function(id, fallback) {
        const node = document.getElementById(id);
        if (!node) return fallback;
        return String(node.value == null ? '' : node.value);
      };
      state.auditWindow = pick('audit_window', '24h') || '24h';
      state.auditDecision = pick('audit_decision', 'ALL') || 'ALL';
      state.auditChannel = pick('audit_channel', 'ALL') || 'ALL';
      state.auditProtocol = pick('audit_protocol', 'ALL') || 'ALL';
      state.auditProvider = pick('audit_provider', 'ALL') || 'ALL';
      state.auditNode = pick('audit_node', 'ALL') || 'ALL';
      state.auditDeploymentMode = pick('audit_deployment_mode', 'ALL') || 'ALL';
      state.auditRepo = pick('audit_repo', 'ALL') || 'ALL';
      state.auditIngressMode = pick('audit_ingress_mode', 'ALL') || 'ALL';
      state.auditUpstreamProfile = pick('audit_upstream_profile', 'ALL') || 'ALL';
      state.auditRouteSource = pick('audit_route_source', 'ALL') || 'ALL';
      state.auditOriginalTarget = pick('audit_original_target', '');
      state.auditSession = pick('audit_session', '');
      state.auditAPIKey = pick('audit_api_key', '');
      state.auditRequest = pick('audit_request', '');
      state.auditKeyword = pick('audit_keyword', '');
    }

    function resetAuditFilters() {
      state.auditWindow = '24h';
      state.auditDecision = 'ALL';
      state.auditChannel = 'ALL';
      state.auditProtocol = 'ALL';
      state.auditProvider = 'ALL';
      state.auditNode = 'ALL';
      state.auditDeploymentMode = 'ALL';
      state.auditRepo = 'ALL';
      state.auditIngressMode = 'ALL';
      state.auditUpstreamProfile = 'ALL';
      state.auditRouteSource = 'ALL';
      state.auditOriginalTarget = '';
      state.auditSession = '';
      state.auditAPIKey = '';
      state.auditRequest = '';
      state.auditKeyword = '';
      state.auditPage = 1;
      applyAuditStateToControls();
      renderTables();
    }

    function filterAudits(items) {
      const now = Date.now();
      const windowMS = trafficWindowMillis(state.auditWindow);
      const decision = String(state.auditDecision || 'ALL').toUpperCase();
      const channel = String(state.auditChannel || 'ALL').toLowerCase();
      const protocol = String(state.auditProtocol || 'ALL').toLowerCase();
      const provider = String(state.auditProvider || 'ALL').toLowerCase();
      const node = String(state.auditNode || 'ALL').toLowerCase();
      const deploymentMode = String(state.auditDeploymentMode || 'ALL').toLowerCase();
      const repo = String(state.auditRepo || 'ALL').toLowerCase();
      const ingressMode = String(state.auditIngressMode || 'ALL').toLowerCase();
      const upstreamProfile = String(state.auditUpstreamProfile || 'ALL').toLowerCase();
      const routeSource = String(state.auditRouteSource || 'ALL').toLowerCase();
      const originalTargetNeedle = String(state.auditOriginalTarget || '').trim().toLowerCase();
      const sessionNeedle = String(state.auditSession || '').trim().toLowerCase();
      const apiKeyNeedle = String(state.auditAPIKey || '').trim().toLowerCase();
      const requestNeedle = String(state.auditRequest || '').trim().toLowerCase();
      const keyword = String(state.auditKeyword || '').trim().toLowerCase();
      return (items || []).filter(function(item) {
        const tsRaw = String(item && item.timestamp ? item.timestamp : '').trim();
        if (windowMS > 0) {
          const ts = new Date(tsRaw);
          if (Number.isNaN(ts.getTime())) return false;
          if ((now - ts.getTime()) > windowMS) return false;
        }
        const itemDecision = String(item && item.decision ? item.decision : '').toUpperCase();
        if (decision !== 'ALL' && itemDecision !== decision) return false;
        const itemChannel = String(item && item.channel ? item.channel : '').toLowerCase();
        if (channel !== 'all' && itemChannel !== channel) return false;
        const itemProtocol = inferAuditProtocol(item).toLowerCase();
        if (protocol !== 'all' && itemProtocol !== protocol) return false;
        const itemProvider = inferAuditProvider(item).toLowerCase();
        if (provider !== 'all' && itemProvider !== provider) return false;
        const itemNode = auditNodeID(item).toLowerCase();
        if (node !== 'all' && itemNode !== node) return false;
        const itemDeploymentMode = auditDeploymentMode(item).toLowerCase();
        if (deploymentMode !== 'all' && itemDeploymentMode !== deploymentMode) return false;
        const itemRepo = auditRepo(item).toLowerCase();
        if (repo !== 'all' && itemRepo !== repo) return false;
        const itemIngressMode = auditIngressMode(item).toLowerCase();
        if (ingressMode !== 'all' && itemIngressMode !== ingressMode) return false;
        const itemUpstreamProfile = auditUpstreamProfile(item).toLowerCase();
        if (upstreamProfile !== 'all' && itemUpstreamProfile !== upstreamProfile) return false;
        const itemRouteSource = auditRouteSource(item).toLowerCase();
        if (routeSource !== 'all' && itemRouteSource !== routeSource) return false;
        const itemOriginalTarget = auditOriginalTarget(item).toLowerCase();
        if (originalTargetNeedle && !itemOriginalTarget.includes(originalTargetNeedle)) return false;
        const itemSession = String(item && item.session_id ? item.session_id : '').toLowerCase();
        if (sessionNeedle && !itemSession.includes(sessionNeedle)) return false;
        const itemAPIKey = apiKeyLabel(item && item.api_key).toLowerCase();
        if (apiKeyNeedle && !itemAPIKey.includes(apiKeyNeedle)) return false;
        const itemReq = String(item && item.request_id ? item.request_id : '').toLowerCase();
        if (requestNeedle && !itemReq.includes(requestNeedle)) return false;
        if (keyword) {
          const fields = [
            itemReq,
            itemSession,
            String(item && item.tool_name ? item.tool_name : '').toLowerCase(),
            String(item && item.action ? item.action : '').toLowerCase(),
            String(item && item.reason ? item.reason : '').toLowerCase(),
            String(item && item.method ? item.method : '').toLowerCase(),
            itemProtocol,
            itemProvider,
            itemNode,
            itemDeploymentMode,
            itemRepo,
            itemIngressMode,
            itemUpstreamProfile,
            itemRouteSource,
            itemOriginalTarget,
            itemChannel,
            itemAPIKey,
          ];
          if (!fields.some(function(x) { return x.includes(keyword); })) return false;
        }
        return true;
      });
    }

    function paginateItems(items, page, pageSize) {
      const total = Array.isArray(items) ? items.length : 0;
      if (total === 0) {
        return {total: 0, page: 1, pageSize: pageSize, pages: 1, items: []};
      }
      const size = Math.max(1, Number(pageSize) || 1);
      const pages = Math.max(1, Math.ceil(total / size));
      const cur = Math.min(Math.max(1, Number(page) || 1), pages);
      const start = (cur - 1) * size;
      const end = Math.min(total, start + size);
      return {
        total: total,
        page: cur,
        pageSize: size,
        pages: pages,
        items: items.slice(start, end)
      };
    }

    function trafficWindowMillis(windowKey) {
      const key = String(windowKey || 'all').toLowerCase();
      if (key === '5m') return 5 * 60 * 1000;
      if (key === '15m') return 15 * 60 * 1000;
      if (key === '1h') return 60 * 60 * 1000;
      if (key === '24h') return 24 * 60 * 60 * 1000;
      if (key === '7d') return 7 * 24 * 60 * 60 * 1000;
      return 0;
    }

    function costWindowMillis(windowKey) {
      return trafficWindowMillis(windowKey);
    }

    function apiKeyLabel(value) {
      const raw = String(value == null ? '' : value).trim();
      return raw === '' ? bilingualLabel('N/A (not observable)') : raw;
    }

    function auditRepo(item) {
      const topLevelRepo = String(item && item.repo ? item.repo : '').trim();
      if (topLevelRepo) return topLevelRepo;
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const repoPath = String(identity.repo_path || identity.repo_root || '').trim();
      if (repoPath) return repoPath;
      const repoRemote = String(identity.repo_remote || '').trim();
      if (repoRemote) return repoRemote;
      const subject = String(item && item.subject ? item.subject : '').trim();
      if (subject && (subject.startsWith('/') || subject.includes('://') || subject.includes('.git'))) {
        return subject;
      }
      return '';
    }


    function auditNodeID(item) {
      const direct = String(item && item.node_id ? item.node_id : '').trim();
      if (direct) return direct;
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      return String(identity.node_id || '').trim();
    }

    function auditDeploymentMode(item) {
      const direct = String(item && item.deployment_mode ? item.deployment_mode : '').trim();
      if (direct) return direct;
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      return String(identity.deployment_mode || '').trim();
    }

    function auditIngressMode(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const direct = String(identity.ingress_mode || '').trim().toLowerCase();
      if (direct) return direct;
      const channel = String(item && item.channel ? item.channel : '').trim().toLowerCase();
      const method = String(item && item.method ? item.method : '').trim().toLowerCase();
      if (method.startsWith('single_entry/') || channel === 'l-http') return 'base_url';
      if (method === 'https/connect' || method === 'http/connect' || method === 'https/mitm_request' || channel === 'c-https') return 'explicit_proxy';
      return '';
    }

    function auditRouteSource(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      return String(identity.route_source || '').trim();
    }

    function auditUpstreamProfile(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      return String(identity.upstream_profile_id || '').trim();
    }

    function auditOriginalTarget(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const direct = String(identity.original_target || '').trim();
      if (direct) return direct;
      const host = String(identity.original_target_host || '').trim();
      const port = String(identity.original_target_port || '').trim();
      const path = String(identity.original_target_path || '').trim();
      const query = String(identity.original_target_query || '').trim();
      if (host || port || path || query) {
        const authority = host && port ? (host + ':' + port) : (host || port);
        return authority + path + (query ? ('?' + query) : '');
      }
      const connectTarget = String(identity.connect_target || '').trim();
      if (connectTarget && auditIngressMode(item) !== 'base_url') return connectTarget;
      return '';
    }

    function nodeDisplayLabel(nodeID, deploymentMode) {
      const node = String(nodeID == null ? '' : nodeID).trim() || '-';
      const mode = String(deploymentMode == null ? '' : deploymentMode).trim();
      return mode ? (node + ' · ' + mode) : node;
    }

    function costNodeBreakdowns(item) {
      const list = Array.isArray(item && item.node_breakdown) ? item.node_breakdown.filter(Boolean) : [];
      if (list.length) return list;
      const nodeID = auditNodeID(item);
      const deploymentMode = auditDeploymentMode(item);
      if (!nodeID && !deploymentMode) return [];
      return [{
        node_id: nodeID,
        deployment_mode: deploymentMode,
        requests: Number(item && item.requests || 0),
        total_usd: Number(item && item.total_usd || 0),
        last_seen: String(item && item.last_seen || '')
      }];
    }

    function costSessionSlices(sessions) {
      const source = Array.isArray(sessions) ? sessions : [];
      const out = [];
      source.forEach(function(item) {
        if (!item || typeof item !== 'object') return;
        const breakdown = Array.isArray(item.repo_breakdown) ? item.repo_breakdown.filter(Boolean) : [];
        if (!breakdown.length) {
          out.push(item);
          return;
        }
        breakdown.forEach(function(repoItem) {
          const slice = Object.assign({}, item);
          slice.repo_path = String(repoItem && repoItem.repo_path || item.repo_path || '').trim();
          slice.input_tokens = Number(repoItem && repoItem.input_tokens || 0);
          slice.output_tokens = Number(repoItem && repoItem.output_tokens || 0);
          slice.requests = Number(repoItem && repoItem.requests || 0);
          slice.estimated_requests = Number(repoItem && repoItem.estimated_requests || 0);
          slice.total_usd = Number(repoItem && repoItem.total_usd || 0);
          slice.last_seen = String(repoItem && repoItem.last_seen || item.last_seen || '');
          slice.node_breakdown = Array.isArray(repoItem && repoItem.node_breakdown) ? repoItem.node_breakdown.filter(Boolean) : [];
          out.push(slice);
        });
      });
      return out;
    }

    function summarizeNodeBreakdowns(item, limit) {
      const nodes = costNodeBreakdowns(item);
      if (!nodes.length) return '-';
      const counts = new Map();
      nodes.forEach(function(node) {
        bumpCountMap(counts, nodeDisplayLabel(node.node_id, node.deployment_mode), Number(node.requests || 0) || 1);
      });
      return summarizeCountMap(counts, limit || 3);
    }

    function syncCostStateFromControls() {
      const pick = function(id, fallback) {
        const node = document.getElementById(id);
        if (!node) return fallback;
        return String(node.value == null ? '' : node.value);
      };
      state.costWindow = pick('cost_window', '24h') || '24h';
      state.costAPIKey = pick('cost_api_key', '');
      state.costRepo = pick('cost_repo', '');
      state.costNode = pick('cost_node', '');
      state.costDeploymentMode = pick('cost_deployment_mode', 'ALL') || 'ALL';
      state.costIngressMode = pick('cost_ingress_mode', 'ALL') || 'ALL';
    }

    function applyCostStateToControls() {
      const map = {
        cost_window: state.costWindow,
        cost_api_key: state.costAPIKey,
        cost_repo: state.costRepo,
        cost_node: state.costNode,
        cost_deployment_mode: state.costDeploymentMode,
        cost_ingress_mode: state.costIngressMode,
      };
      for (const key of Object.keys(map)) {
        const node = document.getElementById(key);
        if (!node) continue;
        node.value = String(map[key] || '');
      }
    }

    function resetCostFilters() {
      state.costWindow = '24h';
      state.costAPIKey = '';
      state.costRepo = '';
      state.costNode = '';
      state.costDeploymentMode = 'ALL';
      state.costIngressMode = 'ALL';
      applyCostStateToControls();
      renderCostAnalytics();
    }

    function auditTarget(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const connectTarget = String(identity.connect_target || '').trim();
      if (connectTarget) return connectTarget;
      const host = String(identity.target_host || identity.connect_host || '').trim();
      const path = String(identity.target_path || '').trim();
      const query = String(identity.target_query || '').trim();
      if (host || path) {
        const pathPart = path ? path : '';
        const queryPart = query ? ('?' + query) : '';
        return host + pathPart + queryPart;
      }
      const reason = String(item && item.reason ? item.reason : '').trim();
      if (reason.startsWith('C_HTTPS_UNKNOWN_EGRESS:')) {
        const parts = reason.split(':');
        if (parts.length >= 3) {
          const maybeHost = String(parts[parts.length - 1] || '').trim();
          if (maybeHost && maybeHost.includes('.')) return maybeHost;
        }
      }
      return '';
    }

    function auditPath(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const path = String(identity.target_path || '').trim();
      const query = String(identity.target_query || '').trim();
      if (path) {
        return path + (query ? ('?' + query) : '');
      }
      const method = String(item && item.method ? item.method : '').toLowerCase();
      if (method.includes('https/connect') || method.includes('http/connect')) {
        return '(CONNECT no path)';
      }
      return '-';
    }

    function auditRequestPreview(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      return String(identity.request_preview || '').trim();
    }

    function auditResponsePreview(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      return String(identity.response_preview || '').trim();
    }

    function auditModel(item) {
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const model = String(identity.model || item && item.model || '').trim();
      return model || '';
    }
    function auditProtocolHint(item) {
      const direct = String(item && item.protocol ? item.protocol : '').trim().toLowerCase();
      if (direct && direct !== 'other') return direct;
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const hinted = String(identity.protocol || '').trim().toLowerCase();
      if (hinted && hinted !== 'other') return hinted;
      const channel = String(item && item.channel ? item.channel : '').trim().toLowerCase();
      if (channel === 'host_guard') return 'host_guard';
      if (channel === 'l-http' || channel === 'c-https') return 'openai_compatible';
      if (channel.includes('https') || channel.includes('http')) return 'openai_compatible';
      const method = String(item && item.method ? item.method : '').trim().toLowerCase();
      if (method.includes('claude')) return 'claude_code';
      if (method === 'tools/call' || method === 'call_tool' || method === 'tool.call') return 'openai_compatible';
      if (method.startsWith('https/') || method.startsWith('http/') || method.startsWith('https_') || method.startsWith('http_')) return 'openai_compatible';
      return '';
    }

    function inferAuditProtocol(item) {
      const hintedProtocol = auditProtocolHint(item);
      if (hintedProtocol) return hintedProtocol;
      const provider = auditProviderHint(item);
      if (provider === 'claude' || provider === 'anthropic') return 'claude_code';
      if (provider) return 'openai_compatible';
      return 'other';
    }

    function inferProviderFromAPIKey(raw) {
      const key = String(raw == null ? '' : raw).trim().toLowerCase();
      if (key.startsWith('sk-ant-')) return 'claude';
      if (key.startsWith('sk-')) return 'openai';
      return '';
    }

    function inferProviderFromHost(host) {
      host = String(host == null ? '' : host).trim().toLowerCase();
      host = host.replace(/^\*\./, '').replace(/\.$/, '');
      if (!host) return '';
      if (host.includes('anthropic.com')) return 'claude';
      if (host.includes('openai.com') || host.includes('openai.azure.com')) return 'openai';
      if (host.includes('openrouter.ai')) return 'openrouter';
      if (host.includes('deepseek.com')) return 'deepseek';
      if (host.includes('x.ai') || host.includes('grok')) return 'xai';
      if (host.includes('gemini') || host.includes('googleapis.com')) return 'google';
      return '';
    }

    function inferProviderFromReason(reason) {
      const text = String(reason == null ? '' : reason).trim();
      if (!text) return '';
      const parts = text.split(':');
      if (!parts.length) return '';
      let host = String(parts[parts.length - 1] || '').trim();
      if (!host) return '';
      if (host.includes(':')) {
        const match = host.match(/^(.+):(\d+)$/);
        if (match) {
          host = match[1];
        } else {
          const idx = host.lastIndexOf(':');
          if (idx > 0) host = host.slice(0, idx);
        }
      }
      if (host.includes(' ') || !host.includes('.')) return '';
      return inferProviderFromHost(host);
    }

    function auditProviderHint(item) {
      const direct = String(item && item.provider ? item.provider : '').trim().toLowerCase();
      if (direct) return direct;
      const identity = (item && item.identity && typeof item.identity === 'object') ? item.identity : {};
      const hinted = String(identity.provider || '').trim().toLowerCase();
      if (hinted) return hinted;
      const keyProvider = inferProviderFromAPIKey(item && item.api_key);
      if (keyProvider) return keyProvider;
      const protocol = auditProtocolHint(item);
      if (protocol === 'claude_code') return 'claude';
      if (protocol === 'openai_compatible') return 'openai';
      const reasonProvider = inferProviderFromReason(item && item.reason);
      if (reasonProvider) return reasonProvider;
      const method = String(item && item.method ? item.method : '').trim().toLowerCase();
      if (method.includes('claude')) return 'claude';
      if (method.includes('openai') || method.includes('responses')) return 'openai';
      return '';
    }

    function inferAuditProvider(item) {
      const hintedProvider = auditProviderHint(item);
      if (hintedProvider) return hintedProvider;
      const protocol = auditProtocolHint(item);
      if (protocol === 'claude_code') return 'claude';
      if (protocol === 'openai_compatible') return 'openai';
      return '';
    }


    function uniqueTrafficValues(items, key) {
      const set = new Set();
      for (const item of (items || [])) {
        const value = String(item && item[key] ? item[key] : '').trim();
        if (value) set.add(value);
      }
      return Array.from(set).sort(function(a, b) { return a.localeCompare(b); });
    }

    function uniqueTrafficRepoValues(items) {
      const set = new Set();
      for (const item of (items || [])) {
        const value = auditRepo(item);
        if (value) set.add(value);
      }
      return Array.from(set).sort(function(a, b) { return a.localeCompare(b); });
    }

    function refreshTrafficFilterOptions(items) {
      const update = function(id, label, values, selected) {
        const node = document.getElementById(id);
        if (!node) return;
        const known = ['ALL'].concat(values || []);
        node.innerHTML = known.map(function(v) {
          return '<option value="' + esc(v) + '">' + esc(bilingualLabel(v === 'ALL' ? label : v)) + '</option>';
        }).join('');
        node.value = known.includes(selected) ? selected : 'ALL';
      };
      update('traffic_channel', 'Channel: ALL', uniqueTrafficValues(items, 'channel'), state.trafficChannel);
      update('traffic_protocol', 'Protocol: ALL', uniqueTrafficValues(items.map(function(it) { return {protocol: inferAuditProtocol(it)}; }), 'protocol'), state.trafficProtocol);
      update('traffic_provider', 'Provider: ALL', uniqueTrafficValues(items.map(function(it) { return {provider: inferAuditProvider(it)}; }), 'provider'), state.trafficProvider);
      update('traffic_model', 'Model: ALL', uniqueTrafficValues(items.map(function(it) { return {model: auditModel(it)}; }), 'model'), state.trafficModel);
      update('traffic_node', 'Node: ALL', uniqueTrafficValues(items.map(function(it) { return {node_id: auditNodeID(it)}; }), 'node_id'), state.trafficNode);
      update('traffic_deployment_mode', 'Deployment: ALL', uniqueTrafficValues(items.map(function(it) { return {deployment_mode: auditDeploymentMode(it)}; }), 'deployment_mode'), state.trafficDeploymentMode);
      update('traffic_repo', 'Repo: ALL', uniqueTrafficRepoValues(items), state.trafficRepo);
      update('traffic_ingress_mode', 'Ingress: ALL', uniqueTrafficValues(items.map(function(it) { return {ingress_mode: auditIngressMode(it)}; }), 'ingress_mode'), state.trafficIngressMode);
      update('traffic_upstream_profile', 'Upstream: ALL', uniqueTrafficValues(items.map(function(it) { return {upstream_profile_id: auditUpstreamProfile(it)}; }), 'upstream_profile_id'), state.trafficUpstreamProfile);
      update('traffic_route_source', 'Route: ALL', uniqueTrafficValues(items.map(function(it) { return {route_source: auditRouteSource(it)}; }), 'route_source'), state.trafficRouteSource);
    }

    function refreshAuditFilterOptions(items) {
      const update = function(id, label, values, selected) {
        const node = document.getElementById(id);
        if (!node) return;
        const known = ['ALL'].concat(values || []);
        node.innerHTML = known.map(function(v) {
          return '<option value="' + esc(v) + '">' + esc(bilingualLabel(v === 'ALL' ? label : v)) + '</option>';
        }).join('');
        node.value = known.includes(selected) ? selected : 'ALL';
      };
      update('audit_channel', 'Channel: ALL', uniqueTrafficValues(items, 'channel'), state.auditChannel);
      update('audit_protocol', 'Protocol: ALL', uniqueTrafficValues(items.map(function(it) { return {protocol: inferAuditProtocol(it)}; }), 'protocol'), state.auditProtocol);
      update('audit_provider', 'Provider: ALL', uniqueTrafficValues(items.map(function(it) { return {provider: inferAuditProvider(it)}; }), 'provider'), state.auditProvider);
      update('audit_node', 'Node: ALL', uniqueTrafficValues(items.map(function(it) { return {node_id: auditNodeID(it)}; }), 'node_id'), state.auditNode);
      update('audit_deployment_mode', 'Deployment: ALL', uniqueTrafficValues(items.map(function(it) { return {deployment_mode: auditDeploymentMode(it)}; }), 'deployment_mode'), state.auditDeploymentMode);
      update('audit_repo', 'Repo: ALL', uniqueTrafficRepoValues(items), state.auditRepo);
      update('audit_ingress_mode', 'Ingress: ALL', uniqueTrafficValues(items.map(function(it) { return {ingress_mode: auditIngressMode(it)}; }), 'ingress_mode'), state.auditIngressMode);
      update('audit_upstream_profile', 'Upstream: ALL', uniqueTrafficValues(items.map(function(it) { return {upstream_profile_id: auditUpstreamProfile(it)}; }), 'upstream_profile_id'), state.auditUpstreamProfile);
      update('audit_route_source', 'Route: ALL', uniqueTrafficValues(items.map(function(it) { return {route_source: auditRouteSource(it)}; }), 'route_source'), state.auditRouteSource);
    }

    function filterTraffic(items) {
      const now = Date.now();
      const windowMS = trafficWindowMillis(state.trafficWindow);
      const decision = String(state.trafficDecision || 'ALL').toUpperCase();
      const channel = String(state.trafficChannel || 'ALL').toLowerCase();
      const protocol = String(state.trafficProtocol || 'ALL').toLowerCase();
      const provider = String(state.trafficProvider || 'ALL').toLowerCase();
      const model = String(state.trafficModel || 'ALL').toLowerCase();
      const node = String(state.trafficNode || 'ALL').toLowerCase();
      const deploymentMode = String(state.trafficDeploymentMode || 'ALL').toLowerCase();
      const repo = String(state.trafficRepo || 'ALL').toLowerCase();
      const ingressMode = String(state.trafficIngressMode || 'ALL').toLowerCase();
      const upstreamProfile = String(state.trafficUpstreamProfile || 'ALL').toLowerCase();
      const routeSource = String(state.trafficRouteSource || 'ALL').toLowerCase();
      const originalTargetNeedle = String(state.trafficOriginalTarget || '').trim().toLowerCase();
      const sessionNeedle = String(state.trafficSession || '').trim().toLowerCase();
      const apiKeyNeedle = String(state.trafficAPIKey || '').trim().toLowerCase();
      const requestNeedle = String(state.trafficRequest || '').trim().toLowerCase();
      const keyword = String(state.trafficKeyword || '').trim().toLowerCase();
      return (items || []).filter(function(item) {
        const tsRaw = String(item && item.timestamp ? item.timestamp : '').trim();
        if (windowMS > 0) {
          const ts = new Date(tsRaw);
          if (Number.isNaN(ts.getTime())) return false;
          if ((now - ts.getTime()) > windowMS) return false;
        }
        const itemDecision = String(item && item.decision ? item.decision : '').toUpperCase();
        if (decision !== 'ALL' && itemDecision !== decision) return false;
        const itemChannel = String(item && item.channel ? item.channel : '').toLowerCase();
        if (channel !== 'all' && itemChannel !== channel) return false;
        const itemTarget = auditTarget(item).toLowerCase();
        const itemOriginalTarget = auditOriginalTarget(item).toLowerCase();
        const itemReqPreview = auditRequestPreview(item).toLowerCase();
        const itemRespPreview = auditResponsePreview(item).toLowerCase();
        const itemProtocol = inferAuditProtocol(item).toLowerCase();
        if (protocol !== 'all' && itemProtocol !== protocol) return false;
        const itemProvider = inferAuditProvider(item).toLowerCase();
        if (provider !== 'all' && itemProvider !== provider) return false;
        const itemNode = auditNodeID(item).toLowerCase();
        if (node !== 'all' && itemNode !== node) return false;
        const itemDeploymentMode = auditDeploymentMode(item).toLowerCase();
        if (deploymentMode !== 'all' && itemDeploymentMode !== deploymentMode) return false;
        const itemModel = auditModel(item).toLowerCase();
        if (model !== 'all' && itemModel !== model) return false;
        const itemRepo = auditRepo(item).toLowerCase();
        if (repo !== 'all' && itemRepo !== repo) return false;
        const itemIngressMode = auditIngressMode(item).toLowerCase();
        if (ingressMode !== 'all' && itemIngressMode !== ingressMode) return false;
        const itemUpstreamProfile = auditUpstreamProfile(item).toLowerCase();
        if (upstreamProfile !== 'all' && itemUpstreamProfile !== upstreamProfile) return false;
        const itemRouteSource = auditRouteSource(item).toLowerCase();
        if (routeSource !== 'all' && itemRouteSource !== routeSource) return false;
        if (originalTargetNeedle && !itemOriginalTarget.includes(originalTargetNeedle)) return false;
        const itemSession = String(item && item.session_id ? item.session_id : '').toLowerCase();
        if (sessionNeedle && !itemSession.includes(sessionNeedle)) return false;
        const itemAPIKey = apiKeyLabel(item && item.api_key).toLowerCase();
        if (apiKeyNeedle && !itemAPIKey.includes(apiKeyNeedle)) return false;
        const itemReq = String(item && item.request_id ? item.request_id : '').toLowerCase();
        if (requestNeedle && !itemReq.includes(requestNeedle)) return false;
        if (keyword) {
          const fields = [
            itemReq,
            itemSession,
            String(item && item.tool_name ? item.tool_name : '').toLowerCase(),
            String(item && item.action ? item.action : '').toLowerCase(),
            String(item && item.reason ? item.reason : '').toLowerCase(),
            String(item && item.method ? item.method : '').toLowerCase(),
            itemProtocol,
            itemProvider,
            itemNode,
            itemDeploymentMode,
            itemModel,
            itemRepo,
            itemIngressMode,
            itemUpstreamProfile,
            itemRouteSource,
            itemOriginalTarget,
            itemTarget,
            itemReqPreview,
            itemRespPreview,
            itemChannel,
            itemAPIKey,
          ];
          if (!fields.some(function(x) { return x.includes(keyword); })) return false;
        }
        return true;
      });
    }

    function trafficAggRows(items, keyFn, valueFn, limit) {
      const map = new Map();
      for (const item of (items || [])) {
        const key = String(keyFn(item) || '').trim();
        if (!key) continue;
        let row = map.get(key);
        if (!row) {
          row = {key: key, count: 0, lastSeen: '', extra: ''};
          map.set(key, row);
        }
        row.count += 1;
        const ts = String(item && item.timestamp || '');
        if (ts && String(ts).localeCompare(String(row.lastSeen || '')) > 0) {
          row.lastSeen = ts;
        }
        const extra = String(valueFn(item) || '').trim();
        if (extra) row.extra = extra;
      }
      return Array.from(map.values()).sort(function(a, b) {
        const diff = Number(b.count || 0) - Number(a.count || 0);
        if (diff !== 0) return diff;
        return String(b.lastSeen || '').localeCompare(String(a.lastSeen || ''));
      }).slice(0, Math.max(1, Number(limit) || 10));
    }

    function bumpCountMap(map, label, weight) {
      const key = String(label == null ? '' : label).trim();
      if (!key || key === '-') return;
      const delta = Math.max(1, Math.trunc(Number(weight) || 0));
      map.set(key, Number(map.get(key) || 0) + delta);
    }

    function summarizeCountMap(map, limit) {
      if (!(map instanceof Map) || map.size === 0) return '-';
      const top = Array.from(map.entries()).sort(function(a, b) {
        const diff = Number(b[1] || 0) - Number(a[1] || 0);
        if (diff !== 0) return diff;
        return String(a[0] || '').localeCompare(String(b[0] || ''));
      }).slice(0, Math.max(1, Number(limit) || 3));
      const text = top.map(function(entry) {
        return String(entry[0]) + ' (' + String(Math.trunc(Number(entry[1] || 0))) + ')';
      }).join(', ');
      const extra = map.size > top.length ? ' +' + String(map.size - top.length) : '';
      return text + extra;
    }

    function trafficHotKey(label, extra) {
      const main = String(label == null ? '' : label).trim() || '-';
      const suffix = String(extra == null ? '' : extra).trim();
      const attrs = ' title="' + esc(suffix ? (main + ' · ' + suffix) : main) + '"';
      let html = '<span class="k"' + attrs + '>' +
        '<span class="k-main">' + esc(shortPreview(main, 44)) + '</span>';
      if (suffix) {
        html += '<span class="k-extra">' + esc(shortPreview(suffix, 40)) + '</span>';
      }
      html += '</span>';
      return html;
    }

    function trafficHotMeta(row) {
      const count = Math.trunc(Number(row && row.count || 0));
      return '<span class="v">' +
        '<span class="count">' + esc(bi(String(count) + ' req', String(count) + ' 次请求')) + '</span>' +
        '<span class="time">' + esc(fmtTime(row && row.lastSeen)) + '</span>' +
      '</span>';
    }

    function includeIngressHotspot(item) {
      return auditIngressMode(item) !== 'transparent_interception';
    }

    function includeUpstreamHotspot(item) {
      if (auditIngressMode(item) === 'transparent_interception') return false;
      if (auditRouteSource(item) === 'global_default_profile') return false;
      return true;
    }

    function renderTrafficHotspots(filtered) {
      const root = document.getElementById('traffic_hotspots');
      if (!root) return;
      const sessions = trafficAggRows(filtered,
        function(item) { return item && item.session_id; },
        function(item) { return auditRepo(item); },
        8);
      const repos = trafficAggRows(filtered,
        function(item) { return auditRepo(item); },
        function(item) { return ''; },
        6);
      const keys = trafficAggRows(filtered,
        function(item) { return apiKeyLabel(item && item.api_key); },
        function(item) { return inferAuditProvider(item) || ''; },
        6);
      const nodes = trafficAggRows(filtered,
        function(item) { return auditNodeID(item); },
        function(item) { return auditDeploymentMode(item) || ''; },
        6);
      const models = trafficAggRows(filtered,
        function(item) { return auditModel(item); },
        function(item) { return inferAuditProvider(item) || inferAuditProtocol(item) || ''; },
        6);
      const ingressItems = (filtered || []).filter(includeIngressHotspot);
      const ingresses = trafficAggRows(ingressItems,
        function(item) { return auditIngressMode(item); },
        function(item) { return auditRouteSource(item) || ''; },
        6);
      const upstreamItems = (filtered || []).filter(includeUpstreamHotspot);
      const upstreams = trafficAggRows(upstreamItems,
        function(item) { return auditUpstreamProfile(item); },
        function(item) { return auditRouteSource(item) || auditIngressMode(item) || ''; },
        6);
      const section = function(title, rows, formatter) {
        if (!rows.length) {
          return '<div class="traffic-hot-card"><h4>' + esc(bilingualLabel(title)) + '</h4><div class="hint">' + esc(bilingualLabel('No data in current window.')) + '</div></div>';
        }
        return '<div class="traffic-hot-card"><h4>' + esc(bilingualLabel(title)) + '</h4>' + rows.map(formatter).join('') + '</div>';
      };
      root.innerHTML = [
        section('Active Sessions', sessions, function(row) {
          return '<div class="ops-row">' + trafficHotKey(row.key, row.extra) + trafficHotMeta(row) + '</div>';
        }),
        section('Active Repos', repos, function(row) {
          return '<div class="ops-row">' + trafficHotKey(row.key, '') + trafficHotMeta(row) + '</div>';
        }),
        section('Active API Keys', keys, function(row) {
          return '<div class="ops-row">' + trafficHotKey(row.key, row.extra) + trafficHotMeta(row) + '</div>';
        }),
        section('Active Nodes', nodes, function(row) {
          return '<div class="ops-row">' + trafficHotKey(row.key, row.extra) + trafficHotMeta(row) + '</div>';
        }),
        section('Active Models', models, function(row) {
          return '<div class="ops-row">' + trafficHotKey(row.key, row.extra) + trafficHotMeta(row) + '</div>';
        }),
        section('Active Ingress Modes', ingresses, function(row) {
          return '<div class="ops-row">' + trafficHotKey(row.key, row.extra) + trafficHotMeta(row) + '</div>';
        }),
        section('Active Upstream Profiles', upstreams, function(row) {
          return '<div class="ops-row">' + trafficHotKey(row.key, row.extra) + trafficHotMeta(row) + '</div>';
        })
      ].join('');
    }

    function renderTrafficLogs() {
      const tbody = document.getElementById('traffic_tbody');
      if (!tbody) return;
      let items = Array.isArray(state.trafficItems) ? state.trafficItems.slice() : [];
      refreshTrafficFilterOptions(items);
      syncTrafficStateFromControls();
      let filtered = filterTraffic(items);
      filtered = filtered.slice().sort(function(a, b) {
        return new Date(b.timestamp || 0).getTime() - new Date(a.timestamp || 0).getTime();
      });
      const pageData = paginateItems(filtered, state.trafficPage, state.trafficPageSize);
      state.trafficPage = pageData.page;
      const total = pageData.total;
      const shown = pageData.items;
      renderTrafficHotspots(filtered);
      const summary = document.getElementById('traffic_summary');
      if (summary) {
        summary.innerHTML =
          '<span>' + esc(bilingualLabel('matched')) + '=' + esc(String(total)) + '</span>' +
          '<span>' + esc(bilingualLabel('showing')) + '=' + esc(String(shown.length)) + '</span>' +
          '<span>' + esc(bilingualLabel('source')) + '=' + esc(String(items.length)) + '</span>' +
          '<span>' + esc(bilingualLabel('page')) + '=' + esc(String(pageData.page)) + '/' + esc(String(pageData.pages)) + '</span>';
      }
      const pageState = document.getElementById('traffic_page_state');
      if (pageState) pageState.innerText = bilingualLabel('Page') + ' ' + String(pageData.page) + ' / ' + String(pageData.pages);
      const prevBtn = document.getElementById('btn_traffic_prev');
      if (prevBtn) prevBtn.disabled = pageData.page <= 1;
      const nextBtn = document.getElementById('btn_traffic_next');
      if (nextBtn) nextBtn.disabled = pageData.page >= pageData.pages;
      const sizeSel = document.getElementById('traffic_page_size');
      if (sizeSel) sizeSel.value = String(state.trafficPageSize);
      if (shown.length === 0) {
        tbody.innerHTML = '<tr><td colspan="24" style="color:#607186;">' + esc(bilingualLabel('No traffic logs matched current filters.')) + '</td></tr>';
        return;
      }
      tbody.innerHTML = shown.map(function(item) {
        const repo = auditRepo(item);
        const ingress = auditIngressMode(item);
        const originalTarget = auditOriginalTarget(item);
        const upstreamProfile = auditUpstreamProfile(item);
        const routeSource = auditRouteSource(item);
        const target = auditTarget(item);
        const path = auditPath(item);
        const reqPreview = auditRequestPreview(item);
        const respPreview = auditResponsePreview(item);
        const protocol = auditProtocolHint(item);
        const provider = inferAuditProvider(item);
        const model = auditModel(item);
        return '<tr>' +
          '<td>' + esc(item.timestamp) + '</td>' +
          '<td>' + esc(item.request_id) + '</td>' +
          '<td>' + esc(item.session_id) + '</td>' +
          '<td>' + esc(auditNodeID(item) || '-') + '</td>' +
          '<td>' + esc(auditDeploymentMode(item) || '-') + '</td>' +
          '<td>' + esc(repo || '-') + '</td>' +
          '<td>' + esc(ingress || '-') + '</td>' +
          '<td><span title="' + esc(originalTarget) + '">' + esc(originalTarget ? shortPreview(originalTarget) : '-') + '</span></td>' +
          '<td><span title="' + esc(upstreamProfile) + '">' + esc(upstreamProfile ? shortPreview(upstreamProfile) : '-') + '</span></td>' +
          '<td><span title="' + esc(routeSource) + '">' + esc(routeSource ? shortPreview(routeSource) : '-') + '</span></td>' +
          '<td><span title="' + esc(target) + '">' + esc(target ? shortPreview(target) : '-') + '</span></td>' +
          '<td>' + esc(path) + '</td>' +
          '<td><span title="' + esc(reqPreview) + '">' + esc(reqPreview ? shortPreview(reqPreview) : '-') + '</span></td>' +
          '<td><span title="' + esc(respPreview) + '">' + esc(respPreview ? shortPreview(respPreview) : '-') + '</span></td>' +
          '<td>' + esc(protocol || '-') + '</td>' +
          '<td>' + esc(provider || '-') + '</td>' +
          '<td>' + esc(model || '-') + '</td>' +
          '<td>' + esc(apiKeyLabel(item.api_key)) + '</td>' +
          '<td>' + esc(item.channel) + '</td>' +
          '<td>' + esc(item.action || item.method || '-') + '</td>' +
          '<td>' + esc(item.tool_name) + '</td>' +
          '<td>' + decisionBadge(item.decision) + '</td>' +
          '<td><span title="' + esc(item.reason) + '">' + esc(shortReason(item.reason)) + '</span></td>' +
          '<td><div class="action-row">' +
            '<button class="btn-small" data-traffic-request="' + encodeURIComponent(String(item.request_id || '')) + '">DETAILS</button>' +
            '<button class="btn-small" data-policy-promote-mode="guardrail" data-policy-request="' + encodeURIComponent(String(item.request_id || '')) + '" data-policy-record="' + esc(String(Number(item.record_id || 0))) + '">GUARD</button>' +
            '<button class="btn-small warn" data-policy-promote-mode="exception" data-policy-request="' + encodeURIComponent(String(item.request_id || '')) + '" data-policy-record="' + esc(String(Number(item.record_id || 0))) + '">RELAX</button>' +
          '</div></td>' +
          '</tr>';
      }).join('');
    }

    function decisionBadge(value) {
      const d = String(value || '').toUpperCase();
      const denySet = new Set(['DENY', 'DENIED', 'EXPIRED']);
      const allowSet = new Set(['ALLOW', 'APPROVED']);
      const cls = denySet.has(d) ? 'deny' : (allowSet.has(d) ? 'allow' : 'approve');
      return '<span class="badge ' + cls + '">' + esc(bilingualLabel(d || '-')) + '</span>';
    }

    function renderCell(item, col, tableID) {
      const value = getPath(item, col.key);
      const kind = String(col.type || 'text');
      if (col.key === 'api_key') return esc(apiKeyLabel(value));
      if (col.key === 'protocol') return esc(inferAuditProtocol(item) || '-');
      if (col.key === 'provider') return esc(inferAuditProvider(item) || '-');
      if (col.key === 'repo') return esc(auditRepo(item) || '-');
      if (col.key === 'node_id') return esc(auditNodeID(item) || '-');
      if (col.key === 'deployment_mode') return esc(auditDeploymentMode(item) || '-');
      if (col.key === 'ingress_mode') return esc(auditIngressMode(item) || '-');
      if (col.key === 'upstream_profile_id') return esc(auditUpstreamProfile(item) || '-');
      if (col.key === 'route_source') return esc(auditRouteSource(item) || '-');
      if (col.key === 'original_target') return esc(auditOriginalTarget(item) || '-');
      if (col.key === 'model') return esc(auditModel(item) || '-');
      if (kind === 'decision_badge') return decisionBadge(value);
      if (kind === 'reason_short') return '<span title="' + esc(value) + '">' + esc(shortReason(value)) + '</span>';
      if (kind === 'approval_actions') {
        const requestID = String(item.request_id || '');
        const nonce = String(item.nonce || '');
        if (!requestID || !nonce) return '-';
        return '<div class="action-row">' +
          '<button class="btn-small allow" data-approval-request="' + encodeURIComponent(requestID) + '" data-approval-nonce="' + encodeURIComponent(nonce) + '" data-approval-decision="ALLOW">' + esc(bilingualLabel('ALLOW')) + '</button>' +
          '<button class="btn-small deny" data-approval-request="' + encodeURIComponent(requestID) + '" data-approval-nonce="' + encodeURIComponent(nonce) + '" data-approval-decision="DENY">' + esc(bilingualLabel('DENY')) + '</button>' +
          '</div>';
      }
      if (kind === 'policy_suggestion_actions') {
        const requestID = String(item.request_id || '');
        const recordID = Number(item && item.record_id || 0);
        if (!requestID && recordID <= 0) return '-';
        return '<div class="action-row">' +
          '<button class="btn-small" data-policy-promote-mode="guardrail" data-policy-request="' + encodeURIComponent(requestID) + '" data-policy-record="' + esc(String(recordID)) + '">' + esc(bilingualLabel('GUARD')) + '</button>' +
          '<button class="btn-small warn" data-policy-promote-mode="exception" data-policy-request="' + encodeURIComponent(requestID) + '" data-policy-record="' + esc(String(recordID)) + '">' + esc(bilingualLabel('RELAX')) + '</button>' +
          '</div>';
      }
      if (kind === 'semantic_unblock_actions') {
        const sessionID = String(item.session_id || '');
        if (!sessionID) return '-';
        return '<div class="action-row">' +
          '<button class="btn-small warn" data-semantic-unblock-session="' + encodeURIComponent(sessionID) + '">' + esc(bilingualLabel('UNBLOCK')) + '</button>' +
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
        items = Array.isArray(state.auditItems) ? state.auditItems.slice() : [];
        refreshAuditFilterOptions(items);
        syncAuditStateFromControls();
        const sourceCount = items.length;
        items = filterAudits(items);
        items = items.slice().sort(function(a, b) {
          return new Date(b.timestamp || 0).getTime() - new Date(a.timestamp || 0).getTime();
        });
        const pageData = paginateItems(items, state.auditPage, state.auditPageSize);
        state.auditPage = pageData.page;
        const total = pageData.total;
        const pageState = document.getElementById('audit_page_state');
        if (pageState) pageState.innerText = bilingualLabel('Page') + ' ' + String(pageData.page) + ' / ' + String(pageData.pages);
        const summary = document.getElementById('audit_summary');
        if (summary) {
          summary.innerHTML =
            '<span>' + esc(bilingualLabel('matched')) + '=' + esc(String(total)) + '</span>' +
            '<span>' + esc(bilingualLabel('showing')) + '=' + esc(String(pageData.items.length)) + '</span>' +
            '<span>' + esc(bilingualLabel('source')) + '=' + esc(String(sourceCount)) + '</span>' +
            '<span>' + esc(bilingualLabel('page')) + '=' + esc(String(pageData.page)) + '/' + esc(String(pageData.pages)) + '</span>';
        }
        const prevBtn = document.getElementById('btn_audit_prev');
        if (prevBtn) prevBtn.disabled = pageData.page <= 1;
        const nextBtn = document.getElementById('btn_audit_next');
        if (nextBtn) nextBtn.disabled = pageData.page >= pageData.pages;
        const sizeSel = document.getElementById('audit_page_size');
        if (sizeSel) sizeSel.value = String(state.auditPageSize);
        items = pageData.items;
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
        if (table.id === 'semantic_blocked') msg = 'No blocked sessions. Blocked semantic sessions can be unblocked here.';
        if (table.id === 'approvals_history') msg = 'No approval history yet.';
        tbody.innerHTML = '<tr><td colspan="' + String((table.columns || []).length || 1) + '" style="color:#607186;">' + esc(bilingualLabel(msg)) + '</td></tr>';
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
      const items = Array.isArray(state.auditItems) ? state.auditItems : [];
      if (!Array.isArray(items) || items.length === 0) {
        el.innerHTML = '<span class="warn">' + esc(bilingualLabel('No audit events yet')) + '</span>';
        return;
      }
      const latest = items[items.length - 1];
      const ts = new Date(latest.timestamp || 0);
      if (Number.isNaN(ts.getTime())) {
        el.innerHTML = '<span class="warn">' + esc(bilingualLabel('Audit timestamp unavailable')) + '</span>';
        return;
      }
      const ageSec = Math.max(0, Math.floor((Date.now() - ts.getTime()) / 1000));
      const cls = ageSec > 300 ? 'warn' : 'ok';
      el.innerHTML = '<span class="' + cls + '">' + esc(bi('Latest audit', '最新审计')) + ': ' + esc(ts.toLocaleString()) + ' (' + ageSec + ' ' + esc(bi('s ago', '秒前')) + ')</span>';
    }

    function renderRuntimeSnapshot() {
      const values = (state.settings && state.settings.values) || {};
      const viewer = authUser();
      const box = document.getElementById('runtime_snapshot');
      if (!box) return;
      const rows = [];
      if (viewer) {
        rows.push([bi('Console User', '控制台用户'), viewer.username || '-']);
        rows.push([bi('Role', '角色'), viewer.role || '-']);
        rows.push([bi('Auth Mode', '认证模式'), authIsLegacyToken() ? bi('legacy token', '兼容 token') : bi('console session', '控制台会话')]);
        rows.push([bi('Password Policy', '密码策略'), viewer.force_password_change ? bi('change required', '必须改密') : bi('ok', '正常')]);
      }
      rows.push([bi('Mode', '模式'), values['mode']]);
      rows.push([bi('Fail Strategy', '失败策略'), values['fail_strategy']]);
      rows.push([bi('Protocol', '协议'), values['protocol']]);
      rows.push([bi('L-IPC', 'L-IPC'), values['channels.l_ipc.enabled']]);
      rows.push([bi('L-HTTP', 'L-HTTP'), values['channels.l_http.enabled']]);
      rows.push([bi('C-HTTPS', 'C-HTTPS'), values['channels.c_https.enabled']]);
      rows.push([bi('MITM', 'MITM'), values['channels.c_https.mitm_enabled']]);
      rows.push([bi('Host Guard', '主机防护'), values['host_guard.enabled']]);
      rows.push([bi('Host Mode', '主机模式'), values['host_guard.mode']]);
      rows.push([bi('Cost Guard', '成本防护'), values['cost.enabled']]);
      rows.push([bi('Semantic', '语义治理'), values['semantic.enabled']]);
      box.innerHTML = '<h4>' + esc(bilingualLabel('Runtime Snapshot')) + '</h4>' + rows.map(function(row) {
        return '<div class="runtime-row"><span class="k">' + esc(String(row[0] == null ? '-' : row[0])) + '</span><span class="v">' + esc(String(row[1] == null || row[1] === '' ? '-' : row[1])) + '</span></div>';
      }).join('');
    }

    function accessField(label, control) {
      return '<label class="access-field"><span>' + esc(label) + '</span>' + control + '</label>';
    }

    function accessInput(id, value, placeholder, type) {
      const inputType = String(type || 'text');
      return '<input id="' + esc(id) + '" type="' + esc(inputType) + '" value="' + esc(String(value == null ? '' : value)) + '" placeholder="' + esc(String(placeholder == null ? '' : placeholder)) + '" autocomplete="off" />';
    }

    function accessSelect(id, options, value) {
      return '<select id="' + esc(id) + '">' + (options || []).map(function(option) {
        const raw = option && option.value != null ? option.value : option;
        const label = option && option.label != null ? option.label : raw;
        const selected = String(raw) === String(value == null ? '' : value) ? ' selected' : '';
        return '<option value="' + esc(String(raw)) + '"' + selected + '>' + esc(String(label)) + '</option>';
      }).join('') + '</select>';
    }

    function accessInputValue(id) {
      const node = document.getElementById(id);
      return String((node && node.value) || '').trim();
    }

    function accessCheckboxValue(id) {
      const node = document.getElementById(id);
      return !!(node && node.checked);
    }

    function accessDetail(label, value) {
      return '<div class="detail-item"><div class="k">' + esc(label) + '</div><div class="v">' + esc(String(value == null || value === '' ? '-' : value)) + '</div></div>';
    }

    function accessUserOptions(selected) {
      const seen = new Set();
      const items = [];
      const viewer = authUser();
      if (viewer && viewer.id != null) {
        items.push({value: String(viewer.id), label: String(viewer.username || '-') + ' · ' + String(viewer.role || '-')});
        seen.add(String(viewer.id));
      }
      (Array.isArray(state.accessUsers) ? state.accessUsers : []).forEach(function(user) {
        const key = String(user && user.id || '');
        if (!key || seen.has(key)) return;
        seen.add(key);
        items.push({value: key, label: String(user && user.username || '-') + ' · ' + String(user && user.role || '-')});
      });
      if (!items.length) {
        items.push({value: '', label: '-'});
      }
      return accessSelect('access_new_credential_owner', items, String(selected == null ? '' : selected));
    }

    function availableProfileIDs() {
      const ids = new Set();
      const govDocument = state.upstreamGovernance && state.upstreamGovernance.document;
      if (govDocument && Array.isArray(govDocument.profiles)) {
        govDocument.profiles.forEach(function(profile) {
          const id = String(profile && profile.id || '').trim();
          if (id) ids.add(id);
        });
      }
      (Array.isArray(state.accessCredentials) ? state.accessCredentials : []).forEach(function(item) {
        const id = String(item && item.profile_id || '').trim();
        if (id) ids.add(id);
      });
      return Array.from(ids.values()).sort();
    }

    function accessProfileInput(id, value) {
      const profiles = availableProfileIDs();
      if (!profiles.length) {
        return accessInput(id, value, bi('optional profile id', '可选 profile id'));
      }
      const options = [{value: '', label: bi('No profile binding', '不绑定 profile')}].concat(profiles.map(function(profileID) {
        return {value: profileID, label: profileID};
      }));
      return accessSelect(id, options, value);
    }

    async function fetchAuthState() {
      try {
        state.auth = await fetchJSON('/api/auth/me');
      } catch (err) {
        if (err && Number(err.status) === 401) {
          state.auth = null;
          applyRoleChrome();
          renderRuntimeSnapshot();
          renderAccessPanel();
          return;
        }
        throw err;
      }
      applyRoleChrome();
      renderRuntimeSnapshot();
      renderAccessPanel();
    }

    async function refreshAccessControlData(force) {
      const root = document.getElementById('access_root');
      if (!root || !state.schema) return;
      if (!force && state.activePanel !== 'access' && state.accessLoaded) return;
      if (!authUser()) {
        state.accessLoaded = true;
        state.accessUsers = [];
        state.accessCredentials = [];
        state.accessGovernance = null;
        state.accessError = '';
        renderAccessPanel();
        return;
      }
      state.accessLoading = true;
      state.accessError = '';
      renderAccessPanel();
      try {
        const credsPromise = fetchJSON('/api/access/credentials');
        const usersPromise = authIsAdmin() ? fetchJSON('/api/access/users') : Promise.resolve({ok: true, items: []});
        const govPromise = authIsAdmin() ? fetchJSON('/api/access/governance') : Promise.resolve(null);
        const results = await Promise.all([credsPromise, usersPromise, govPromise]);
        state.accessCredentials = Array.isArray(results[0] && results[0].items) ? results[0].items : [];
        state.accessUsers = Array.isArray(results[1] && results[1].items) ? results[1].items : [];
        state.accessGovernance = results[2] || null;
        state.accessLoaded = true;
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        state.accessError = String((err && err.message) ? err.message : err);
        state.accessLoaded = true;
      } finally {
        state.accessLoading = false;
        renderAccessPanel();
      }
    }

    function renderAccessPanel() {
      const root = document.getElementById('access_root');
      if (!root) return;
      const viewer = authUser();
      if (!viewer) {
        root.innerHTML = '<section class="access-card"><h3>' + esc(bi('Console Access', '控制台访问')) + '</h3><p class="access-note">' + esc(bi('Sign in with a console account or a legacy access token to manage credentials and governance.', '请使用控制台账号或兼容访问令牌登录后再管理凭证与治理。')) + '</p></section>';
        return;
      }
      if (state.accessLoading && !state.accessLoaded) {
        root.innerHTML = '<section class="access-card"><h3>' + esc(bi('Access Control', '访问控制')) + '</h3><div class="access-empty">' + esc(bi('Loading access control data...', '正在加载访问控制数据...')) + '</div></section>';
        return;
      }
      const users = Array.isArray(state.accessUsers) ? state.accessUsers : [];
      const credentials = Array.isArray(state.accessCredentials) ? state.accessCredentials : [];
      const governance = state.accessGovernance && state.accessGovernance.document ? state.accessGovernance.document : {};
      const banner = authIsLegacyToken()
        ? '<div class="access-banner">' + esc(bi('Legacy token compatibility mode is active. Account password change is unavailable, but admin governance remains available for compatibility.', '当前处于兼容 Token 模式。账号改密不可用，但为兼容旧流程仍保留管理员治理能力。')) + '</div>'
        : (viewer.force_password_change
          ? '<div class="access-banner">' + esc(bi('This account must change the bootstrap password before regular use.', '当前账号必须先修改初始密码后再正常使用。')) + '</div>'
          : '');
      const sessionMode = authIsLegacyToken() ? bi('legacy token', '兼容 token') : bi('console session', '控制台会话');
      const sessionCard = [
        '<section class="access-card">',
        '<div class="access-card-head"><h3>' + esc(bi('Session Identity', '会话身份')) + '</h3><span class="access-pill">' + esc(sessionMode) + '</span></div>',
        banner,
        state.accessError ? '<div class="access-banner">' + esc(state.accessError) + '</div>' : '',
        '<div class="detail-grid">' +
          accessDetail(bi('Username', '用户名'), viewer.username || '-') +
          accessDetail(bi('Role', '角色'), viewer.role || '-') +
          accessDetail(bi('Auth Mode', '认证模式'), sessionMode) +
          accessDetail(bi('Credentials', '凭证数量'), String(credentials.length)) +
        '</div>',
        !authIsLegacyToken()
          ? '<div class="access-form-grid">' +
              accessField(bi('Current Password', '当前密码'), accessInput('access_current_password', '', bi('current password', '当前密码'), 'password')) +
              accessField(bi('New Password', '新密码'), accessInput('access_new_password', '', bi('new password', '新密码'), 'password')) +
            '</div>' +
            '<div class="access-actions">' +
              '<button class="save" data-access-action="change-password">' + esc(bi('Change Password', '修改密码')) + '</button>' +
              '<button data-access-action="refresh">' + esc(bi('Refresh Access Data', '刷新访问数据')) + '</button>' +
              '<button class="warn" data-access-action="logout">' + esc(bi('Sign Out', '退出登录')) + '</button>' +
            '</div>'
          : '<div class="access-actions">' +
              '<button data-access-action="refresh">' + esc(bi('Refresh Access Data', '刷新访问数据')) + '</button>' +
              '<button class="warn" data-access-action="logout">' + esc(bi('Sign Out', '退出登录')) + '</button>' +
            '</div>',
        '</section>'
      ].join('');

      const credentialCardParts = [
        '<section class="access-card">',
        '<div class="access-card-head"><h3>' + esc(bi('Credentials', '凭证')) + '</h3><span class="access-count">' + esc(String(credentials.length)) + '</span></div>',
        '<p class="access-note">' + esc(bi('Credentials are stored as hashes. To rotate a secret, create a new credential and delete the old one.', '凭证以哈希形式保存。若要轮换密钥，请新建一条凭证后再删除旧凭证。')) + '</p>',
        '<div class="access-form-grid">' +
          (authIsAdmin() ? accessField(bi('Owner', '归属用户'), accessUserOptions(viewer.id || '')) : '') +
          accessField(bi('Label', '标签'), accessInput('access_new_credential_label', '', bi('credential label', '凭证标签'))) +
          accessField(bi('Secret', '密钥明文'), accessInput('access_new_credential_secret', '', bi('api key or bearer token', 'API Key 或 Bearer Token'), 'password')) +
          accessField(bi('Kind', '类型'), accessSelect('access_new_credential_kind', [{value: 'api_key', label: bi('api_key', 'API Key')}, {value: 'bearer_token', label: bi('bearer_token', 'Bearer Token')}, {value: 'session_token', label: bi('session_token', 'Session Token')}, {value: 'indie_token', label: bi('indie_token', 'Indie Token')}], 'api_key')) +
          accessField(bi('Provider', '提供方'), accessInput('access_new_credential_provider', '', bi('provider, e.g. openai / anthropic / custom', '提供方，例如 openai / anthropic / custom'))) +
          accessField(bi('Profile ID', 'Profile ID'), accessProfileInput('access_new_credential_profile', '')) +
        '</div>',
        '<div class="access-actions"><button class="save" data-access-action="create-credential">' + esc(bi('Create Credential', '创建凭证')) + '</button></div>'
      ];
      if (credentials.length) {
        credentialCardParts.push(
          '<div class="access-table-wrap"><table class="access-table"><thead><tr>' +
            '<th>' + esc(bi('Owner', '归属用户')) + '</th>' +
            '<th>' + esc(bi('Label', '标签')) + '</th>' +
            '<th>' + esc(bi('Kind', '类型')) + '</th>' +
            '<th>' + esc(bi('Provider', '提供方')) + '</th>' +
            '<th>' + esc(bi('Profile ID', 'Profile ID')) + '</th>' +
            '<th>' + esc(bi('Preview', '预览')) + '</th>' +
            '<th>' + esc(bi('Enabled', '启用')) + '</th>' +
            '<th>' + esc(bi('Last Seen', '最后使用')) + '</th>' +
            '<th>' + esc(bi('Actions', '操作')) + '</th>' +
          '</tr></thead><tbody>' + credentials.map(function(item) {
            const id = String(item && item.id || '0');
            const ownerID = String(item && item.owner_user_id || viewer.id || '');
            const ownerLabel = authIsAdmin()
              ? accessUserOptions(ownerID).replace('id="access_new_credential_owner"', 'id="access_credential_owner_' + esc(id) + '"')
              : '<span class="access-pill">' + esc(String(viewer.username || '-')) + '</span>';
            return '<tr>' +
              '<td>' + ownerLabel + '</td>' +
              '<td>' + accessInput('access_credential_label_' + id, String(item && item.label || ''), '', 'text') + '</td>' +
              '<td>' + accessSelect('access_credential_kind_' + id, [{value: 'api_key', label: bi('api_key', 'API Key')}, {value: 'bearer_token', label: bi('bearer_token', 'Bearer Token')}, {value: 'session_token', label: bi('session_token', 'Session Token')}, {value: 'indie_token', label: bi('indie_token', 'Indie Token')}], String(item && item.kind || 'api_key')) + '</td>' +
              '<td>' + accessInput('access_credential_provider_' + id, String(item && item.provider || ''), bi('provider', '提供方')) + '</td>' +
              '<td>' + accessProfileInput('access_credential_profile_' + id, String(item && item.profile_id || '')) + '</td>' +
              '<td><span class="access-pill">' + esc(String(item && item.secret_preview || '-')) + '</span></td>' +
              '<td><label class="access-field"><span>' + esc(bi('enabled', '启用')) + '</span><input id="access_credential_enabled_' + esc(id) + '" type="checkbox"' + ((item && item.enabled) ? ' checked' : '') + ' /></label></td>' +
              '<td>' + esc(String(item && item.last_seen_at || '-')) + '</td>' +
              '<td><div class="access-actions">' +
                '<button class="save" data-access-action="update-credential" data-credential-id="' + esc(id) + '">' + esc(bi('Save', '保存')) + '</button>' +
                '<button class="warn" data-access-action="delete-credential" data-credential-id="' + esc(id) + '">' + esc(bi('Delete', '删除')) + '</button>' +
              '</div></td>' +
            '</tr>';
          }).join('') + '</tbody></table></div>'
        );
      } else {
        credentialCardParts.push('<div class="access-empty">' + esc(bi('No credentials registered yet.', '还没有登记任何凭证。')) + '</div>');
      }
      credentialCardParts.push('</section>');

      const mainCards = [credentialCardParts.join('')];
      const sideCards = [sessionCard];

      if (authIsAdmin()) {
        const govSource = String(state.accessGovernance && state.accessGovernance.source || '-');
        const govVersion = String(state.accessGovernance && state.accessGovernance.version && state.accessGovernance.version.id || '-');
        sideCards.push(
          '<section class="access-card">' +
            '<div class="access-card-head"><h3>' + esc(bi('Ingress Admission Governance', '入口准入治理')) + '</h3><span class="access-pill">' + esc(String(governance.admission_mode || 'allow_all')) + '</span></div>' +
            '<p class="access-note">' + esc(bi('Workstation defaults to observe unknown credentials. Shared gateway defaults to registered-only admission and reject unknown credentials.', '工作站默认观察未知凭证；共享网关默认只允许已登记凭证并拒绝未知凭证。')) + '</p>' +
            '<div class="detail-grid">' +
              accessDetail(bi('Source', '来源'), govSource) +
              accessDetail(bi('Version', '版本'), govVersion) +
              accessDetail(bi('Generated At', '生成时间'), String(state.accessGovernance && state.accessGovernance.generated_at || '-')) +
            '</div>' +
            '<div class="access-form-grid">' +
              accessField(bi('Deployment Intent', '部署意图'), accessSelect('access_gov_deployment_intent', [{value: 'workstation', label: bi('workstation', '工作站')}, {value: 'shared_gateway', label: bi('shared_gateway', '共享网关')}], governance.deployment_intent || 'workstation')) +
              accessField(bi('Admission Mode', '准入模式'), accessSelect('access_gov_admission_mode', [{value: 'allow_all', label: bi('allow_all', '允许全部')}, {value: 'registered_only', label: bi('registered_only', '仅已登记')}], governance.admission_mode || 'allow_all')) +
              accessField(bi('Unknown Credential Policy', '未知凭证策略'), accessSelect('access_gov_unknown_policy', [{value: 'observe', label: bi('observe', '观察')}, {value: 'reject', label: bi('reject', '拒绝')}], governance.unknown_credential_policy || 'observe')) +
            '</div>' +
            '<div class="access-actions"><button class="save" data-access-action="save-governance">' + esc(bi('Save Governance', '保存治理策略')) + '</button></div>' +
          '</section>'
        );

        const userCardParts = [
          '<section class="access-card">',
          '<div class="access-card-head"><h3>' + esc(bi('Console Users', '控制台用户')) + '</h3><span class="access-count">' + esc(String(users.length)) + '</span></div>',
          '<p class="access-note">' + esc(bi('Bootstrap admin/admin is only for empty-db bootstrap. New users are created with force-password-change enabled.', 'admin/admin 仅用于空库首启。新用户创建后默认强制改密。')) + '</p>',
          '<div class="access-form-grid">' +
            accessField(bi('Username', '用户名'), accessInput('access_new_user_username', '', bi('new username', '新用户名'))) +
            accessField(bi('Password', '密码'), accessInput('access_new_user_password', '', bi('temporary password', '临时密码'), 'password')) +
            accessField(bi('Role', '角色'), accessSelect('access_new_user_role', [{value: 'admin', label: bi('admin', '管理员')}, {value: 'member', label: bi('member', '普通用户')}], 'member')) +
          '</div>',
          '<div class="access-actions"><button class="save" data-access-action="create-user">' + esc(bi('Create User', '创建用户')) + '</button></div>'
        ];
        if (users.length) {
          userCardParts.push(
            '<div class="access-table-wrap"><table class="access-table"><thead><tr>' +
              '<th>' + esc(bi('User', '用户')) + '</th>' +
              '<th>' + esc(bi('Role', '角色')) + '</th>' +
              '<th>' + esc(bi('Disabled', '禁用')) + '</th>' +
              '<th>' + esc(bi('Password Reset', '重置密码')) + '</th>' +
              '<th>' + esc(bi('Force Change', '强制改密')) + '</th>' +
              '<th>' + esc(bi('Actions', '操作')) + '</th>' +
            '</tr></thead><tbody>' + users.map(function(user) {
              const id = String(user && user.id || '0');
              return '<tr>' +
                '<td><div>' + esc(String(user && user.username || '-')) + '</div><div class="access-note">' + esc(String(user && user.updated_at || '-')) + '</div></td>' +
                '<td>' + accessSelect('access_user_role_' + id, [{value: 'admin', label: bi('admin', '管理员')}, {value: 'member', label: bi('member', '普通用户')}], String(user && user.role || 'member')) + '</td>' +
                '<td><label class="access-field"><span>' + esc(bi('disabled', '禁用')) + '</span><input id="access_user_disabled_' + esc(id) + '" type="checkbox"' + ((user && user.disabled) ? ' checked' : '') + ' /></label></td>' +
                '<td>' + accessInput('access_user_password_' + id, '', bi('new password', '新密码'), 'password') + '</td>' +
                '<td><label class="access-field"><span>' + esc(bi('force change', '强制改密')) + '</span><input id="access_user_force_' + esc(id) + '" type="checkbox"' + ((user && user.force_password_change) ? ' checked' : '') + ' /></label></td>' +
                '<td><div class="access-actions">' +
                  '<button class="save" data-access-action="update-user" data-user-id="' + esc(id) + '">' + esc(bi('Save', '保存')) + '</button>' +
                  '<button data-access-action="reset-user-password" data-user-id="' + esc(id) + '">' + esc(bi('Reset Password', '重置密码')) + '</button>' +
                  '<button class="warn" data-access-action="delete-user" data-user-id="' + esc(id) + '">' + esc(bi('Delete', '删除')) + '</button>' +
                '</div></td>' +
              '</tr>';
            }).join('') + '</tbody></table></div>'
          );
        } else {
          userCardParts.push('<div class="access-empty">' + esc(bi('No console users yet.', '还没有控制台用户。')) + '</div>');
        }
        userCardParts.push('</section>');
        mainCards.push(userCardParts.join(''));
      }

      let html = '<div class="access-shell">';
      html += '<div class="access-main">' + mainCards.join('') + '</div>';
      html += '<aside class="access-side">' + sideCards.join('') + '</aside>';
      html += '</div>';
      root.innerHTML = html;
    }

    async function submitAccountPasswordChange() {
      const currentPassword = accessInputValue('access_current_password');
      const newPassword = accessInputValue('access_new_password');
      if (!currentPassword || !newPassword) {
        renderStatus(bi('Please input current password and new password.', '请输入当前密码和新密码。'), 'warn');
        return;
      }
      try {
        await fetchJSON('/api/account/password', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({current_password: currentPassword, new_password: newPassword})
        });
        renderStatus(bi('Password updated.', '密码已更新。'));
        await fetchAuthState();
        await refreshAccessControlData(true);
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Password update failed: ', '密码更新失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function logoutConsole() {
      try {
        await fetchJSON('/api/auth/logout', {method: 'POST'});
      } catch (_) {}
      state.auth = null;
      state.accessUsers = [];
      state.accessCredentials = [];
      state.accessGovernance = null;
      state.accessLoaded = false;
      applyRoleChrome();
      renderAccessPanel();
      showLogin('Session expired. Please login again.');
    }

    async function saveAccessGovernance() {
      try {
        const result = await fetchJSON('/api/access/governance', {
          method: 'PATCH',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({
            document: {
              deployment_intent: accessInputValue('access_gov_deployment_intent'),
              admission_mode: accessInputValue('access_gov_admission_mode'),
              unknown_credential_policy: accessInputValue('access_gov_unknown_policy')
            }
          })
        });
        state.accessGovernance = result || null;
        renderAccessPanel();
        renderStatus(bi('Access governance saved.', '访问治理已保存。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Governance save failed: ', '治理保存失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function createConsoleUser() {
      try {
        await fetchJSON('/api/access/users', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({
            username: accessInputValue('access_new_user_username'),
            password: accessInputValue('access_new_user_password'),
            role: accessInputValue('access_new_user_role')
          })
        });
        await refreshAccessControlData(true);
        renderStatus(bi('Console user created.', '控制台用户已创建。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Create user failed: ', '创建用户失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function updateConsoleUser(userID) {
      try {
        await fetchJSON('/api/access/users', {
          method: 'PATCH',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({
            user_id: Number(userID || 0),
            role: accessInputValue('access_user_role_' + userID),
            disabled: accessCheckboxValue('access_user_disabled_' + userID)
          })
        });
        await refreshAccessControlData(true);
        renderStatus(bi('Console user updated.', '控制台用户已更新。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Update user failed: ', '更新用户失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function resetConsoleUserPassword(userID) {
      const nextPassword = accessInputValue('access_user_password_' + userID);
      if (!nextPassword) {
        renderStatus(bi('Please input the new password for reset.', '请输入用于重置的新密码。'), 'warn');
        return;
      }
      try {
        await fetchJSON('/api/access/users/password', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({
            user_id: Number(userID || 0),
            new_password: nextPassword,
            force_password_change: accessCheckboxValue('access_user_force_' + userID)
          })
        });
        await refreshAccessControlData(true);
        renderStatus(bi('User password reset completed.', '用户密码重置完成。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Reset password failed: ', '重置密码失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function deleteConsoleUser(userID) {
      if (!window.confirm(bi('Delete this console user?', '确认删除该控制台用户？'))) return;
      try {
        await fetchJSON('/api/access/users', {
          method: 'DELETE',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({user_id: Number(userID || 0)})
        });
        await refreshAccessControlData(true);
        renderStatus(bi('Console user deleted.', '控制台用户已删除。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Delete user failed: ', '删除用户失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function createCredential() {
      try {
        const viewer = authUser() || {};
        await fetchJSON('/api/access/credentials', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({
            owner_user_id: authIsAdmin() ? Number(accessInputValue('access_new_credential_owner') || 0) : Number(viewer.id || 0),
            label: accessInputValue('access_new_credential_label'),
            kind: accessInputValue('access_new_credential_kind'),
            provider: accessInputValue('access_new_credential_provider'),
            profile_id: accessInputValue('access_new_credential_profile'),
            secret: accessInputValue('access_new_credential_secret')
          })
        });
        await refreshAccessControlData(true);
        renderStatus(bi('Credential created.', '凭证已创建。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Create credential failed: ', '创建凭证失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function updateCredential(credentialID) {
      const viewer = authUser() || {};
      try {
        await fetchJSON('/api/access/credentials', {
          method: 'PATCH',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({
            id: Number(credentialID || 0),
            owner_user_id: authIsAdmin() ? Number(accessInputValue('access_credential_owner_' + credentialID) || 0) : Number(viewer.id || 0),
            label: accessInputValue('access_credential_label_' + credentialID),
            kind: accessInputValue('access_credential_kind_' + credentialID),
            provider: accessInputValue('access_credential_provider_' + credentialID),
            profile_id: accessInputValue('access_credential_profile_' + credentialID),
            enabled: accessCheckboxValue('access_credential_enabled_' + credentialID)
          })
        });
        await refreshAccessControlData(true);
        renderStatus(bi('Credential updated.', '凭证已更新。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Update credential failed: ', '更新凭证失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    async function deleteCredential(credentialID) {
      if (!window.confirm(bi('Delete this credential?', '确认删除该凭证？'))) return;
      try {
        await fetchJSON('/api/access/credentials', {
          method: 'DELETE',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({id: Number(credentialID || 0)})
        });
        await refreshAccessControlData(true);
        renderStatus(bi('Credential deleted.', '凭证已删除。'));
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus(bi('Delete credential failed: ', '删除凭证失败：') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    function prettyJSON(value) {
      try {
        return JSON.stringify(value == null ? null : value, null, 2);
      } catch (_) {
        return String(value == null ? '' : value);
      }
    }

    function currentRuntimeBaselinePreviewMode() {
      return String(state.runtimeBaselineView || 'current_bundle');
    }

    function runtimeBaselinePreviewTitle(mode) {
      switch (mode) {
        case 'default_bundle': return bilingualLabel('Default Bundle SQL');
        case 'current_docs': return bilingualLabel('Current Documents JSON');
        case 'default_docs': return bilingualLabel('Default Documents JSON');
        default: return bilingualLabel('Current Bundle SQL');
      }
    }

    function runtimeBaselinePreviewText(mode) {
      const payload = state.runtimeBaseline || {};
      const current = payload.current || {};
      const defaults = payload.defaults || {};
      switch (mode) {
        case 'default_bundle':
          return getPath(defaults, 'sql.bundle') || '';
        case 'current_docs':
          return prettyJSON(getPath(current, 'documents') || {});
        case 'default_docs':
          return prettyJSON(getPath(defaults, 'documents') || {});
        default:
          return getPath(current, 'sql.bundle') || '';
      }
    }

    function runtimeBaselineDownloadName(mode) {
      switch (mode) {
        case 'default_bundle': return 'indie-default-runtime-baseline.sql';
        case 'current_docs': return 'indie-current-runtime-documents.json';
        case 'default_docs': return 'indie-default-runtime-documents.json';
        default: return 'indie-current-runtime-baseline.sql';
      }
    }

    function runtimeBaselineVersionSummary(side) {
      const versions = (side && side.versions) || {};
      const dash = versions['dashboard.runtime_settings'] && versions['dashboard.runtime_settings'].id;
      const single = versions['channels.single_entry'] && versions['channels.single_entry'].id;
      const policy = versions['policy.active'] && versions['policy.active'].id;
      const parts = [];
      if (dash) parts.push('dashboard=' + dash);
      if (single) parts.push('single_entry=' + single);
      if (policy) parts.push('policy=' + policy);
      return parts.length ? parts.join(', ') : '-';
    }

    async function copyRuntimeBaselinePreview() {
      const mode = currentRuntimeBaselinePreviewMode();
      const text = runtimeBaselinePreviewText(mode);
      if (!text) {
        renderStatus('Runtime baseline unavailable.', 'warn');
        return;
      }
      try {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          await navigator.clipboard.writeText(text);
        } else {
          const area = document.createElement('textarea');
          area.value = text;
          document.body.appendChild(area);
          area.select();
          document.execCommand('copy');
          document.body.removeChild(area);
        }
        renderStatus(runtimeBaselinePreviewTitle(mode) + ' copied');
      } catch (err) {
        renderStatus('Copy failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    function downloadRuntimeBaselinePreview() {
      const mode = currentRuntimeBaselinePreviewMode();
      const text = runtimeBaselinePreviewText(mode);
      if (!text) {
        renderStatus('Runtime baseline unavailable.', 'warn');
        return;
      }
      const blob = new Blob([text], {type: mode.endsWith('_docs') ? 'application/json' : 'text/plain'});
      const link = document.createElement('a');
      link.href = URL.createObjectURL(blob);
      link.download = runtimeBaselineDownloadName(mode);
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      setTimeout(function() { URL.revokeObjectURL(link.href); }, 1000);
    }

    async function refreshRuntimeBaseline() {
      if (!state.schema) return;
      const endpoint = getPath(state.schema, 'endpoints.runtime_baseline') || '/api/runtime/baseline';
      state.runtimeBaseline = await fetchOptionalJSON(endpoint);
      renderRuntimeBaselinePanel();
    }

    async function refreshUpstreamGovernance() {
      if (!state.schema) return;
      const endpoint = getPath(state.schema, 'endpoints.upstream_governance') || '/api/upstream/governance';
      state.upstreamGovernance = await fetchOptionalJSON(endpoint);
      if (!state.upstreamGovernanceDirty) state.upstreamGovernanceText = '';
      renderUpstreamGovernancePanel();
    }

    function upstreamGovernanceDocumentText() {
      if (state.upstreamGovernanceDirty) return String(state.upstreamGovernanceText || '');
      const payload = state.upstreamGovernance || {};
      return JSON.stringify(payload.document || {}, null, 2);
    }

    async function copyUpstreamGovernanceJSON() {
      const text = upstreamGovernanceDocumentText();
      if (!text) {
        renderStatus(bilingualLabel('Upstream governance unavailable.'), 'warn');
        return;
      }
      try {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          await navigator.clipboard.writeText(text);
        } else {
          throw new Error('clipboard unavailable');
        }
        renderStatus(bilingualLabel('Document JSON') + ' copied');
      } catch (err) {
        renderStatus((err && err.message) ? err.message : String(err), 'warn');
      }
    }

    async function saveUpstreamGovernance() {
      const endpoint = getPath(state.schema, 'endpoints.upstream_governance') || '/api/upstream/governance';
      const editor = document.getElementById('upstream_governance_text');
      const raw = String((editor && editor.value) || state.upstreamGovernanceText || '').trim();
      let documentPayload = {};
      try {
        documentPayload = raw ? JSON.parse(raw) : {};
      } catch (err) {
        renderStatus(bilingualLabel('Governance validation failed: ') + ((err && err.message) ? err.message : err), 'warn');
        return;
      }
      try {
        const result = await fetchJSON(endpoint, {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({document: documentPayload})
        });
        state.upstreamGovernance = result || null;
        state.upstreamGovernanceText = '';
        state.upstreamGovernanceDirty = false;
        renderUpstreamGovernancePanel();
        await refreshRuntimeBaseline();
        renderStatus(bilingualLabel('Governance saved.'));
      } catch (err) {
        renderStatus(bilingualLabel('Governance save failed: ') + ((err && err.message) ? err.message : err), 'warn');
      }
    }

    function renderUpstreamGovernancePanel() {
      const root = document.getElementById('upstream_governance_panel');
      if (!root) return;
      const payload = state.upstreamGovernance;
      if (!payload) {
        root.innerHTML = '<h3>' + esc(bilingualLabel('Upstream Governance')) + '</h3><div class="baseline-meta">' + esc(bilingualLabel('Loading upstream governance...')) + '</div>';
        return;
      }
      if (payload.unavailable) {
        root.innerHTML = '<h3>' + esc(bilingualLabel('Upstream Governance')) + '</h3><div class="settings-result"><span class="warn">' + esc(payload.error || bilingualLabel('Upstream governance unavailable.')) + '</span></div>';
        return;
      }
      const version = payload.version || {};
      const source = String(payload.source || '-');
      const preview = upstreamGovernanceDocumentText();
      root.innerHTML =
        '<h3>' + esc(bilingualLabel('Upstream Governance')) + '</h3>' +
        '<p class="settings-help">' + esc(bilingualLabel('Manage DB-backed api_key + model routing profiles.')) + '</p>' +
        '<div class="baseline-summary">' +
          '<div class="baseline-card">' +
            '<h4>' + esc(bilingualLabel('Current source')) + '</h4>' +
            '<div class="runtime-row"><span class="k">source</span><span class="v">' + esc(source) + '</span></div>' +
            '<div class="runtime-row"><span class="k">version</span><span class="v">' + esc(String(version.id || '-')) + '</span></div>' +
            '<div class="runtime-row"><span class="k">updated</span><span class="v">' + esc(String(version.created_at || payload.generated_at || '-')) + '</span></div>' +
          '</div>' +
        '</div>' +
        '<div class="baseline-toolbar">' +
          '<button id="btn_upstream_governance_refresh">' + esc(bilingualLabel('Refresh Governance')) + '</button>' +
          '<button id="btn_upstream_governance_copy">' + esc(bilingualLabel('Copy JSON')) + '</button>' +
          '<button id="btn_upstream_governance_save">' + esc(bilingualLabel('Save Governance')) + '</button>' +
        '</div>' +
        '<div class="settings-field">' +
          '<div class="settings-label">' + esc(bilingualLabel('Document JSON')) + '</div>' +
          '<textarea id="upstream_governance_text" class="settings-textarea baseline-preview">' + esc(preview) + '</textarea>' +
        '</div>';
      const refreshBtn = document.getElementById('btn_upstream_governance_refresh');
      if (refreshBtn) refreshBtn.onclick = function() { refreshUpstreamGovernance(); };
      const copyBtn = document.getElementById('btn_upstream_governance_copy');
      if (copyBtn) copyBtn.onclick = function() { copyUpstreamGovernanceJSON(); };
      const saveBtn = document.getElementById('btn_upstream_governance_save');
      if (saveBtn) saveBtn.onclick = function() { saveUpstreamGovernance(); };
      const editor = document.getElementById('upstream_governance_text');
      if (editor) editor.oninput = function(e) {
        state.upstreamGovernanceDirty = true;
        state.upstreamGovernanceText = String((e && e.target && e.target.value) || '');
      };
    }

    function renderRuntimeBaselinePanel() {
      const root = document.getElementById('runtime_baseline_panel');
      if (!root) return;
      const payload = state.runtimeBaseline;
      if (!payload) {
        root.innerHTML = '<h3>' + esc(bilingualLabel('Runtime Baseline')) + '</h3><div class="baseline-meta">' + esc(bilingualLabel('Loading runtime baseline...')) + '</div>';
        return;
      }
      if (payload.unavailable) {
        root.innerHTML = '<h3>' + esc(bilingualLabel('Runtime Baseline')) + '</h3><div class="settings-result"><span class="warn">' + esc(payload.error || bilingualLabel('Runtime baseline unavailable.')) + '</span></div>';
        return;
      }
      const current = payload.current || {};
      const defaults = payload.defaults || {};
      const mode = currentRuntimeBaselinePreviewMode();
      const preview = runtimeBaselinePreviewText(mode);
      root.innerHTML =
        '<h3>' + esc(bilingualLabel('Runtime Baseline')) + '</h3>' +
        '<p class="settings-help">' + esc(bilingualLabel('Inspect and export DB-backed runtime baseline bundles for team reuse.')) + '</p>' +
        '<div class="baseline-summary">' +
          '<div class="baseline-card">' +
            '<h4>' + esc(bilingualLabel('Current source')) + '</h4>' +
            '<div class="runtime-row"><span class="k">driver</span><span class="v">' + esc(String(payload.shared_state_driver || '-')) + '</span></div>' +
            '<div class="runtime-row"><span class="k">policy</span><span class="v">' + esc(String((((current.document_sources || {})['policy.active'])) || '-')) + '</span></div>' +
            '<div class="runtime-row"><span class="k">' + esc(bilingualLabel('Current version ids')) + '</span><span class="v">' + esc(runtimeBaselineVersionSummary(current)) + '</span></div>' +
          '</div>' +
          '<div class="baseline-card">' +
            '<h4>' + esc(bilingualLabel('Default source')) + '</h4>' +
            '<div class="runtime-row"><span class="k">policy</span><span class="v">' + esc(String((((defaults.document_sources || {})['policy.active'])) || '-')) + '</span></div>' +
            '<div class="runtime-row"><span class="k">schema</span><span class="v">' + esc(String(getPath(defaults, 'artifact_paths.schema_sql') || '-')) + '</span></div>' +
            '<div class="runtime-row"><span class="k">bundle</span><span class="v">' + esc(String(getPath(defaults, 'artifact_paths.runtime_seed_sql') || '-')) + '</span></div>' +
          '</div>' +
        '</div>' +
        '<div class="baseline-toolbar">' +
          '<select id="runtime_baseline_view">' +
            '<option value="current_bundle" ' + (mode === 'current_bundle' ? 'selected' : '') + '>' + esc(bilingualLabel('Current Bundle SQL')) + '</option>' +
            '<option value="default_bundle" ' + (mode === 'default_bundle' ? 'selected' : '') + '>' + esc(bilingualLabel('Default Bundle SQL')) + '</option>' +
            '<option value="current_docs" ' + (mode === 'current_docs' ? 'selected' : '') + '>' + esc(bilingualLabel('Current Documents JSON')) + '</option>' +
            '<option value="default_docs" ' + (mode === 'default_docs' ? 'selected' : '') + '>' + esc(bilingualLabel('Default Documents JSON')) + '</option>' +
          '</select>' +
          '<button id="btn_runtime_baseline_refresh">' + esc(bilingualLabel('Refresh Baseline')) + '</button>' +
          '<button id="btn_runtime_baseline_copy">' + esc(bilingualLabel('Copy Preview')) + '</button>' +
          '<button id="btn_runtime_baseline_download">' + esc(bilingualLabel('Download Preview')) + '</button>' +
        '</div>' +
        '<div class="baseline-meta">' + esc(bilingualLabel('Export current SQL after dashboard edits to seed another cluster or teammate environment.')) + '</div>' +
        '<div class="baseline-meta">' + esc(bilingualLabel('Generated')) + ': ' + esc(String(payload.generated_at || '-')) + '</div>' +
        '<div class="settings-field">' +
          '<div class="settings-label">' + esc(runtimeBaselinePreviewTitle(mode)) + '</div>' +
          '<textarea class="settings-textarea baseline-preview" readonly>' + esc(preview) + '</textarea>' +
        '</div>';
      const view = document.getElementById('runtime_baseline_view');
      if (view) {
        view.onchange = function(e) {
          state.runtimeBaselineView = String(e.target.value || 'current_bundle');
          renderRuntimeBaselinePanel();
        };
      }
      const refreshBtn = document.getElementById('btn_runtime_baseline_refresh');
      if (refreshBtn) refreshBtn.onclick = function() { refreshRuntimeBaseline(); };
      const copyBtn = document.getElementById('btn_runtime_baseline_copy');
      if (copyBtn) copyBtn.onclick = function() { copyRuntimeBaselinePreview(); };
      const downloadBtn = document.getElementById('btn_runtime_baseline_download');
      if (downloadBtn) downloadBtn.onclick = function() { downloadRuntimeBaselinePreview(); };
    }

    function fmtTime(v) {
      const s = String(v == null ? '' : v).trim();
      if (!s) return '-';
      const d = new Date(s);
      if (Number.isNaN(d.getTime())) return s;
      return d.toLocaleString();
    }

    function fmtPID(v) {
      const n = Number(v || 0);
      return n > 0 ? String(Math.trunc(n)) : '-';
    }

    function processHandoffLabel(v) {
      const raw = String(v || '').trim();
      switch (raw) {
        case 'active': return bi('active', '运行中');
        case 'starting_replacement': return bi('starting replacement', '启动替换实例');
        case 'draining_old': return bi('draining old worker', '旧实例排空中');
        case 'replacement_active': return bi('replacement active', '替换实例已接管');
        case 'restart_failed': return bi('restart failed', '重启失败');
        default: return raw || '-';
      }
    }

    function renderOpsRows(targetID, rows, trailingHTML) {
      const root = document.getElementById(targetID);
      if (!root) return;
      const body = (rows || []).map(function(row) {
        return '<div class="ops-row"><span class="k">' + esc(bilingualLabel(row[0])) + '</span><span class="v">' + esc(String(row[1])) + '</span></div>';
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
      return '<button class="btn-small" data-toggle-setting-key="' + esc(key) + '" data-toggle-next="' + esc(next) + '" data-toggle-label="' + esc(label) + '">' + esc(bilingualLabel(action)) + '</button>';
    }

    function renderChannelOperations() {
      const lipcEnabled = settingBool('channels.l_ipc.enabled', true);
      const lhttpEnabled = settingBool('channels.l_http.enabled', false);
      const chttpsEnabled = settingBool('channels.c_https.enabled', false);
      const mitmEnabled = settingBool('channels.c_https.mitm_enabled', false);
      const hostGuardEnabled = settingBool('host_guard.enabled', false);
      const hostMode = String(((state.settings && state.settings.values) || {})['host_guard.mode'] || 'enforce');

      const lipc = channelSnapshot('L-IPC');
      const lhttp = channelSnapshot('L-HTTP');
      const chttps = channelSnapshot('C-HTTPS');
      const hostGuard = channelSnapshot('HOST-GUARD');
      const channelSystem = getPath(state.overview, 'system.channels') || {};
      const lipcSystem = channelSystem.l_ipc || {};
      const lhttpSystem = channelSystem.l_http || {};
      const chttpsSystem = channelSystem.c_https || {};
      const hostGuardSystem = channelSystem.host_guard || {};
      const hostSystem = getPath(state.overview, 'system.host_guard') || {};
      const tail =
        '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;display:grid;gap:6px;">' +
          '<div class="ops-row"><span class="k">' + esc(bilingualLabel('L-IPC Control')) + '</span><span class="v">' + toggleButton('channels.l_ipc.enabled', lipcEnabled, 'L-IPC') + '</span></div>' +
          '<div class="ops-row"><span class="k">' + esc(bilingualLabel('L-HTTP Control')) + '</span><span class="v">' + toggleButton('channels.l_http.enabled', lhttpEnabled, 'L-HTTP') + '</span></div>' +
          '<div class="ops-row"><span class="k">' + esc(bilingualLabel('C-HTTPS Control')) + '</span><span class="v">' + toggleButton('channels.c_https.enabled', chttpsEnabled, 'C-HTTPS') + '</span></div>' +
          '<div class="ops-row"><span class="k">' + esc(bilingualLabel('MITM Control')) + '</span><span class="v">' + toggleButton('channels.c_https.mitm_enabled', mitmEnabled, 'MITM') + '</span></div>' +
          '<div class="ops-row"><span class="k">' + esc(bilingualLabel('Host Guard Control')) + '</span><span class="v">' + toggleButton('host_guard.enabled', hostGuardEnabled, 'Host Guard') + '</span></div>' +
          '<div style="color:var(--muted);font-size:11px;">' + esc(bilingualLabel('channel toggles are applied live when runtime whitelist allows it')) + '</div>' +
        '</div>';
      renderOpsRows('ops_channels', [
        ['L-IPC enabled', lipcEnabled],
        ['L-IPC qps', formatValue(lipc.qps || 0, 'number:2')],
        ['L-IPC deny_rate', formatValue(lipc.deny_rate || 0, 'percent:2')],
        ['L-IPC processed_24h', formatValue(lipc.processed_24h || 0, 'int')],
        ['L-IPC status', String(lipcSystem.runtime_status || '-')],
        ['L-IPC last_error', String(lipcSystem.last_error || '-')],
        ['L-HTTP enabled', lhttpEnabled],
        ['L-HTTP qps', formatValue(lhttp.qps || 0, 'number:2')],
        ['L-HTTP deny_rate', formatValue(lhttp.deny_rate || 0, 'percent:2')],
        ['L-HTTP processed_24h', formatValue(lhttp.processed_24h || 0, 'int')],
        ['L-HTTP status', String(lhttpSystem.runtime_status || '-')],
        ['L-HTTP last_error', String(lhttpSystem.last_error || '-')],
        ['C-HTTPS enabled', chttpsEnabled],
        ['C-HTTPS qps', formatValue(chttps.qps || 0, 'number:2')],
        ['C-HTTPS deny_rate', formatValue(chttps.deny_rate || 0, 'percent:2')],
        ['C-HTTPS processed_24h', formatValue(chttps.processed_24h || 0, 'int')],
        ['C-HTTPS status', String(chttpsSystem.runtime_status || '-')],
        ['C-HTTPS last_error', String(chttpsSystem.last_error || '-')],
        ['MITM enabled', mitmEnabled],
        ['Host Guard enabled', hostGuardEnabled],
        ['Host Guard mode', hostMode],
        ['Host Guard qps', formatValue(hostGuard.qps || 0, 'number:2')],
        ['Host Guard deny_rate', formatValue(hostGuard.deny_rate || 0, 'percent:2')],
        ['Host Guard processed_24h', formatValue(hostGuard.processed_24h || 0, 'int')],
        ['Host Guard status', String(hostGuardSystem.runtime_status || '-')],
        ['Host Guard last_error(channel)', String(hostGuardSystem.last_error || '-')],
        ['Host Guard coverage', String(hostSystem.coverage || '-')],
        ['Host Guard privileged', String(!!hostSystem.privileged)],
        ['Host Guard last_event', fmtTime(hostSystem.last_event_at)],
        ['Host Guard last_error', String(hostSystem.last_error || '-')]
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
        const applied = Array.isArray(result && result.applied_runtime_fields) ? result.applied_runtime_fields : [];
        const restart = Array.isArray(result && result.restart_required_fields) ? result.restart_required_fields : [];
        if (applied.includes(key)) {
          renderStatus(bi(label + ' set to ' + String(nextValue) + ' (live applied).', label + ' 已设置为 ' + String(nextValue) + '（已热更新）'));
        } else if (restart.includes(key)) {
          renderStatus(bi(label + ' set to ' + String(nextValue) + ' (restart required).', label + ' 已设置为 ' + String(nextValue) + '（需要重启）'), 'warn');
        } else {
          renderStatus(bi(label + ' set to ' + String(nextValue) + '.', label + ' 已设置为 ' + String(nextValue) + '。'));
        }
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
              const repo = String(item && item.repo_path || '-');
              const proto = String(item && item.protocol || 'other');
              const ingress = String(item && item.ingress_mode || '-');
              const provider = String(item && item.provider || '-');
              const apiKey = String(item && item.api_key || '-');
              const blocked = !!(item && item.blocked);
              const input = Number(item && item.input_tokens || 0);
              const output = Number(item && item.output_tokens || 0);
              const total = Number(item && item.total_usd || 0);
              const model = String(item && item.model || '-');
              const stateLabel = blocked ? ' ' + bilingualLabel('BLOCKED') : '';
              const left = sid + ' [' + proto + '/' + ingress + ']' + stateLabel;
              const right = '$' + total.toFixed(4) + ' in:' + Math.trunc(input) + ' out:' + Math.trunc(output) + ' model:' + model + ' provider:' + provider + ' key:' + apiKey + ' repo:' + repo;
              return '<div class="ops-row"><span class="k">' + esc(left) + '</span><span class="v">' + esc(right) + '</span></div>';
            }).join('') +
            (costSessions.length > 30 ? '<div style="color:var(--muted);">' + esc(bilingualLabel('... showing top 30 sessions by cost')) + '</div>' : '') +
          '</div>'
        : '<div style="margin-top:6px;color:var(--muted);">' + esc(bilingualLabel('No session cost records yet')) + '</div>';
      renderOpsRows('ops_cost_sessions', [
        ['enabled', cost.enabled],
        ['budget_usd', formatValue(cost.budget_usd || 0, 'number:4')],
        ['total_usd', formatValue(cost.total_usd || 0, 'number:4')],
        ['active_sessions', cost.active_sessions || 0],
        ['blocked_sessions', cost.blocked_sessions || 0]
      ], costTail);
      const costRepos = Array.isArray(cost.repos) ? cost.repos.slice() : [];
      costRepos.sort(function(a, b) {
        const x = Number(a && a.total_usd ? a.total_usd : 0);
        const y = Number(b && b.total_usd ? b.total_usd : 0);
        if (x === y) {
          return String(b && b.last_seen || '').localeCompare(String(a && a.last_seen || ''));
        }
        return y - x;
      });
      const repoTail = costRepos.length
        ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;">' +
            costRepos.slice(0, 20).map(function(item) {
              const repo = String(item && item.repo_path || '-');
              const sessions = Number(item && item.sessions || 0);
              const blockedSessions = Number(item && item.blocked_sessions || 0);
              const input = Number(item && item.input_tokens || 0);
              const output = Number(item && item.output_tokens || 0);
              const total = Number(item && item.total_usd || 0);
              const left = repo;
              const right = '$' + total.toFixed(4) + ' sessions:' + Math.trunc(sessions) + ' blocked:' + Math.trunc(blockedSessions) + ' in:' + Math.trunc(input) + ' out:' + Math.trunc(output);
              return '<div class="ops-row"><span class="k">' + esc(left) + '</span><span class="v">' + esc(right) + '</span></div>';
            }).join('') +
            (costRepos.length > 20 ? '<div style="color:var(--muted);">' + esc(bilingualLabel('... showing top 20 repos by cost')) + '</div>' : '') +
          '</div>'
        : '<div style="margin-top:6px;color:var(--muted);">' + esc(bilingualLabel('No repo cost records yet')) + '</div>';
      renderOpsRows('ops_cost_repos', [
        ['active_repos', cost.active_repos || 0]
      ], repoTail);
      const costKeys = Array.isArray(cost.api_keys) ? cost.api_keys.slice() : [];
      costKeys.sort(function(a, b) {
        const x = Number(a && a.total_usd ? a.total_usd : 0);
        const y = Number(b && b.total_usd ? b.total_usd : 0);
        if (x === y) {
          return String(b && b.last_seen || '').localeCompare(String(a && a.last_seen || ''));
        }
        return y - x;
      });
      const keyTail = costKeys.length
        ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;">' +
            costKeys.slice(0, 30).map(function(item) {
              const provider = String(item && item.provider || 'unknown');
              const key = String(item && item.api_key || '-');
              const blocked = !!(item && item.blocked);
              const input = Number(item && item.input_tokens || 0);
              const output = Number(item && item.output_tokens || 0);
              const total = Number(item && item.total_usd || 0);
              const sessions = Number(item && item.sessions || 0);
              const stateLabel = blocked ? ' ' + bilingualLabel('BLOCKED') : '';
              const left = provider + ' :: ' + key + stateLabel;
              const right = '$' + total.toFixed(4) + ' sessions:' + Math.trunc(sessions) + ' in:' + Math.trunc(input) + ' out:' + Math.trunc(output);
              return '<div class="ops-row"><span class="k">' + esc(left) + '</span><span class="v">' + esc(right) + '</span></div>';
            }).join('') +
            (costKeys.length > 30 ? '<div style="color:var(--muted);">' + esc(bilingualLabel('... showing top 30 api keys by cost')) + '</div>' : '') +
          '</div>'
        : '<div style="margin-top:6px;color:var(--muted);">' + esc(bilingualLabel('No api key cost records yet')) + '</div>';
      renderOpsRows('ops_cost_keys', [
        ['active_api_keys', cost.active_api_keys || 0],
        ['blocked_api_keys', cost.blocked_api_keys || 0]
      ], keyTail);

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
      const handoffs = Array.isArray(process.handoff_events) ? process.handoff_events : [];
      const handoffTail = handoffs.length
        ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;">' +
            '<div style="margin-bottom:4px;color:var(--muted);">Recent handoffs</div>' +
            handoffs.slice(-6).reverse().map(function(ev) {
              const reason = ev.reason ? (' :: ' + ev.reason) : '';
              const route = ' old=' + fmtPID(ev.previous_worker_pid) + ' new=' + fmtPID(ev.replacement_pid || ev.worker_pid);
              const note = ev.error ? (' :: ' + ev.error) : '';
              return '<div class="ops-row"><span class="k">' + esc(fmtTime(ev.timestamp) + ' ' + processHandoffLabel(ev.status)) + '</span><span class="v">' + esc(route + reason + note) + '</span></div>';
            }).join('') +
          '</div>'
        : '';
      const reloadTail = reloads.length
        ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;">' +
            '<div style="margin-bottom:4px;color:var(--muted);">Recent reloads</div>' +
            reloads.slice(-8).reverse().map(function(ev) {
              const ok = ev.success ? 'OK' : 'ERR';
              const note = ev.error ? (' ' + ev.error) : '';
              return '<div class="ops-row"><span class="k">' + esc(fmtTime(ev.timestamp) + ' ' + ev.source) + '</span><span class="v">' + esc(ok + note) + '</span></div>';
            }).join('') +
          '</div>'
        : '';
      renderOpsRows('ops_process', [
        ['started_at', fmtTime(process.started_at)],
        ['worker_pid', fmtPID(process.worker_pid)],
        ['worker_started_at', fmtTime(process.worker_started_at)],
        ['handoff_status', processHandoffLabel(process.handoff_status)],
        ['handoff_reason', process.handoff_reason || '-'],
        ['previous_worker_pid', fmtPID(process.previous_worker_pid)],
        ['replacement_worker_pid', fmtPID(process.replacement_worker_pid)],
        ['handoff_requested_at', fmtTime(process.handoff_requested_at)],
        ['handoff_completed_at', fmtTime(process.handoff_completed_at)],
        ['handoff_error', process.handoff_error || '-'],
        ['child_pid', fmtPID(process.child_pid)],
        ['child_started_at', fmtTime(process.child_started_at)],
        ['child_exited', process.child_exited],
        ['child_exited_at', fmtTime(process.child_exited_at)],
        ['child_exit_error', process.child_exit_error || '-'],
        ['reload_count', process.reload_count || 0],
        ['last_reload_at', fmtTime(process.last_reload_at)]
      ], handoffTail + reloadTail);

      const clusterSupport = system.cluster_support || {};
      const clusterOps = system.cluster_operations || {};
      const stateCounts = clusterOps.state_counts || {};
      const supportWarnings = Array.isArray(clusterSupport.warnings) ? clusterSupport.warnings : [];
      const supportTail = supportWarnings.length
        ? '<div style="margin-top:6px;color:var(--warn);">' + supportWarnings.map(function(item) { return '<div>' + esc(String(item || '')) + '</div>'; }).join('') + '</div>'
        : '';
      renderOpsRows('ops_cluster_support', [
        ['enabled', clusterSupport.enabled],
        ['supported_topology', clusterSupport.supported_topology],
        ['shared_state_driver', clusterSupport.shared_state_driver || '-'],
        ['coordination_driver', clusterSupport.coordination_driver || '-'],
        ['warning_count', supportWarnings.length]
      ], supportTail);

      const versions = Array.isArray(clusterOps.recent_config_versions) ? clusterOps.recent_config_versions : [];
      const approvals = Array.isArray(clusterOps.recent_approval_history) ? clusterOps.recent_approval_history : [];
      const clusterTail =
        (versions.length ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;"><div style="margin-bottom:4px;color:var(--muted);">' + esc(bilingualLabel('Recent config versions')) + '</div>' + versions.slice(0, 6).map(function(item) { return '<div class="ops-row"><span class="k">' + esc(String(item.version || '-')) + '</span><span class="v">' + esc(fmtTime(item.applied_at) + ' @ ' + String(item.node_id || '-')) + '</span></div>'; }).join('') + '</div>' : '') +
        (approvals.length ? '<div style="margin-top:6px;border-top:1px dashed var(--line);padding-top:6px;"><div style="margin-bottom:4px;color:var(--muted);">' + esc(bilingualLabel('Recent approvals')) + '</div>' + approvals.slice(0, 6).map(function(item) { return '<div class="ops-row"><span class="k">' + esc(String(item.request_id || '-')) + '</span><span class="v">' + esc(String(item.status || '-') + ' · ' + fmtTime(item.updated_at || item.created_at)) + '</span></div>'; }).join('') + '</div>' : '');
      renderOpsRows('ops_cluster_coordination', [
        ['cluster_id', clusterOps.cluster_id || '-'],
        ['node_count', clusterOps.node_count || 0],
        ['ready_nodes', stateCounts.READY || 0],
        ['draining_nodes', stateCounts.DRAINING || 0],
        ['stale_nodes', clusterOps.stale_nodes || stateCounts.STALE || 0],
        ['pending_approvals', clusterOps.pending_approval_count || 0],
        ['max_heartbeat_lag_seconds', clusterOps.max_heartbeat_lag_seconds || 0]
      ], clusterTail);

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

    function refreshCostFilterOptions(sessions) {
      const slices = costSessionSlices(sessions);
      const update = function(id, label, values, selected) {
        const node = document.getElementById(id);
        if (!node) return;
        const known = ['ALL'].concat(values || []);
        node.innerHTML = known.map(function(v) {
          return '<option value="' + esc(v) + '">' + esc(bilingualLabel(v === 'ALL' ? label : v)) + '</option>';
        }).join('');
        node.value = known.includes(selected) ? selected : 'ALL';
      };
      update('cost_deployment_mode', 'Deployment: ALL', uniqueTrafficValues((slices || []).map(function(item) {
        return {deployment_mode: auditDeploymentMode(item)};
      }), 'deployment_mode'), state.costDeploymentMode);
      update('cost_ingress_mode', 'Ingress: ALL', uniqueTrafficValues((slices || []).map(function(item) {
        return {ingress_mode: String(item && item.ingress_mode || '').trim()};
      }), 'ingress_mode'), state.costIngressMode);
    }

    function joinList(values, limit) {
      const items = Array.isArray(values) ? values.filter(Boolean).map(function(item) {
        return String(item).trim();
      }).filter(Boolean) : [];
      if (!items.length) return '-';
      const max = Math.max(1, Number(limit) || 3);
      if (items.length <= max) return items.join(', ');
      return items.slice(0, max).join(', ') + ' +' + String(items.length - max);
    }

    function policyKindBadge(kind) {
      const raw = String(kind || '').trim().toLowerCase();
      if (raw === 'exception') return '<span class="badge approve">' + esc(bilingualLabel('exception')) + '</span>';
      return '<span class="badge hot">' + esc(bilingualLabel(raw || 'guardrail')) + '</span>';
    }

    function policyStatusBadge(status) {
      const raw = String(status || '').trim().toLowerCase();
      let cls = 'approve';
      if (raw === 'validated') cls = 'hot';
      if (raw === 'tested' || raw === 'applied') cls = 'allow';
      if (raw === 'dismissed') cls = 'deny';
      return '<span class="badge ' + cls + '">' + esc(bilingualLabel(raw || '-')) + '</span>';
    }

    function policySuggestionApplied(item) {
      return Number(item && item.applied_version_id || 0) > 0 || String(item && item.status || '').trim().toLowerCase() === 'applied';
    }

    function policySuggestionDismissed(item) {
      return String(item && item.status || '').trim().toLowerCase() === 'dismissed';
    }

    function policyNextActionMeta(item) {
      const applied = policySuggestionApplied(item);
      const dismissed = policySuggestionDismissed(item);
      if (dismissed) {
        return {
          action: '',
          tone: 'deny',
          shortLabel: bi('Closed', '已关闭'),
          title: bi('Suggestion dismissed', '建议已忽略'),
          copy: bi('This suggestion has been closed. Keep it as audit evidence or create a fresh suggestion from new traffic.', '这条建议已关闭。可保留为审计证据，或基于新流量再创建新建议。'),
          note: String(item && item.dismissed_reason || '').trim()
            ? bi('Dismiss reason: ', '忽略原因：') + String(item && item.dismissed_reason || '')
            : bi('Dismissed suggestions remain visible for audit traceability.', '已忽略的建议仍会保留，方便审计追踪。')
        };
      }
      if (applied) {
        return {
          action: '',
          tone: 'allow',
          shortLabel: bi('Applied', '已应用'),
          title: bi('Suggestion applied', '建议已应用'),
          copy: bi('The draft has already been promoted into the active policy set.', '该草稿已经提升为活动策略的一部分。'),
          note: bi('Applied version: ', '已应用版本：') + '#' + String(Number(item && item.applied_version_id || 0))
        };
      }
      if (!(item && item.validation_ok)) {
        return {
          action: 'validate',
          tone: 'warn',
          shortLabel: bi('Validate', '校验'),
          buttonLabel: bi('1. Validate Draft', '1. 校验草稿'),
          title: bi('Next: validate the draft', '下一步：校验草稿'),
          copy: bi('Check YAML merge and policy validation first. Validation failures will show up in the report below.', '先检查 YAML 合并和策略校验。校验失败的细节会出现在下方报告中。'),
          note: bi('Save the draft after edits. Saving clears old validation and test results.', '修改后先保存草稿。保存会清空旧的校验和测试结果。')
        };
      }
      if (!(item && item.test_ok)) {
        return {
          action: 'test',
          tone: 'warn',
          shortLabel: bi('Run Tests', '运行测试'),
          buttonLabel: bi('2. Run Tests', '2. 运行测试'),
          title: bi('Next: run tests', '下一步：运行测试'),
          copy: bi('Validation passed. Run tests against bundled scenarios before touching the active policy.', '校验已通过。请先跑内置测试场景，再去修改活动策略。'),
          note: bi('If tests fail, adjust the draft YAML or insertion point, save again, then re-run validation.', '若测试失败，请调整 YAML 或插入位置，重新保存后再做校验。')
        };
      }
      return {
        action: 'apply',
        tone: 'allow',
        shortLabel: bi('Apply', '应用'),
        buttonLabel: bi('3. Apply Policy', '3. 应用策略'),
        title: bi('Next: apply the change', '下一步：应用变更'),
        copy: bi('Validation and tests both passed. Applying now will create a new policy version and reload the runtime.', '校验和测试都已通过。现在应用会生成新的策略版本，并重载运行时。'),
        note: bi('Use dismiss only if this suggestion should not be promoted at all.', '只有在这条建议不应被采纳时，才使用忽略。')
      };
    }

    function policyWorkflowSteps(item) {
      const applied = policySuggestionApplied(item);
      const dismissed = policySuggestionDismissed(item);
      const validationOK = !!(item && item.validation_ok);
      const testOK = !!(item && item.test_ok);
      const activeStep = dismissed || applied
        ? 'done'
        : (!validationOK ? 'validate' : (!testOK ? 'test' : 'apply'));
      return [
        {
          index: 1,
          title: bi('Review Evidence', '查看证据'),
          copy: bi('Confirm why this suggestion exists by checking repo, request, decision, and reason.', '先看 repo、request、decision 和 reason，确认这条建议为什么出现。'),
          state: 'done'
        },
        {
          index: 2,
          title: bi('Adjust Draft', '调整草稿'),
          copy: bi('Edit summary, review note, insertion point, and draft YAML before checks begin.', '在校验开始前，先修改摘要、审核备注、插入位置和草稿 YAML。'),
          state: 'done'
        },
        {
          index: 3,
          title: bi('Validate', '校验'),
          copy: bi('Run validation to catch syntax, merge, or policy-structure issues.', '运行校验，检查语法、合并或策略结构问题。'),
          state: validationOK || applied || dismissed ? 'done' : (activeStep === 'validate' ? 'current' : 'pending')
        },
        {
          index: 4,
          title: bi('Run Tests', '运行测试'),
          copy: bi('Execute bundled policy tests after validation passes.', '校验通过后，再执行内置策略测试。'),
          state: testOK || applied || dismissed ? 'done' : (activeStep === 'test' ? 'current' : 'pending')
        },
        {
          index: 5,
          title: bi('Apply or Dismiss', '应用或忽略'),
          copy: dismissed
            ? bi('This suggestion was dismissed and kept for audit traceability.', '这条建议已忽略，并保留用于审计追踪。')
            : bi('Apply only after checks pass. If it is not worth keeping, dismiss it with a reason.', '只有检查通过后再应用；如果不值得保留，就填写原因后忽略。'),
          state: applied || dismissed ? 'done' : (activeStep === 'apply' ? 'current' : 'pending')
        }
      ];
    }

    function renderPolicyWorkflowGuide(item) {
      const steps = item ? policyWorkflowSteps(item) : [
        {
          index: 1,
          title: bi('Pick a Suggestion', '选择一条建议'),
          copy: bi('Choose a record from the left queue. Suggestions come from GUARD or RELAX actions in audits and traffic logs.', '先从左侧队列选择一条记录。建议来自审计或流量日志中的 GUARD / RELAX 操作。'),
          state: 'current'
        },
        {
          index: 2,
          title: bi('Review Evidence', '查看证据'),
          copy: bi('Read the repo, request, and reason so you know why the suggestion was created.', '阅读 repo、request 和 reason，明确建议的来源。'),
          state: 'pending'
        },
        {
          index: 3,
          title: bi('Edit Draft', '编辑草稿'),
          copy: bi('Adjust summary, note, insertion point, and YAML to match your intended policy change.', '调整摘要、备注、插入位置和 YAML，让它匹配你想要的策略变更。'),
          state: 'pending'
        },
        {
          index: 4,
          title: bi('Validate and Test', '校验并测试'),
          copy: bi('Run validation first, then tests. Fix the draft if either report shows problems.', '先跑校验，再跑测试；如果报告有问题，就继续修改草稿。'),
          state: 'pending'
        },
        {
          index: 5,
          title: bi('Apply or Dismiss', '应用或忽略'),
          copy: bi('Apply only when the reports are clean enough. Otherwise dismiss with a clear reason.', '只有在报告足够干净时才应用；否则填写明确原因后忽略。'),
          state: 'pending'
        }
      ];
      const next = policyNextActionMeta(item);
      const workflowHTML = steps.map(function(step) {
        return '<div class="policy-workflow-step ' + esc(step.state) + '">' +
          '<span class="policy-workflow-index">' + esc(String(step.index)) + '</span>' +
          '<div class="policy-workflow-body">' +
            '<div class="policy-workflow-title">' + esc(step.title) + '</div>' +
            '<div class="policy-workflow-copy">' + esc(step.copy) + '</div>' +
          '</div>' +
        '</div>';
      }).join('');
      if (!item) {
        return '<div class="policy-guide-grid">' +
          '<section class="policy-guide-card">' +
            '<div class="policy-editor-title"><div class="title">' + esc(bi('How to use Policy Ops', '如何使用策略运维')) + '</div><div class="policy-editor-copy">' + esc(bi('This area is for reviewing evidence-driven suggestions before they touch the active policy.', '这里用于审核基于证据生成的策略建议，只有通过审核后才会影响活动策略。')) + '</div></div>' +
            '<div class="policy-workflow-list">' + workflowHTML + '</div>' +
          '</section>' +
          '<section class="policy-next-card">' +
            '<div class="policy-next-kicker">' + esc(bi('Start Here', '从这里开始')) + '</div>' +
            '<div class="policy-next-title">' + esc(bi('Select a suggestion from the left queue', '先从左侧队列选择一条建议')) + '</div>' +
            '<div class="policy-next-copy">' + esc(bi('Suggestions are created from GUARD or RELAX actions in Audit Timeline and Traffic Logs. Once selected, the dashboard will tell you the next recommended step.', '建议来自 Audit Timeline 和 Traffic Logs 里的 GUARD / RELAX 操作。选中后，控制台会直接告诉你下一步该做什么。')) + '</div>' +
            '<div class="policy-action-note">' + esc(bi('No active suggestion is selected right now.', '当前还没有选中任何建议。')) + '</div>' +
          '</section>' +
        '</div>';
      }
      const primaryAction = next.action
        ? '<button class="btn-primary ' + esc(next.tone || '') + '" data-policy-action="' + esc(next.action) + '">' + esc(next.buttonLabel || next.title || '-') + '</button>'
        : '';
      const dismissDisabled = (policySuggestionApplied(item) || policySuggestionDismissed(item)) ? ' disabled' : '';
      return '<div class="policy-guide-grid">' +
        '<section class="policy-guide-card">' +
          '<div class="policy-editor-title"><div class="title">' + esc(bi('Review Flow', '审核流程')) + '</div><div class="policy-editor-copy">' + esc(bi('Follow the steps in order. The highlighted step is the one that should happen next.', '按照顺序执行。高亮步骤就是当前最推荐的下一步。')) + '</div></div>' +
          '<div class="policy-workflow-list">' + workflowHTML + '</div>' +
        '</section>' +
        '<section class="policy-next-card">' +
          '<div class="policy-next-kicker">' + esc(bi('Recommended Next Action', '推荐下一步')) + '</div>' +
          '<div class="policy-next-title">' + esc(next.title || '-') + '</div>' +
          '<div class="policy-next-copy">' + esc(next.copy || '-') + '</div>' +
          '<div class="policy-badge-row">' +
            policyStatusBadge(item.status) +
            policyKindBadge(item.kind) +
            ((item && item.validation_ok) ? '<span class="badge allow">' + esc(bi('validated', '已校验')) + '</span>' : '<span class="badge approve">' + esc(bi('validation pending', '待校验')) + '</span>') +
            ((item && item.test_ok) ? '<span class="badge allow">' + esc(bi('tested', '已测试')) + '</span>' : '<span class="badge approve">' + esc(bi('tests pending', '待测试')) + '</span>') +
          '</div>' +
          '<div class="policy-action-stack">' +
            '<div class="action-row">' +
              '<button class="btn-small" data-policy-action="save">' + esc(bi('Save Draft', '保存草稿')) + '</button>' +
              primaryAction +
              '<button class="btn-small deny" data-policy-action="dismiss"' + dismissDisabled + '>' + esc(bi('Dismiss', '忽略')) + '</button>' +
            '</div>' +
            '<div class="policy-action-note">' + esc(next.note || '') + '</div>' +
            '<div class="policy-field"><label for="policy_dismiss_reason">' + esc(bi('Dismiss Reason', '忽略原因')) + '</label><input id="policy_dismiss_reason" class="policy-input" value="' + esc(String(item && item.dismissed_reason || '')) + '" placeholder="' + esc(bi('required for dismiss', '忽略时必填')) + '" /></div>' +
          '</div>' +
        '</section>' +
      '</div>';
    }

    function ensureSelectedPolicySuggestion() {
      const items = Array.isArray(state.policySuggestions) ? state.policySuggestions : [];
      if (!items.length) {
        state.selectedPolicySuggestionID = 0;
        return null;
      }
      const want = Number(state.selectedPolicySuggestionID || 0);
      const found = items.find(function(item) {
        return Number(item && item.id || 0) === want;
      });
      if (found) return found;
      state.selectedPolicySuggestionID = Number(items[0] && items[0].id || 0);
      return items[0];
    }

    function currentPolicySuggestion() {
      return ensureSelectedPolicySuggestion();
    }

    function policyVersionTabs() {
      return [
        {
          id: 'config',
          title: bi('Config Versions', '配置版本'),
          hint: bi('Runtime settings saves, patches, and rollbacks', '运行时设置保存、补丁与回滚'),
          bodyTitle: bi('Runtime Config History', '运行时配置历史'),
          bodyCopy: bi('Track config saves and inspect which fields changed, applied live, or still require restart.', '跟踪配置保存记录，并查看哪些字段已热应用、哪些字段仍需重启。'),
          rows: Array.isArray(state.configVersions) ? state.configVersions : [],
          emptyLabel: 'config'
        },
        {
          id: 'policy',
          title: bi('Policy Versions', '策略版本'),
          hint: bi('Evidence-driven rule updates and rollbacks', '基于证据的规则更新与回滚'),
          bodyTitle: bi('Policy Rule History', '策略规则历史'),
          bodyCopy: bi('Review applied policy edits, the affected fields, and whether any change requires restart.', '查看已应用的策略编辑、受影响字段，以及是否存在需要重启的变更。'),
          rows: Array.isArray(state.policyVersions) ? state.policyVersions : [],
          emptyLabel: 'policy'
        }
      ];
    }

    function normalizePolicyVersionTab(tabID, tabs) {
      const list = Array.isArray(tabs) ? tabs : [];
      const target = String(tabID || '').trim();
      if (target && list.some(function(tab) { return tab.id === target; })) return target;
      return list.length ? String(list[0].id || 'config') : 'config';
    }

    function applyPolicyVersionTabSelection(root) {
      const host = root || document.getElementById('policy_versions_workspace');
      if (!host) return;
      const activeID = String(state.policyVersionTab || '');
      host.querySelectorAll('[data-version-tab]').forEach(function(node) {
        const isActive = String(node.getAttribute('data-version-tab') || '') === activeID;
        node.classList.toggle('active', isActive);
        node.setAttribute('aria-pressed', isActive ? 'true' : 'false');
      });
      host.querySelectorAll('[data-version-pane]').forEach(function(node) {
        const isActive = String(node.getAttribute('data-version-pane') || '') === activeID;
        node.classList.toggle('active', isActive);
      });
    }

    function bindPolicyVersionTabs(root) {
      const host = root || document.getElementById('policy_versions_workspace');
      if (!host) return;
      host.querySelectorAll('[data-version-tab]').forEach(function(node) {
        node.onclick = function() {
          state.policyVersionTab = String(node.getAttribute('data-version-tab') || '');
          applyPolicyVersionTabSelection(host);
        };
      });
    }

    function policyVersionStats(rows) {
      const items = Array.isArray(rows) ? rows : [];
      const sourceSet = new Set();
      const changedSet = new Set();
      let restartCount = 0;
      let latestTime = 0;
      let latestLabel = '-';
      items.forEach(function(item) {
        const source = String(item && item.source || '').trim();
        if (source) sourceSet.add(source);
        (Array.isArray(item && item.changed_fields) ? item.changed_fields : []).forEach(function(field) {
          const key = String(field || '').trim();
          if (key) changedSet.add(key);
        });
        if (Array.isArray(item && item.restart_fields) && item.restart_fields.length) {
          restartCount += 1;
        }
        const createdAt = String(item && item.created_at || '');
        const ts = createdAt ? new Date(createdAt).getTime() : 0;
        if (Number.isFinite(ts) && ts > latestTime) {
          latestTime = ts;
          latestLabel = fmtTime(createdAt);
        }
      });
      return {
        count: items.length,
        sourceCount: sourceSet.size,
        changedFieldCount: changedSet.size,
        restartCount: restartCount,
        latestLabel: latestLabel
      };
    }

    function versionMetric(label, value) {
      return '<div class="version-metric"><div class="k">' + esc(label) + '</div><div class="v">' + esc(String(value == null || value === '' ? '-' : value)) + '</div></div>';
    }

    function versionFieldLine(label, items, badgeClass) {
      const list = Array.isArray(items) ? items.filter(Boolean) : [];
      const safeLabel = esc(label);
      if (!list.length) {
        return '<div class="version-field-line"><span class="badge ' + esc(badgeClass || '') + '">' + safeLabel + ' 0</span><div class="list">-</div></div>';
      }
      return '<div class="version-field-line"><span class="badge ' + esc(badgeClass || '') + '">' + safeLabel + ' ' + esc(String(list.length)) + '</span><div class="list" title="' + esc(joinList(list, 24)) + '">' + esc(joinList(list, 6)) + '</div></div>';
    }

    function renderPolicyVersionWorkspace() {
      const root = document.getElementById('policy_versions_workspace');
      if (!root) return;
      const tabs = policyVersionTabs();
      state.policyVersionTab = normalizePolicyVersionTab(state.policyVersionTab, tabs);
      const totalRows = tabs.reduce(function(sum, tab) { return sum + tab.rows.length; }, 0);
      const totalRestart = tabs.reduce(function(sum, tab) {
        return sum + policyVersionStats(tab.rows).restartCount;
      }, 0);
      const allRows = tabs.reduce(function(out, tab) {
        return out.concat(tab.rows);
      }, []);
      const latestOverall = policyVersionStats(allRows).latestLabel;
      const parts = [];
      parts.push('<div class="version-workspace">');
      parts.push('<div class="version-overview">' +
        versionMetric(bi('Total Versions', '总版本数'), String(totalRows)) +
        versionMetric(bi('Config Versions', '配置版本'), String((Array.isArray(state.configVersions) ? state.configVersions : []).length)) +
        versionMetric(bi('Policy Versions', '策略版本'), String((Array.isArray(state.policyVersions) ? state.policyVersions : []).length)) +
        versionMetric(bi('Restart Gates', '需重启版本'), String(totalRestart)) +
        versionMetric(bi('Latest Activity', '最近活动'), latestOverall) +
      '</div>');
      parts.push('<div class="version-tabbar" role="tablist" aria-label="' + esc(bi('Version sections', '版本分区')) + '">');
      tabs.forEach(function(tab) {
        parts.push(
          '<button class="version-tab" type="button" data-version-tab="' + esc(tab.id) + '" role="tab">' +
            '<div class="version-tab-head"><span>' + esc(tab.title) + '</span><span class="access-count">' + esc(String(tab.rows.length)) + '</span></div>' +
            '<div class="version-tab-copy">' + esc(tab.hint) + '</div>' +
          '</button>'
        );
      });
      parts.push('</div>');
      tabs.forEach(function(tab) {
        const stats = policyVersionStats(tab.rows);
        parts.push('<section class="version-pane" data-version-pane="' + esc(tab.id) + '">');
        parts.push('<div class="version-overview">' +
          versionMetric(bi('Versions', '版本数'), String(stats.count)) +
          versionMetric(bi('Sources', '来源数'), String(stats.sourceCount)) +
          versionMetric(bi('Changed Fields', '变更字段'), String(stats.changedFieldCount)) +
          versionMetric(bi('Restart Gates', '需重启版本'), String(stats.restartCount)) +
          versionMetric(bi('Latest', '最近版本'), stats.latestLabel) +
        '</div>');
        parts.push(
          '<section class="version-card">' +
            '<div class="version-card-head">' +
              '<div class="version-card-title">' +
                '<div class="title">' + esc(tab.bodyTitle) + '</div>' +
                '<div class="version-card-copy">' + esc(tab.bodyCopy) + '</div>' +
              '</div>' +
              '<span class="access-count">' + esc(String(tab.rows.length)) + '</span>' +
            '</div>' +
            '<div class="table-wrap">' +
              '<table class="version-table">' +
                '<thead><tr>' +
                  '<th>' + esc(bi('Created', '创建时间')) + '</th>' +
                  '<th>' + esc(bi('Source', '来源')) + '</th>' +
                  '<th>' + esc(bi('Summary', '摘要')) + '</th>' +
                  '<th>' + esc(bi('Field Delta', '字段变化')) + '</th>' +
                  '<th>' + esc(bi('Action', '操作')) + '</th>' +
                '</tr></thead>' +
                '<tbody id="' + esc(tab.id) + '_versions_tbody"></tbody>' +
              '</table>' +
            '</div>' +
          '</section>'
        );
        parts.push('</section>');
      });
      parts.push('</div>');
      root.innerHTML = parts.join('');
      tabs.forEach(function(tab) {
        renderVersionRows(tab.id + '_versions_tbody', tab.rows, tab.emptyLabel);
      });
      bindPolicyVersionTabs(root);
      applyPolicyVersionTabSelection(root);
    }

    function renderVersionRows(targetID, items, emptyLabel) {
      const tbody = document.getElementById(targetID);
      if (!tbody) return;
      const rows = Array.isArray(items) ? items : [];
      if (!rows.length) {
        const scopeLabel = String(emptyLabel || '') === 'config'
          ? bi('config', '配置')
          : (String(emptyLabel || '') === 'policy' ? bi('policy', '策略') : String(emptyLabel || 'version'));
        tbody.innerHTML = '<tr><td colspan="5" style="color:#607186;">' + esc(bi('No ' + String(scopeLabel) + ' versions yet.', '暂无' + String(scopeLabel) + '版本记录。')) + '</td></tr>';
        return;
      }
      tbody.innerHTML = rows.map(function(item) {
        const versionID = String(Number(item && item.id || 0));
        const summary = String(item && item.summary || '-');
        const source = String(item && item.source || '-');
        const path = String(item && (item.display_path || item.path) || item && item.scope || '-');
        return '<tr>' +
          '<td><div class="version-primary">' + esc(fmtTime(item.created_at)) + '</div><div class="version-secondary">#' + esc(versionID) + '</div></td>' +
          '<td><span class="badge hot">' + esc(source) + '</span><div class="version-secondary">' + esc(path) + '</div></td>' +
          '<td><div class="version-primary"><span title="' + esc(summary) + '">' + esc(shortPreview(summary)) + '</span></div><div class="version-secondary">' + esc(String(item && item.scope || '-')) + '</div></td>' +
          '<td><div class="version-fields">' +
            versionFieldLine(bi('Changed', '已变更'), item && item.changed_fields, 'hot') +
            versionFieldLine(bi('Applied', '已应用'), item && item.applied_fields, 'allow') +
            versionFieldLine(bi('Restart', '需重启'), item && item.restart_fields, 'restart') +
          '</div></td>' +
          '<td class="version-action-cell"><button class="btn-small warn" data-config-rollback="' + esc(versionID) + '">' + esc(bi('ROLLBACK', '回滚')) + '</button></td>' +
          '</tr>';
      }).join('');
    }

    function renderPolicyOps() {
      const items = Array.isArray(state.policySuggestions) ? state.policySuggestions : [];
      const summary = document.getElementById('policy_summary');
      if (summary) {
        const queueCount = items.filter(function(item) {
          return !policySuggestionApplied(item) && !policySuggestionDismissed(item);
        }).length;
        const readyToTest = items.filter(function(item) {
          return !!(item && item.validation_ok) && !(item && item.test_ok) && !policySuggestionApplied(item) && !policySuggestionDismissed(item);
        }).length;
        const readyToApply = items.filter(function(item) {
          return !!(item && item.validation_ok) && !!(item && item.test_ok) && !policySuggestionApplied(item) && !policySuggestionDismissed(item);
        }).length;
        summary.innerHTML =
          '<span class="badge approve">' + esc(bi('Queue', '待处理')) + ' ' + esc(String(queueCount)) + '</span> ' +
          '<span class="badge hot">' + esc(bi('Ready to Test', '待测试')) + ' ' + esc(String(readyToTest)) + '</span> ' +
          '<span class="badge allow">' + esc(bi('Ready to Apply', '可应用')) + ' ' + esc(String(readyToApply)) + '</span>';
      }
      const statusSel = document.getElementById('policy_status');
      if (statusSel) statusSel.value = String(state.policySuggestionStatus || 'ALL');

      const list = document.getElementById('policy_suggestion_list');
      if (list) {
        if (!items.length) {
          list.innerHTML = '<div class="policy-empty">' + esc(bilingualLabel('No policy suggestions yet. Use GUARD or RELAX from Audit Timeline or Traffic Logs to create one.')) + '</div>';
        } else {
          list.innerHTML = items.map(function(item) {
            const id = Number(item && item.id || 0);
            const active = id === Number(state.selectedPolicySuggestionID || 0) ? ' active' : '';
            const repo = auditRepo(item) || '-';
            const next = policyNextActionMeta(item);
            return '<div class="policy-item' + active + '" data-policy-select="' + esc(String(id)) + '">' +
              '<div class="policy-item-top">' +
                '<span class="policy-queue-next">' + esc(bi('Next', '下一步')) + ': ' + esc(next.shortLabel || '-') + '</span>' +
                '<span class="policy-item-time">' + esc(fmtTime(item.updated_at || item.created_at)) + '</span>' +
              '</div>' +
              '<div class="title">' + esc(item.title || ('Suggestion #' + String(id))) + '</div>' +
              '<div class="summary">' + esc(item.summary || shortReason(item.reason || '-')) + '</div>' +
              '<div class="policy-item-foot">' +
                '<div class="policy-item-pills">' +
                  policyStatusBadge(item.status) +
                  policyKindBadge(item.kind) +
                  '<span class="policy-item-pill">' + esc(String(item.channel || '-')) + '</span>' +
                  '<span class="policy-item-pill">' + esc(String(item.tool_name || '-')) + '</span>' +
                '</div>' +
                '<span class="policy-item-pill">' + esc(repo) + '</span>' +
              '</div>' +
            '</div>';
          }).join('');
        }
      }

      const item = ensureSelectedPolicySuggestion();
      const editor = document.getElementById('policy_editor');
      if (editor) {
        if (!item) {
          editor.innerHTML = renderPolicyWorkflowGuide(null);
        } else {
          const repo = auditRepo(item) || '-';
          const title = String(item.title || ('Suggestion #' + String(Number(item.id || 0))));
          const summaryText = String(item.summary || shortReason(item.reason || '-'));
          editor.innerHTML =
            renderPolicyWorkflowGuide(item) +
            '<div class="policy-editor-shell">' +
              '<div class="policy-editor-main">' +
                '<section class="policy-editor-card">' +
                  '<div class="policy-editor-head">' +
                    '<div class="policy-editor-title">' +
                      '<div class="title">' + esc(title) + '</div>' +
                      '<div class="policy-editor-copy">' + esc(bi('First clarify what this rule should do in plain language. The YAML draft should match that intent.', '先用自然语言说明这条规则应该做什么，再确保 YAML 草稿与该意图一致。')) + '</div>' +
                    '</div>' +
                    '<span class="badge hot">' + esc(repo) + '</span>' +
                  '</div>' +
                  '<div class="policy-field"><label for="policy_title">' + esc(bilingualLabel('Title')) + '</label><input id="policy_title" class="policy-input" value="' + esc(String(item.title || '')) + '" /></div>' +
                  '<div class="policy-field"><label for="policy_summary_text">' + esc(bilingualLabel('Summary')) + '</label><textarea id="policy_summary_text" class="policy-textarea">' + esc(String(item.summary || '')) + '</textarea></div>' +
                  '<div class="policy-field"><label for="policy_review_note">' + esc(bilingualLabel('Review Note')) + '</label><textarea id="policy_review_note" class="policy-textarea">' + esc(String(item.review_note || '')) + '</textarea></div>' +
                '</section>' +
                '<section class="policy-editor-card soft">' +
                  '<div class="policy-editor-title">' +
                    '<div class="title">' + esc(bilingualLabel('Draft Rule Workspace')) + '</div>' +
                    '<div class="policy-editor-copy">' + esc(bi('Edit the YAML directly and keep placement hints close to the rule body.', '直接编辑 YAML，并将插入位置提示与规则正文放在一起。')) + '</div>' +
                  '</div>' +
                  '<div class="policy-field"><label for="policy_insert_before">' + esc(bilingualLabel('Insert Before Rule')) + '</label><input id="policy_insert_before" class="policy-input" value="' + esc(String(item.insert_before_rule_id || '')) + '" placeholder="SEC-004" /></div>' +
                  '<div class="policy-field"><label for="policy_draft_rule">' + esc(bilingualLabel('Draft Rule YAML')) + '</label><textarea id="policy_draft_rule" class="policy-textarea code">' + esc(String(item.draft_rule_yaml || '')) + '</textarea></div>' +
                '</section>' +
              '</div>' +
              '<aside class="policy-editor-side">' +
                '<section class="policy-editor-card">' +
                  '<div class="policy-editor-title">' +
                    '<div class="title">' + esc(bilingualLabel('Evidence Context')) + '</div>' +
                    '<div class="policy-editor-copy">' + esc(summaryText) + '</div>' +
                  '</div>' +
                  '<div class="policy-meta-grid">' +
                    '<div class="policy-kv"><div class="k">' + esc(bilingualLabel('Evidence')) + '</div><div class="v">' + esc(String(item.evidence_type || '-') + ' / ' + String(item.evidence_ref || '-')) + '</div></div>' +
                    '<div class="policy-kv"><div class="k">' + esc(bilingualLabel('Request')) + '</div><div class="v">' + esc(String(item.request_id || '-')) + '</div></div>' +
                    '<div class="policy-kv"><div class="k">Channel</div><div class="v">' + esc(String(item.channel || '-')) + '</div></div>' +
                    '<div class="policy-kv"><div class="k">Tool</div><div class="v">' + esc(String(item.tool_name || '-')) + '</div></div>' +
                    '<div class="policy-kv"><div class="k">' + esc(bilingualLabel('Repo')) + '</div><div class="v">' + esc(repo) + '</div></div>' +
                    '<div class="policy-kv"><div class="k">Reason</div><div class="v">' + esc(String(item.reason || '-')) + '</div></div>' +
                  '</div>' +
                '</section>' +
                '<section class="policy-editor-card">' +
                  '<div class="policy-editor-title"><div class="title">' + esc(bilingualLabel('Validation Report')) + '</div><div class="policy-editor-copy">' + esc(bi('Use this report to fix syntax, merge position, or required metadata problems.', '用这份报告修正语法、插入位置或必填元数据问题。')) + '</div></div>' +
                  '<div class="policy-report">' + esc(bilingualLabel(String(item.validation_report || 'No validation report yet.'))) + '</div>' +
                '</section>' +
                '<section class="policy-editor-card">' +
                  '<div class="policy-editor-title"><div class="title">' + esc(bilingualLabel('Test Report')) + '</div><div class="policy-editor-copy">' + esc(bi('Only apply after this report is clean enough for the target workflow.', '只有当这份报告对目标流程足够干净时，才继续应用。')) + '</div></div>' +
                  '<div class="policy-report">' + esc(bilingualLabel(String(item.test_report || 'No test report yet.'))) + '</div>' +
                '</section>' +
              '</aside>' +
            '</div>';
        }
      }

      renderPolicyVersionWorkspace();
    }

    function collectPolicySuggestionEdits() {
      const item = currentPolicySuggestion();
      if (!item) throw new Error(bilingualLabel('No policy suggestion selected'));
      return {
        id: Number(item.id || 0),
        title: String((document.getElementById('policy_title') || {}).value || '').trim(),
        summary: String((document.getElementById('policy_summary_text') || {}).value || '').trim(),
        insert_before_rule_id: String((document.getElementById('policy_insert_before') || {}).value || '').trim(),
        review_note: String((document.getElementById('policy_review_note') || {}).value || '').trim(),
        dismiss_reason: String((document.getElementById('policy_dismiss_reason') || {}).value || '').trim(),
        draft_rule_yaml: String((document.getElementById('policy_draft_rule') || {}).value || '')
      };
    }

    async function promotePolicySuggestion(requestID, recordID, mode) {
      if (state.policyBusy) return;
      if (!requestID && Number(recordID || 0) <= 0) return;
      state.policyBusy = true;
      try {
        const res = await fetchJSON(state.schema.endpoints.policy_promote || '/api/policy/suggestions/promote', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({request_id: requestID || '', record_id: Number(recordID || 0), mode: mode || 'guardrail'})
        });
        if (res && res.item && res.item.id) {
          state.selectedPolicySuggestionID = Number(res.item.id || 0);
        }
        showPanel('policy');
        renderStatus('Policy suggestion created from evidence');
        await refreshAll(true);
      } catch (err) {
        renderStatus('Policy suggestion create failed: ' + (err && err.message ? err.message : err), 'warn');
      } finally {
        state.policyBusy = false;
      }
    }

    async function runPolicySuggestionAction(action) {
      if (state.policyBusy) return;
      let payload = null;
      try {
        payload = collectPolicySuggestionEdits();
      } catch (err) {
        renderStatus(err && err.message ? err.message : String(err), 'warn');
        return;
      }
      if (action === 'dismiss' && !payload.dismiss_reason) {
        renderStatus('Dismiss reason is required', 'warn');
        return;
      }
      payload.action = action;
      state.policyBusy = true;
      try {
        const res = await fetchJSON(state.schema.endpoints.policy_action || '/api/policy/suggestions/action', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify(payload)
        });
        if (res && res.item && res.item.id) {
          state.selectedPolicySuggestionID = Number(res.item.id || 0);
        }
        renderStatus('Policy action ' + action + ' completed');
        await refreshAll(true);
      } catch (err) {
        renderStatus('Policy action failed: ' + (err && err.message ? err.message : err), 'warn');
      } finally {
        state.policyBusy = false;
      }
    }

    async function rollbackRuntimeVersionRequest(versionID) {
      if (state.policyBusy || Number(versionID || 0) <= 0) return;
      state.policyBusy = true;
      try {
        await fetchJSON(state.schema.endpoints.config_rollback || '/api/config/rollback', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({version_id: Number(versionID || 0)})
        });
        renderStatus('Rollback applied for version ' + String(Number(versionID || 0)));
        await refreshAll(true);
      } catch (err) {
        renderStatus('Rollback failed: ' + (err && err.message ? err.message : err), 'warn');
      } finally {
        state.policyBusy = false;
      }
    }

    function renderCostAnalytics() {
      const cost = (state.overview && state.overview.cost) || {};
      const sessions = Array.isArray(cost.sessions) ? cost.sessions.slice() : [];
      refreshCostFilterOptions(sessions);
      syncCostStateFromControls();
      const slices = costSessionSlices(sessions);
      const now = Date.now();
      const windowMS = costWindowMillis(state.costWindow);
      const apiKeyNeedle = String(state.costAPIKey || '').trim().toLowerCase();
      const repoNeedle = String(state.costRepo || '').trim().toLowerCase();
      const nodeNeedle = String(state.costNode || '').trim().toLowerCase();
      const deploymentMode = String(state.costDeploymentMode || 'ALL').trim().toLowerCase();
      const ingressMode = String(state.costIngressMode || 'ALL').trim().toLowerCase();

      const inWindow = function(lastSeen) {
        if (windowMS <= 0) return true;
        const ts = new Date(String(lastSeen || ''));
        if (Number.isNaN(ts.getTime())) return false;
        return (now - ts.getTime()) <= windowMS;
      };
      const matchesNode = function(item) {
        const nodes = costNodeBreakdowns(item);
        if (!nodeNeedle && deploymentMode === 'all') return true;
        if (!nodes.length) {
          if (nodeNeedle) return false;
          return deploymentMode === 'all';
        }
        return nodes.some(function(node) {
          const id = String(node && node.node_id || '').toLowerCase();
          const mode = String(node && node.deployment_mode || '').toLowerCase();
          if (nodeNeedle && !id.includes(nodeNeedle)) return false;
          if (deploymentMode !== 'all' && mode !== deploymentMode) return false;
          return true;
        });
      };

      const filteredSessions = slices.filter(function(item) {
        if (!inWindow(item && item.last_seen)) return false;
        const repo = String(item && item.repo_path || '').toLowerCase();
        const apiKey = apiKeyLabel(item && item.api_key).toLowerCase();
        const itemIngress = String(item && item.ingress_mode || '').trim().toLowerCase();
        if (repoNeedle && !repo.includes(repoNeedle)) return false;
        if (apiKeyNeedle && !apiKey.includes(apiKeyNeedle)) return false;
        if (ingressMode !== 'all' && itemIngress !== ingressMode) return false;
        if (!matchesNode(item)) return false;
        return true;
      });

      const keyBuckets = new Map();
      const repoBuckets = new Map();
      const modelBuckets = new Map();
      let filteredTotalUSD = 0;
      const accumulateNodes = function(target, item, fallbackRequests) {
        const list = costNodeBreakdowns(item);
        if (!list.length) return;
        list.forEach(function(node) {
          bumpCountMap(target, nodeDisplayLabel(node.node_id, node.deployment_mode), Number(node && node.requests || 0) || fallbackRequests || 1);
        });
      };

      for (const item of filteredSessions) {
        const provider = String(item && item.provider || '-');
        const apiKeyRaw = String(item && item.api_key || '');
        const apiKeyText = apiKeyLabel(apiKeyRaw);
        const repoPath = String(item && item.repo_path || '-');
        const model = String(item && item.model || '').trim();
        const protocol = String(item && item.protocol || '').trim();
        const ingress = String(item && item.ingress_mode || '').trim();
        const totalUSD = Number(item && item.total_usd || 0);
        const input = Number(item && item.input_tokens || 0);
        const output = Number(item && item.output_tokens || 0);
        const requests = Number(item && item.requests || 0);
        const blocked = !!(item && item.blocked);
        const lastSeen = String(item && item.last_seen || '');
        filteredTotalUSD += totalUSD;

        const keyID = provider + '\n' + apiKeyText;
        let keyItem = keyBuckets.get(keyID);
        if (!keyItem) {
          keyItem = {
            provider: provider,
            api_key: apiKeyText,
            input_tokens: 0,
            output_tokens: 0,
            requests: 0,
            total_usd: 0,
            blocked: false,
            last_seen: lastSeen,
            sessions: new Set(),
            repos: new Set(),
            models: new Map(),
            ingress_modes: new Map(),
            nodes: new Map(),
          };
          keyBuckets.set(keyID, keyItem);
        }
        keyItem.input_tokens += input;
        keyItem.output_tokens += output;
        keyItem.requests += requests;
        keyItem.total_usd += totalUSD;
        keyItem.blocked = keyItem.blocked || blocked;
        keyItem.sessions.add(String(item && item.session_id || '-'));
        keyItem.repos.add(repoPath);
        bumpCountMap(keyItem.models, model, requests);
        bumpCountMap(keyItem.ingress_modes, ingress || '-', requests || 1);
        accumulateNodes(keyItem.nodes, item, requests);
        if (String(lastSeen).localeCompare(String(keyItem.last_seen || '')) > 0) {
          keyItem.last_seen = lastSeen;
        }

        let repoItem = repoBuckets.get(repoPath);
        if (!repoItem) {
          repoItem = {
            repo_path: repoPath,
            api_keys: new Set(),
            sessions: new Set(),
            blocked_sessions: new Set(),
            input_tokens: 0,
            output_tokens: 0,
            requests: 0,
            total_usd: 0,
            last_seen: lastSeen,
            models: new Map(),
            ingress_modes: new Map(),
            nodes: new Map(),
          };
          repoBuckets.set(repoPath, repoItem);
        }
        repoItem.api_keys.add(provider + '\n' + apiKeyText);
        repoItem.sessions.add(String(item && item.session_id || '-'));
        if (blocked) repoItem.blocked_sessions.add(String(item && item.session_id || '-'));
        repoItem.input_tokens += input;
        repoItem.output_tokens += output;
        repoItem.requests += requests;
        repoItem.total_usd += totalUSD;
        bumpCountMap(repoItem.models, model, requests);
        bumpCountMap(repoItem.ingress_modes, ingress || '-', requests || 1);
        accumulateNodes(repoItem.nodes, item, requests);
        if (String(lastSeen).localeCompare(String(repoItem.last_seen || '')) > 0) {
          repoItem.last_seen = lastSeen;
        }

        if (model) {
          const modelID = provider + '\n' + protocol + '\n' + model;
          let modelItem = modelBuckets.get(modelID);
          if (!modelItem) {
            modelItem = {
              provider: provider,
              protocol: protocol,
              model: model,
              sessions: new Set(),
              repos: new Set(),
              api_keys: new Set(),
              input_tokens: 0,
              output_tokens: 0,
              requests: 0,
              total_usd: 0,
              last_seen: lastSeen,
              ingress_modes: new Map(),
              nodes: new Map(),
            };
            modelBuckets.set(modelID, modelItem);
          }
          modelItem.sessions.add(String(item && item.session_id || '-'));
          modelItem.repos.add(repoPath);
          modelItem.api_keys.add(provider + '\n' + apiKeyText);
          modelItem.input_tokens += input;
          modelItem.output_tokens += output;
          modelItem.requests += requests;
          modelItem.total_usd += totalUSD;
          bumpCountMap(modelItem.ingress_modes, ingress || '-', requests || 1);
          accumulateNodes(modelItem.nodes, item, requests);
          if (String(lastSeen).localeCompare(String(modelItem.last_seen || '')) > 0) {
            modelItem.last_seen = lastSeen;
          }
        }
      }

      const filteredKeys = Array.from(keyBuckets.values()).map(function(item) {
        return {
          provider: item.provider,
          api_key: item.api_key,
          repo_count: item.repos.size,
          sessions: item.sessions.size,
          models: summarizeCountMap(item.models, 3),
          ingress_modes: summarizeCountMap(item.ingress_modes, 3),
          nodes: summarizeCountMap(item.nodes, 3),
          input_tokens: item.input_tokens,
          output_tokens: item.output_tokens,
          requests: item.requests,
          total_usd: item.total_usd,
          blocked: item.blocked,
          last_seen: item.last_seen,
        };
      }).sort(function(a, b) {
        const diff = Number(b && b.total_usd || 0) - Number(a && a.total_usd || 0);
        if (diff !== 0) return diff;
        return String(b && b.last_seen || '').localeCompare(String(a && a.last_seen || ''));
      });

      const filteredRepos = Array.from(repoBuckets.values()).map(function(item) {
        return {
          repo_path: item.repo_path,
          api_key_count: item.api_keys.size,
          sessions: item.sessions.size,
          blocked_sessions: item.blocked_sessions.size,
          models: summarizeCountMap(item.models, 4),
          ingress_modes: summarizeCountMap(item.ingress_modes, 3),
          nodes: summarizeCountMap(item.nodes, 3),
          input_tokens: item.input_tokens,
          output_tokens: item.output_tokens,
          requests: item.requests,
          total_usd: item.total_usd,
          last_seen: item.last_seen,
        };
      }).sort(function(a, b) {
        const diff = Number(b && b.total_usd || 0) - Number(a && a.total_usd || 0);
        if (diff !== 0) return diff;
        return String(b && b.last_seen || '').localeCompare(String(a && a.last_seen || ''));
      });

      const filteredModels = Array.from(modelBuckets.values()).map(function(item) {
        return {
          provider: item.provider,
          protocol: item.protocol,
          model: item.model,
          sessions: item.sessions.size,
          repo_count: item.repos.size,
          api_key_count: item.api_keys.size,
          ingress_modes: summarizeCountMap(item.ingress_modes, 3),
          nodes: summarizeCountMap(item.nodes, 3),
          input_tokens: item.input_tokens,
          output_tokens: item.output_tokens,
          requests: item.requests,
          total_usd: item.total_usd,
          last_seen: item.last_seen,
        };
      }).sort(function(a, b) {
        const diff = Number(b && b.total_usd || 0) - Number(a && a.total_usd || 0);
        if (diff !== 0) return diff;
        return String(b && b.last_seen || '').localeCompare(String(a && a.last_seen || ''));
      });

      const summary = document.getElementById('cost_summary');
      if (summary) {
        const sourceSessions = new Set(filteredSessions.map(function(item) {
          return String(item && item.session_id || '-');
        })).size;
        summary.innerHTML =
          '<span>' + esc(bilingualLabel('api_keys')) + '=' + esc(String(filteredKeys.length)) + '</span>' +
          '<span>' + esc(bilingualLabel('repos')) + '=' + esc(String(filteredRepos.length)) + '</span>' +
          '<span>' + esc(bilingualLabel('models')) + '=' + esc(String(filteredModels.length)) + '</span>' +
          '<span>' + esc(bilingualLabel('source_sessions')) + '=' + esc(String(sourceSessions)) + '</span>' +
          '<span>' + esc(bilingualLabel('window')) + '=' + esc(String(state.costWindow || '24h')) + '</span>' +
          '<span>' + esc(bilingualLabel('Ingress')) + '=' + esc(String(state.costIngressMode || 'ALL')) + '</span>' +
          '<span>' + esc(bilingualLabel('budget_usd')) + '=' + esc(formatValue(cost.budget_usd || 0, 'number:4')) + '</span>' +
          '<span>' + esc(bilingualLabel('total_usd')) + '=' + esc(formatValue(filteredTotalUSD || 0, 'number:4')) + '</span>';
      }

      const keyBody = document.getElementById('cost_key_tbody');
      if (keyBody) {
        if (filteredKeys.length === 0) {
          keyBody.innerHTML = '<tr><td colspan="12" style="color:#607186;">' + esc(bi('No API key cost records matched current filters. Only traffic that actually traversed indie is counted here.', '当前筛选条件下没有命中的 API Key 成本记录。这里只统计真正经过 indie 的流量。')) + '</td></tr>';
        } else {
          keyBody.innerHTML = filteredKeys.map(function(item) {
            return '<tr>' +
              '<td>' + esc(String(item.provider || '-')) + '</td>' +
              '<td>' + esc(String(item.api_key || '-')) + '</td>' +
              '<td><span title="' + esc(String(item.models || '-')) + '">' + esc(item.models ? shortPreview(item.models) : '-') + '</span></td>' +
              '<td><span title="' + esc(String(item.ingress_modes || '-')) + '">' + esc(item.ingress_modes ? shortPreview(item.ingress_modes) : '-') + '</span></td>' +
              '<td><span title="' + esc(String(item.nodes || '-')) + '">' + esc(item.nodes ? shortPreview(item.nodes) : '-') + '</span></td>' +
              '<td>' + esc(String(Math.trunc(Number(item.repo_count || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.sessions || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.input_tokens || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.output_tokens || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.requests || 0)))) + '</td>' +
              '<td>' + esc(Number(item.total_usd || 0).toFixed(4)) + '</td>' +
              '<td>' + esc(fmtTime(item.last_seen)) + '</td>' +
              '</tr>';
          }).join('');
        }
      }

      const repoBody = document.getElementById('cost_repo_tbody');
      if (repoBody) {
        if (filteredRepos.length === 0) {
          repoBody.innerHTML = '<tr><td colspan="12" style="color:#607186;">' + esc(bi('No repo cost records matched current filters. If your current repo is not shown, its traffic likely is not traversing indie yet.', '当前筛选条件下没有命中的仓库成本记录。如果没有看到当前仓库，说明它的流量大概率还没有经过 indie。')) + '</td></tr>';
        } else {
          repoBody.innerHTML = filteredRepos.map(function(item) {
            return '<tr>' +
              '<td>' + esc(String(item.repo_path || '-')) + '</td>' +
              '<td><span title="' + esc(String(item.models || '-')) + '">' + esc(item.models ? shortPreview(item.models) : '-') + '</span></td>' +
              '<td><span title="' + esc(String(item.ingress_modes || '-')) + '">' + esc(item.ingress_modes ? shortPreview(item.ingress_modes) : '-') + '</span></td>' +
              '<td><span title="' + esc(String(item.nodes || '-')) + '">' + esc(item.nodes ? shortPreview(item.nodes) : '-') + '</span></td>' +
              '<td>' + esc(String(Math.trunc(Number(item.api_key_count || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.sessions || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.blocked_sessions || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.input_tokens || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.output_tokens || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.requests || 0)))) + '</td>' +
              '<td>' + esc(Number(item.total_usd || 0).toFixed(4)) + '</td>' +
              '<td>' + esc(fmtTime(item.last_seen)) + '</td>' +
              '</tr>';
          }).join('');
        }
      }

      const modelBody = document.getElementById('cost_model_tbody');
      if (modelBody) {
        if (filteredModels.length === 0) {
          modelBody.innerHTML = '<tr><td colspan="12" style="color:#607186;">' + esc(bi('No model cost records matched current filters.', '当前筛选条件下没有命中的模型成本记录。')) + '</td></tr>';
        } else {
          modelBody.innerHTML = filteredModels.map(function(item) {
            return '<tr>' +
              '<td>' + esc(String(item.provider || '-')) + '</td>' +
              '<td>' + esc(String(item.protocol || '-')) + '</td>' +
              '<td>' + esc(String(item.model || '-')) + '</td>' +
              '<td><span title="' + esc(String(item.ingress_modes || '-')) + '">' + esc(item.ingress_modes ? shortPreview(item.ingress_modes) : '-') + '</span></td>' +
              '<td><span title="' + esc(String(item.nodes || '-')) + '">' + esc(item.nodes ? shortPreview(item.nodes) : '-') + '</span></td>' +
              '<td>' + esc(String(Math.trunc(Number(item.repo_count || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.api_key_count || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.sessions || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.requests || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.input_tokens || 0)))) + '</td>' +
              '<td>' + esc(String(Math.trunc(Number(item.output_tokens || 0)))) + '</td>' +
              '<td>' + esc(Number(item.total_usd || 0).toFixed(4)) + '</td>' +
              '</tr>';
          }).join('');
        }
      }
    }

    function inputIDForKey(key) {
      return 'setting_' + String(key).replaceAll('.', '_').replaceAll('-', '_');
    }

    function normalizeList(value) {
      if (Array.isArray(value)) {
        return value.map(function(x) { return String(x || '').trim(); }).filter(Boolean);
      }
      const text = String(value == null ? '' : value);
      return text.split(/[\n,;]/).map(function(x) { return x.trim(); }).filter(Boolean);
    }

    function normalizeStringMap(value) {
      const out = {};
      if (!value || typeof value !== 'object' || Array.isArray(value)) return out;
      Object.keys(value).sort().forEach(function(key) {
        const nextKey = String(key || '').trim();
        if (!nextKey) return;
        const nextValue = String(value[key] == null ? '' : value[key]).trim();
        out[nextKey] = nextValue;
      });
      return out;
    }

    function valueForField(field, values) {
      return Object.prototype.hasOwnProperty.call(values || {}, field.key) ? values[field.key] : '';
    }

    function localizedSettingText(field, key) {
      const item = field || {};
      const base = String(item[key] == null ? '' : item[key]).trim();
      const zhKey = key + '_zh';
      const zh = String(item[zhKey] == null ? '' : item[zhKey]).trim();
      if (currentLanguage() === 'zh' && zh) return zh;
      if (base) return base;
      return bilingualLabel(zh);
    }

    function inputHTMLForField(field, value) {
      const id = inputIDForKey(field.key);
      const type = String(field.type || 'string');
      if (type === 'bool') {
        return '<label class="settings-bool">' +
          '<input type="checkbox" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '" ' + (value ? 'checked' : '') + ' />' +
          '<span>' + esc(bilingualLabel('Enabled')) + '</span>' +
          '</label>';
      }
      if (type === 'select') {
        const options = Array.isArray(field.options) ? field.options : [];
        return '<select class="settings-select" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '">' +
          options.map(function(opt) {
            const selected = String(opt) === String(value) ? 'selected' : '';
            return '<option value="' + esc(opt) + '" ' + selected + '>' + esc(bilingualLabel(opt)) + '</option>';
          }).join('') +
          '</select>';
      }
      if (type === 'string_list') {
        return '<textarea class="settings-textarea" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '" placeholder="' + esc(bilingualLabel('one item per line')) + '">' + esc(normalizeList(value).join('\n')) + '</textarea>';
      }
      if (type === 'string_map') {
        const normalizedMap = normalizeStringMap(value);
        const lines = Object.keys(normalizedMap).map(function(key) {
          return key + '=' + String(normalizedMap[key] || '');
        });
        return '<textarea class="settings-textarea" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '" placeholder="' + esc(localizedSettingText(field, 'placeholder') || 'alias=provider') + '">' + esc(lines.join('\n')) + '</textarea>';
      }
      const inputType = (type === 'password') ? 'password' : ((type === 'int' || type === 'int64' || type === 'float') ? 'number' : 'text');
      const step = type === 'float' ? 'any' : '1';
      return '<input class="settings-input" data-setting-key="' + esc(field.key) + '" id="' + esc(id) + '" type="' + esc(inputType) + '" step="' + esc(step) + '" placeholder="' + esc(localizedSettingText(field, 'placeholder')) + '" value="' + esc(value) + '" />';
    }

    function settingsTabDefinitions(fields) {
      const catalog = [
        {
          id: 'core',
          title: bi('Core Runtime', '核心运行时'),
          hint: bi('Mode, approvals, deployment', '模式、审批、部署'),
          groups: ['Runtime Guard', 'Deployment']
        },
        {
          id: 'analysis',
          title: bi('Analysis & Cost', '分析与成本'),
          hint: bi('Cost guard, semantic, streaming', '成本、语义、流式分析'),
          groups: ['Cost Guard', 'Semantic Engine', 'Streaming Analyzer']
        },
        {
          id: 'gateway',
          title: bi('Ingress & Gateway', '入口与网关'),
          hint: bi('Protocols, L-HTTP, MITM, host guard', '协议、L-HTTP、MITM、主机防护'),
          groups: ['Protocol & Gateway']
        },
        {
          id: 'storage',
          title: bi('Storage & Console', '存储与控制台'),
          hint: bi('Audit, SQLite/Postgres shared state, Redis coordination, dashboard', '审计、SQLite/Postgres 共享状态、Redis 协调、控制台'),
          groups: ['Storage & Console']
        },
        {
          id: 'pricing',
          title: bi('Pricing Feed', '定价源'),
          hint: bi('Remote pricing refresh + signatures', '远程定价刷新与签名校验'),
          groups: ['Pricing Feed']
        }
      ];
      const present = new Set((fields || []).map(function(field) {
        return String(field && field.group || 'General');
      }));
      const seen = new Set();
      const tabs = catalog.map(function(tab) {
        const groups = tab.groups.filter(function(group) {
          return present.has(group);
        });
        groups.forEach(function(group) { seen.add(group); });
        return Object.assign({}, tab, {groups: groups});
      }).filter(function(tab) {
        return tab.groups.length > 0;
      });
      const extraGroups = Array.from(present.values()).filter(function(group) {
        return !seen.has(group);
      }).sort();
      if (extraGroups.length) {
        tabs.push({
          id: 'other',
          title: bi('Other', '其他'),
          hint: bi('Additional settings groups', '其余设置分组'),
          groups: extraGroups
        });
      }
      return tabs;
    }

    function normalizeSettingsTab(tabID, tabs) {
      const list = Array.isArray(tabs) ? tabs : [];
      const target = String(tabID || '').trim();
      if (target && list.some(function(tab) { return tab.id === target; })) return target;
      return list.length ? String(list[0].id || 'core') : 'core';
    }

    function applySettingsTabSelection(root) {
      const host = root || document.getElementById('settings_form');
      if (!host) return;
      const activeID = String(state.settingsTab || '');
      host.querySelectorAll('[data-settings-tab]').forEach(function(node) {
        const isActive = String(node.getAttribute('data-settings-tab') || '') === activeID;
        node.classList.toggle('active', isActive);
        node.setAttribute('aria-pressed', isActive ? 'true' : 'false');
      });
      host.querySelectorAll('[data-settings-pane]').forEach(function(node) {
        const isActive = String(node.getAttribute('data-settings-pane') || '') === activeID;
        node.classList.toggle('active', isActive);
      });
    }

    function bindSettingsTabButtons(root) {
      const host = root || document.getElementById('settings_form');
      if (!host) return;
      host.querySelectorAll('[data-settings-tab]').forEach(function(node) {
        node.onclick = function() {
          state.settingsTab = String(node.getAttribute('data-settings-tab') || '');
          applySettingsTabSelection(host);
        };
      });
    }

    function renderSettingsForm() {
      const root = document.getElementById('settings_form');
      if (!root) return;
      const fields = Array.isArray(state.settings.fields) ? state.settings.fields : [];
      const values = state.settings.values || {};
      if (fields.length === 0) {
        root.innerHTML = '<div class="settings-result">' + esc(bilingualLabel('Settings schema unavailable.')) + '</div>';
        return;
      }

      const groups = {};
      for (const field of fields) {
        const group = String(field.group || 'General');
        if (!groups[group]) groups[group] = [];
        groups[group].push(field);
      }

      const tabs = settingsTabDefinitions(fields);
      state.settingsTab = normalizeSettingsTab(state.settingsTab, tabs);
      const parts = [];
      parts.push('<div class="settings-tabbar" role="tablist" aria-label="' + esc(bi('Settings sections', '设置分区')) + '">');
      tabs.forEach(function(tab) {
        const count = tab.groups.reduce(function(sum, group) {
          return sum + ((groups[group] || []).length);
        }, 0);
        parts.push(
          '<button class="settings-tab" type="button" data-settings-tab="' + esc(tab.id) + '" role="tab">' +
            '<div class="settings-tab-title"><span>' + esc(tab.title) + '</span><span class="settings-tab-count">' + esc(String(count)) + '</span></div>' +
            '<div class="settings-tab-copy">' + esc(tab.hint) + '</div>' +
          '</button>'
        );
      });
      parts.push('</div>');
      tabs.forEach(function(tab) {
        parts.push('<section class="settings-tab-pane" data-settings-pane="' + esc(tab.id) + '"><div class="settings-tab-groups">');
        tab.groups.forEach(function(group) {
          parts.push('<section class="settings-group"><h3>' + esc(bilingualLabel(group)) + '</h3>');
          (groups[group] || []).forEach(function(field) {
            const reloadBadge = String(field.reload || '').toLowerCase() === 'hot'
              ? '<span class="badge hot">' + esc(bilingualLabel('live')) + '</span>'
              : '<span class="badge restart">' + esc(bilingualLabel('restart')) + '</span>';
            const val = valueForField(field, values);
            parts.push(
              '<div class="settings-field">' +
                '<div class="settings-meta">' +
                  '<div class="settings-label">' + esc(localizedSettingText(field, 'label') || field.key) + '</div>' +
                  reloadBadge +
                '</div>' +
                '<p class="settings-help">' + esc(localizedSettingText(field, 'help')) + '</p>' +
                inputHTMLForField(field, val) +
              '</div>'
            );
          });
          parts.push('</section>');
        });
        parts.push('</div></section>');
      });
      root.innerHTML = parts.join('');
      bindSettingsTabButtons(root);
      applySettingsTabSelection(root);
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
      if (dot) dot.innerHTML = dirty ? '<span class="warn">' + esc(bilingualLabel('Unsaved changes')) + '</span>' : '<span class="ok">' + esc(bilingualLabel('All changes saved')) + '</span>';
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
        if (raw.trim() === '') throw new Error(bi(field.label + ' is required', field.label + ' 为必填项'));
        const n = Number.parseInt(raw, 10);
        if (!Number.isFinite(n)) throw new Error(bi(field.label + ' must be an integer', field.label + ' 必须为整数'));
        return n;
      }
      if (type === 'float') {
        if (raw.trim() === '') throw new Error(field.label + ' is required');
        const n = Number.parseFloat(raw);
        if (!Number.isFinite(n)) throw new Error(bi(field.label + ' must be a number', field.label + ' 必须为数字'));
        return n;
      }
      if (type === 'string_list') {
        return normalizeList(raw);
      }
      if (type === 'string_map') {
        const out = {};
        raw.split(/\r?\n/).forEach(function(line, idx) {
          const text = String(line || '').trim();
          if (!text) return;
          const pos = text.indexOf('=');
          if (pos <= 0) {
            throw new Error(bi(field.label + ' line ' + String(idx + 1) + ' must be alias=provider', field.label + ' 第 ' + String(idx + 1) + ' 行必须为 alias=provider'));
          }
          const key = text.slice(0, pos).trim();
          const value = text.slice(pos + 1).trim();
          if (!key) {
            throw new Error(bi(field.label + ' line ' + String(idx + 1) + ' alias is required', field.label + ' 第 ' + String(idx + 1) + ' 行 alias 不能为空'));
          }
          out[key] = value;
        });
        return normalizeStringMap(out);
      }
      return raw;
    }

    function valuesEqual(a, b) {
      if (Array.isArray(a) || Array.isArray(b)) {
        return JSON.stringify(normalizeList(a)) === JSON.stringify(normalizeList(b));
      }
      if ((a && typeof a === 'object' && !Array.isArray(a)) || (b && typeof b === 'object' && !Array.isArray(b))) {
        return JSON.stringify(normalizeStringMap(a)) === JSON.stringify(normalizeStringMap(b));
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
        '<div><span class="ok">' + esc(bilingualLabel('Applied live:')) + '</span> ' + esc(String(applied.length)) + '</div>' +
        '<div><span class="warn">' + esc(bilingualLabel('Need restart:')) + '</span> ' + esc(String(restart.length)) + '</div>' +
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
      if (btn) btn.innerText = bilingualLabel(state.paused ? 'Resume' : 'Pause');
      renderStatus(state.paused ? 'Auto refresh paused' : 'Auto refresh resumed');
    }

    function rerenderLocalizedUI() {
      const refreshMs = Number(state.autoRefreshMs || 2000);
      if (state.schema) {
        applySchema(state.schema);
        state.autoRefreshMs = refreshMs;
        const refreshSelect = document.getElementById('refresh_select');
        if (refreshSelect) refreshSelect.value = String(refreshMs);
        if (!state.settingsDirty) {
          renderSettingsForm();
          renderRuntimeSnapshot();
        }
        renderRuntimeBaselinePanel();
        updateCards();
        renderTables();
        renderTrafficLogs();
        renderOperations();
        renderCostAnalytics();
        renderPolicyOps();
        renderFreshness();
      } else {
        applyBilingualChrome();
      }
      if (state.lastStatusMessage) renderStatus(state.lastStatusMessage, state.lastStatusLevel);
      if (state.authRequired) {
        const msg = document.getElementById('login_message');
        if (msg) msg.textContent = bilingualRuntimeMessage(state.loginMessage || '');
      }
      if (state.trafficDetailRequestID) {
        const current = (Array.isArray(state.trafficItems) ? state.trafficItems : []).find(function(item) {
          return String(item && item.request_id || '') === state.trafficDetailRequestID;
        });
        if (current) openTrafficDetails(current);
      }
    }

    function setLanguageMode(mode, opts) {
      state.languageMode = normalizeLanguageMode(mode) || 'auto';
      updateResolvedLanguage();
      if (!(opts && opts.skipPersist)) {
        try { window.localStorage.setItem(LANGUAGE_STORAGE_KEY, state.languageMode); } catch (_) {}
      }
      rerenderLocalizedUI();
    }

    function applyTrafficStateToControls() {
      const map = {
        traffic_window: state.trafficWindow,
        traffic_decision: state.trafficDecision,
        traffic_channel: state.trafficChannel,
        traffic_protocol: state.trafficProtocol,
        traffic_provider: state.trafficProvider,
        traffic_model: state.trafficModel,
        traffic_node: state.trafficNode,
        traffic_deployment_mode: state.trafficDeploymentMode,
        traffic_repo: state.trafficRepo,
        traffic_ingress_mode: state.trafficIngressMode,
        traffic_upstream_profile: state.trafficUpstreamProfile,
        traffic_route_source: state.trafficRouteSource,
        traffic_original_target: state.trafficOriginalTarget,
        traffic_session: state.trafficSession,
        traffic_api_key: state.trafficAPIKey,
        traffic_request: state.trafficRequest,
        traffic_keyword: state.trafficKeyword,
      };
      for (const key of Object.keys(map)) {
        const node = document.getElementById(key);
        if (!node) continue;
        node.value = String(map[key] || '');
      }
    }

    function syncTrafficStateFromControls() {
      const pick = function(id, fallback) {
        const node = document.getElementById(id);
        if (!node) return fallback;
        return String(node.value == null ? '' : node.value);
      };
      state.trafficWindow = pick('traffic_window', '24h') || '24h';
      state.trafficDecision = pick('traffic_decision', 'ALL') || 'ALL';
      state.trafficChannel = pick('traffic_channel', 'ALL') || 'ALL';
      state.trafficProtocol = pick('traffic_protocol', 'ALL') || 'ALL';
      state.trafficProvider = pick('traffic_provider', 'ALL') || 'ALL';
      state.trafficModel = pick('traffic_model', 'ALL') || 'ALL';
      state.trafficNode = pick('traffic_node', 'ALL') || 'ALL';
      state.trafficDeploymentMode = pick('traffic_deployment_mode', 'ALL') || 'ALL';
      state.trafficRepo = pick('traffic_repo', 'ALL') || 'ALL';
      state.trafficIngressMode = pick('traffic_ingress_mode', 'ALL') || 'ALL';
      state.trafficUpstreamProfile = pick('traffic_upstream_profile', 'ALL') || 'ALL';
      state.trafficRouteSource = pick('traffic_route_source', 'ALL') || 'ALL';
      state.trafficOriginalTarget = pick('traffic_original_target', '');
      state.trafficSession = pick('traffic_session', '');
      state.trafficAPIKey = pick('traffic_api_key', '');
      state.trafficRequest = pick('traffic_request', '');
      state.trafficKeyword = pick('traffic_keyword', '');
    }

    function resetTrafficFilters() {
      state.trafficWindow = '24h';
      state.trafficDecision = 'ALL';
      state.trafficChannel = 'ALL';
      state.trafficProtocol = 'ALL';
      state.trafficProvider = 'ALL';
      state.trafficModel = 'ALL';
      state.trafficNode = 'ALL';
      state.trafficDeploymentMode = 'ALL';
      state.trafficRepo = 'ALL';
      state.trafficIngressMode = 'ALL';
      state.trafficUpstreamProfile = 'ALL';
      state.trafficRouteSource = 'ALL';
      state.trafficOriginalTarget = '';
      state.trafficSession = '';
      state.trafficAPIKey = '';
      state.trafficRequest = '';
      state.trafficKeyword = '';
      state.trafficPage = 1;
      applyTrafficStateToControls();
      renderTrafficLogs();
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
      const languageSwitch = document.getElementById('language_switch');
      if (languageSwitch) {
        languageSwitch.onclick = function(e) {
          const target = e.target && e.target.closest ? e.target.closest('[data-language-mode]') : null;
          if (!target) return;
          setLanguageMode(target.getAttribute('data-language-mode') || 'auto');
        };
      }
      document.getElementById('btn_save_settings').onclick = saveSettings;
      document.getElementById('btn_discard_settings').onclick = discardSettingsEdits;
      const policyStatus = document.getElementById('policy_status');
      if (policyStatus) {
        policyStatus.onchange = function(e) {
          state.policySuggestionStatus = String(e.target.value || 'ALL');
          refreshAll(true);
        };
      }
      const policyRefresh = document.getElementById('btn_policy_refresh');
      if (policyRefresh) {
        policyRefresh.onclick = function() {
          refreshAll(true);
        };
      }

      document.getElementById('refresh_select').onchange = function(e) {
        setRefreshInterval(Number(e.target.value));
      };
      document.getElementById('filter_decision').onchange = function(e) {
        state.filterDecision = e.target.value || 'ALL';
        state.auditDecision = state.filterDecision;
        applyAuditStateToControls();
        state.auditPage = 1;
        renderTables();
      };
      document.getElementById('filter_keyword').oninput = function(e) {
        state.filterKeyword = e.target.value || '';
        state.auditKeyword = state.filterKeyword;
        applyAuditStateToControls();
        state.auditPage = 1;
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
      const trafficInputs = [
        'traffic_window',
        'traffic_decision',
        'traffic_channel',
        'traffic_protocol',
        'traffic_provider',
        'traffic_model',
        'traffic_node',
        'traffic_deployment_mode',
        'traffic_repo',
        'traffic_ingress_mode',
        'traffic_upstream_profile',
        'traffic_route_source',
        'traffic_original_target',
        'traffic_session',
        'traffic_api_key',
        'traffic_request',
        'traffic_keyword',
      ];
      for (const id of trafficInputs) {
        const node = document.getElementById(id);
        if (!node) continue;
        const handler = function() {
          syncTrafficStateFromControls();
          state.trafficPage = 1;
          renderTrafficLogs();
        };
        node.onchange = handler;
        node.oninput = handler;
      }
      const clearTraffic = document.getElementById('btn_traffic_clear');
      if (clearTraffic) {
        clearTraffic.onclick = function() {
          resetTrafficFilters();
        };
      }
      const trafficPrev = document.getElementById('btn_traffic_prev');
      if (trafficPrev) {
        trafficPrev.onclick = function() {
          state.trafficPage = Math.max(1, Number(state.trafficPage || 1) - 1);
          renderTrafficLogs();
        };
      }
      const trafficNext = document.getElementById('btn_traffic_next');
      if (trafficNext) {
        trafficNext.onclick = function() {
          state.trafficPage = Number(state.trafficPage || 1) + 1;
          renderTrafficLogs();
        };
      }
      const trafficSize = document.getElementById('traffic_page_size');
      if (trafficSize) {
        trafficSize.onchange = function(e) {
          const n = Number((e && e.target && e.target.value) || 100);
          state.trafficPageSize = Number.isFinite(n) && n > 0 ? Math.trunc(n) : 100;
          state.trafficPage = 1;
          renderTrafficLogs();
        };
      }
      const costInputs = ['cost_window', 'cost_api_key', 'cost_repo', 'cost_node', 'cost_deployment_mode', 'cost_ingress_mode'];
      for (const id of costInputs) {
        const node = document.getElementById(id);
        if (!node) continue;
        const handler = function() {
          syncCostStateFromControls();
          renderCostAnalytics();
        };
        node.onchange = handler;
        node.oninput = handler;
      }
      const clearCost = document.getElementById('btn_cost_clear');
      if (clearCost) {
        clearCost.onclick = function() {
          resetCostFilters();
        };
      }
      const auditPrev = document.getElementById('btn_audit_prev');
      if (auditPrev) {
        auditPrev.onclick = function() {
          state.auditPage = Math.max(1, Number(state.auditPage || 1) - 1);
          renderTables();
        };
      }
      const auditNext = document.getElementById('btn_audit_next');
      if (auditNext) {
        auditNext.onclick = function() {
          state.auditPage = Number(state.auditPage || 1) + 1;
          renderTables();
        };
      }
      const auditSize = document.getElementById('audit_page_size');
      if (auditSize) {
        auditSize.onchange = function(e) {
          const n = Number((e && e.target && e.target.value) || 50);
          state.auditPageSize = Number.isFinite(n) && n > 0 ? Math.trunc(n) : 50;
          state.auditPage = 1;
          renderTables();
        };
      }
      const auditInputs = [
        'audit_window',
        'audit_decision',
        'audit_channel',
        'audit_protocol',
        'audit_provider',
        'audit_node',
        'audit_deployment_mode',
        'audit_repo',
        'audit_ingress_mode',
        'audit_upstream_profile',
        'audit_route_source',
        'audit_original_target',
        'audit_session',
        'audit_api_key',
        'audit_request',
        'audit_keyword',
      ];
      for (const id of auditInputs) {
        const node = document.getElementById(id);
        if (!node) continue;
        const handler = function() {
          syncAuditStateFromControls();
          state.auditPage = 1;
          renderTables();
        };
        node.onchange = handler;
        node.oninput = handler;
      }
      const clearAudit = document.getElementById('btn_audit_clear');
      if (clearAudit) {
        clearAudit.onclick = function() {
          resetAuditFilters();
        };
      }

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
        const policySelect = evt.target.closest('[data-policy-select]');
        if (policySelect) {
          state.selectedPolicySuggestionID = Number(policySelect.getAttribute('data-policy-select') || 0);
          renderPolicyOps();
          return;
        }
        const policyPromoteBtn = evt.target.closest('button[data-policy-promote-mode]');
        if (policyPromoteBtn) {
          const requestID = decodeURIComponent(policyPromoteBtn.getAttribute('data-policy-request') || '');
          const recordID = Number(policyPromoteBtn.getAttribute('data-policy-record') || 0);
          const mode = String(policyPromoteBtn.getAttribute('data-policy-promote-mode') || 'guardrail');
          promotePolicySuggestion(requestID, recordID, mode);
          return;
        }
        const policyActionBtn = evt.target.closest('button[data-policy-action]');
        if (policyActionBtn) {
          const action = String(policyActionBtn.getAttribute('data-policy-action') || 'save');
          runPolicySuggestionAction(action);
          return;
        }
        const rollbackBtn = evt.target.closest('button[data-config-rollback]');
        if (rollbackBtn) {
          const versionID = Number(rollbackBtn.getAttribute('data-config-rollback') || 0);
          rollbackRuntimeVersionRequest(versionID);
          return;
        }
        const accessBtn = evt.target.closest('button[data-access-action]');
        if (accessBtn) {
          const action = String(accessBtn.getAttribute('data-access-action') || '');
          if (action === 'refresh') {
            refreshAccessControlData(true);
            return;
          }
          if (action === 'logout') {
            logoutConsole();
            return;
          }
          if (action === 'change-password') {
            submitAccountPasswordChange();
            return;
          }
          if (action === 'save-governance') {
            saveAccessGovernance();
            return;
          }
          if (action === 'create-user') {
            createConsoleUser();
            return;
          }
          if (action === 'update-user') {
            updateConsoleUser(accessBtn.getAttribute('data-user-id') || '0');
            return;
          }
          if (action === 'reset-user-password') {
            resetConsoleUserPassword(accessBtn.getAttribute('data-user-id') || '0');
            return;
          }
          if (action === 'delete-user') {
            deleteConsoleUser(accessBtn.getAttribute('data-user-id') || '0');
            return;
          }
          if (action === 'create-credential') {
            createCredential();
            return;
          }
          if (action === 'update-credential') {
            updateCredential(accessBtn.getAttribute('data-credential-id') || '0');
            return;
          }
          if (action === 'delete-credential') {
            deleteCredential(accessBtn.getAttribute('data-credential-id') || '0');
            return;
          }
        }
        const closeModalBtn = evt.target.closest('[data-close-traffic-details]');
        if (closeModalBtn) {
          closeTrafficDetails();
          return;
        }
        const trafficBtn = evt.target.closest('button[data-traffic-request]');
        if (trafficBtn) {
          const requestID = decodeURIComponent(trafficBtn.getAttribute('data-traffic-request') || '');
          const item = (Array.isArray(state.trafficItems) ? state.trafficItems : []).find(function(entry) {
            return String(entry && entry.request_id || '') === requestID;
          });
          openTrafficDetails(item || null);
          return;
        }
        const semanticBtn = evt.target.closest('button[data-semantic-unblock-session]');
        if (semanticBtn) {
          const sessionID = decodeURIComponent(semanticBtn.getAttribute('data-semantic-unblock-session') || '');
          if (!sessionID) return;
          unblockSemanticSession(sessionID);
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
      document.getElementById('title').innerText = bilingualLabel(schema.title || 'indie dashboard');
      document.getElementById('subtitle').innerText = bilingualLabel(schema.subtitle || '');
      buildMenu();
      buildCards(schema.cards || []);
      buildTables(schema.tables || []);

      const select = document.getElementById('refresh_select');
      const opts = Array.isArray(schema.refresh_options_ms) && schema.refresh_options_ms.length > 0
        ? schema.refresh_options_ms
        : [1000, 2000, 5000, 10000];
      select.innerHTML = opts.map(function(ms) {
        const sec = Number(ms) / 1000;
        return '<option value="' + esc(ms) + '">' + esc(bilingualRefreshLabel(sec)) + '</option>';
      }).join('');
      state.autoRefreshMs = Number(opts[0]) || 2000;
      select.value = String(state.autoRefreshMs);

      applyTrafficStateToControls();
      applyAuditStateToControls();
      applyCostStateToControls();
      showPanel(state.activePanel || 'overview');
      applyBilingualChrome();
    }

    async function unblockSemanticSession(sessionID) {
      const id = String(sessionID || '').trim();
      if (!id) return;
      const endpoint = (state.schema && state.schema.endpoints && state.schema.endpoints.semantic_unblock) || '/api/semantic/unblock';
      await fetchJSON(endpoint, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({session_id: id})
      });
      await refreshAll(true);
      renderStatus('Semantic session unblocked: ' + id);
    }

    function closeTrafficDetails() {
      state.trafficDetailRequestID = '';
      const modal = document.getElementById('traffic_details_modal');
      if (modal) modal.classList.remove('open');
    }

    function openTrafficDetails(item) {
      const modal = document.getElementById('traffic_details_modal');
      const title = document.getElementById('traffic_details_title');
      const meta = document.getElementById('traffic_details_meta');
      const req = document.getElementById('traffic_details_request');
      const resp = document.getElementById('traffic_details_response');
      const reason = document.getElementById('traffic_details_reason');
      if (!modal || !title || !meta || !req || !resp || !reason || !item) return;
      state.trafficDetailRequestID = String(item.request_id || '');
      title.innerText = bilingualLabel('Traffic Details') + ' · ' + String(item.request_id || '-');
      const metaItems = [
        ['Timestamp', item.timestamp || '-'],
        ['Session', item.session_id || '-'],
        ['Node', auditNodeID(item) || '-'],
        ['Deployment', auditDeploymentMode(item) || '-'],
        ['Ingress', auditIngressMode(item) || '-'],
        ['Original Target', auditOriginalTarget(item) || '-'],
        ['Upstream Profile', auditUpstreamProfile(item) || '-'],
        ['Route Source', auditRouteSource(item) || '-'],
        ['Protocol', inferAuditProtocol(item) || '-'],
        ['Provider', inferAuditProvider(item) || '-'],
        ['Model', auditModel(item) || '-'],
        ['Repo', auditRepo(item) || '-'],
        ['Target', auditTarget(item) || '-'],
        ['Path', auditPath(item) || '-'],
        ['Channel', item.channel || '-'],
        ['Action', item.action || item.method || '-'],
        ['Tool', item.tool_name || '-'],
        ['Decision', item.decision || '-']
      ];
      meta.innerHTML = metaItems.map(function(pair) {
        return '<div class="detail-item"><div class="k">' + esc(bilingualLabel(pair[0])) + '</div><div class="v">' + esc(pair[1]) + '</div></div>';
      }).join('');
      req.innerText = auditRequestPreview(item) || '-';
      resp.innerText = auditResponsePreview(item) || '-';
      reason.innerText = String(item.reason || '-');
      modal.classList.add('open');
    }

    async function refreshAll(force) {
      if ((!force && state.paused) || !state.schema) return;
      try {
        const query = {};
        const admin = authIsAdmin();
        if (state.approvalHistoryStatus && state.approvalHistoryStatus !== 'ALL') query.approvals_history_status = state.approvalHistoryStatus;
        if (state.approvalHistoryWindow && state.approvalHistoryWindow !== 'all') query.approvals_history_window = state.approvalHistoryWindow;

        const overviewURL = buildURLWithQuery(state.schema.endpoints.overview, query);
        const auditsURL = buildURLWithQuery(state.schema.endpoints.audits || '/api/audits', {mode: 'timeline', source_limit: 5000});
        const trafficURL = buildURLWithQuery(state.schema.endpoints.traffic || '/api/traffic', {mode: 'traffic', source_limit: 5000});
        const policySuggestionsURL = buildURLWithQuery(state.schema.endpoints.policy_suggestions || '/api/policy/suggestions', {
          status: state.policySuggestionStatus === 'ALL' ? '' : state.policySuggestionStatus,
          limit: 200
        });
        const configVersionsURL = buildURLWithQuery(state.schema.endpoints.config_versions || '/api/config/versions', {
          scope: 'config',
          limit: 100
        });
        const policyVersionsURL = buildURLWithQuery(state.schema.endpoints.config_versions || '/api/config/versions', {
          scope: 'policy',
          limit: 100
        });
        const requests = [
          fetchJSON(overviewURL),
          admin ? fetchJSON(state.schema.endpoints.settings || '/api/settings') : Promise.resolve(state.settings || {values: {}, fields: []}),
          fetchJSON(auditsURL),
          fetchJSON(trafficURL),
          admin ? fetchJSON(policySuggestionsURL) : Promise.resolve({items: []}),
          admin ? fetchJSON(configVersionsURL) : Promise.resolve({items: []}),
          admin ? fetchJSON(policyVersionsURL) : Promise.resolve({items: []}),
          admin ? fetchOptionalJSON(state.schema.endpoints.runtime_baseline || '/api/runtime/baseline') : Promise.resolve(null),
          admin ? fetchOptionalJSON(state.schema.endpoints.upstream_governance || '/api/upstream/governance') : Promise.resolve(null)
        ];
        const results = await Promise.all(requests);
        const overview = results[0];
        const settings = results[1];
        const audits = results[2];
        const traffic = results[3];
        const policySuggestions = results[4];
        const configVersions = results[5];
        const policyVersions = results[6];
        const runtimeBaseline = results[7];
        const upstreamGovernance = results[8];

        state.overview = overview || {};
        state.auditItems = Array.isArray(audits && audits.items) ? audits.items : [];
        state.trafficItems = Array.isArray(traffic && traffic.items) ? traffic.items : [];
        state.policySuggestions = Array.isArray(policySuggestions && policySuggestions.items) ? policySuggestions.items : [];
        state.configVersions = Array.isArray(configVersions && configVersions.items) ? configVersions.items : [];
        state.policyVersions = Array.isArray(policyVersions && policyVersions.items) ? policyVersions.items : [];
        state.runtimeBaseline = runtimeBaseline || null;
        state.upstreamGovernance = upstreamGovernance || null;
        ensureSelectedPolicySuggestion();
        if (admin && (!state.settingsDirty || force)) {
          state.settings = settings || {values: {}, fields: []};
          renderSettingsForm();
        } else if (!admin) {
          state.settings = {values: {}, fields: []};
        }
        renderRuntimeSnapshot();
        renderRuntimeBaselinePanel();
        renderUpstreamGovernancePanel();

        updateCards();
        renderTables();
        renderTrafficLogs();
        renderOperations();
        renderCostAnalytics();
        renderPolicyOps();
        renderFreshness();
        if (force || state.activePanel === 'access') {
          await refreshAccessControlData(force);
        } else {
          renderAccessPanel();
        }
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
      try {
        await fetchAuthState();
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus('Auth state load failed: ' + (err && err.message ? err.message : err), 'warn');
      }
      await refreshAll(true);
    }

    window.onload = function() {
      state.languageMode = readInitialLanguageMode();
      updateResolvedLanguage();
      bindLoginControls();
      applyBilingualChrome();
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
          <div class="hero-meta">
            <div class="sub" id="subtitle">P0 Console / Local Zero-Trust / Extensible UI</div>
            <div id="language_switch" class="lang-switch" role="group"></div>
          </div>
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
          <p class="hint">Decision/channel/session/repo/time-range filters for policy decision timeline.</p>
        </div>
        <div class="audit-toolbar">
          <select id="audit_window">
            <option value="24h" selected>Window: 24h</option>
            <option value="1h">Window: 1h</option>
            <option value="15m">Window: 15m</option>
            <option value="5m">Window: 5m</option>
            <option value="7d">Window: 7d</option>
            <option value="all">Window: ALL</option>
          </select>
          <select id="audit_decision">
            <option value="ALL" selected>Decision: ALL</option>
            <option value="ALLOW">ALLOW</option>
            <option value="DENY">DENY</option>
            <option value="APPROVE">APPROVE</option>
          </select>
          <select id="audit_channel">
            <option value="ALL" selected>Channel: ALL</option>
          </select>
          <select id="audit_protocol">
            <option value="ALL" selected>Protocol: ALL</option>
          </select>
          <select id="audit_provider">
            <option value="ALL" selected>Provider: ALL</option>
          </select>
          <select id="audit_node">
            <option value="ALL" selected>Node: ALL</option>
          </select>
          <select id="audit_deployment_mode">
            <option value="ALL" selected>Deployment: ALL</option>
          </select>
          <select id="audit_repo">
            <option value="ALL" selected>Repo: ALL</option>
          </select>
          <select id="audit_ingress_mode">
            <option value="ALL" selected>Ingress: ALL</option>
          </select>
          <select id="audit_upstream_profile">
            <option value="ALL" selected>Upstream: ALL</option>
          </select>
          <select id="audit_route_source">
            <option value="ALL" selected>Route: ALL</option>
          </select>
          <input id="audit_original_target" placeholder="Original target contains..." />
          <input id="audit_session" placeholder="Session contains..." />
          <input id="audit_api_key" placeholder="API key contains..." />
          <input id="audit_request" placeholder="Request ID contains..." />
          <input id="audit_keyword" placeholder="Keyword (tool/reason/method)..." />
          <button id="btn_audit_clear">Clear Filters</button>
        </div>
        <div class="traffic-summary">
          <span id="audit_summary"></span>
          <select id="audit_page_size">
            <option value="20">Audit Page Size: 20</option>
            <option value="50" selected>Audit Page Size: 50</option>
            <option value="100">Audit Page Size: 100</option>
            <option value="200">Audit Page Size: 200</option>
          </select>
          <button id="btn_audit_prev">Prev</button>
          <button id="btn_audit_next">Next</button>
          <span id="audit_page_state">Page 1 / 1</span>
        </div>
        <div id="panel_audits_tables"></div>
      </section>

      <section id="panel_traffic" class="panel">
        <div class="panel-head">
          <h2>Traffic Logs</h2>
          <p class="hint">Session/provider/api key/channel filters for runtime traffic records.</p>
        </div>
        <div class="traffic-toolbar">
          <select id="traffic_window">
            <option value="24h" selected>Window: 24h</option>
            <option value="1h">Window: 1h</option>
            <option value="15m">Window: 15m</option>
            <option value="5m">Window: 5m</option>
            <option value="7d">Window: 7d</option>
            <option value="all">Window: ALL</option>
          </select>
          <select id="traffic_decision">
            <option value="ALL" selected>Decision: ALL</option>
            <option value="ALLOW">ALLOW</option>
            <option value="DENY">DENY</option>
            <option value="APPROVE">APPROVE</option>
          </select>
          <select id="traffic_channel">
            <option value="ALL" selected>Channel: ALL</option>
          </select>
          <select id="traffic_protocol">
            <option value="ALL" selected>Protocol: ALL</option>
          </select>
          <select id="traffic_provider">
            <option value="ALL" selected>Provider: ALL</option>
          </select>
          <select id="traffic_model">
            <option value="ALL" selected>Model: ALL</option>
          </select>
          <select id="traffic_node">
            <option value="ALL" selected>Node: ALL</option>
          </select>
          <select id="traffic_deployment_mode">
            <option value="ALL" selected>Deployment: ALL</option>
          </select>
          <select id="traffic_repo">
            <option value="ALL" selected>Repo: ALL</option>
          </select>
          <select id="traffic_ingress_mode">
            <option value="ALL" selected>Ingress: ALL</option>
          </select>
          <select id="traffic_upstream_profile">
            <option value="ALL" selected>Upstream: ALL</option>
          </select>
          <select id="traffic_route_source">
            <option value="ALL" selected>Route: ALL</option>
          </select>
          <input id="traffic_original_target" placeholder="Original target contains..." />
          <input id="traffic_session" placeholder="Session ID contains..." />
          <input id="traffic_api_key" placeholder="API key contains..." />
          <input id="traffic_request" placeholder="Request ID contains..." />
          <input id="traffic_keyword" placeholder="Keyword: tool/reason/method..." />
          <button id="btn_traffic_clear">Clear Filters</button>
        </div>
        <div id="traffic_summary" class="traffic-summary"></div>
        <div id="traffic_hotspots" class="ops-grid traffic-hotspots-grid"></div>
        <div class="traffic-summary">
          <select id="traffic_page_size">
            <option value="50">Traffic Page Size: 50</option>
            <option value="100" selected>Traffic Page Size: 100</option>
            <option value="200">Traffic Page Size: 200</option>
            <option value="500">Traffic Page Size: 500</option>
          </select>
          <button id="btn_traffic_prev">Prev</button>
          <button id="btn_traffic_next">Next</button>
          <span id="traffic_page_state">Page 1 / 1</span>
        </div>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Timestamp</th>
                <th>Request ID</th>
                <th>Session ID</th>
                <th>Node</th>
                <th>Deployment</th>
                <th>Repo</th>
                <th>Ingress</th>
                <th>Original Target</th>
                <th>Upstream Profile</th>
                <th>Route Source</th>
                <th>Target</th>
                <th>Path</th>
                <th>Request Preview</th>
                <th>Response Preview</th>
                <th>Protocol</th>
                <th>Provider</th>
                <th>Model</th>
                <th>API Key</th>
                <th>Channel</th>
                <th>Action</th>
                <th>Tool</th>
                <th>Decision</th>
                <th>Reason</th>
                <th>Details</th>
              </tr>
            </thead>
            <tbody id="traffic_tbody"></tbody>
          </table>
        </div>
      </section>

      <section id="panel_access" class="panel">
        <div class="panel-head">
          <h2>Access Control</h2>
          <p class="hint">Manage console accounts, credentials, and ingress admission governance.</p>
        </div>
        <div id="access_root"></div>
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
            <h3>Cost API Keys</h3>
            <div class="ops-body" id="ops_cost_keys"></div>
          </section>
          <section class="ops-card">
            <h3>Cost Repos</h3>
            <div class="ops-body" id="ops_cost_repos"></div>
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
          <section class="ops-card">
            <h3>Cluster Support</h3>
            <div class="ops-body" id="ops_cluster_support"></div>
          </section>
          <section class="ops-card">
            <h3>Cluster Coordination</h3>
            <div class="ops-body" id="ops_cluster_coordination"></div>
          </section>
          <section class="ops-card" style="grid-column: 1 / -1;">
            <h3>SSE Analyzer</h3>
            <div class="ops-body" id="ops_sse"></div>
          </section>
        </div>
      </section>

      <section id="panel_cost" class="panel">
        <div class="panel-head">
          <h2>Cost Analytics</h2>
          <p class="hint">Aggregated cost view by repo and API key. Only traffic that actually traversed indie is counted here.</p>
        </div>
        <div class="traffic-toolbar">
          <select id="cost_window">
            <option value="24h" selected>Window: 24h</option>
            <option value="1h">Window: 1h</option>
            <option value="15m">Window: 15m</option>
            <option value="5m">Window: 5m</option>
            <option value="7d">Window: 7d</option>
            <option value="all">Window: ALL</option>
          </select>
          <input id="cost_api_key" placeholder="API key contains..." />
          <input id="cost_repo" placeholder="Repo contains..." />
          <input id="cost_node" placeholder="Node contains..." />
          <select id="cost_deployment_mode">
            <option value="ALL" selected>Deployment: ALL</option>
          </select>
          <select id="cost_ingress_mode">
            <option value="ALL" selected>Ingress: ALL</option>
          </select>
          <button id="btn_cost_clear">Clear Filters</button>
        </div>
        <div id="cost_summary" class="traffic-summary"></div>

        <section class="table-section">
          <h3 class="table-title">By API Key</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Provider</th>
                  <th>API Key</th>
                  <th>Models</th>
                  <th>Ingress Modes</th>
                  <th>Nodes</th>
                  <th>Repos</th>
                  <th>Sessions</th>
                  <th>Input</th>
                  <th>Output</th>
                  <th>Requests</th>
                  <th>Total USD</th>
                  <th>Last Seen</th>
                </tr>
              </thead>
              <tbody id="cost_key_tbody"></tbody>
            </table>
          </div>
        </section>

        <section class="table-section">
          <h3 class="table-title">By Repo</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Repo</th>
                  <th>Models</th>
                  <th>Ingress Modes</th>
                  <th>Nodes</th>
                  <th>API Keys</th>
                  <th>Sessions</th>
                  <th>Blocked Sessions</th>
                  <th>Input</th>
                  <th>Output</th>
                  <th>Requests</th>
                  <th>Total USD</th>
                  <th>Last Seen</th>
                </tr>
              </thead>
              <tbody id="cost_repo_tbody"></tbody>
            </table>
          </div>
        </section>

        <section class="table-section">
          <h3 class="table-title">By Model</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Provider</th>
                  <th>Protocol</th>
                  <th>Model</th>
                  <th>Ingress Modes</th>
                  <th>Nodes</th>
                  <th>Repos</th>
                  <th>API Keys</th>
                  <th>Sessions</th>
                  <th>Requests</th>
                  <th>Input</th>
                  <th>Output</th>
                  <th>Total USD</th>
                </tr>
              </thead>
              <tbody id="cost_model_tbody"></tbody>
            </table>
          </div>
        </section>
      </section>

      <section id="panel_policy" class="panel">
        <div class="panel-head">
          <h2>Policy Ops</h2>
          <p class="hint">Review evidence, edit draft, validate, test, then apply or dismiss.</p>
        </div>
        <div class="policy-toolbar">
          <div class="policy-toolbar-copy">
            <div id="policy_toolbar_title" class="title">Operator Queue</div>
            <div id="policy_toolbar_copy" class="hint">Pick one suggestion and follow the recommended next step.</div>
          </div>
          <div class="policy-toolbar-controls">
            <select id="policy_status" class="policy-select">
              <option value="ALL" selected>Status: ALL</option>
              <option value="pending_review">Status: pending_review</option>
              <option value="validated">Status: validated</option>
              <option value="tested">Status: tested</option>
              <option value="applied">Status: applied</option>
              <option value="dismissed">Status: dismissed</option>
            </select>
            <button id="btn_policy_refresh">Refresh</button>
            <div id="policy_summary" class="status"></div>
          </div>
        </div>
        <div class="policy-shell">
          <aside class="policy-queue-column">
            <section class="policy-surface">
              <div class="policy-surface-head">
                <div>
                  <div id="policy_queue_title" class="policy-surface-title">Evidence Queue</div>
                  <div id="policy_queue_copy" class="policy-surface-copy">Suggestions created from traffic and audit evidence.</div>
                </div>
              </div>
              <div id="policy_suggestion_list" class="policy-list"></div>
            </section>
          </aside>
          <div class="policy-main-column">
            <section class="policy-surface">
              <div class="policy-surface-head">
                <div>
                  <div id="policy_review_title" class="policy-surface-title">Review Workflow</div>
                  <div id="policy_review_copy" class="policy-surface-copy">Edit the draft, then follow validation, test, and apply in order.</div>
                </div>
              </div>
              <div id="policy_editor" class="policy-editor"></div>
            </section>
            <section id="policy_versions_workspace"></section>
          </div>
        </div>
      </section>

      <section id="panel_upstream" class="panel">
        <div class="panel-head">
          <h2>Upstream Governance</h2>
          <p class="hint">Manage DB-backed api_key + model routing profiles.</p>
        </div>
        <section id="upstream_governance_panel" class="settings-group baseline-panel"></section>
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
        <section id="runtime_baseline_panel" class="settings-group baseline-panel"></section>
        <div id="settings_result" class="settings-result"></div>
        <div id="settings_form" class="settings-grid"></div>
      </section>
    </main>
  </div>

  <div id="traffic_details_modal" class="modal-backdrop">
    <div class="modal-card">
      <div class="modal-head">
        <h3 id="traffic_details_title">Traffic Details</h3>
        <button class="btn-small" data-close-traffic-details>Close</button>
      </div>
      <div id="traffic_details_meta" class="detail-grid"></div>
      <div class="policy-field">
        <label>Request Preview</label>
        <pre id="traffic_details_request" class="policy-report"></pre>
      </div>
      <div class="policy-field">
        <label>Response Preview</label>
        <pre id="traffic_details_response" class="policy-report"></pre>
      </div>
      <div class="policy-field">
        <label>Reason</label>
        <pre id="traffic_details_reason" class="policy-report"></pre>
      </div>
    </div>
  </div>

  <div id="login_gate" class="login-gate">
    <div class="login-card">
      <h3>Console Login</h3>
      <div id="login_hint">Sign in with a local console account. Legacy token mode remains available for compatibility.</div>
      <div class="login-stack">
        <input id="login_username" type="text" placeholder="Username" autocomplete="username" />
        <input id="login_password" type="password" placeholder="Password" autocomplete="current-password" />
        <button id="btn_login">Sign In</button>
      </div>
      <details class="login-compat">
        <summary id="login_token_summary">Use legacy access token</summary>
        <div class="login-row">
          <input id="login_token" type="password" placeholder="Access token" autocomplete="off" />
          <button id="btn_login_token">Legacy Token Login</button>
        </div>
      </details>
      <div id="login_message" class="login-msg"></div>
    </div>
  </div>
</body>
</html>`
