/* Halaman import video baru. */
(function () {
  'use strict';
  const { $, toast } = window.VTF;

  let busy = false;

  const drop = $('#drop');
  drop.onclick = () => { if (!busy) $('#file').click(); };

  ['dragover', 'dragenter'].forEach(e =>
    drop.addEventListener(e, ev => { ev.preventDefault(); drop.classList.add('over'); }));
  ['dragleave', 'drop'].forEach(e =>
    drop.addEventListener(e, ev => { ev.preventDefault(); drop.classList.remove('over'); }));

  drop.addEventListener('drop', ev => {
    if (!busy && ev.dataTransfer.files.length) upload(ev.dataTransfer.files[0]);
  });
  $('#file').onchange = e => {
    if (e.target.files.length) upload(e.target.files[0]);
  };

  function upload(file) {
    busy = true;
    const fd = new FormData();
    fd.append('video', file);
    const name = $('#pname').value.trim();
    if (name) fd.append('name', name);

    $('#upbox').style.display = 'block';
    $('#upbar').style.width = '0%';
    $('#uptxt').textContent = 'Mengunggah ' + file.name + '…';

    // XHR dipakai (bukan fetch) supaya dapat progress upload
    const xhr = new XMLHttpRequest();
    xhr.open('POST', '/api/upload');

    xhr.upload.onprogress = e => {
      if (!e.lengthComputable) return;
      const p = e.loaded / e.total * 100;
      $('#upbar').style.width = p + '%';
      $('#uptxt').textContent = 'Mengunggah… ' + p.toFixed(0) + '%';
    };

    xhr.onload = () => {
      let r = {};
      try { r = JSON.parse(xhr.responseText); } catch (e) { /* ditangani di bawah */ }
      if (xhr.status === 200 && r.id) {
        $('#uptxt').textContent = 'Berhasil. Membuka project…';
        window.location = '/project/' + r.id;   // langsung ke halaman review
      } else {
        busy = false;
        $('#upbox').style.display = 'none';
        $('#file').value = '';
        toast(r.error || ('Gagal upload (HTTP ' + xhr.status + ')'), 'err');
      }
    };

    xhr.onerror = () => {
      busy = false;
      $('#upbox').style.display = 'none';
      $('#file').value = '';
      toast('Koneksi gagal saat mengunggah.', 'err');
    };

    xhr.send(fd);
  }
})();
