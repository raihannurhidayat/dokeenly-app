# Project Context: Dokeenly App

## Overview
- **Project name:** `dokeenly-app`
- **Purpose:** Personal, customizable task management application inspired by **TickTick**, tailored specifically to the owner's workflow rather than building a generic multi-tenant clone.
- **Stage:** Fase 0 Complete — Ready for Fase 2 spec/implementation.

## Finalized Product Decisions (from PRD v1.0)
1. **Authentication (MVP):** **None** (single-user local). Data access must go through a Repository/Storage Adapter so auth + `owner_id` can be added in v2 without rewriting UI logic.
2. **Organization Hierarchy (MVP — no `Folder` level):**
   - `Workspace` → `List` → `Section` (custom group, shared by List & Kanban) → `Task` → `Subtask` (1-level checklist).
   - Cross-cutting organization via workspace-scoped **Tags** (many-to-many, unique case-insensitively per workspace).
3. **Workspace Isolation:**
   - Tasks and Tags are strictly isolated per `Workspace` (e.g., *Kuliah*, *Bekerja*).
   - Workspace switcher shows overdue/due-today **badge counts** for inactive workspaces.
   - Includes one optional global view: **"Hari Ini (Semua Workspace)"** (showing source workspace labels).
4. **Sidebar Navigation:**
   - Displays Workspace Switcher, minimal Smart Lists (`Inbox`, `Today`, `Completed` per workspace + optional global Today), **Lists** (NOT individual tasks), **Tags** (workspace-scoped), and quick link to Focus/Pomodoro & Settings.
5. **Dual View (List ↔ Kanban) & Custom Groups:**
   - Kanban is a display mode of the same `List` backed by a shared `sections` table (per-List custom groups).
   - Drag-and-drop uses **fractional indexing (`rank`)** for 1-row writes, with snapshot rollback on cancel/failure.
   - Task completion (`is_completed`) is **manual checkbox only** — moving a card to any column does NOT auto-complete it.
   - Deleting a section moves its tasks to `section_id = null` (*"Tanpa Kelompok"*), never deleting the tasks.
6. **Tags & Filtering:**
   - Multi-tag per task, displayed in sidebar; clicking opens workspace-scoped Tag View across Lists.
   - Multi-tag filter defaults to **`AND`** with an explicit toggle to **`OR`**.
7. **Pomodoro & Focus Engine:**
   - Supports **Pomodoro** (customizable countdown) and **Stopwatch** (count-up).
   - Can run **standalone** or **linked to a task**, persisted with **wall-clock timestamp (`endTime = time.Now().Add(duration)`)**, **Mini Focus Bar** across navigation, focus notes, and `focus_sessions` history table.
8. **Language & Theme:**
   - Default UI language: **Bahasa Indonesia**, with **Light / Dark mode**.
9. **Non-Goals for MVP:** No auth/collaboration, no Folders, no Calendar/Timeline, no Habit Tracker/Eisenhower/Countdown, no nested 2-level tags, no cross-workspace task moving.

## Reference Baseline (TickTick Core Concepts)
- Primary PRD source of truth: [PRD.md](./PRD.md)
- TickTick Features: https://ticktick.com/features
- TickTick Hierarchy Guide: https://help.ticktick.com/articles/7055782309420597248
- TickTick Kanban View: https://help.ticktick.com/articles/7055782353376903168
- TickTick Tags: https://help.ticktick.com/articles/7055782255804809216
- TickTick Focus/Pomodoro: https://help.ticktick.com/articles/7055782010496745472

## Finalized Tech Stack & Architecture
- **Status:** Finalized (2026-12-28)
- **Framework:** **MyGo Native UI** (`github.com/egoist/mygo`, Pure Go, **no cgo**, GPU-drawn via Direct3D 11 / Metal / OpenGL; no webview).
- **Target Platform:** Native Desktop (Windows primary; macOS/Linux supported by MyGo).
- **Local Storage:** SQLite — **`github.com/egoist/mygo/plugins/sqlite`** (zero-cgo prebuilt Zig module, wrapped in `internal/sqlite/`).
- **Fractional Indexing:** **`roci.dev/fracdex`** (repo: `github.com/rocicorp/fracdex`, pure Go, base62).
- **Primary Key ID:** **`github.com/google/uuid`** (`uuid.NewV7()`, time-ordered).
- **Built-in MyGo APIs:** `package ui` (signals, layout, `richtext.Editor`/Markdown, `TokenField`, `List`, `Drag`/`OnDrop`, `Toast`, `ui.NewTester`), `mygo.Dialog`, `mygo.NewNotification`, `package audio`, `mygo.NewTray`, `mygo.Theme`, i18n catalogs.
- **UI Kit Decision (MVP):** Pure **`package ui`** (`github.com/lobehub/lobe-mygo` rejected for MVP due to incompatibility with MyGo `v1.0.0-beta.17` retained/signal engine and lack of built-in Bahasa Indonesia strings).

### Folder Structure Convention: **Package-by-Feature** (Domain-Oriented / Vertical Slice)
- Follow official Go module layout (`main.go` & `mygo.json` at root per `mygo init -template native`, all app code under `internal/`, no `pkg/` or `cmd/` until multiple binaries exist).
- Group code by **feature/domain** inside `internal/`:
  - `internal/workspace/` — Workspace CRUD, switcher, overdue badge logic
  - `internal/list/` — List & Smart Lists (`Inbox`, `Today`, `Completed`, global Today)
  - `internal/board/` — Custom `Section` & Dual View List ↔ Kanban (`fracdex` + rollback)
  - `internal/task/` — Task, Subtask, Detail Pane (Markdown), soft delete/Trash & Undo
  - `internal/tag/` — Workspace-scoped Tags & `AND`/`OR` multi-tag filter
  - `internal/focus/` — Pomodoro/Stopwatch wall-clock engine, Mini Focus Bar, `focus_sessions`
  - `internal/backup/` — JSON export/import & schema version validation
- Shared infrastructure packages:
  - `internal/sqlite/` — DB open/close, pragmas, embedded `migrations/*.sql` runner
  - `internal/platform/` — Thin wrappers for `mygo.Dialog`, `mygo.Notification`, `audio`, `mygo.Tray`
  - `internal/theme/` — Light/Dark design tokens & shared UI styles
- **Anti-circular-import rule:** Define interfaces in the **consumer** package (idiomatic Go), never in the provider package.
- **Note on PRD metrics:** Web-specific KPIs (e.g., *Lighthouse Accessibility ≥ 90*) should be mapped to native equivalents (Narrator/NVDA screen reader checks & `ui.NewTester` tests) in `PRD.md` / Fase 0 spec.

## Locked Fase 0 Technical Decisions
1. **SQLite driver:** **`github.com/egoist/mygo/plugins/sqlite`** (zero-cgo built-in plugin; wrapped inside `internal/sqlite/`).
2. **UI kit:** Pure **`package ui`** (no `lobe-mygo` in MVP).
3. **IDs & Ordering:** **`github.com/google/uuid`** (`uuid.NewV7()`) and **`roci.dev/fracdex`** (official Go module path).

## Spec Folder & Tracking Convention
- Store all technical implementation specs under `docs/spec/` using **2-digit sequential numbered folders**:
  - Folder format: `docs/spec/NN-<short-slug>/` (e.g., `docs/spec/01-phase-0-setup-and-dependencies/`).
  - File format: `PHASE_<PHASE_NO>_<SHORT_NAME>_SPEC.md`.
- Always register and update execution status (`Pending` → `In Progress` → `Done`) in [docs/spec/README.md](./spec/README.md) and in the spec YAML frontmatter.
- Every new spec created in future sessions must increment `NN` sequentially without duplicating or skipping numbers.

## Working Guidelines for Agents in This Repo
- Keep this workspace strictly focused on developing **Dokeenly**.
- Update this file whenever major decisions (tech stack, schema, MVP scope, custom features, conventions) are finalized so future sessions stay aligned.
- Follow a discovery-first workflow: confirm requirements / PRD / spec before writing large feature implementations.
