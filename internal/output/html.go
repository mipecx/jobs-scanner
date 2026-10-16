package output

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
)

var pageTemplate = template.Must(template.New("page").Parse(pageHTML))

type pageData struct {
	Data  template.JS
	Marks template.JS
}

// WriteHTML renders records as a self-contained, sortable and filterable HTML
// page. marks maps a vacancy URL to "shortlist", "applied" or "hidden".
func WriteHTML(w io.Writer, records []Record, marks map[string]string) error {
	if records == nil {
		records = []Record{}
	}
	if marks == nil {
		marks = map[string]string{}
	}
	// json.Marshal escapes "<", ">" and "&", so the payload cannot break out of
	// the <script> elements it is embedded in.
	data, err := json.Marshal(records)
	if err != nil {
		return fmt.Errorf("output: marshal html data: %w", err)
	}
	marksJSON, err := json.Marshal(marks)
	if err != nil {
		return fmt.Errorf("output: marshal marks: %w", err)
	}
	if err := pageTemplate.Execute(w, pageData{Data: template.JS(data), Marks: template.JS(marksJSON)}); err != nil {
		return fmt.Errorf("output: render html: %w", err)
	}
	return nil
}

const pageHTML = `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>jobs-scanner</title>
<style>
  :root {
    color-scheme: light dark;
    --border: color-mix(in srgb, canvastext 12%, transparent);
    --border-strong: color-mix(in srgb, canvastext 24%, transparent);
    --muted: color-mix(in srgb, canvastext 55%, transparent);
    --accent: #3b82f6;
    --saved: #2e9e5b;
    --applied: #3b82f6;
    --hidden: #d23f3f;
  }
  * { box-sizing: border-box; }
  html, body { height: 100%; margin: 0; }
  body { display: flex; flex-direction: column; font: 14px/1.45 -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Arial, sans-serif; -webkit-font-smoothing: antialiased; }

  header {
    flex: 0 0 auto;
    padding: 10px 16px 12px;
    background: canvas;
    border-bottom: 1px solid var(--border);
  }
  .bar { display: flex; align-items: baseline; gap: 12px; margin-bottom: 10px; }
  h1 { margin: 0; font-size: 16px; letter-spacing: .2px; }
  .count { color: var(--muted); font-size: 12.5px; }

  .controls { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
  .controls input, .controls select {
    padding: 6px 9px; font: inherit; font-size: 13px;
    border: 1px solid var(--border-strong); border-radius: 8px;
    background: canvas; color: canvastext;
  }
  .controls input:focus, .controls select:focus {
    outline: 2px solid color-mix(in srgb, var(--accent) 45%, transparent);
    outline-offset: 0;
  }
  #q { min-width: 220px; flex: 0 1 320px; }
  .min { display: inline-flex; align-items: center; gap: 6px; color: var(--muted); font-size: 13px; }
  .min input { width: 64px; }

  main { flex: 1 1 auto; min-height: 0; padding: 12px 16px 16px; }
  .table-wrap { height: 100%; overflow: auto; border: 1px solid var(--border); border-radius: 10px; }
  table { width: 100%; min-width: 1180px; border-collapse: separate; border-spacing: 0; table-layout: fixed; }
  col.c-score { width: 58px; }
  col.c-source { width: 108px; }
  col.c-company { width: 168px; }
  col.c-salary { width: 132px; }
  col.c-location { width: 140px; }
  col.c-experience { width: 118px; }
  col.c-schedule { width: 108px; }
  col.c-date { width: 102px; }
  col.c-act { width: 110px; }

  th, td {
    padding: 9px 10px; border-bottom: 1px solid var(--border);
    vertical-align: top; text-align: left; overflow-wrap: break-word;
  }
  th {
    position: sticky; top: 0; z-index: 1;
    background: canvas; box-shadow: inset 0 -1px 0 var(--border);
    font-weight: 600; font-size: 12.5px; color: var(--muted);
    cursor: pointer; user-select: none; white-space: nowrap;
  }
  th:hover { color: var(--accent); }
  th[data-key="score"] { text-align: right; }
  th.act { cursor: default; }
  th.act:hover { color: var(--muted); }

  tbody tr:nth-child(even) { background: color-mix(in srgb, canvastext 3.5%, transparent); }
  tbody tr:hover { background: color-mix(in srgb, canvastext 8%, transparent); }
  tbody tr.hidden { opacity: .55; }
  tr.saved td.score { box-shadow: inset 3px 0 0 var(--saved); }
  tr.applied td.score { box-shadow: inset 3px 0 0 var(--applied); }
  tr.hidden td.score { box-shadow: inset 3px 0 0 var(--hidden); }

  td.score { text-align: right; padding-right: 12px; box-shadow: inset 3px 0 0 transparent; }
  .badge {
    display: inline-block; min-width: 40px; padding: 2px 8px; border-radius: 999px;
    font-size: 12.5px; font-weight: 600; font-variant-numeric: tabular-nums;
    text-align: center; white-space: nowrap;
    background: color-mix(in srgb, currentColor 16%, transparent);
  }
  .badge.hi { color: var(--saved); }
  .badge.mid { color: #b07a10; }
  .badge.lo { color: var(--muted); }

  td.src { color: var(--muted); font-size: 12.5px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  td.date { color: var(--muted); white-space: nowrap; }
  td.title a { color: inherit; font-weight: 600; text-decoration: none; }
  td.title a:hover { text-decoration: underline; }

  td.act { white-space: nowrap; }
  .actions { display: inline-flex; gap: 4px; }
  .btn {
    width: 28px; height: 26px; display: inline-flex; align-items: center; justify-content: center;
    border: 1px solid var(--border-strong); background: canvas; color: canvastext;
    border-radius: 7px; padding: 0; cursor: pointer; font-size: 13px; line-height: 1;
  }
  .btn:hover { border-color: var(--accent); color: var(--accent); }
  .btn.on { background: var(--accent); border-color: var(--accent); color: #fff; }
  .btn.saved.on { background: var(--saved); border-color: var(--saved); }
  .btn.hide.on { background: var(--hidden); border-color: var(--hidden); }

  .empty { padding: 48px; text-align: center; color: var(--muted); }
</style>
</head>
<body>
<header>
  <div class="bar">
    <h1>jobs-scanner</h1>
    <span id="count" class="count"></span>
  </div>
  <div class="controls">
    <input id="q" type="search" placeholder="поиск…">
    <select id="source"><option value="">все источники</option></select>
    <select id="view">
      <option value="all">все</option>
      <option value="shortlist">★ шорт-лист</option>
      <option value="applied">✓ откликнулся</option>
      <option value="hidden">✕ скрытые</option>
    </select>
    <label class="min">скор ≥ <input id="minscore" type="number" value="0" min="0" max="100"></label>
  </div>
</header>
<main>
  <div class="table-wrap">
    <table>
      <colgroup>
        <col class="c-score"><col class="c-source"><col class="c-title"><col class="c-company">
        <col class="c-salary"><col class="c-location"><col class="c-experience">
        <col class="c-schedule"><col class="c-date"><col class="c-act">
      </colgroup>
      <thead>
        <tr>
          <th data-key="score">Скор</th>
          <th data-key="source">Источник</th>
          <th data-key="title">Вакансия</th>
          <th data-key="company">Компания</th>
          <th data-key="salary">Доход</th>
          <th data-key="location">Место</th>
          <th data-key="experience">Опыт</th>
          <th data-key="schedule">Формат</th>
          <th data-key="published_at">Дата</th>
          <th class="act" title="★ шорт-лист · ✓ откликнулся · ✕ скрыть">Отметки</th>
        </tr>
      </thead>
      <tbody id="rows"></tbody>
    </table>
  </div>
</main>
<script id="data" type="application/json">{{.Data}}</script>
<script id="marks" type="application/json">{{.Marks}}</script>
<script>
(function () {
  var rows = [], marks = {};
  try { rows = JSON.parse(document.getElementById('data').textContent || '[]'); } catch (e) {}
  try { marks = JSON.parse(document.getElementById('marks').textContent || '{}'); } catch (e) {}
  var offline = location.protocol === 'file:';
  if (offline) { try { marks = JSON.parse(localStorage.getItem('jobsMarks') || '{}'); } catch (e) { marks = {}; } }

  var state = { sort: 'score', dir: -1, q: '', source: '', min: 0, view: 'all' };
  var tbody = document.getElementById('rows');
  var countEl = document.getElementById('count');
  var qEl = document.getElementById('q');
  var srcEl = document.getElementById('source');
  var minEl = document.getElementById('minscore');
  var viewEl = document.getElementById('view');

  function persist() {
    var json = JSON.stringify(marks);
    if (offline) { try { localStorage.setItem('jobsMarks', json); } catch (e) {} return; }
    try {
      fetch('api/marks', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: json });
    } catch (e) {}
  }
  function status(r) { return marks[r.url] || ''; }
  function toggle(r, value) {
    if (!r.url) return;
    marks[r.url] = marks[r.url] === value ? '' : value;
    if (!marks[r.url]) delete marks[r.url];
    persist();
    render();
  }
  function haystack(r) {
    return [r.title, r.company, r.salary, r.location, r.experience,
            r.schedule, r.description, r.raw_text].join(' ').toLowerCase();
  }
  function fmtDate(s) { return s ? String(s).slice(0, 10) : ''; }

  function inView(r) {
    var st = status(r);
    if (state.view === 'hidden') return st === 'hidden';
    if (state.view === 'shortlist') return st === 'shortlist';
    if (state.view === 'applied') return st === 'applied';
    return st !== 'hidden';
  }

  function view() {
    var q = state.q.toLowerCase();
    return rows.filter(function (r) {
      if (!inView(r)) return false;
      if (state.source && r.source !== state.source) return false;
      if ((r.score || 0) < state.min) return false;
      if (q && haystack(r).indexOf(q) < 0) return false;
      return true;
    }).sort(function (a, b) {
      var x = a[state.sort], y = b[state.sort];
      if (state.sort === 'score') { x = +x || 0; y = +y || 0; }
      else { x = x || ''; y = y || ''; }
      if (x < y) return -state.dir;
      if (x > y) return state.dir;
      return 0;
    });
  }

  function cell(text, cls) {
    var td = document.createElement('td');
    if (cls) td.className = cls;
    td.textContent = text == null ? '' : text;
    return td;
  }

  function actionBtn(label, cls, on, handler) {
    var b = document.createElement('button');
    b.className = 'btn ' + cls + (on ? ' on' : '');
    b.type = 'button';
    b.textContent = label;
    b.title = label === '★' ? 'шорт-лист' : label === '✓' ? 'откликнулся' : 'скрыть';
    b.addEventListener('click', handler);
    return b;
  }

  function scoreCell(score) {
    var td = document.createElement('td');
    td.className = 'score';
    var badge = document.createElement('span');
    badge.className = 'badge ' + (score >= 70 ? 'hi' : score >= 40 ? 'mid' : 'lo');
    badge.textContent = String(score);
    td.appendChild(badge);
    return td;
  }

  function render() {
    var list = view();
    tbody.textContent = '';
    list.forEach(function (r) {
      var st = status(r);
      var tr = document.createElement('tr');
      if (st) tr.className = st;

      tr.appendChild(scoreCell(r.score || 0));
      tr.appendChild(cell(r.source, 'src'));

      var tdTitle = document.createElement('td');
      tdTitle.className = 'title';
      if (r.url) {
        var a = document.createElement('a');
        a.href = r.url; a.target = '_blank'; a.rel = 'noopener';
        a.textContent = r.title || '(без названия)';
        tdTitle.appendChild(a);
      } else {
        tdTitle.textContent = r.title || '';
      }
      tr.appendChild(tdTitle);

      tr.appendChild(cell(r.company));
      tr.appendChild(cell(r.salary));
      tr.appendChild(cell(r.location));
      tr.appendChild(cell(r.experience));
      tr.appendChild(cell(r.schedule));
      tr.appendChild(cell(fmtDate(r.published_at), 'date'));

      var actions = document.createElement('td');
      actions.className = 'act';
      var wrap = document.createElement('div');
      wrap.className = 'actions';
      wrap.appendChild(actionBtn('★', 'saved', st === 'shortlist', function () { toggle(r, 'shortlist'); }));
      wrap.appendChild(actionBtn('✓', 'applied', st === 'applied', function () { toggle(r, 'applied'); }));
      wrap.appendChild(actionBtn('✕', 'hide', st === 'hidden', function () { toggle(r, 'hidden'); }));
      actions.appendChild(wrap);
      tr.appendChild(actions);

      tbody.appendChild(tr);
    });
    if (!list.length) {
      var tr = document.createElement('tr');
      var td = cell('ничего не найдено', 'empty');
      td.colSpan = 10;
      tr.appendChild(td);
      tbody.appendChild(tr);
    }
    var saved = rows.filter(function (r) { return status(r) === 'shortlist'; }).length;
    var hidden = rows.filter(function (r) { return status(r) === 'hidden'; }).length;
    countEl.textContent = 'показано ' + list.length + ' из ' + rows.length +
      ' · ★ ' + saved + ' · ✕ ' + hidden;
  }

  var sources = [];
  rows.forEach(function (r) { if (r.source && sources.indexOf(r.source) < 0) sources.push(r.source); });
  sources.sort().forEach(function (s) {
    var o = document.createElement('option'); o.value = s; o.textContent = s; srcEl.appendChild(o);
  });

  qEl.addEventListener('input', function () { state.q = qEl.value; render(); });
  srcEl.addEventListener('change', function () { state.source = srcEl.value; render(); });
  minEl.addEventListener('input', function () { state.min = +minEl.value || 0; render(); });
  viewEl.addEventListener('change', function () { state.view = viewEl.value; render(); });

  document.querySelectorAll('th[data-key]').forEach(function (th) {
    th.addEventListener('click', function () {
      var key = th.getAttribute('data-key');
      if (state.sort === key) { state.dir = -state.dir; }
      else { state.sort = key; state.dir = key === 'score' ? -1 : 1; }
      render();
    });
  });

  render();
})();
</script>
</body>
</html>
`
