# Spec Tracker — Dokeenly App

Folder ini menyimpan seluruh spesifikasi teknis implementasi **secara berurutan** agar mudah dilacak mana yang sudah dan belum dijalankan.

## Konvensi Penomoran (Wajib untuk Spec Baru)

1. Setiap spec baru disimpan di dalam **subfolder bernomor urut 2 digit** di `docs/spec/`:
   - Format folder: `docs/spec/NN-<nama-singkat>/` (contoh: `01-phase-0-setup-and-dependencies/`, `02-phase-2-workspace-sidebar/`).
   - Format file di dalam folder: `PHASE_<NOMOR>_<NAMA_SINGKAT>_SPEC.md`.
2. Nomor urut (`01`, `02`, `03`, ...) terus bertambah berdasarkan urutan eksekusi, **tidak boleh melompat atau menduplikasi nomor**.
3. Setiap kali spec dibuat atau selesai dieksekusi, perbarui tabel tracking di bawah ini dan ubah status di frontmatter YAML file spec (`pending` → `in_progress` → `done`).

## Daftar Urutan Spec

| No | Folder | File Spec | Fase PRD | Status | Tanggal |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `01` | `01-phase-0-setup-and-dependencies/` | [PHASE_0_SETUP_AND_DEPENDENCIES_SPEC.md](./01-phase-0-setup-and-dependencies/PHASE_0_SETUP_AND_DEPENDENCIES_SPEC.md) | Fase 0 — Setup, Dependency & Fondasi | `[x] Done` | 2026-12-28 |
| `02` | `02-phase-1-auth-deferred/` | [PHASE_1_AUTH_DEFERRED_SPEC.md](./02-phase-1-auth-deferred/PHASE_1_AUTH_DEFERRED_SPEC.md) | Fase 1 — Autentikasi *(Skipped/Deferred MVP + `NFR-1.1` / `US-1.1`)* | `[x] Done` | 2026-12-28 |
| `03` | `03-phase-2-workspace-sidebar/` | [PHASE_2_WORKSPACE_SIDEBAR_SPEC.md](./03-phase-2-workspace-sidebar/PHASE_2_WORKSPACE_SIDEBAR_SPEC.md) | Fase 2 — Fondasi Data, Workspace & Sidebar Navigation | `[x] Done` | 2026-12-28 |
| `04` | `04-phase-3-task-detail-tags/` | [PHASE_3_TASK_DETAIL_TAGS_SPEC.md](./04-phase-3-task-detail-tags/PHASE_3_TASK_DETAIL_TAGS_SPEC.md) | Fase 3 — Manajemen Task, Detail Pane & Multi-Tag | `[x] Done` | 2026-12-28 |
