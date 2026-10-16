"""xani-face — the face-verification sidecar.

Localhost-only FastAPI process the identity service calls per capture:
  detect (YuNet) -> align -> embed (AuraFace, 512-dim) -> quality gates ->
  anti-spoof (optional MiniFASNet ONNX) -> challenge geometry check -> thumb.

It holds no state and talks to no database: images in, verdict + embedding
out. The Go service owns thresholds, storage, dedupe and decisions.

Models (see MODELS.md for licences — all commercially usable):
  models/yunet.onnx       face detection + 5 landmarks   (MIT, OpenCV zoo)
  models/auraface.onnx    glintr100 recognition          (Apache-2.0, fal/AuraFace-v1)
  models/antispoof.onnx   optional MiniFASNet export     (see MODELS.md)
"""

from __future__ import annotations

import base64
import json
import os
import threading

import cv2
import numpy as np
from fastapi import FastAPI, File, Form, UploadFile
from fastapi.responses import JSONResponse

MODEL_DIR = os.environ.get("FACE_MODEL_DIR", os.path.join(os.path.dirname(__file__), "models"))
MODEL_VERSION = "auraface-v1"
DET_SIZE = 640          # detector input long side
EMBED_SIZE = 112        # arcface-style aligned crop
THUMB_SIZE = 96
MIN_FACE_RATIO = 0.18   # face width / frame width lower bound
MAX_FACE_RATIO = 0.85
TURN_RATIO = 0.22       # |nose offset| / inter-eye distance that counts as a turn
NEUTRAL_RATIO = 0.15

# Canonical arcface 5-point destination (112x112).
ARC_DST = np.array(
    [[38.2946, 51.6963], [73.5318, 51.5014], [56.0252, 71.7366],
     [41.5493, 92.3655], [70.7299, 92.2041]],
    dtype=np.float32,
)

app = FastAPI()
_lock = threading.Lock()  # YuNet instances are not thread-safe


def _require(path: str) -> str:
    if not os.path.isfile(path):
        raise RuntimeError(f"model missing: {path} (run install.sh)")
    return path


_detector = cv2.FaceDetectorYN.create(
    _require(os.path.join(MODEL_DIR, "yunet.onnx")), "", (DET_SIZE, DET_SIZE),
    score_threshold=0.7, nms_threshold=0.3, top_k=5,
)

import onnxruntime as ort  # noqa: E402

_sess_opts = ort.SessionOptions()
_sess_opts.intra_op_num_threads = int(os.environ.get("FACE_ORT_THREADS", "2"))
_embedder = ort.InferenceSession(
    _require(os.path.join(MODEL_DIR, "auraface.onnx")),
    sess_options=_sess_opts, providers=["CPUExecutionProvider"],
)
_embed_input = _embedder.get_inputs()[0].name

_antispoof = None
_AS_PATH = os.path.join(MODEL_DIR, "antispoof.onnx")
if os.path.isfile(_AS_PATH):
    _antispoof = ort.InferenceSession(
        _AS_PATH, sess_options=_sess_opts, providers=["CPUExecutionProvider"])


def _decode(data: bytes):
    img = cv2.imdecode(np.frombuffer(data, np.uint8), cv2.IMREAD_COLOR)
    return img


def _detect(img):
    """Returns (faces Nx15 float32 or None). Thread-safe."""
    h, w = img.shape[:2]
    scale = DET_SIZE / max(h, w)
    small = cv2.resize(img, (int(w * scale), int(h * scale))) if scale < 1 else img.copy()
    with _lock:
        _detector.setInputSize((small.shape[1], small.shape[0]))
        _, faces = _detector.detect(small)
    if faces is None:
        return None
    if scale < 1:
        faces[:, :14] /= scale
    return faces


def _landmarks(face):
    """YuNet row -> 5 (x,y) points: right eye, left eye, nose, mouth R, mouth L."""
    return face[4:14].reshape(5, 2).astype(np.float32)


def _align(img, lm):
    m, _ = cv2.estimateAffinePartial2D(lm, ARC_DST, method=cv2.LMEDS)
    if m is None:
        return None
    return cv2.warpAffine(img, m, (EMBED_SIZE, EMBED_SIZE), borderValue=0)


def _embed(aligned) -> np.ndarray:
    blob = aligned.astype(np.float32)
    blob = (blob - 127.5) / 127.5
    blob = blob[:, :, ::-1]  # BGR -> RGB
    blob = np.transpose(blob, (2, 0, 1))[None]
    out = _embedder.run(None, {_embed_input: blob})[0][0]
    norm = np.linalg.norm(out)
    if norm == 0:
        return out
    return out / norm


def _quality(img, face) -> tuple[float, str]:
    """0..1 quality from face size, brightness and sharpness, with the first
    failing gate named so the app can coach the user."""
    h, w = img.shape[:2]
    fw = face[2]
    ratio = fw / w
    if ratio < MIN_FACE_RATIO:
        return 0.0, "too_far"
    if ratio > MAX_FACE_RATIO:
        return 0.0, "too_close"
    x, y, fw_, fh = (int(max(0, face[0])), int(max(0, face[1])), int(face[2]), int(face[3]))
    crop = img[y:y + fh, x:x + fw_]
    if crop.size == 0:
        return 0.0, "no_face"
    gray = cv2.cvtColor(crop, cv2.COLOR_BGR2GRAY)
    brightness = float(gray.mean()) / 255.0
    if brightness < 0.18:
        return 0.1, "too_dark"
    if brightness > 0.92:
        return 0.1, "too_bright"
    sharp = float(cv2.Laplacian(gray, cv2.CV_64F).var())
    sharp_score = min(1.0, sharp / 120.0)
    size_score = min(1.0, (ratio - MIN_FACE_RATIO) / 0.15)
    bright_score = 1.0 - abs(brightness - 0.5) * 1.4
    q = max(0.0, min(1.0, 0.45 * sharp_score + 0.3 * max(0.0, bright_score) + 0.25 * size_score))
    return q, ""


def _spoof_score(img, face) -> float:
    """1.0 = live. Without the optional model this returns 1.0 and /healthz
    reports antispoof:false — the server-side challenge still stands."""
    if _antispoof is None:
        return 1.0
    x, y, fw, fh = (int(max(0, face[0])), int(max(0, face[1])), int(face[2]), int(face[3]))
    # MiniFASNet-style inputs use a scaled crop around the face.
    cx, cy = x + fw / 2, y + fh / 2
    s = max(fw, fh) * 1.5
    x1, y1 = int(max(0, cx - s / 2)), int(max(0, cy - s / 2))
    x2, y2 = int(min(img.shape[1], cx + s / 2)), int(min(img.shape[0], cy + s / 2))
    crop = img[y1:y2, x1:x2]
    if crop.size == 0:
        return 0.0
    inp = _antispoof.get_inputs()[0]
    size = inp.shape[-1] if isinstance(inp.shape[-1], int) else 80
    blob = cv2.resize(crop, (size, size)).astype(np.float32)
    blob = np.transpose(blob, (2, 0, 1))[None]
    out = _antispoof.run(None, {inp.name: blob})[0][0]
    e = np.exp(out - out.max())
    probs = e / e.sum()
    # Convention: index 1 = live for the documented export (see MODELS.md).
    return float(probs[1]) if probs.shape[0] >= 2 else float(probs[0])


def _yaw_ratio(lm) -> float:
    """Signed nose offset relative to the eye line — a cheap yaw proxy."""
    eye_mid = (lm[0] + lm[1]) / 2.0
    inter = np.linalg.norm(lm[1] - lm[0])
    if inter < 1e-3:
        return 0.0
    return float((lm[2][0] - eye_mid[0]) / inter)


def _challenge_ok(frames: list[bytes], sequence: list[str]) -> tuple[bool, str]:
    """A head-turn challenge needs at least one keyframe clearly turned and
    one near-neutral. Direction is not enforced (front cameras mirror
    inconsistently across devices); magnitude + the single-use server nonce
    carry the replay protection."""
    turns = [s for s in sequence if s.startswith("turn_")]
    if not turns:
        return True, ""
    if len(frames) < 2:
        return False, "missing challenge frames"
    ratios = []
    for data in frames:
        img = _decode(data)
        if img is None:
            continue
        faces = _detect(img)
        if faces is None or len(faces) == 0:
            continue
        ratios.append(_yaw_ratio(_landmarks(faces[0])))
    if len(ratios) < 2:
        return False, "challenge frames unreadable"
    if max(abs(r) for r in ratios) < TURN_RATIO:
        return False, "head turn not detected"
    if min(abs(r) for r in ratios) > NEUTRAL_RATIO:
        return False, "neutral frame not detected"
    return True, ""


def _fail(code: str, reason: str = ""):
    return JSONResponse({"ok": False, "code": code, "reason": reason,
                         "model_version": MODEL_VERSION})


@app.get("/healthz")
def healthz():
    return {"ok": True, "model_version": MODEL_VERSION, "antispoof": _antispoof is not None}


@app.post("/process")
async def process(
    final: UploadFile = File(...),
    sequence: str = Form("[]"),
    min_quality: float = Form(0.35),
    frame0: UploadFile | None = File(None),
    frame1: UploadFile | None = File(None),
    frame2: UploadFile | None = File(None),
):
    img = _decode(await final.read())
    if img is None:
        return _fail("no_face", "image unreadable")

    faces = _detect(img)
    if faces is None or len(faces) == 0:
        return _fail("no_face", "no face in frame")
    if len(faces) > 1:
        return _fail("multi_face", "more than one face in frame")
    face = faces[0]

    quality, gate = _quality(img, face)
    if gate or quality < min_quality:
        return _fail("low_quality", gate or "image quality too low")

    spoof = _spoof_score(img, face)
    if spoof < 0.5:
        return _fail("spoof", "liveness check failed")

    try:
        seq = json.loads(sequence) or []
    except json.JSONDecodeError:
        seq = []
    frames = []
    for f in (frame0, frame1, frame2):
        if f is not None:
            frames.append(await f.read())
    ok, reason = _challenge_ok(frames, seq)
    if not ok:
        return _fail("challenge_failed", reason)

    lm = _landmarks(face)
    aligned = _align(img, lm)
    if aligned is None:
        return _fail("no_face", "alignment failed")
    emb = _embed(aligned)

    x, y = int(max(0, face[0])), int(max(0, face[1]))
    fw, fh = int(face[2]), int(face[3])
    crop = img[max(0, y - fh // 4):y + fh + fh // 4, max(0, x - fw // 4):x + fw + fw // 4]
    if crop.size == 0:
        crop = img
    thumb = cv2.resize(crop, (THUMB_SIZE, int(THUMB_SIZE * crop.shape[0] / crop.shape[1])))
    ok_enc, buf = cv2.imencode(".jpg", thumb, [cv2.IMWRITE_JPEG_QUALITY, 70])

    return {
        "ok": True,
        "embedding": [round(float(v), 6) for v in emb.tolist()],
        "quality": round(quality, 4),
        "spoof_score": round(spoof, 4),
        "model_version": MODEL_VERSION,
        "thumb_b64": base64.b64encode(buf.tobytes()).decode() if ok_enc else "",
    }
