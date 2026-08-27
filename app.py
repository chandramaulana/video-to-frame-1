#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""
Video To Frame Dashboard — entrypoint.

Ekstraksi frame dari video untuk bahan anotasi Label Studio (training YOLO).

Jalankan:  python app.py
Buka:      http://127.0.0.1:5000
"""

from core.config import PROJECTS_DIR, HOST, PORT
from web import create_app

app = create_app()


if __name__ == "__main__":
    print("=" * 62)
    print("  Video To Frame Dashboard")
    print("  Projects : %s" % PROJECTS_DIR)
    print("  URL      : http://127.0.0.1:%d" % PORT)
    print("=" * 62)
    app.run(host=HOST, port=PORT, debug=False, threaded=True)
