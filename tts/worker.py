"""Local JSON-lines worker. Only the parent Go process supplies file paths."""
import json
import os
from pathlib import Path
import sys
import traceback

# Reserve stdout for replies, including during third-party imports.
out = sys.stdout
sys.stdout = sys.stderr
os.environ["HF_HUB_OFFLINE"] = "1"
os.environ["TRANSFORMERS_OFFLINE"] = "1"
os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"

import soundfile as sf
import torch
from qwen_tts import Qwen3TTSModel

MODEL = "0c0e3051f131929182e2c023b9537f8b1c68adfe"
model_dir = Path(__file__).resolve().parents[1] / ".tts" / "model" / MODEL
if not torch.cuda.is_available():
    raise RuntimeError("Qwen3-TTS requires PyTorch with CUDA")

model = Qwen3TTSModel.from_pretrained(
    str(model_dir), device_map="cuda:0", dtype=torch.bfloat16,
    attn_implementation="sdpa", local_files_only=True,
)

for line in sys.stdin.buffer:
    try:
        job = json.loads(line)
        text = job["text"]
        with torch.inference_mode():
            waves, rate = model.generate_custom_voice(
                text=text, language="Russian", speaker=job["voice"],
                instruct="Speak clear, natural Russian like a quiz show host. Read the question verbatim, at a lively pace.",
                max_new_tokens=min(1800, 100 + 2 * len(text)),
            )
        sf.write(job["path"], waves[0], rate, format="WAV", subtype="PCM_16")
        reply = {"ok": True}
    except Exception:
        traceback.print_exc()
        reply = {"ok": False}
    print(json.dumps(reply), file=out, flush=True)
