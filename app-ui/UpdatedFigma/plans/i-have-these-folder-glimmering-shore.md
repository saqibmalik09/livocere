# Plan: Import Existing Figma Make Project

## Context

The user has a previously exported Figma Make project on their local Windows machine (`C:\Users\kfuei\Downloads\Prepare Figma prompts`). They want to continue designing from where they left off by bringing those files into this workspace. The current workspace is a near-blank Figma Make scaffold with an empty `App.tsx` — no conflicting custom code.

## What Needs to Come Over

From the exported project:
- `src/App.tsx` — the main work (279 KB, so it has real content)
- `src/index.css` — custom global styles / font wiring
- `src/imports/` — any component sub-files
- `package.json` — to identify any extra dependencies to install
- `vite.config.ts` — may have custom plugins/aliases
- `.figma/make/site.json` — project metadata (title, routes, etc.)

Files to **skip** (already correct in this workspace):
- `index.html`, `main.tsx`, `vite-env.d.ts`, `.gitignore`, `.gitattributes`, `.mise.toml`, `CLAUDE.md`, `AGENTS.md`

## Steps

### 1. Upload files via chat attachments
The user must upload the key files as attachments in this chat. Minimum required:
- `src/App.tsx`
- `src/index.css`
- Contents of `src/imports/` (if any files exist there)

Optional but useful:
- `package.json` (to diff for extra deps)
- `vite.config.ts` (to check for custom aliases/plugins)
- `.figma/make/site.json`

### 2. Copy `src/App.tsx`
Replace `/workspaces/default/code/src/App.tsx` entirely with the uploaded version.

### 3. Copy `src/index.css`
Replace `/workspaces/default/code/src/index.css` with the uploaded version, **ensuring `@import 'tailwindcss';` remains at the top** (Tailwind v4 requirement).

### 4. Copy `src/imports/` contents
Create the `src/imports/` folder and copy any component files from the uploaded imports directory.

### 5. Diff `package.json` for extra dependencies
Compare the uploaded `package.json` with the current one. For any extra runtime deps (e.g., `framer-motion`, `lucide-react`, `react-router-dom`), run:
```bash
pnpm add <package>
```

### 6. Check `vite.config.ts` for differences
If the uploaded config has extra plugins or aliases, merge them into `/workspaces/default/code/vite.config.ts`.

### 7. Copy `.figma/make/site.json` (optional)
If the user wants the original project title/routes metadata, replace `/workspaces/default/code/.figma/make/site.json`.

## Verification
- Hot-reload preview should render the imported UI immediately after files are in place.
- If build errors appear (missing imports), install the missing packages with `pnpm add`.
- Run `pnpm build` to confirm a clean production build.

## Critical Files Modified
- `src/App.tsx` — full replacement
- `src/index.css` — full replacement
- `src/imports/*` — new files
- `package.json` / `vite.config.ts` — selective merge if extra deps/plugins needed
