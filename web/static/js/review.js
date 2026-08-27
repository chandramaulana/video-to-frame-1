/* Halaman review project: parameter, ekstraksi, preview & edit frame. */
(function () {
  'use strict';
  const { $, api, jsonReq, toast, fmtDur, showImage, store, load } = window.VTF;

  const PID = $('#reviewPage').dataset.pid;
  const COLS_KEY = 'vtf-cols';

  const S = {
    meta: null,
    sel: new Set(),
    mode: 'count',
    poll: null
  };

  // ==================== KERAPATAN GRID ====================
  function initCols() {
    const saved = parseInt(load(COLS_KEY), 10);
    const el = $('#cols');
    if (saved >= 2 && saved <= 10) el.value = saved;
    applyCols(el.value);
    el.oninput = () => { applyCols(el.value); store(COLS_KEY, el.value); };
  }

  function applyCols(n) {
    n = parseInt(n, 10) || 6;
    const grid = $('#grid');
    grid.style.setProperty('--cols', n);
    // grid renggang -> caption & checkbox ikut diperbesar
    grid.classList.toggle('wide', n <= 4);
    $('#colsVal').textContent = n + ' / baris';
  }

  // ==================== PARAMETER ====================
  function initParams() {
    document.querySelectorAll('#segmode button').forEach(b => {
      b.onclick = () => {
        document.querySelectorAll('#segmode button').forEach(x => x.classList.remove('on'));
        b.classList.add('on');
        S.mode = b.dataset.m;
        ['count', 'interval', 'fps'].forEach(m =>
          $('#m-' + m).style.display = (m === S.mode ? 'block' : 'none'));
        estimate();
      };
    });

    $('#quality').oninput = e => { $('#qval').textContent = e.target.value; };
    $('#res').onchange = e => {
      $('#customres').style.display = (e.target.value === 'custom' ? 'flex' : 'none');
    };
    ['#count', '#every', '#tfps', '#tstart', '#tend'].forEach(sel => {
      const el = $(sel);
      if (el) el.oninput = estimate;
    });
  }

  /** Estimasi jumlah gambar sebelum ekstraksi dijalankan. */
  function estimate() {
    if (!S.meta) return;
    const vi = S.meta.video_info || {};
    const dur = vi.duration || 0;
    const fps = vi.fps || 25;

    let a = parseFloat($('#tstart').value) || 0;
    let b = parseFloat($('#tend').value);
    if (!b || b > dur) b = dur;
    if (b <= a) { a = 0; b = dur; }
    const span = Math.max(0, b - a);

    $('#durHint').textContent = 'Durasi video ' + fmtDur(dur) +
      ' · rentang aktif ' + fmtDur(span) + ' · ' + fps.toFixed(2) + ' fps';

    const every = Math.max(1, parseInt($('#every').value) || 10);
    $('#everyHint').textContent = '≈ ' + Math.floor(span * fps / every) +
      ' gambar (tiap ' + (every / fps).toFixed(2) + ' detik)';

    const tf = Math.max(0.01, parseFloat($('#tfps').value) || 1);
    $('#fpsHint').textContent = '≈ ' + Math.floor(span * tf) + ' gambar';
  }

  function readParams() {
    return {
      mode: S.mode,
      count: parseInt($('#count').value) || 100,
      every: parseInt($('#every').value) || 10,
      target_fps: parseFloat($('#tfps').value) || 1,
      start_time: parseFloat($('#tstart').value) || 0,
      end_time: parseFloat($('#tend').value) || 0,
      resolution: $('#res').value,
      custom_w: parseInt($('#cw').value) || 0,
      custom_h: parseInt($('#chh').value) || 0,
      format: $('#fmt').value,
      quality: parseInt($('#quality').value) || 90,
      prefix: $('#prefix').value || 'frame',
      dedup: $('#dedup').checked,
      skip_blur: $('#skipblur').checked
    };
  }

  /** Muat ulang form dari parameter terakhir yang dipakai project. */
  function applyParams(p) {
    p = p || {};
    if (p.mode) {
      const btn = document.querySelector('#segmode button[data-m="' + p.mode + '"]');
      if (btn) btn.click();
    }
    if (p.count) $('#count').value = p.count;
    if (p.every) $('#every').value = p.every;
    if (p.target_fps) $('#tfps').value = p.target_fps;
    if (p.resolution) {
      $('#res').value = p.resolution;
      $('#customres').style.display = (p.resolution === 'custom' ? 'flex' : 'none');
    }
    if (p.custom_w) $('#cw').value = p.custom_w;
    if (p.custom_h) $('#chh').value = p.custom_h;
    if (p.format) $('#fmt').value = p.format;
    if (p.quality) { $('#quality').value = p.quality; $('#qval').textContent = p.quality; }
    if (p.prefix) $('#prefix').value = p.prefix;
    $('#dedup').checked = !!p.dedup;
    $('#skipblur').checked = !!p.skip_blur;
    $('#tstart').value = p.start_time || '';
    $('#tend').value = p.end_time || '';
  }

  // ==================== MUAT PROJECT ====================
  async function reload() {
    let m;
    try { m = await api('/api/project/' + PID); }
    catch (e) { toast(e.message, 'err'); return; }

    S.meta = m;
    S.sel.clear();

    $('#ptitle').textContent = m.name;
    const badge = $('#pbadge');
    badge.textContent = m.status;
    badge.className = 'badge ' + m.status;

    applyParams(m.params);
    estimate();
    renderInfo();
    renderFrames();

    if (m.status === 'processing') startPoll();
  }

  function renderInfo() {
    const vi = S.meta.video_info || {};
    const rows = [
      ['Resolusi', vi.width + '×' + vi.height],
      ['Frame rate', (vi.fps || 0).toFixed(2) + ' fps'],
      ['Durasi', fmtDur(vi.duration)],
      ['Total frame', vi.total_frames || 0],
      ['Ukuran file', S.meta.video_size_h || '-']
    ];
    $('#vinfo').innerHTML = rows
      .map(r => '<dt>' + r[0] + '</dt><dd>' + r[1] + '</dd>')
      .join('');
  }

  // ==================== GRID FRAME ====================
  function renderFrames() {
    const m = S.meta;
    const fr = m.frames || [];
    const bytes = fr.reduce((a, b) => a + (b.size || 0), 0);

    $('#fcount').textContent = fr.length ? '(' + fr.length + ' frame)' : '';
    $('#pstat').innerHTML = fr.length
      ? 'Hasil: <b>' + fr.length + '</b> frame · <b>' +
        (bytes / 1048576).toFixed(1) + ' MB</b>' +
        (fr[0] ? ' · <b>' + fr[0].w + '×' + fr[0].h + '</b>' : '') +
        (m.skipped ? ' · dilewati <b>' + m.skipped + '</b>' : '')
      : '';

    const g = $('#grid');
    $('#selbar').style.display = fr.length ? 'flex' : 'none';

    if (!fr.length) {
      g.innerHTML = '<div class="empty" style="grid-column:1/-1">' +
        '<div class="ico">🖼</div>' +
        '<p>Belum ada frame.<br>Atur parameter di kiri lalu klik <b>Ekstrak Frame</b>.</p>' +
        '</div>';
      updateSelUI();
      return;
    }

    g.innerHTML = '';
    fr.forEach(f => {
      const d = document.createElement('div');
      d.className = 'fr' + (S.sel.has(f.file) ? ' sel' : '');
      d.innerHTML =
        '<img loading="lazy" src="/frames/' + PID + '/' +
          encodeURIComponent(f.file) + '" alt="">' +
        '<div class="ck">✓</div>' +
        '<div class="cap"><b>' + f.file + '</b>' +
          f.time.toFixed(2) + 's · ' + f.w + '×' + f.h + '</div>';

      d.onclick = ev => {
        if (ev.shiftKey) { preview(f); return; }   // shift+klik = lihat besar
        if (S.sel.has(f.file)) S.sel.delete(f.file); else S.sel.add(f.file);
        d.classList.toggle('sel');
        updateSelUI();
      };
      d.ondblclick = () => preview(f);
      g.appendChild(d);
    });

    updateSelUI();
  }

  function preview(f) {
    showImage('/frames/' + PID + '/' + encodeURIComponent(f.file),
      f.file + ' — detik ' + f.time.toFixed(3) + ' · frame #' + f.index +
      ' · ' + f.w + '×' + f.h + ' · ' + (f.size / 1024).toFixed(0) + ' KB');
  }

  function updateSelUI() {
    $('#bdel').textContent = '🗑 Hapus terpilih (' + S.sel.size + ')';
    $('#bdel').disabled = S.sel.size === 0;
  }

  // ==================== AKSI ====================
  function initActions() {
    $('#ball').onclick = () => {
      (S.meta.frames || []).forEach(f => S.sel.add(f.file));
      renderFrames();
    };

    $('#bnone').onclick = () => { S.sel.clear(); renderFrames(); };

    $('#binvert').onclick = () => {
      const n = new Set();
      (S.meta.frames || []).forEach(f => { if (!S.sel.has(f.file)) n.add(f.file); });
      S.sel = n;
      renderFrames();
    };

    $('#bdel').onclick = async () => {
      if (!S.sel.size) return;
      if (!confirm('Hapus ' + S.sel.size + ' frame terpilih? Tindakan ini permanen.')) return;
      try {
        const j = await api('/api/project/' + PID + '/frames',
          jsonReq('DELETE', { files: [...S.sel] }));
        toast(j.removed + ' frame dihapus, sisa ' + j.remaining, 'ok');
        await reload();
      } catch (e) { toast(e.message, 'err'); }
    };

    $('#bzip').onclick = () => {
      if (!S.meta.frames || !S.meta.frames.length) { toast('Belum ada frame.', 'err'); return; }
      toast('Menyiapkan ZIP…');
      window.location = '/api/download/' + PID;
    };

    $('#brename').onclick = async () => {
      const n = prompt('Nama project:', S.meta.name);
      if (n === null) return;
      try {
        const j = await api('/api/project/' + PID + '/rename', jsonReq('POST', { name: n }));
        S.meta.name = j.name;
        $('#ptitle').textContent = j.name;
        document.title = j.name + ' — Video To Frame';
        toast('Nama diperbarui', 'ok');
      } catch (e) { toast(e.message, 'err'); }
    };

    $('#bdelproj').onclick = async () => {
      if (!confirm('Hapus project "' + S.meta.name + '" beserta video dan semua frame?')) return;
      try {
        await api('/api/project/' + PID, { method: 'DELETE' });
        window.location = '/';
      } catch (e) { toast(e.message, 'err'); }
    };

    $('#run').onclick = async () => {
      const n = (S.meta.frames || []).length;
      if (n && !confirm('Ekstrak ulang akan MENGHAPUS ' + n + ' frame yang ada. Lanjutkan?')) return;

      $('#run').disabled = true;
      $('#progbox').style.display = 'block';
      $('#pbar').style.width = '0%';
      $('#ptxt').textContent = 'Memulai…';

      try {
        await api('/api/extract/' + PID, jsonReq('POST', readParams()));
        startPoll();
      } catch (e) {
        toast(e.message, 'err');
        $('#run').disabled = false;
        $('#progbox').style.display = 'none';
      }
    };
  }

  // ==================== PROGRESS ====================
  function startPoll() {
    clearInterval(S.poll);
    $('#run').disabled = true;
    $('#progbox').style.display = 'block';

    S.poll = setInterval(async () => {
      let j;
      try { j = await api('/api/progress/' + PID); }
      catch (e) { return; }   // gangguan sesaat — coba lagi tick berikutnya

      $('#pbar').style.width = (j.progress || 0) + '%';
      $('#ptxt').textContent = j.message || '';

      if (j.status === 'done') {
        clearInterval(S.poll);
        $('#run').disabled = false;
        toast(j.message || 'Ekstraksi selesai', 'ok');
        setTimeout(() => { $('#progbox').style.display = 'none'; }, 2500);
        await reload();
      } else if (j.status === 'error') {
        clearInterval(S.poll);
        $('#run').disabled = false;
        toast(j.message || 'Ekstraksi gagal', 'err');
        await reload();
      }
    }, 700);
  }

  // ==================== INIT ====================
  initCols();
  initParams();
  initActions();
  reload();
})();
