# -*- coding: utf-8 -*-
"""Proses ekstraksi frame di background thread + pelacakan progress."""

import os
import shutil
import threading
import traceback
from datetime import datetime

import cv2

from .utils import project_path, safe_prefix, to_int, to_float
from .video import (probe_video, resize_frame, frame_signature, hamming,
                    blur_score, encoder_for, build_index_list)
from .storage import read_meta, write_meta, invalidate_zip

# progress job di memori: { pid: {status, progress, message, done, total, skipped} }
_JOBS = {}
_LOCK = threading.Lock()


def set_job(pid, **kw):
    with _LOCK:
        _JOBS.setdefault(pid, {}).update(kw)


def get_job(pid):
    with _LOCK:
        return dict(_JOBS.get(pid, {}))


def clear_job(pid):
    with _LOCK:
        _JOBS.pop(pid, None)


def is_running(pid):
    return get_job(pid).get("status") == "running"


def start(pid, video_file, params):
    """Jalankan ekstraksi di thread terpisah supaya UI tidak nge-freeze."""
    set_job(pid, status="running", progress=0, message="Menyiapkan...",
            done=0, total=0, skipped=0)
    t = threading.Thread(target=_worker, args=(pid, video_file, params), daemon=True)
    t.start()
    return t


def _worker(pid, video_file, params):
    frames_dir = project_path(pid, "frames")
    try:
        set_job(pid, status="running", progress=0, message="Membaca video...",
                done=0, total=0, skipped=0)

        info = probe_video(video_file)
        indexes = build_index_list(info, params)
        if not indexes:
            raise RuntimeError("Tidak ada frame yang cocok dengan parameter tersebut.")
        total_out = len(indexes)

        # ekstraksi ulang: bersihkan hasil lama
        if os.path.isdir(frames_dir):
            shutil.rmtree(frames_dir, ignore_errors=True)
        os.makedirs(frames_dir, exist_ok=True)

        fmt, ext, enc = encoder_for(params.get("format", "jpg"), params.get("quality", 90))
        rmode = params.get("resolution", "original")
        cw, ch = params.get("custom_w", 0), params.get("custom_h", 0)
        prefix = safe_prefix(params.get("prefix"))

        dedup = bool(params.get("dedup"))
        dedup_thr = max(0, min(32, to_int(params.get("dedup_threshold"), 3)))
        skip_blur = bool(params.get("skip_blur"))
        blur_thr = to_float(params.get("blur_threshold"), 60.0)

        cap = cv2.VideoCapture(video_file)
        if not cap.isOpened():
            raise RuntimeError("Gagal membuka video.")

        fps = info["fps"]
        want = set(indexes)
        max_idx = max(indexes)
        frames_meta = []
        saved = skipped = 0
        last_sig = None
        cur = 0

        set_job(pid, message="Mengekstrak frame...", total=total_out)

        # scan berurutan: lebih andal daripada seek acak pada video ter-kompresi
        while cur <= max_idx:
            ret, frame = cap.read()
            if not ret:
                break

            if cur in want:
                keep = True

                if dedup:
                    sig = frame_signature(frame)
                    if last_sig is not None and hamming(sig, last_sig) <= dedup_thr:
                        keep = False
                    else:
                        last_sig = sig

                if keep and skip_blur and blur_score(frame) < blur_thr:
                    keep = False

                if not keep:
                    skipped += 1
                else:
                    out = resize_frame(frame, rmode, cw, ch)
                    fname = "%s_%06d%s" % (prefix, saved, ext)
                    fpath = os.path.join(frames_dir, fname)
                    if cv2.imwrite(fpath, out, enc):
                        frames_meta.append({
                            "file": fname,
                            "index": cur,
                            "time": round(cur / fps, 3),
                            "w": int(out.shape[1]),
                            "h": int(out.shape[0]),
                            "size": os.path.getsize(fpath),
                        })
                        saved += 1

                processed = saved + skipped
                if processed % 5 == 0 or processed == total_out:
                    set_job(pid, done=saved, skipped=skipped,
                            progress=round(processed / float(total_out) * 100, 1),
                            message="Mengekstrak... %d tersimpan / %d diproses"
                                    % (saved, processed))
            cur += 1

        cap.release()

        if saved == 0:
            raise RuntimeError("Tidak ada frame tersimpan. Longgarkan filter blur/duplikat.")

        meta = read_meta(pid) or {}
        meta.update({
            "id": pid,
            "video_info": info,
            "params": params,
            "frames": frames_meta,
            "frame_count": saved,
            "skipped": skipped,
            "extracted_at": datetime.now().isoformat(timespec="seconds"),
            "status": "ready",
        })
        meta.pop("error", None)
        meta.setdefault("created_at", meta["extracted_at"])
        write_meta(pid, meta)
        invalidate_zip(pid)

        set_job(pid, status="done", progress=100, done=saved, skipped=skipped,
                total=total_out,
                message="Selesai. %d frame dihasilkan%s."
                        % (saved, (", %d dilewati" % skipped) if skipped else ""))

    except Exception as e:
        traceback.print_exc()
        meta = read_meta(pid) or {}
        meta["status"] = "error"
        meta["error"] = str(e)
        meta.setdefault("id", pid)
        try:
            write_meta(pid, meta)
        except OSError:
            pass
        set_job(pid, status="error", message=str(e), progress=0)
