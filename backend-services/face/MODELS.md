# xani-face models — provenance and licences

The identity service must never ship weights we cannot use commercially.
InsightFace's own pretrained packs (buffalo_l, antelopev2) are licensed for
**non-commercial research only** and are deliberately NOT used here.

| File (models/) | Source | Licence | Role |
|---|---|---|---|
| `yunet.onnx` | [opencv_zoo face_detection_yunet_2023mar](https://github.com/opencv/opencv_zoo/tree/main/models/face_detection_yunet) | MIT | Detection + 5 landmarks |
| `auraface.onnx` | [fal/AuraFace-v1 `glintr100.onnx`](https://huggingface.co/fal/AuraFace-v1) | Apache-2.0 | 512-dim recognition embedding (ArcFace-compatible, trained for commercial use) |
| `antispoof.onnx` | optional — MiniFASNet export, see below | verify before install | Print/replay anti-spoof |

`install.sh` downloads the first two from the pinned URLs and records each
file's SHA-256 in `models/MODELS.sha256` on first install; later runs verify
against that record and refuse a changed file.

## Anti-spoof (optional)

The sidecar runs without `antispoof.onnx`: `/healthz` then reports
`antispoof: false` and the spoof gate passes. Replay protection still comes
from the server-issued single-use head-turn challenge validated here.

To enable model-based anti-spoof, export MiniFASNetV2 from
[minivision-ai/Silent-Face-Anti-Spoofing](https://github.com/minivision-ai/Silent-Face-Anti-Spoofing)
(Apache-2.0) to ONNX with output `[spoof, live]` softmax order, verify the
repo licence at download time, and place it at `models/antispoof.onnx`.

Honest limits: MiniFASNet catches printed photos and screen replays; it does
not reliably defeat deepfakes or virtual cameras. Those are mitigated by the
challenge, rate limits and manual review — not claimed away.

## Embedding compatibility

`model_version` (`auraface-v1`) is stored on every embedding row. Swapping the
recognition model requires a re-embed of `face_identities` — embeddings from
different models must never be compared.
