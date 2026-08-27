# -*- coding: utf-8 -*-
"""Semua endpoint HTTP / API."""

import os
import shutil
from datetime import datetime

from flask import (Blueprint, request, jsonify, send_file, abort,
                   render_template, current_app)

from core.config import ALLOWED_EXT, PROJECTS_DIR
from core.utils import (new_project_id, project_path, project_dir,
                        human_size, is_valid_pid)
from core.video import probe_video
from core import storage, extractor

bp = Blueprint("main", __name__)


def _check_pid(pid):
    if not is_valid_pid(pid):
        abort(400, "Project id tidak valid")


# --------------------------------------------------------------------------
# Halaman
# --------------------------------------------------------------------------
@bp.route("/")
def page_projects():
    """Daftar semua project."""
    return render_template("projects.html", active="projects")


@bp.route("/new")
def page_new():
    """Form import video baru."""
    return render_template("new.html", active="new")


@bp.route("/project/<pid>")
def page_review(pid):
    """Halaman review: parameter, ekstraksi, preview & edit frame."""
    _check_pid(pid)
    m = storage.read_meta(pid)
    if not m:
        abort(404, "Project tidak ditemukan")
    return render_template("review.html", active="projects", project=m)


# --------------------------------------------------------------------------
# Project
# --------------------------------------------------------------------------
@bp.route("/api/projects")
def api_projects():
    return jsonify(storage.list_projects())


@bp.route("/api/upload", methods=["POST"])
def api_upload():
    if "video" not in request.files:
        return jsonify({"error": "File video tidak ditemukan."}), 400

    f = request.files["video"]
    if not f.filename:
        return jsonify({"error": "Nama file kosong."}), 400

    ext = os.path.splitext(f.filename)[1].lower()
    if ext not in ALLOWED_EXT:
        return jsonify({"error": "Format tidak didukung: %s" % ext}), 400

    pid = new_project_id(f.filename)
    pdir = project_dir(pid)
    os.makedirs(pdir, exist_ok=True)
    vpath = os.path.join(pdir, "source" + ext)
    f.save(vpath)

    try:
        info = probe_video(vpath)
    except Exception as e:
        shutil.rmtree(pdir, ignore_errors=True)
        return jsonify({"error": str(e)}), 400

    size = os.path.getsize(vpath)
    meta = {
        "id": pid,
        "name": (request.form.get("name") or "").strip()
                or os.path.splitext(f.filename)[0],
        "original_filename": f.filename,
        "video_file": os.path.basename(vpath),
        "video_size": size,
        "video_size_h": human_size(size),
        "video_info": info,
        "created_at": datetime.now().isoformat(timespec="seconds"),
        "status": "uploaded",
        "frames": [],
    }
    storage.write_meta(pid, meta)
    return jsonify({"id": pid, "meta": meta})


@bp.route("/api/project/<pid>")
def api_project(pid):
    _check_pid(pid)
    m = storage.read_meta(pid)
    if not m:
        return jsonify({"error": "Project tidak ditemukan."}), 404
    return jsonify(m)


@bp.route("/api/project/<pid>", methods=["DELETE"])
def api_project_delete(pid):
    _check_pid(pid)
    if not storage.delete_project(pid):
        return jsonify({"error": "Project tidak ditemukan."}), 404
    extractor.clear_job(pid)
    return jsonify({"ok": True})


@bp.route("/api/project/<pid>/rename", methods=["POST"])
def api_project_rename(pid):
    _check_pid(pid)
    m = storage.read_meta(pid)
    if not m:
        return jsonify({"error": "Project tidak ditemukan."}), 404

    name = ((request.get_json(force=True, silent=True) or {}).get("name") or "").strip()
    if not name:
        return jsonify({"error": "Nama tidak boleh kosong."}), 400

    m["name"] = name[:120]
    storage.write_meta(pid, m)
    return jsonify({"ok": True, "name": m["name"]})


# --------------------------------------------------------------------------
# Ekstraksi
# --------------------------------------------------------------------------
@bp.route("/api/extract/<pid>", methods=["POST"])
def api_extract(pid):
    _check_pid(pid)
    m = storage.read_meta(pid)
    if not m:
        return jsonify({"error": "Project tidak ditemukan."}), 404

    vpath = project_path(pid, m["video_file"])
    if not os.path.exists(vpath):
        return jsonify({"error": "File video sumber hilang."}), 404
    if extractor.is_running(pid):
        return jsonify({"error": "Ekstraksi sedang berjalan."}), 409

    params = request.get_json(force=True, silent=True) or {}
    m["status"] = "processing"
    m["params"] = params
    storage.write_meta(pid, m)

    extractor.start(pid, vpath, params)
    return jsonify({"ok": True})


@bp.route("/api/progress/<pid>")
def api_progress(pid):
    _check_pid(pid)
    job = extractor.get_job(pid)
    if job:
        return jsonify(job)

    # tidak ada job di memori (mis. server baru restart) — pakai status dari meta
    m = storage.read_meta(pid)
    if m and m.get("status") == "ready":
        n = len(m.get("frames", []))
        return jsonify({"status": "done", "progress": 100,
                        "message": "Selesai.", "done": n, "total": n})
    return jsonify({"status": "idle", "progress": 0, "message": ""})


# --------------------------------------------------------------------------
# Frame
# --------------------------------------------------------------------------
@bp.route("/api/project/<pid>/frames", methods=["DELETE"])
def api_delete_frames(pid):
    _check_pid(pid)
    files = (request.get_json(force=True, silent=True) or {}).get("files") or []
    if not files:
        return jsonify({"error": "Tidak ada frame yang dipilih."}), 400

    res = storage.delete_frames(pid, files)
    if res is None:
        return jsonify({"error": "Project tidak ditemukan."}), 404
    res["ok"] = True
    return jsonify(res)


@bp.route("/frames/<pid>/<path:fname>")
def serve_frame(pid, fname):
    _check_pid(pid)
    if ".." in fname or fname.startswith(("/", "\\")):
        abort(400)
    fp = project_path(pid, "frames", fname)
    if not os.path.exists(fp):
        abort(404)
    return send_file(fp, conditional=True)


@bp.route("/video/<pid>")
def serve_video(pid):
    _check_pid(pid)
    m = storage.read_meta(pid)
    if not m:
        abort(404)
    fp = project_path(pid, m["video_file"])
    if not os.path.exists(fp):
        abort(404)
    return send_file(fp, conditional=True)


@bp.route("/api/download/<pid>")
def api_download(pid):
    _check_pid(pid)
    zpath, name = storage.build_zip(pid)
    if not zpath:
        abort(400, name)
    return send_file(zpath, as_attachment=True,
                     download_name=name, mimetype="application/zip")
