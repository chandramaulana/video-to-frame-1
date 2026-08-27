/* Dipakai semua halaman: tema, toast, helper API, modal preview. */
window.VTF = (function () {
  'use strict';

  const $ = s => document.querySelector(s);

  // ==================== TEMA ====================
  const THEME_KEY = 'vtf-theme';

  function store(k, v) { try { localStorage.setItem(k, v); } catch (e) {} }
  function load(k) { try { return localStorage.getItem(k); } catch (e) { return null; } }

  /** Tema efektif saat ini: pilihan user, kalau tidak ada ikut sistem. */
  function currentTheme() {
    const t = document.documentElement.dataset.theme;
    if (t === 'light' || t === 'dark') return t;
    return window.matchMedia &&
           window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
  }

  function applyTheme(t) {
    if (t) { document.documentElement.dataset.theme = t; store(THEME_KEY, t); }
    const btn = $('#themeBtn');
    // ikon menunjukkan tema yang akan dituju kalau diklik
    if (btn) btn.textContent = currentTheme() === 'dark' ? '☀️' : '🌙';
  }

  function initTheme() {
    applyTheme(null);
    const btn = $('#themeBtn');
    if (btn) btn.onclick = () => applyTheme(currentTheme() === 'dark' ? 'light' : 'dark');

    // ikuti perubahan sistem selama user belum memilih manual
    if (window.matchMedia) {
      const mq = window.matchMedia('(prefers-color-scheme: light)');
      const onChange = () => { if (!load(THEME_KEY)) applyTheme(null); };
      if (mq.addEventListener) mq.addEventListener('change', onChange);
      else if (mq.addListener) mq.addListener(onChange);
    }
  }

  // ==================== TOAST ====================
  function toast(msg, kind) {
    const box = $('#toast');
    if (!box) return;
    const d = document.createElement('div');
    d.className = 'tst ' + (kind || '');
    d.textContent = msg;
    box.appendChild(d);
    setTimeout(() => { d.style.opacity = 0; setTimeout(() => d.remove(), 300); }, 3600);
  }

  // ==================== API ====================
  async function api(url, opts) {
    const r = await fetch(url, opts);
    let j;
    try { j = await r.json(); }
    catch (e) { throw new Error('Respons server tidak valid (HTTP ' + r.status + ').'); }
    if (j && j.error) throw new Error(j.error);
    return j;
  }

  const jsonReq = (method, body) => ({
    method: method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body)
  });

  // ==================== FORMAT ====================
  function fmtDur(s) {
    s = Math.max(0, Math.round(s || 0));
    const m = Math.floor(s / 60);
    return (m ? m + 'm ' : '') + (s % 60) + 's';
  }

  function fmtDate(iso) {
    if (!iso) return '-';
    const d = new Date(iso);
    if (isNaN(d)) return iso;
    const p = n => String(n).padStart(2, '0');
    return p(d.getDate()) + '/' + p(d.getMonth() + 1) + '/' + d.getFullYear() +
           ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
  }

  // ==================== MODAL ====================
  function initModal() {
    const m = $('#modal');
    if (!m) return;
    m.onclick = () => m.classList.remove('on');
    document.addEventListener('keydown', e => {
      if (e.key === 'Escape') m.classList.remove('on');
    });
  }

  function showImage(src, caption) {
    const m = $('#modal');
    if (!m) return;
    $('#mimg').src = src;
    $('#mtxt').textContent = caption || '';
    m.classList.add('on');
  }

  // ==================== JAM NAVBAR ====================
  const HARI = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];
  const BULAN = ['Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni', 'Juli',
                 'Agustus', 'September', 'Oktober', 'November', 'Desember'];

  function initClock() {
    const elDate = $('#clockDate');
    const elTime = $('#clockTime');
    if (!elDate || !elTime) return;

    const pad = n => String(n).padStart(2, '0');

    function tick() {
      const d = new Date();
      elDate.textContent = HARI[d.getDay()] + ', ' + d.getDate() + ' ' +
                           BULAN[d.getMonth()] + ' ' + d.getFullYear();
      elTime.textContent = pad(d.getHours()) + ':' + pad(d.getMinutes()) +
                           ':' + pad(d.getSeconds());
    }

    tick();
    // sinkron ke pergantian detik supaya tidak ngesot
    setTimeout(() => { tick(); setInterval(tick, 1000); }, 1000 - new Date().getMilliseconds());
  }

  // ==================== TINGGI HEADER ====================
  /* Header bisa berubah tinggi (wrap di layar sempit). Ukur dan simpan ke
     --hdr supaya sidebar sticky menempel tepat di bawahnya. */
  function initHeaderVar() {
    const hd = document.querySelector('header');
    if (!hd) return;

    const sync = () => {
      const h = Math.round(hd.getBoundingClientRect().height);
      if (h) document.documentElement.style.setProperty('--hdr', h + 'px');
    };

    sync();
    if (window.ResizeObserver) new ResizeObserver(sync).observe(hd);
    else window.addEventListener('resize', sync);
  }

  // ==================== INIT ====================
  initTheme();
  initModal();
  initClock();
  initHeaderVar();

  return { $, api, jsonReq, toast, fmtDur, fmtDate, showImage, store, load };
})();
