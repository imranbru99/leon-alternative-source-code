(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  const sent = new WeakMap();
  document.addEventListener('submit', e => {
    const b = e.submitter, f = e.target; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) return e.preventDefault();
    if (e.defaultPrevented || f.getAttribute('method') !== 'post') return;
    const what = [b?.getAttribute('formaction') || f.getAttribute('action'), ...[...new FormData(f)].map(([k, v]) => k + '=' + (v.name ?? v)), b?.name, b?.value].join('\n');
    if (sent.get(f) === what) return e.preventDefault(); // a double click sends the same form only once
    setTimeout(() => { if (!e.defaultPrevented) { sent.set(f, what); setTimeout(() => sent.delete(f), 10000); } });
  });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  const form = document.getElementById('say'); if (!form) return;
  const $ = id => document.getElementById(id), log = $('log'), mic = $('mic'), hear = $('hear'), aloud = $('aloud'), wake = $('wake'), lang = $('lang'), box = form.elements.text;
  const store = (el, k, prop) => { const v = localStorage.getItem(k); if (v !== null) el[prop] = prop === 'checked' ? v === 'true' : v; el.addEventListener('change', () => localStorage.setItem(k, el[prop])); };
  log.scrollTop = log.scrollHeight;
  store(aloud, 'aloud', 'checked'); store(lang, 'lang', 'value');
  const el = (c, t) => { const e = document.createElement('div'); e.className = c; e.textContent = t; log.append(e); log.scrollTop = log.scrollHeight; return e; };
  const speak = t => { if (!aloud.checked || !window.speechSynthesis) return; const u = new SpeechSynthesisUtterance(t.replace(/https?:\S+/g, '')); u.lang = lang.value; speechSynthesis.cancel(); speechSynthesis.speak(u); };
  const send = async (text, voice) => {
    text = text.trim(); if (!text) return; $('first')?.remove(); el('said', text); const r = el('reply', '…');
    try {
      const a = await fetch('/app/say', { method: 'POST', headers: { accept: 'application/json' }, body: new URLSearchParams({ text, voice: voice ? '1' : '' }) }), d = await a.json();
      r.textContent = d.reply || d.error; if (d.status !== 'answered') r.classList.add('off');
      if (d.skill) { const s = document.createElement('small'); s.textContent = d.skill + (d.confidence ? ', ' + d.confidence + '%' : ''); r.append(s); } log.scrollTop = log.scrollHeight; speak(d.reply || d.error);
    } catch { r.textContent = 'The server cannot be reached.'; r.classList.add('off'); }
  };
  form.addEventListener('submit', e => { e.preventDefault(); const t = box.value; box.value = ''; send(t); });
  window.live?.addEventListener('notification', e => speak(JSON.parse(e.data).title));
  const Rec = window.SpeechRecognition || window.webkitSpeechRecognition;
  if (!Rec) { mic.disabled = wake.disabled = true; hear.textContent = 'This browser has no speech recognition. Typing works.'; return; }
  let rec = null, always = false;
  const stop = () => { always = false; const r = rec; rec = null; r?.stop(); mic.classList.remove('on'); };
  const listen = cont => {
    stop(); always = cont; const r = rec = new Rec(); r.lang = lang.value; r.continuous = cont; r.interimResults = !cont;
    r.onresult = e => { const x = e.results[e.results.length - 1], t = x[0].transcript; if (!x.isFinal) { box.value = t; return; } box.value = ''; if (!cont) return send(t, true); const m = t.match(/\bcorvid\b[,\s]*(.+)/i); if (m) send(m[1], true); };
    r.onerror = e => { if (e.error === 'not-allowed' || e.error === 'service-not-allowed') { stop(); wake.checked = false; hear.textContent = 'The microphone is blocked in this browser.'; } };
    r.onend = () => { if (rec !== r) return; if (always) { setTimeout(() => { if (rec === r) r.start(); }, 400); } else { rec = null; mic.classList.remove('on'); hear.textContent = ''; } };
    r.start(); if (cont) hear.textContent = 'Say “Corvid” and your request.'; else { mic.classList.add('on'); hear.textContent = 'Listening'; }
  };
  mic.onclick = () => { if (mic.classList.contains('on')) { stop(); hear.textContent = ''; } else { wake.checked = false; listen(false); } };
  wake.onchange = () => { if (wake.checked) listen(true); else { stop(); hear.textContent = ''; } };
})();
