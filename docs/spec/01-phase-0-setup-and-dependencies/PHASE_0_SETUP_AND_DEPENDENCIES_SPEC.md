---
title: Fase 0 — Setup Project, Dependency & Fondasi Arsitektur Dokeenly App
version: 1.0
date_created: 2026-12-28
last_updated: 2026-12-28
owner: Dokeenly App Owner
phase: 0
order: 1
status: done
tags: [infrastructure, architecture, setup, dependencies, phase-0]
---

PHASE_0_SETUP_AND_DEPENDENCIES_SPEC.md

> **Urutan Tracking:** `01` (`docs/spec/01-phase-0-setup-and-dependencies/`)
> **Sumber Acuan:** [docs/PRD.md](../../PRD.md) (v1.1) & [docs/AGENTS.md](../../AGENTS.md)

---

# 1. Konteks & Visi Produk

- **Tentang Aplikasi**: **Dokeenly App** adalah aplikasi *task management* personal bergaya **TickTick** berbasis **Native Desktop** (MyGo Native UI, pure Go, *zero-cgo*) yang dirancang khusus dengan **Workspace terisolasi**, navigasi Sidebar berbasis **List**, dual view **List ↔ Kanban** berbasis kelompok kustom (`SECTION`), **multi-tag per workspace** (filter `AND`/`OR`), serta **Pomodoro & Stopwatch** berbasis *wall-clock timestamp*.
- **Tujuan & Sasaran (Fase 0)**:
  1. Memetakan dan mengonfirmasi seluruh **package & dependency** (eksternal, bawaan MyGo, dan *standard library* Go) yang dibutuhkan oleh PRD v1.1, sekaligus menolak dependency yang tidak kompatibel.
  2. Membangun fondasi struktur folder **Package-by-Feature** (`internal/`), konfigurasi proyek (`mygo.json`, `.gitignore`), sistem tema **Light / Dark mode** (`internal/theme/`), dan fondasi database SQLite lokal (`internal/sqlite/`) dengan migrasi skema ber-versi (`//go:embed migrations/*.sql`).
  3. Menyediakan PoC/verifikasi awal (compile bersih tanpa *cgo*, `go vet`, `go tool mygo vet .`, `go test ./...`, dan `go tool mygo build`) sebelum fitur bisnis Fase 2–6 dieksekusi.
- **Target Pengguna (User Personas)**:
  - **Owner / Developer (Fase 0)**: Pemilik proyek tunggal yang menyiapkan environment lokal dan mengeksekusi pengembangan MVP di Windows (utama; macOS/Linux didukung oleh MyGo).
  - **Owner / Power User Personal (End-user)**: Pengguna tunggal lokal yang nantinya menggunakan aplikasi tanpa layar login.

### Definisi & Istilah Penting
- **Zero-cgo (`CGO_ENABLED=0`)**: Proses kompilasi Go murni tanpa compiler C eksternal; wajib dipenuhi agar build Windows ringan dan portabel.
- **Retained + Signal Engine (MyGo 1.0)**: Arsitektur UI MyGo `v1.0.0-beta.17` di mana fungsi view dijalankan sekali dan pembaruan antarmuka dikendalikan oleh `ui.Signal`, `ui.Memo`, `ui.Show`, `ui.For`, dan `ui.List`.
- **Fractional Indexing (`rank`)**: Teknik pengurutan leksikografis string base62 sehingga perpindahan posisi 1 kartu di List/Kanban hanya memperbarui **1 baris** di SQLite.
- **Package-by-Feature (Vertical Slice)**: Pola organisasi kode Go di bawah `internal/` berdasarkan domain fitur, bukan berdasarkan layer teknis global.

---

# 2. Matriks Otorisasi & Hak Akses Fitur (RBAC)

MVP Dokeenly berjalan **tanpa autentikasi (single-user lokal)**; Fase 1 (*Autentikasi*) dilewati secara eksplisit. Meski demikian, seluruh akses data tetap melalui interface *Repository* di paket pemakai agar `owner_id` & autentikasi dapat ditambahkan pada v2 tanpa menulis ulang UI.

| Modul / Fitur | Deskripsi Singkat | Aktor yang Berhak Mengakses | Hak Akses (CRUD / Read Only / Specific Scope) | Route / Endpoint Scope |
|---|---|---|---|---|
| **Project Config & Build Tooling** | Instalasi dependency (`go.mod`), konfigurasi `mygo.json`, `.gitignore` | Owner / Developer | Full (Local Repo) | Root proyek (`go.mod`, `mygo.json`, `.gitignore`) |
| **SQLite Engine & Migrasi (`internal/sqlite`)** | Inisialisasi DB lokal, pragmas, runner migrasi ber-versi | Owner (Single-User Lokal) | Read / Write / Migrate (Local FS) | File DB di `mygo.PathUserData` (tanpa network endpoint) |
| **Theme Tokens (`internal/theme`)** | Palet warna, tipografi, spacing Light & Dark mode | Owner (Single-User Lokal) | Read / Toggle Theme | Window UI Native (`ui.Current().SetThemes`) |
| **Platform Wrapper (`internal/platform`)** | Wrapper tipis `Dialog`, `Notification`, `audio`, `Tray` | Owner (Single-User Lokal) | Execute OS Native API | In-process Go package |
| **Shell UI 3-Kolom (`main.go`)** | Kerangka layout kosong (Sidebar, Area Utama, Detail Pane) | Owner (Single-User Lokal) | Read / Render | Window utama desktop MyGo |

---

# 3. Audit Lengkap Package & Dependency (Berdasarkan PRD v1.1)

Hasil pemetaan seluruh kebutuhan [docs/PRD.md](../../PRD.md) terhadap ekosistem Go `1.27.5` dan `github.com/egoist/mygo v1.0.0-beta.17` (telah diverifikasi via `context7`, `exa`, dan `go list` lokal).

### 3.1 Sudah Terpasang (Tidak Perlu `go get`)
| Package / Module | Versi Saat Ini | Peran dalam PRD | Kebutuhan Fase |
|---|---|---|---|
| `github.com/egoist/mygo` | `v1.0.0-beta.17` | Framework Native Desktop (`App`, `Window`, `Dialog`, `NewNotification`, `NewTray`) | Fase 0–6 |
| `github.com/egoist/mygo/cmd/mygo` (`tool`) | `v1.0.0-beta.17` | CLI `go tool mygo dev`, `build`, `vet`, `skills` | Fase 0–6 |
| `github.com/egoist/mygo/ui` | Built-in MyGo | Signal-based UI, layout, `Show`, `For`, `List`, `Drag`/`OnDrop`, `Toast`, `NewTester` | Fase 0–6 |
| `github.com/egoist/mygo/style` | Built-in MyGo | Styling GPU, `Palette`, `Dynamic`, state attrs (`Hover`, `Pressed`, `Focused`, `Checked`) | Fase 0–6 |
| `github.com/egoist/mygo/plugins/sqlite` | Built-in MyGo | SQLite lokal *zero-cgo* (modul Zig prebuilt, SQLite 3.53.4) dengan `Open`, `Execute`, `Query`, `Transaction`, `TransactionFunc` | Fase 0, 2–6 |
| `github.com/egoist/mygo/ui/markdown` | Built-in MyGo | Renderer Markdown native GPU (bebas XSS DOM HTML) | Fase 3 |
| `github.com/egoist/mygo/ui/richtext` | Built-in MyGo | `richtext.Editor` untuk penyuntingan deskripsi/catatan task | Fase 3 |
| `github.com/egoist/mygo/audio` | Built-in MyGo | Efek suara selesai timer Pomodoro | Fase 5 |
| `github.com/egoist/mygo/i18n` | Built-in MyGo | Katalog string UI Bahasa Indonesia (siap multi-bahasa) | Fase 2–6 |

### 3.2 Package Eksternal yang HARUS Di-install (`go get`)
| Import Path | Versi Acuan | Lisensi | Alasan & Peran dalam PRD | Perintah Instalasi |
|---|---|---|---|---|
| `roci.dev/fracdex` | `v0.0.0-20241211175510-82d7df79e312` | CC0-1.0 | **Fractional indexing** pure Go (base62, `KeyBetween` & `NKeysBetween`) untuk kolom `rank` pada `WORKSPACE`, `LIST`, `SECTION`, `TASK`, `SUBTASK`, `TAG` — menjamin 1 drag-and-drop = 1 baris write. **Catatan penting:** import path resminya adalah `roci.dev/fracdex` (bukan `github.com/rocicorp/fracdex`), karena file `go.mod` repositorinya mendeklarasikan `module roci.dev/fracdex`. | `go get roci.dev/fracdex` |
| `github.com/google/uuid` | `v1.6.x` (latest) | BSD-3-Clause | Pembuatan primary key string (`id`) menggunakan **UUIDv7** (`uuid.NewV7()`) yang *time-ordered* dan ramah indeks B-tree SQLite untuk seluruh entitas. | `go get github.com/google/uuid` |

> **Perintah gabungan instalasi Fase 0:**
> ```powershell
> go get roci.dev/fracdex github.com/google/uuid
> go mod tidy
> ```

### 3.3 Standard Library Go (Zero External Dependency)
| Package Stdlib | Peran dalam PRD |
|---|---|
| `embed` | Menyematkan `internal/sqlite/migrations/*.sql` ke dalam binary Go (`//go:embed`) |
| `encoding/json` | Serialisasi/deserialisasi `APP_SETTINGS.value_json` serta Ekspor/Impor Backup JSON (Fase 6) |
| `time` | *Wall-clock timestamp* (`endTime`, `startedAt`), `time.Ticker`, dan perhitungan lokal *Hari Ini* / *Overdue* |
| `context`, `errors`, `fmt`, `strings`, `path/filepath`, `os`, `log`, `testing` | Manajemen konteks query DB, normalisasi tag (`strings.ToLower` + `strings.TrimSpace`), path `UserData`, dan automated testing |

### 3.4 Package yang Sengaja TIDAK Di-install (Keputusan Arsitektur)
| Package | Status | Alasan |
|---|---|---|
| `github.com/lobehub/lobe-mygo` | **Ditolak (MVP)** | Branch `main` masih bergantung pada `github.com/egoist/mygo v0.10.0` (immediate-mode), tidak kompatibel dengan `v1.0.0-beta.17` (retained + signal engine). PR upgrade (#13) masih *open*. Gunakan `package ui` murni. |
| `modernc.org/sqlite` | **Cadangan saja** | Tidak di-install karena `github.com/egoist/mygo/plugins/sqlite` sudah tersedia built-in (*zero-cgo*), memiliki `TransactionFunc`, dan mengikuti konvensi resmi MyGo tanpa menambah ukuran dependency eksternal. |
| `github.com/golang-migrate/migrate` / ORM (GORM/Ent) | **Tidak diperlukan** | Runner migrasi ber-versi sederhana (~60 baris Go + `//go:embed`) cukup untuk 9 tabel SQLite dan menjaga binary tetap ramping & deterministik. |

---

# 4. Breakdown Pekerjaan Teknis (Epic & Task)

### MOD-01 — Instalasi Dependency & Konfigurasi Proyek
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai developer/pemilik proyek, saya ingin seluruh dependency wajib terpasang dan konfigurasi proyek rapi tanpa *cgo*, sehingga pengembangan fitur Fase 2–6 dapat berjalan stabil dan konsisten.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Jalankan `go get roci.dev/fracdex github.com/google/uuid && go mod tidy`.
    - Verifikasi `go.mod` tetap mempertahankan `github.com/egoist/mygo v1.0.0-beta.17` dan directive `tool github.com/egoist/mygo/cmd/mygo`.
    - Perbarui `.gitignore` agar mengabaikan file database lokal (`*.db`, `*.db-wal`, `*.db-shm`, `*.sqlite`).
    - Pastikan `resources/sounds/` disiapkan (placeholder atau dokumentasi aset audio selesai Pomodoro).
  - [x] **Frontend & UI**:
    - Perbarui `mygo.json` (ganti `identifier` dari `com.example.dokeenlyapp` ke identifier personal yang bersih, mis. `com.dokeenly.app`, pertahankan nama `dokeenly-app`).
- **Acceptance Criteria**:
  - **AC-001**: Given `go.mod` dan `go.sum` diperbarui, When menjalankan `CGO_ENABLED=0 go build ./...`, Then build berhasil (`exit code 0`).
  - **AC-002**: Given `roci.dev/fracdex` dan `github.com/google/uuid` terpasang, When menjalankan unit test sederhana `fracdex.KeyBetween("", "")` dan `uuid.NewV7()`, Then keduanya mengembalikan nilai valid tanpa error.
  - **AC-003**: Tidak ada dependency `github.com/lobehub/lobe-mygo` maupun `modernc.org/sqlite` di `go.mod`.

### MOD-02 — Scaffolding Struktur Package-by-Feature
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai developer, saya ingin struktur folder `internal/` mengikuti pola Package-by-Feature sesuai PRD, sehingga kode setiap domain terisolasi rapi dan bebas *circular import*.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Buat direktori paket fitur (stub minimal dengan `doc.go` atau `package` declaration sesuai kebutuhan): `internal/workspace/`, `internal/list/`, `internal/board/`, `internal/task/`, `internal/tag/`, `internal/focus/`, `internal/backup/`.
    - Buat direktori infrastruktur bersama: `internal/sqlite/`, `internal/sqlite/migrations/`, `internal/platform/`, `internal/theme/`.
    - Terapkan aturan **anti-circular import**: interface *Repository* selalu didefinisikan di paket **pemakai (*consumer*)**.
  - [x] **Frontend & UI**:
    - Pastikan `main.go` tetap menjadi entrypoint tipis (init DB → wiring → window → `mygo.App.Run()`).
- **Acceptance Criteria**:
  - **AC-004**: Given struktur folder `internal/` terbentuk, When menjalankan `go vet ./...`, Then tidak ada error maupun import cycle.
  - **AC-005**: Tidak ada folder `pkg/`, `cmd/`, `src/`, atau `utils/` yang dibuat.

### MOD-03 — Infrastruktur SQLite Lokal & Migrasi Ber-versi (`internal/sqlite`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna tunggal lokal, saya ingin database SQLite terbuka aman dengan migrasi skema otomatis saat aplikasi dijalankan, sehingga seluruh entitas PRD tersimpan persisten dan terisolasi per workspace.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Buat `internal/sqlite/sqlite.go` yang membungkus `github.com/egoist/mygo/plugins/sqlite` (`sqlite.Open`, `Close`, serta helper pragma wajib: `PRAGMA foreign_keys = ON;`, `PRAGMA journal_mode = WAL;`, `PRAGMA busy_timeout = 5000;`).
    - Buat runner migrasi ber-versi berbasis tabel `schema_migrations` dan `//go:embed migrations/*.sql`.
    - Buat `internal/sqlite/migrations/0001_initial_schema.sql` mencakup seluruh 9 tabel dari ERD PRD v1.1: `workspaces`, `lists`, `sections`, `tasks`, `subtasks`, `tags`, `task_tags`, `focus_sessions`, `app_settings`.
    - Terapkan indeks wajib & constraint integritas:
      - `UNIQUE(workspace_id, normalized_name)` pada `tags`
      - Index `(workspace_id, is_completed, due_date)` pada `tasks` (untuk badge overdue & Smart List `Today`)
      - Index `(list_id, section_id, rank, created_at)` pada `tasks` (untuk urutan deterministik Kanban/List)
      - Index `(task_id)` pada `subtasks` dan `focus_sessions`
      - Foreign key `ON DELETE SET NULL` untuk `tasks.section_id` (hapus section tidak menghapus task) dan `ON DELETE CASCADE` untuk `task_tags`.
    - Buat unit test `internal/sqlite/sqlite_test.go` menggunakan `:memory:` atau `t.TempDir()` untuk memverifikasi migrasi idempotent, constraint `UNIQUE(workspace_id, normalized_name)`, dan perilaku `ON DELETE SET NULL` pada `section_id`.
  - [x] **Frontend & UI**:
    - Tidak ada UI khusus pada modul ini; error inisialisasi DB ditangani di `main.go` via log + dialog error native bila diperlukan.
- **Acceptance Criteria**:
  - **AC-006**: Given database kosong baru dibuka, When `OpenAndMigrate` dijalankan 2 kali berturut-turut, Then semua 9 tabel terbentuk pada run pertama dan run kedua bersifat *idempotent* (0 error, versi tidak duplikat).
  - **AC-007**: Given dua tag `"Urgent"` dan `"urgent"` (dinormalisasi lowercase/trim) dimasukkan pada `workspace_id` yang sama, When `INSERT` dijalankan, Then SQLite menolak dengan constraint error; jika pada `workspace_id` berbeda, `INSERT` berhasil.
  - **AC-008**: Given sebuah `task` merujuk ke `section_id` tertentu, When `section` tersebut dihapus, Then baris `task` tetap ada dengan `section_id IS NULL`.

### MOD-04 — Theme Tokens Light/Dark & Shell Layout 3-Kolom (`internal/theme` + `main.go`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin aplikasi langsung menampilkan kerangka 3 kolom (Sidebar, Area Utama, Detail Pane) dengan dukungan Light/Dark mode yang kontrasnya nyaman, sehingga fondasi UI siap diisi fitur Fase 2–6.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Tidak diperlukan query DB di Fase 0 (preferensi tema akan dipersist ke `app_settings` pada Fase 2).
  - [x] **Frontend & UI**:
    - Buat `internal/theme/theme.go` berisi definisi `*ui.Theme` untuk Light & Dark mode, helper `Apply(c *ui.Context)` via `c.SetThemes(Light, Dark)`, serta shared style bundle (`s.Of(...)`) untuk tipografi, spacing, radius, dan border.
    - Perbarui `main.go` menjadi shell layout 3 kolom responsif sederhana:
      - Kolom 1: Placeholder Sidebar (lebar tetap ~240 DIP)
      - Kolom 2: Placeholder Area Utama (`s.Grow(1)`)
      - Kolom 3: Placeholder Detail Pane (opsional tampil saat lebar ≥ 1024 DIP)
      - Tombol sementara/minimal untuk memverifikasi toggle Light/Dark mode (jika diperlukan).
    - Perbarui `main_test.go` menggunakan `ui.NewTester` untuk memverifikasi shell ter-render, `tt.Untracked()` kosong, dan `tt.StaticEffects()` kosong.
- **Acceptance Criteria**:
  - **AC-009**: Given aplikasi dibuka melalui `ui.NewTester`, When shell 3-kolom dirender, Then tidak ada panic, `tt.Untracked()` kosong, dan `tt.StaticEffects()` kosong.
  - **AC-010**: Given `go tool mygo vet .` dijalankan, Then tidak ada temuan (0 warning/error terkait signal read atau element lifecycle).

### MOD-05 — Sinkronisasi Dokumentasi Minor
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai developer/agent di sesi berikutnya, saya ingin dokumentasi di `docs/` akurat dan konsisten dengan kondisi repo, sehingga tidak ada kebingungan saat masuk ke Fase 2.
- **Daftar Pekerjaan**:
  - [x] Rapikan detail kecil di [docs/AGENTS.md](../../AGENTS.md) (hapus status *"Open Details: Sync PRD.md"*, kunci pilihan `mygo/plugins/sqlite` & `package ui` murni).
  - [x] Rapikan path `AGENTS.md`/`PRD.md` pada diagram folder di [docs/PRD.md](../../PRD.md) (sekarang berada di `docs/`) dan ganti catatan *"pengingat browser"* di Roadmap v1.1 menjadi *"notifikasi desktop lokal"*.
- **Acceptance Criteria**:
  - **AC-011**: `docs/AGENTS.md`, `docs/PRD.md`, dan `docs/spec/README.md` konsisten soal tech stack final dan konvensi penomoran spec.

---

# 5. Kontrak Data & Skema SQL Awal (`0001_initial_schema.sql`)

```sql
CREATE TABLE IF NOT EXISTS workspaces (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    icon        TEXT NOT NULL DEFAULT '',
    color       TEXT NOT NULL DEFAULT '',
    is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    rank        TEXT NOT NULL,
    archived_at TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS lists (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    icon         TEXT NOT NULL DEFAULT '',
    color        TEXT NOT NULL DEFAULT '',
    is_inbox     INTEGER NOT NULL DEFAULT 0 CHECK (is_inbox IN (0, 1)),
    default_view TEXT NOT NULL DEFAULT 'list' CHECK (default_view IN ('list', 'kanban')),
    rank         TEXT NOT NULL,
    archived_at  TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sections (
    id         TEXT PRIMARY KEY,
    list_id    TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    color      TEXT NOT NULL DEFAULT '',
    rank       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    list_id        TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
    section_id     TEXT REFERENCES sections(id) ON DELETE SET NULL,
    title          TEXT NOT NULL,
    description_md TEXT NOT NULL DEFAULT '',
    priority       TEXT NOT NULL DEFAULT 'none' CHECK (priority IN ('none', 'low', 'medium', 'high')),
    due_date       TEXT,
    due_time       TEXT,
    is_completed   INTEGER NOT NULL DEFAULT 0 CHECK (is_completed IN (0, 1)),
    completed_at   TEXT,
    rank           TEXT NOT NULL,
    deleted_at     TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS subtasks (
    id           TEXT PRIMARY KEY,
    task_id      TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    title        TEXT NOT NULL,
    is_completed INTEGER NOT NULL DEFAULT 0 CHECK (is_completed IN (0, 1)),
    rank         TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tags (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    normalized_name TEXT NOT NULL,
    color           TEXT NOT NULL DEFAULT '',
    rank            TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    UNIQUE (workspace_id, normalized_name)
);

CREATE TABLE IF NOT EXISTS task_tags (
    task_id    TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    tag_id     TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (task_id, tag_id)
);

CREATE TABLE IF NOT EXISTS focus_sessions (
    id                  TEXT PRIMARY KEY,
    workspace_id        TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    task_id             TEXT REFERENCES tasks(id) ON DELETE SET NULL,
    mode                TEXT NOT NULL CHECK (mode IN ('pomodoro', 'stopwatch')),
    target_duration_sec INTEGER,
    actual_duration_sec INTEGER NOT NULL DEFAULT 0,
    started_at          TEXT NOT NULL,
    ended_at            TEXT,
    status              TEXT NOT NULL CHECK (status IN ('running', 'paused', 'completed', 'cancelled')),
    note                TEXT,
    created_at          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tasks_ws_due ON tasks (workspace_id, deleted_at, is_completed, due_date);
CREATE INDEX IF NOT EXISTS idx_tasks_list_section_rank ON tasks (list_id, section_id, rank, created_at);
CREATE INDEX IF NOT EXISTS idx_subtasks_task_rank ON subtasks (task_id, rank, created_at);
CREATE INDEX IF NOT EXISTS idx_sections_list_rank ON sections (list_id, rank, created_at);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_ws_started ON focus_sessions (workspace_id, started_at DESC);
```

---

# 6. Dependency, Urutan Pengerjaan & Risiko

- **Urutan Eksekusi Wajib (MOD-01 → MOD-05)**:
  1. **MOD-01**: Install `roci.dev/fracdex` & `github.com/google/uuid`, rapikan `mygo.json` & `.gitignore`.
  2. **MOD-02**: Scaffold struktur folder Package-by-Feature di `internal/`.
  3. **MOD-03**: Implementasi `internal/sqlite` + `0001_initial_schema.sql` + unit test migrasi & constraint.
  4. **MOD-04**: Implementasi `internal/theme` + shell 3-kolom di `main.go` + `main_test.go` (`ui.NewTester`).
  5. **MOD-05**: Sinkronisasi minor `docs/AGENTS.md`, `docs/PRD.md`, dan update status di `docs/spec/README.md`.
- **Blokir & Dependensi**:
  - MOD-03 bergantung pada MOD-01 & MOD-02 (`internal/sqlite/`).
  - MOD-04 bergantung pada MOD-02 (`internal/theme/`).
  - **Seluruh spec Fase 2–6** bergantung pada penyelesaian spec `01` ini.
- **Potensi Risiko Teknis & Mitigasi**:
  1. **Import path `roci.dev/fracdex`:** Berbeda dari URL repo GitHub-nya (`github.com/rocicorp/fracdex`). Selalu gunakan `roci.dev/fracdex` saat `go get` dan `import`.
  2. **SQLite `plugins/sqlite` API:** Menggunakan API kustom MyGo (`Execute`, `Query`, `TransactionFunc`), bukan `database/sql`. Isolasi seluruh pemanggilan di `internal/sqlite/` agar paket fitur tidak terkunci ke driver.
  3. **Perubahan API MyGo beta (`v1.0.0-beta.17`):** Versi di-pin di `go.mod`; verifikasi setiap pola UI dengan `go tool mygo vet .` dan panduan `go tool mygo skills get maintenance`.
  4. **Isolasi lintas workspace pada `task_tags`:** Foreign key SQLite tidak otomatis menjamin `task.workspace_id == tag.workspace_id` tanpa trigger tambahan; validasi wajib dijalankan di Domain Service (`internal/tag` & `internal/task`) saat Fase 3 (dapat juga diperkuat dengan trigger DB di migrasi berikutnya).

---

# 7. Strategi Verifikasi & Definition of Done (DoD)

Seluruh perintah berikut wajib lulus (`exit code 0`) sebelum spec `01` ditandai selesai di [docs/spec/README.md](../README.md):

```powershell
go vet ./...
go tool mygo vet .
$env:CGO_ENABLED="0"; go test -v ./...
go tool mygo build
```

---

# 8. Referensi
- [PRD Dokeenly App v1.1](../../PRD.md)
- [AGENTS.md](../../AGENTS.md)
- [MyGo SQLite Plugin Docs](https://mygo.run/docs/plugins/sqlite)
- [roci.dev/fracdex — Go Packages](https://pkg.go.dev/roci.dev/fracdex)
- [github.com/google/uuid — Go Packages](https://pkg.go.dev/github.com/google/uuid)
- [lobe-mygo PR #13 — upgrade to mygo v1.0.0-beta.13 (open)](https://github.com/lobehub/lobe-mygo/pull/13)
