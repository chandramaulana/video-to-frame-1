# -*- coding: utf-8 -*-
"""Operasi tingkat rendah pada video & frame (OpenCV)."""

import math

import cv2

from .config import MAX_FRAMES
from .utils import to_int, to_float


def probe_video(path):
    """Baca metadata video. Raise RuntimeError kalau tidak bisa dibuka."""
    cap = cv2.VideoCapture(path)
    if not cap.isOpened():
        raise RuntimeError("Video tidak bisa dibaca / codec tidak didukung.")
    fps = cap.get(cv2.CAP_PROP_FPS) or 0
    total = int(cap.get(cv2.CAP_PROP_FRAME_COUNT) or 0)
    width = int(cap.get(cv2.CAP_PROP_FRAME_WIDTH) or 0)
    height = int(cap.get(cv2.CAP_PROP_FRAME_HEIGHT) or 0)
    cap.release()

    # sebagian container melaporkan fps ngawur
    if fps <= 0 or math.isnan(fps) or fps > 1000:
        fps = 25.0

    return {
        "fps": round(fps, 3),
        "total_frames": total,
        "width": width,
        "height": height,
        "duration": round((total / fps) if total > 0 else 0, 2),
    }


def resize_frame(frame, mode, custom_w=0, custom_h=0):
    """mode: original | 1440 | 1080 | 720 | 640 | 480 | custom (angka = tinggi target)."""
    h, w = frame.shape[:2]

    if mode == "original":
        return frame

    if mode == "custom":
        tw, th = to_int(custom_w), to_int(custom_h)
        if tw <= 0 and th <= 0:
            return frame
        if tw <= 0:
            tw = max(2, int(round(w * (th / float(h)))))
        if th <= 0:
            th = max(2, int(round(h * (tw / float(w)))))
    else:
        th = to_int(mode, -1)
        if th <= 0:
            return frame
        if th >= h:
            return frame                    # jangan upscale
        tw = max(2, int(round(w * (th / float(h)))))

    tw += tw % 2                            # genapkan, ramah encoder
    th += th % 2
    interp = cv2.INTER_AREA if (tw * th) < (w * h) else cv2.INTER_CUBIC
    return cv2.resize(frame, (tw, th), interpolation=interp)


def frame_signature(frame):
    """dHash 64-bit untuk mendeteksi frame kembar (CCTV / video statis)."""
    small = cv2.resize(frame, (9, 8), interpolation=cv2.INTER_AREA)
    gray = cv2.cvtColor(small, cv2.COLOR_BGR2GRAY)
    diff = gray[:, 1:] > gray[:, :-1]
    bits = 0
    for b in diff.flatten():
        bits = (bits << 1) | int(b)
    return bits


def hamming(a, b):
    return bin(a ^ b).count("1")


def blur_score(frame):
    """Variance of Laplacian — makin kecil makin buram."""
    gray = cv2.cvtColor(frame, cv2.COLOR_BGR2GRAY)
    return cv2.Laplacian(gray, cv2.CV_64F).var()


def encoder_for(fmt, quality):
    """Kembalikan (format, ekstensi, parameter encode OpenCV)."""
    quality = max(1, min(100, to_int(quality, 90)))
    if fmt == "png":
        # PNG: 0 = tanpa kompresi, 9 = maksimal
        return "png", ".png", [cv2.IMWRITE_PNG_COMPRESSION,
                               int(round((100 - quality) / 100.0 * 9))]
    if fmt == "webp":
        return "webp", ".webp", [cv2.IMWRITE_WEBP_QUALITY, quality]
    return "jpg", ".jpg", [cv2.IMWRITE_JPEG_QUALITY, quality]


def build_index_list(info, params):
    """Susun daftar index frame yang akan diambil sesuai mode."""
    total = info["total_frames"]
    fps = info["fps"]
    duration = info["duration"]
    mode = params.get("mode", "count")

    start = to_float(params.get("start_time"), 0.0)
    end = to_float(params.get("end_time"), 0.0)

    if start < 0:
        start = 0.0
    if end <= 0 or end > duration:
        end = duration
    if end <= start:                        # rentang terbalik -> pakai penuh
        start, end = 0.0, duration

    f_start = max(0, int(round(start * fps)))
    f_end = int(round(end * fps))
    if total > 0:
        f_start = min(f_start, total - 1)
        f_end = min(f_end, total - 1)
    if f_end < f_start:
        f_end = f_start
    span = f_end - f_start + 1

    if mode == "interval":
        every = max(1, to_int(params.get("every"), 10))
        return list(range(f_start, f_end + 1, every))[:MAX_FRAMES]

    if mode == "fps":
        target = to_float(params.get("target_fps"), 1.0)
        target = max(0.01, min(target, fps))
        step = fps / target
        out, cur = [], float(f_start)
        while cur <= f_end and len(out) < MAX_FRAMES:
            out.append(int(round(cur)))
            cur += step
        return sorted(set(out))

    # default: mode "count" — sebar merata
    n = max(1, min(to_int(params.get("count"), 50), MAX_FRAMES))
    if span > 0:
        n = min(n, span)
    if n == 1:
        return [f_start]
    step = (span - 1) / float(n - 1)
    return sorted({int(round(f_start + i * step)) for i in range(n)})
