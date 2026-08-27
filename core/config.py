# -*- coding: utf-8 -*-
"""Konfigurasi global aplikasi."""

import os

BASE_DIR = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PROJECTS_DIR = os.path.join(BASE_DIR, "projects")

# Format video yang boleh diunggah
ALLOWED_EXT = {".mp4", ".avi", ".mov", ".mkv", ".webm", ".flv",
               ".wmv", ".m4v", ".mpg", ".mpeg", ".3gp", ".ts"}

MAX_UPLOAD = 8 * 1024 * 1024 * 1024   # 8 GB
MAX_FRAMES = 20000                    # pengaman per project

HOST = "0.0.0.0"
PORT = 5000


def ensure_dirs():
    os.makedirs(PROJECTS_DIR, exist_ok=True)
