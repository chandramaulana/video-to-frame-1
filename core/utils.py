# -*- coding: utf-8 -*-
"""Fungsi bantu umum: slug, ukuran, path project."""

import os
import re
from datetime import datetime

from .config import PROJECTS_DIR


def slugify(name):
    """Ubah nama file/project jadi slug aman untuk nama folder."""
    name = os.path.splitext(name)[0]
    name = re.sub(r"[^A-Za-z0-9_\-]+", "-", name).strip("-").lower()
    return name[:40] or "project"


def new_project_id(original_name):
    """ID project = timestamp + slug, supaya unik dan urut secara alami."""
    stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
    return "%s_%s" % (stamp, slugify(original_name))


def is_valid_pid(pid):
    """Cegah path traversal dari input user."""
    return bool(pid) and ".." not in pid and re.fullmatch(r"[A-Za-z0-9_\-\.]+", pid) is not None


def project_dir(pid):
    return os.path.join(PROJECTS_DIR, pid)


def project_path(pid, *parts):
    return os.path.join(PROJECTS_DIR, pid, *parts)


def human_size(n):
    n = float(n)
    for unit in ["B", "KB", "MB", "GB", "TB"]:
        if n < 1024.0:
            return "%.1f %s" % (n, unit)
        n /= 1024.0
    return "%.1f PB" % n


def safe_prefix(value, fallback="frame"):
    out = re.sub(r"[^A-Za-z0-9_\-]+", "", value or "")
    return out or fallback


def to_int(value, default=0):
    try:
        return int(value)
    except (TypeError, ValueError):
        return default


def to_float(value, default=0.0):
    try:
        return float(value)
    except (TypeError, ValueError):
        return default
