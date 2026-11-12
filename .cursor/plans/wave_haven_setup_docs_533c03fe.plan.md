---
name: Wave Haven Setup Docs
overview: Write a numbered, step-by-step documentation set inside the existing `ai-codegen` (OpenHands 0.46) repo that takes a reader - human or AI - from a bare machine to a working Cursor-style coding agent driven by open-weight models, covering prerequisites, running locally, model selection, serving, wiring, and agent configuration.
todos:
  - id: overview
    content: "Write docs/wave-haven/00-OVERVIEW.md: architecture, three layers, mermaid diagram, hard GPU dependency, orphaned-fork tradeoff"
    status: pending
  - id: prereqs
    content: "Write 01-PREREQUISITES.md: Python 3.12 side-by-side, Node 22 via nvm, Poetry, cache redirection to D:, venv recreation, git safe.directory fix"
    status: pending
  - id: runlocal
    content: "Write 02-RUN-LOCAL.md: make build/make run, tmux workaround, runtime choice (docker/local/cli), troubleshooting"
    status: pending
  - id: models
    content: "Write 03-MODELS.md: Devstral-Small-2505 primary, OpenHands-LM-32B, Qwen3-Coder/GLM-4.6/DeepSeek/Kimi alternatives, Qwen2.5-Coder-7B as cheap model, licenses and VRAM each"
    status: pending
  - id: serve
    content: "Write 04-SERVE-MODELS.md: vLLM with prefix caching, Ollama with OLLAMA_CONTEXT_LENGTH=32768, reverse proxy, API keys, GPU sizing"
    status: pending
  - id: connect
    content: "Write 05-CONNECT.md: config.toml [llm] blocks with openai/ prefix, web UI advanced settings, multiple providers"
    status: pending
  - id: powers
    content: "Write 06-AGENT-POWERS.md: agent tool flags, max_iterations, LLM condenser, per-agent model routing, confirmation_mode, microagents for the stack"
    status: pending
  - id: roadmap
    content: Write 07-ROADMAP.md and add a Start here pointer to README.md
    status: pending
isProject: false
---

# Wave Haven: setup and model documentation for ai-codegen

## What was found (research complete)

[D:\OpenHandsAI\ai-codegen](D:\OpenHandsAI\ai-codegen) is **stock OpenHands 0.46.0** with exactly two local changes: one added import in [openhands/runtime/impl/cli/cli_runtime.py](D:\OpenHandsAI\ai-codegen\openhands\runtime\impl\cli\cli_runtime.py) (`DotNetMissingError`, a Windows fix) and a `requirements.txt` tweak. Git history is squashed to 3 commits and the remote `StepSharpDevTeam/ai-codegen` returns 404, so there is no upstream to pull from. Per your decision, we keep this copy and enhance it.

Blockers confirmed by reading the repo:

- `pyproject.toml` line 22: `python = "^3.12,<3.14"` - system has **3.14.3**, explicitly excluded
- `.nvmrc`: `22` - system has Node **24**
- Poetry not installed; `Makefile` has a `check-poetry` gate
- `Makefile` also gates on `tmux`, absent on Windows
- `.venv` is dead - points at `C:\Users\Saqib\...\Python312\python.exe`
- Disk: C: 4.3 GB free, D: 14.2 GB free of 29.3 GB; repo already 2.66 GB

The repo answers the model question itself. [docs/usage/llms/local-llms.mdx](D:\OpenHandsAI\ai-codegen\docs\usage\llms\local-llms.mdx) states the hardware floor is **16 GB VRAM** (or Apple Silicon with 32 GB RAM), and recommends **Devstral Small 2505** - co-developed by Mistral AI and All Hands specifically for OpenHands, 46.8% on SWE-Bench Verified. It also documents **OpenHands LM 32B v0.1** (37.1%).

## Architecture the docs will describe

```mermaid
flowchart LR
  Browser["Browser UI :3000"] --> Backend["ai-codegen backend<br/>FastAPI + CodeActAgent"]
  Backend --> Runtime["Runtime sandbox<br/>docker | local | cli"]
  Runtime --> Repos["Cloned repos, git,<br/>shell, file edits"]
  Backend -->|LiteLLM, OpenAI-compatible| Gateway["Model endpoint"]
  Gateway --> Main["Main coder<br/>Devstral / Qwen3-Coder / GLM"]
  Gateway --> Cheap["Cheap explorer<br/>Qwen2.5-Coder-7B"]
```

The harness runs with no GPU. Only the model endpoint needs one.

## Deliverable: `docs/wave-haven/` (new folder, 7 numbered files)

### `00-OVERVIEW.md`

What this stack is, the three layers (harness / model / gateway), the mermaid diagram above, what runs where, and an explicit statement of the one hard dependency: a 16 GB+ VRAM GPU somewhere, quoting the repo's own `local-llms.mdx`. Written so another AI model can read this file alone and understand the system.

### `01-PREREQUISITES.md`

Exact install steps, with both Windows and Ubuntu paths:

- Python 3.12 (`pyproject.toml` forbids 3.14) installed side-by-side, not replacing 3.14
- `nvm-windows` / `nvm` to get Node 22 per `.nvmrc`
- Poetry
- Redirecting pip and npm caches to D: so C:'s 4.3 GB does not fill mid-install
- Note that `.venv` must be deleted and recreated - it references another user's Python
- The git ownership fix: `git config --global --add safe.directory D:/OpenHandsAI/ai-codegen`

### `02-RUN-LOCAL.md`

- `make build` then `make run` (not the `uvicorn` command in [Run.md](D:\OpenHandsAI\ai-codegen\Run.md), which starts the API with no UI)
- The `tmux` gate and the Windows workaround: set `runtime = "local"` in `[core]`
- Which runtime to use: `docker` (isolated, needs Docker), `local`, or `cli` - all present in [openhands/runtime/impl/](D:\OpenHandsAI\ai-codegen\openhands\runtime\impl)
- Troubleshooting table for the failures this specific copy will hit

### `03-MODELS.md`

The model selection, with evidence and VRAM figures rather than opinion:

- **Main brain, first choice: `Devstral-Small-2505`** (24B, Apache 2.0). Purpose-built for OpenHands by Mistral + All Hands, 46.8% SWE-Bench Verified, runs in 16 GB VRAM at 4-bit. Note to check for newer Devstral releases.
- **Alternative: `OpenHands-LM-32B-v0.1`** (Apache 2.0, 37.1%), All Hands' own model.
- **Stronger, needs more VRAM: `Qwen3-Coder`** (Apache 2.0), `**GLM-4.6**` (MIT), `**DeepSeek-V3`-class** (MIT), `**Kimi-K2`**. Better at planning and system design; for a bigger server.
- **Cheap second model: `Qwen2.5-Coder-7B`** for `RepoExplorerAgent` and the summarizing condenser.
- Every entry carries its license and a note to verify the exact current version name on HuggingFace, since these ship monthly.
- Honest statement that agent quality drops sharply on small models, quoting the repo's own warning.

### `04-SERVE-MODELS.md`

Serving on your own GPU server, from the repo's documented commands:

- vLLM: `vllm serve <model> --host 0.0.0.0 --port 8000 --api-key <key> --enable-prefix-caching` - prefix caching is what makes follow-up turns fast
- Ollama alternative, with the critical trap spelled out: `OLLAMA_CONTEXT_LENGTH=32768`, because the 4096 default cannot even fit the system prompt
- Reverse proxy, TLS, and per-user API keys so your signup-and-keys plan has somewhere to plug in
- Which GPU buys what: 16 GB runs Devstral 24B at 4-bit; 24 GB runs it comfortably; 48 GB+ for the 32B/30B class

### `05-CONNECT.md`

Wiring the agent to the endpoint, with the exact values from [config.template.toml](D:\OpenHandsAI\ai-codegen\config.template.toml):

```toml
[llm]
model = "openai/Devstral-Small-2505"   # openai/ prefix routes via LiteLLM
base_url = "https://models.yourdomain.com/v1"
api_key = "..."
caching_prompt = true

[llm.cheap]
model = "openai/Qwen2.5-Coder-7B-Instruct"
base_url = "https://models.yourdomain.com/v1"
```

Plus the equivalent in the web UI (Advanced settings: Custom Model, Base URL, API Key), and how to add other providers with their own keys alongside.

### `06-AGENT-POWERS.md`

The settings that give the agent the Cursor-like abilities you listed, all from `config.template.toml`:

- Full tool access: `[agent]` with `enable_cmd`, `enable_editor`, `enable_jupyter`, `enable_browsing`, `enable_think`, `enable_finish`
- Long multi-task runs: `[core] max_iterations = 500`, `max_concurrent_conversations`
- Surviving long sessions: `[condenser] type = "llm"` with `llm_config = "cheap"` so history gets summarized by the cheap model instead of blowing the context
- The router: `[agent.RepoExplorerAgent] llm_config = 'cheap'` - big model for coding, cheap model for scanning
- Safety gate: `[security] confirmation_mode` for destructive commands
- `native_tool_calling` - and the repo's own warning that enabling it can make results worse, which matters more for open models
- Teaching it your stack with no training: `microagents/` and `.openhands/microagents/repo.md` for Go, Kotlin, Next.js, Laravel, Prisma conventions

### `07-ROADMAP.md`

Ordered next steps: get it running locally with a rented or borrowed GPU endpoint, run the existing [evaluation/](D:\OpenHandsAI\ai-codegen\evaluation) harness to compare two or three models on numbers, add microagents for your repos, then stand up the gateway with signup and keys, then consider your own GPU, and only after that consider fine-tuning.

## Also updated

`README.md` gets a short "Start here" pointer to `docs/wave-haven/00-OVERVIEW.md`.

## Explicitly not doing

Not re-forking from upstream OpenHands (your call - documented as a known tradeoff in `00-OVERVIEW.md`). Not modifying any Python or frontend code. Not installing anything. Not touching the two existing local changes.

## One decision still open

The docs cover both, but step 2 of the roadmap needs an answer: which machine actually runs `ai-codegen` first - this Windows laptop with the `local` runtime, or the other device you mentioned. And what serves the model on day one, given no GPU yet.