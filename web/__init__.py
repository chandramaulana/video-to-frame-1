# -*- coding: utf-8 -*-
"""Lapisan web: Flask app factory."""

from flask import Flask

from core.config import MAX_UPLOAD, ensure_dirs


def create_app():
    ensure_dirs()
    app = Flask(__name__,
                template_folder="templates",
                static_folder="static")
    app.config["MAX_CONTENT_LENGTH"] = MAX_UPLOAD

    from .routes import bp
    app.register_blueprint(bp)
    return app
