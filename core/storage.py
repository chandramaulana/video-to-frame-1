# -*- coding: utf-8 -*-
"""Penyimpanan project di disk: meta.json, daftar project, hapus, ZIP."""

import os
import json
import shutil
import zipfile

from .config import PROJECTS_DIR
from .utils import project_dir, project_path, human_size, slugify


def meta_path(pid):
    return project_path(pid, "meta.json")


def read_meta(pid):
    p = meta_path(pid)
    if not os.path.exists(p):
        return None
    try:
        with open(p, "r", encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def write_meta(pid, meta):
    with open(meta_path(pid), "w", encoding="utf-8") as f:
        json.dump(meta, f, indent=2, ensure_ascii=False)


def project_exists(pid):
    return os.path.isdir(project_dir(pid))


def list_projects():
    """Ringkasan semua project, terbaru di atas."""
    items = []
    if not os.path.isdir(PROJECTS_DIR):
        return items

    for pid in os.listdir(PROJECTS_DIR):
        if not os.path.isdir(os.path.join(PROJECTS_DIR, pid)):
            continue
        m = read_meta(pid)
        if not m:
            continue
        frames = m.get("frames", [])
        vi = m.get("video_info", {})
        items.append({
            "id": pid,
            "name": m.get("name", pid),
            "created_at": m.get("created_at", ""),
            "frame_count": len(frames),
            "status": m.get("status", "unknown"),
            "error": m.get("error"),
            "thumb": frames[0]["file"] if frames else None,
            "size_h": human_size(sum(f.get("size", 0) for f in frames)),
            "video_size_h": m.get("video_size_h", "-"),
            "duration": vi.get("duration", 0),
            "resolution": "%sx%s" % (vi.get("width", "?"), vi.get("height", "?")),
        })

    items.sort(key=lambda x: x["created_at"], reverse=True)
    return items


def delete_project(pid):
    d = project_dir(pid)
    if not os.path.isdir(d):
        return False
    shutil.rmtree(d, ignore_errors=True)
    return True


def invalidate_zip(pid):
    """Buang ZIP lama supaya tidak basi setelah frame berubah."""
    zp = project_path(pid, "download.zip")
    if os.path.exists(zp):
        try:
            os.remove(zp)
        except OSError:
            pass


def delete_frames(pid, files):
    """Hapus sebagian frame (permanen) lalu perbarui meta."""
    m = read_meta(pid)
    if not m:
        return None

    files = set(files)
    kept, removed = [], 0
    for fr in m.get("frames", []):
        if fr["file"] in files:
            fp = project_path(pid, "frames", fr["file"])
            try:
                if os.path.exists(fp):
                    os.remove(fp)
                removed += 1
            except OSError:
                kept.append(fr)          # gagal hapus -> tetap dicatat
        else:
            kept.append(fr)

    m["frames"] = kept
    m["frame_count"] = len(kept)
    write_meta(pid, m)
    invalidate_zip(pid)
    return {"removed": removed, "remaining": len(kept)}


def build_zip(pid):
    """Bangun (atau pakai ulang) ZIP berisi frame + info.json."""
    m = read_meta(pid)
    if not m:
        return None, "Project tidak ditemukan"

    frames = m.get("frames", [])
    if not frames:
        return None, "Belum ada frame untuk diunduh"

    zpath = project_path(pid, "download.zip")
    frames_dir = project_path(pid, "frames")

    # bangun ulang hanya kalau ZIP lebih tua dari frame terbaru
    rebuild = True
    if os.path.exists(zpath):
        try:
            newest = max(os.path.getmtime(os.path.join(frames_dir, f["file"]))
                         for f in frames
                         if os.path.exists(os.path.join(frames_dir, f["file"])))
            rebuild = os.path.getmtime(zpath) < newest
        except ValueError:
            rebuild = True

    if rebuild:
        tmp = zpath + ".tmp"
        with zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED, compresslevel=6) as z:
            for fr in frames:
                fp = os.path.join(frames_dir, fr["file"])
                if os.path.exists(fp):
                    z.write(fp, arcname="images/" + fr["file"])
            z.writestr("info.json", json.dumps({
                "project": m.get("name"),
                "created_at": m.get("created_at"),
                "video_info": m.get("video_info"),
                "params": m.get("params"),
                "frame_count": len(frames),
            }, indent=2, ensure_ascii=False))
        if os.path.exists(zpath):
            os.remove(zpath)
        os.replace(tmp, zpath)

    return zpath, "%s_frames.zip" % (slugify(m.get("name", pid)) or pid)
