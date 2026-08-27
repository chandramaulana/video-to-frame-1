/* Halaman daftar project. */
(function () {
  'use strict';
  const { $, api, toast, fmtDur, fmtDate } = window.VTF;

  async function load() {
    let list;
    try {
      list = await api('/api/projects');
    } catch (e) {
      $('#loading').textContent = 'Gagal memuat daftar project: ' + e.message;
      return;
    }

    $('#loading').style.display = 'none';
    $('#pcount').textContent = list.length + ' project';

    const grid = $('#pgrid');
    grid.innerHTML = '';

    if (!list.length) {
      $('#empty').style.display = 'block';
      return;
    }
    $('#empty').style.display = 'none';

    list.forEach(p => grid.appendChild(card(p)));
  }

  function card(p) {
    const el = document.createElement('div');
    el.className = 'pcard';
    const url = '/project/' + p.id;

    const thumb = p.thumb
      ? '<img class="thumb" loading="lazy" src="/frames/' + p.id + '/' +
        encodeURIComponent(p.thumb) + '" alt="">'
      : '<div class="ph">🎞</div>';

    el.innerHTML =
      thumb +
      '<div class="body">' +
        '<div class="nm"></div>' +
        '<div class="meta">' +
          '<b>' + p.frame_count + '</b> frame · ' + p.size_h + '<br>' +
          p.resolution + ' · ' + fmtDur(p.duration) + ' · video ' + p.video_size_h + '<br>' +
          fmtDate(p.created_at) +
        '</div>' +
      '</div>' +
      '<div class="acts">' +
        '<span class="badge ' + p.status + '">' + p.status + '</span>' +
        '<div class="sp"></div>' +
        (p.frame_count ? '<button class="ghost sm" data-act="zip">⬇ ZIP</button>' : '') +
        '<button class="danger ghost sm" data-act="del">Hapus</button>' +
      '</div>';

    // textContent: nama project bisa mengandung karakter HTML
    el.querySelector('.nm').textContent = p.name;

    const go = () => { window.location = url; };
    el.querySelector('.nm').onclick = go;
    const th = el.querySelector('.thumb') || el.querySelector('.ph');
    if (th) th.onclick = go;

    const zip = el.querySelector('[data-act=zip]');
    if (zip) zip.onclick = ev => {
      ev.stopPropagation();
      toast('Menyiapkan ZIP…');
      window.location = '/api/download/' + p.id;
    };

    el.querySelector('[data-act=del]').onclick = async ev => {
      ev.stopPropagation();
      if (!confirm('Hapus project "' + p.name + '" beserta video dan semua frame?')) return;
      try {
        await api('/api/project/' + p.id, { method: 'DELETE' });
        toast('Project dihapus', 'ok');
        load();
      } catch (e) { toast(e.message, 'err'); }
    };

    return el;
  }

  load();
})();
