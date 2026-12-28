---
title: Fase 2 — Fondasi Data, Workspace & Sidebar Navigation
version: 1.0
date_created: 2026-12-28
last_updated: 2026-12-28
owner: Dokeenly App Owner
phase: 2
order: 3
status: done
tags: [workspace, list, smart-list, sidebar, theme, sqlite, phase-2]
---

# PHASE_2_WORKSPACE_SIDEBAR_SPEC.md

> **Urutan Tracking:** `03` (`docs/spec/03-phase-2-workspace-sidebar/`)
> **Prasyarat:** Spec `01` (`Done`) & Spec `02` (`Done` — kontrak `NFR-1.1` wajib dipatuhi)
> **Sumber Acuan:** [docs/PRD.md](../../PRD.md) (v1.1 — `FR-2.1` s.d. `FR-2.6`, `NFR-2.1` s.d. `NFR-2.3`, `US-2.1` s.d. `US-2.3`, Invarian #2, #3, #7, #8) & [docs/AGENTS.md](../../AGENTS.md)

---

# 1. Konteks & Visi Produk

- **Tentang Aplikasi**: **Dokeenly App** adalah aplikasi *task management* personal bergaya **TickTick** berbasis **Native Desktop** (MyGo Native UI `v1.0.0-beta.17`, pure Go, *zero-cgo*) dengan **Workspace terisolasi** (*Kuliah*, *Bekerja*, *Pribadi*, dll.).
- **Tujuan & Sasaran (Fase 2)**:
  1. Menghidupkan fondasi data persisten untuk **`WORKSPACE`**, **`LIST`**, dan **`APP_SETTINGS`** (menggantikan placeholder shell Fase 0).
  2. Menjamin **isolasi ketat antar workspace (`workspace_id`)** pada seluruh query Sidebar, Lists, Smart Lists, dan pratinjau Tags — disertai satu view opsional lintas workspace **"Hari Ini (Semua Workspace)"** dan **badge jumlah task overdue/hari ini** pada Workspace Switcher.
  3. Menyediakan Sidebar navigasi ringkas sesuai prinsip produk: hanya menampilkan **Workspace Switcher**, **Smart Lists minimal**, **Lists** (nama + *counter* task aktif, **tanpa** daftar judul task individual), **Tags** milik workspace aktif, serta tautan cepat **Pomodoro / Fokus** & **Pengaturan**.
  4. Menyimpan preferensi tema (**Light / Dark / System**), status **Sidebar *collapsible***, dan **workspace aktif terakhir** secara persisten di `app_settings`.
  5. Memastikan performa perpindahan workspace/list **≤ 150 ms (p95)** untuk 2.000 task lokal dan kontras warna Light/Dark memenuhi **WCAG 2.2 AA (≥ 4.5:1)**.
- **Target Pengguna (User Personas)**:
  - **Owner / Power User Personal**: Pengguna tunggal lokal yang ingin memisahkan konteks *Kuliah*, *Bekerja*, dan *Pribadi* tanpa kehilangan visibilitas tenggat harian di workspace lain.

### Definisi & Istilah Penting
- **Active Workspace**: Workspace yang sedang dipilih pengguna di Workspace Switcher; menentukan seluruh daftar Lists, Smart Lists, dan Tags yang tampil di Sidebar.
- **Inbox (`is_inbox = true`)**: List default tunggal di setiap workspace yang dibuat otomatis bersama workspace dan **tidak dapat dihapus**.
- **Smart Lists**: Tampilan dinamis berbasis query (`Inbox`, `Hari Ini`, `Selesai` per workspace + `Hari Ini (Semua Workspace)` global).
- **Overdue / Due-Today Badge**: Jumlah task aktif (`deleted_at IS NULL AND is_completed = 0`) dengan `due_date IS NOT NULL AND due_date <= <hari ini lokal YYYY-MM-DD>`.
- **Partial Index (SQLite)**: Indeks dengan klausa `WHERE` yang hanya mengindeks subset baris relevan (mis. task aktif bertenggat atau `is_inbox = 1`) sehingga ukuran file kecil dan query agregasi jauh lebih cepat.

---

# 2. Matriks Otorisasi & Hak Akses Fitur (RBAC)

Sesuai keputusan Fase 1 (Spec `02`), MVP berjalan **tanpa autentikasi (single-user lokal)**. Seluruh operasi akses data wajib melalui interface `Repository` di paket consumer dengan `ctx context.Context` sebagai parameter pertama (`NFR-1.1`).

| Modul / Fitur | Deskripsi Singkat | Aktor yang Berhak Mengakses | Hak Akses (CRUD / Read Only / Specific Scope) | Route / Endpoint Scope |
|---|---|---|---|---|
| **Workspace (`internal/workspace`)** | CRUD, reorder (`rank`), arsip/hapus (min. 1 aktif), badge overdue/due-today | Owner (Single-User Lokal) | Full CRUD (dibatasi: min. 1 workspace aktif) | In-process Service → `workspace.Repository` → SQLite |
| **Workspace Switcher & Global Today** | Pindah workspace aktif & view `"Hari Ini (Semua Workspace)"` | Owner (Single-User Lokal) | Read / Switch Context (lintas workspace **khusus** agregat badge & view Global Today) | In-process Service → `workspace.Repository` / `list.Repository` |
| **List & Smart Lists (`internal/list`)** | CRUD List, rename, ikon/warna, `default_view`, reorder, counter task aktif, Smart Lists | Owner (Single-User Lokal) | Full CRUD scoped by `workspace_id` (`is_inbox = 1` tidak dapat dihapus) | In-process Service → `list.Repository` → SQLite |
| **Tags Preview di Sidebar (`FR-2.4`)** | Menampilkan daftar tag milik workspace aktif (CRUD penuh di Fase 3) | Owner (Single-User Lokal) | Read Only (Fase 2), scoped strictly by `workspace_id` | In-process query ringan / consumer interface |
| **App Settings (`internal/settings`)** | Simpan `theme`, `sidebar_collapsed`, `last_active_workspace_id` | Owner (Single-User Lokal) | Read / Upsert JSON by key | In-process Service → `settings.Repository` → `app_settings` |

---

# 3. Audit Package & Dependency (Fase 2)

| Kategori | Package | Status | Peran pada Fase 2 |
|---|---|---|---|
| **Package Eksternal Baru (`go get`)** | *(Tidak ada — 0 package baru)* | **Tidak Diperlukan** | Seluruh kebutuhan sudah terpenuhi oleh dependency Fase 0 |
| **Sudah Terpasang** | `github.com/egoist/mygo` (`ui`, `style`, `plugins/sqlite`) | Terpasang (`v1.0.0-beta.17`) | `ui.Popover`, `ui.Dialog`, `ui.List` (`Reorder` + `ui.MoveItems`), `ui.Show`, `ui.For`, `c.SetTheme`/`c.SetThemes`, `c.AddToast` |
| **Sudah Terpasang** | `roci.dev/fracdex` | Terpasang (`v0.0.0-20241211175510-82d7df79e312`) | Perhitungan `rank` base62 saat create & reorder `WORKSPACE` dan `LIST` |
| **Sudah Terpasang** | `github.com/google/uuid` | Terpasang (`v1.6.0`) | ID primary key **UUIDv7** (`uuid.NewV7()`) untuk workspace & list baru |
| **Standard Library Go** | `context`, `encoding/json`, `errors`, `fmt`, `strings`, `time`, `math`, `testing` | Built-in Go | Tanggal lokal `YYYY-MM-DD`, serialisasi `app_settings`, formula luminance WCAG AA, unit & benchmark test |

---

# 4. Breakdown Pekerjaan Teknis (Epic & Task)

### MOD-01 — Migrasi Indeks & Constraint Fase 2 (`internal/sqlite`)
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai pengguna, saya ingin perpindahan workspace, badge overdue, dan penghitungan task aktif tetap responsif ≤ 150 ms bahkan saat terdapat 2.000 task lokal, serta setiap workspace dijamin hanya memiliki 1 List `Inbox`.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Buat `internal/sqlite/migrations/0002_phase2_indexes.sql` (memanfaatkan runner migrasi `//go:embed` yang sudah tersedia di [internal/sqlite/sqlite.go](../../../internal/sqlite/sqlite.go)):
      - Partial unique index menjamin **Invarian #3** di level DB:
        `CREATE UNIQUE INDEX IF NOT EXISTS idx_lists_one_inbox_per_ws ON lists (workspace_id) WHERE is_inbox = 1;`
      - Partial index untuk badge overdue/due-today & Smart List `Hari Ini` (sesuai aturan partial index resmi SQLite agar planner selalu memakainya):
        `CREATE INDEX IF NOT EXISTS idx_tasks_active_due_ws ON tasks (workspace_id, due_date) WHERE deleted_at IS NULL AND is_completed = 0 AND due_date IS NOT NULL;`
      - Partial index untuk counter task aktif per List:
        `CREATE INDEX IF NOT EXISTS idx_tasks_active_list ON tasks (workspace_id, list_id) WHERE deleted_at IS NULL AND is_completed = 0;`
      - Partial index untuk urutan deterministik `workspaces` & `lists` aktif:
        `CREATE INDEX IF NOT EXISTS idx_workspaces_active_rank ON workspaces (rank, created_at) WHERE archived_at IS NULL;`
        `CREATE INDEX IF NOT EXISTS idx_lists_ws_active_rank ON lists (workspace_id, rank, created_at) WHERE archived_at IS NULL;`
    - Tambahkan concrete store structs di `internal/sqlite/`:
      - `workspace_store.go` (`*sqlite.WorkspaceStore`)
      - `list_store.go` (`*sqlite.ListStore`)
      - `settings_store.go` (`*sqlite.SettingsStore`)
      *(Semua return concrete struct, semua method menerima `ctx context.Context` sebagai parameter pertama, sesuai `NFR-1.1`.)*
    - Tambahkan `internal/sqlite/phase2_test.go` untuk memverifikasi `idx_lists_one_inbox_per_ws` menolak `Inbox` kedua di workspace yang sama, namun mengizinkan `Inbox` di workspace berbeda.
  - [x] **Frontend & UI**:
    - Tidak ada UI khusus pada modul ini.
- **Acceptance Criteria**:
  - **AC-001**: Given database baru maupun hasil migrasi dari `0001`, When `OpenAndMigrate` dijalankan, Then `0002_phase2_indexes.sql` diterapkan tepat 1 kali dan idempotent.
  - **AC-002**: Given sebuah workspace sudah memiliki 1 list `is_inbox = 1`, When `INSERT` list kedua dengan `is_inbox = 1` dan `workspace_id` sama dijalankan, Then SQLite menolak dengan constraint error.
  - **AC-003**: Given 2.000 baris task tersebar di 3 workspace, When `EXPLAIN QUERY PLAN` dan benchmark Go dijalankan untuk query badge overdue & daftar list + counter, Then query selesai jauh di bawah **150 ms (p95)**.

### MOD-02 — Paket Settings Persisten (`internal/settings`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin pilihan tema Light/Dark, status sidebar terlipat/terbuka, dan workspace aktif terakhir tetap tersimpan ketika aplikasi ditutup lalu dibuka kembali.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Buat paket baru `internal/settings/` (dengan consumer-side `Repository` interface: `Get(ctx, key) (string, bool, error)` dan `Set(ctx, key, valueJSON) error`).
    - Definisikan struct/key terstandar (`encoding/json` ke tabel `app_settings`):
      - `theme_mode`: `"system" | "light" | "dark"` (default `"system"`)
      - `sidebar_collapsed`: `bool` (default `false`)
      - `last_active_workspace_id`: `string` (default `""`)
    - Tambahkan `Service` dengan helper typed (`GetThemeMode`, `SetThemeMode`, `GetSidebarCollapsed`, `SetSidebarCollapsed`, `GetLastWorkspaceID`, `SetLastWorkspaceID`) dan validasi nilai `theme_mode`.
  - [x] **Frontend & UI**:
    - Sambungkan ke shell utama di `main.go` (baca saat startup, tulis asinkron/non-blocking via goroutine atau post saat toggle berubah).
    - Sediakan dialog **Pengaturan** sederhana (`ui.Dialog`) yang dapat dibuka dari tombol Pengaturan di Sidebar untuk memilih tema (`Ikuti Sistem` / `Terang` / `Gelap`).
- **Acceptance Criteria**:
  - **AC-004**: Given user memilih tema `"dark"` dan melipat sidebar (`true`), When aplikasi di-restart, Then aplikasi langsung terbuka dalam mode gelap dengan sidebar terlipat.
  - **AC-005**: Given `theme_mode` berisi string tidak valid (mis. `"neon"`), When `SetThemeMode` dipanggil, Then service mengembalikan error validasi dan tidak menimpa nilai lama.

### MOD-03 — Domain & UI Workspace + Switcher + Badge (`internal/workspace`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin membuat workspace terpisah (mis. *Kuliah* dan *Bekerja*), mengedit/mengurutkan/menghapusnya dengan aman, serta melihat badge task *overdue*/jatuh tempo hari ini untuk workspace lain dari switcher.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Definisikan `Workspace` struct, consumer-side `Repository` interface (semua method `ctx context.Context` pertama), dan `Service` di `internal/workspace/`:
      - `EnsureDefaultWorkspace(ctx) (Workspace, error)`: bila tidak ada workspace aktif, buat `"Pribadi"` (`is_default = true`, `rank = fracdex.KeyBetween("", "")`) **dan** 1 List `"Inbox"` (`is_inbox = true`) secara **atomik** dalam 1 `TransactionFunc` (`FR-2.2`).
      - `ListActive(ctx) ([]Workspace, error)` (`ORDER BY rank ASC, created_at ASC`).
      - `Create(ctx, input)` — validasi nama (non-empty trim, maks 60 karakter), generate UUIDv7 + `rank` akhir via `fracdex.KeyBetween(lastRank, "")`, otomatis membuat List `"Inbox"` dalam 1 transaksi atomik.
      - `Update(ctx, id, input)` — ubah nama, ikon, warna; validasi nama tidak kosong.
      - `Reorder(ctx, orderedIDs / movedID, beforeRank, afterRank)` — hitung `rank` baru dengan `fracdex.KeyBetween` (1 baris write; fallback rebalance jika `len(rank) > 32`).
      - `ArchiveOrDelete(ctx, id, hardDelete bool)` — **guard wajib**: tolak jika workspace yang diminta adalah **satu-satunya** workspace aktif (`ErrLastWorkspace`). Jika workspace aktif terhapus/terarsip, kembalikan `fallbackWorkspaceID` agar UI otomatis berpindah.
      - `CountDueBadges(ctx, todayISO string) (map[string]int, error)` — 1 query teragregasi `GROUP BY workspace_id` untuk seluruh workspace aktif (`deleted_at IS NULL AND is_completed = 0 AND due_date IS NOT NULL AND due_date <= ?`).
  - [x] **Frontend & UI (`internal/workspace/view.go` — tanpa impor `internal/sqlite`)**:
    - **Workspace Switcher** di bagian atas Sidebar:
      - Trigger menampilkan ikon/warna, nama workspace aktif, chevron, dan dot/indikator ringkas bila ada workspace lain yang memiliki task overdue/hari ini.
      - `ui.Popover` menampilkan daftar workspace aktif beserta **badge angka** task overdue/hari ini untuk workspace tidak aktif (`FR-2.3`), tombol `+ Workspace Baru`, dan aksi `Kelola Workspace`.
    - **Modal CRUD Workspace (`ui.Dialog`)**:
      - Form buat/edit (nama, pilihan warna aksen preset, ikon/simbol teks ringan), validasi error inline.
      - Aksi arsip/hapus dengan **konfirmasi berlapis** (`ui.Dialog` menampilkan peringatan jumlah List & Task yang terdampak, serta menonaktifkan tombol hapus bila tersisa 1 workspace aktif).
      - Reorder daftar workspace di dialog manajemen menggunakan `ui.List` + `.Reorder(...)` + `ui.MoveItems`.
- **Acceptance Criteria**:
  - **AC-006**: Given DB masih kosong saat aplikasi pertama kali dibuka, When `EnsureDefaultWorkspace` berjalan, Then terbentuk tepat 1 workspace default (`"Pribadi"`) dan 1 List `"Inbox"` (`is_inbox = true`).
  - **AC-007**: Given user membuat workspace `"Kuliah"`, Then List `"Inbox"` milik `"Kuliah"` otomatis terbuat dalam transaksi yang sama (gagal salah satu → rollback keduanya).
  - **AC-008**: Given workspace `"Kuliah"` memiliki 2 task overdue dan 1 task jatuh tempo hari ini, sedangkan `"Bekerja"` aktif, When Workspace Switcher dibuka, Then `"Kuliah"` menampilkan badge **`3`**.
  - **AC-009**: Given hanya tersisa 1 workspace aktif, When user mencoba menghapus/mengarsipkannya, Then operasi ditolak dengan pesan Bahasa Indonesia yang jelas (`"Minimal harus ada 1 workspace aktif."`).

### MOD-04 — Domain & UI Lists, Smart Lists & Global Today (`internal/list`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin mengelola List di dalam workspace aktif (tanpa memenuhi sidebar dengan daftar task individual), mengakses Smart Lists (`Inbox`, `Hari Ini`, `Selesai`), serta membuka view opsional *"Hari Ini (Semua Workspace)"* agar tidak ada tenggat terlewat.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Definisikan `List`, `SmartListKind` (`inbox | today | completed | global_today`), `TaskSummary` (read-only projection untuk area utama Fase 2 sebelum CRUD penuh di Fase 3!), consumer-side `Repository` interface, dan `Service` di `internal/list/`:
      - `ListByWorkspace(ctx, workspaceID) ([]ListWithCount, error)` — hanya List non-arsip milik `workspaceID` (`ORDER BY rank ASC, created_at ASC`), disertai `active_task_count` (`deleted_at IS NULL AND is_completed = 0`). Memisahkan `is_inbox = true` agar dapat ditempatkan di Smart Lists.
      - `Create(ctx, input)` — validasi `workspace_id` wajib ada, nama non-empty (maks 60 karakter), `default_view` ∈ `{"list", "kanban"}` (default `"list"`), `rank` via `fracdex.KeyBetween`, selalu `is_inbox = false`.
      - `Update(ctx, workspaceID, listID, input)` — validasi kepemilikan `workspace_id` (**Invarian #2**); izinkan rename/ikon/warna/`default_view` (`Inbox` boleh diubah warna/default_view, tetapi `is_inbox` tidak berubah).
      - `Reorder(ctx, workspaceID, listID, prevRank, nextRank)` — update 1 baris `rank` terverifikasi `workspace_id`.
      - `Delete(ctx, workspaceID, listID)` — **guard wajib**: tolak dengan `ErrInboxProtected` jika `is_inbox = true`; konfirmasi jumlah task aktif terdampak sebelum hapus.
      - `GetSmartCounts(ctx, workspaceID, todayISO string) (SmartCounts, error)` — hitung `Inbox`, `Hari Ini` (`due_date <= todayISO`, belum selesai), `Selesai` (`is_completed = 1`), dan `GlobalToday` (lintas seluruh workspace aktif).
      - `ListTasksForView(ctx, filter TaskViewFilter) ([]TaskSummary, error)` — query read-only terisolasi oleh `workspace_id` untuk `List`, `Inbox`, `Hari Ini`, `Selesai`; **pengecualian eksplisit** hanya untuk `global_today` yang mengembalikan task aktif dengan `due_date <= todayISO` dari seluruh workspace aktif disertai `workspace_name` & `workspace_color` (`NFR-2.3`).
      - `ListTagSummariesByWorkspace(ctx, workspaceID) ([]TagSummary, error)` — query read-only ringan untuk menampilkan daftar **Tags** milik workspace aktif di Sidebar (isolasi `workspace_id`; CRUD penuh dikerjakan di Fase 3).
  - [x] **Frontend & UI (`internal/list/view.go` — tanpa impor `internal/sqlite`)**:
    - Bagian **Smart Lists** di Sidebar: `Inbox`, `Hari Ini`, `Selesai` (masing-masing dengan counter), diikuti item terpisah opsional **`Hari Ini (Semua)`** dengan ikon/label penanda lintas workspace.
    - Bagian **LISTS** di Sidebar:
      - Header `"LISTS"` + tombol `+`.
      - Daftar List kustom (`is_inbox = false`) menggunakan `ui.List` + `.Reorder(...)` (drag-and-drop urutan List di sidebar, 1-row write `fracdex`, rollback bila gagal).
      - **Aturan ketat `US-2.3`:** setiap baris hanya menampilkan ikon/titik warna + **nama List** + **counter task aktif** (bukan daftar judul task!).
      - Tombol aksi `⋮` / menu `ui.Popover` per List untuk `Edit`, `Atur Default View (List/Kanban)`, dan `Hapus` (dengan dialog konfirmasi jumlah task terdampak).
    - **Area Utama Preview (`main.go`):** saat Smart List atau List dipilih, tampilkan header (nama List/Smart List, badge workspace jika `global_today`, indikator `default_view`) dan daftar ringkas `TaskSummary` (read-only) atau *empty state* Bahasa Indonesia yang ramah (siap ditingkatkan menjadi CRUD Task + Kanban di Fase 3–4).
- **Acceptance Criteria**:
  - **AC-010**: Given workspace *Kuliah* dan *Bekerja* masing-masing memiliki Lists, Tags, dan Tasks, When user berpindah dari *Kuliah* ke *Bekerja*, Then 0 List, 0 Tag, dan 0 Task *Kuliah* tampil di Sidebar maupun Smart Lists *Bekerja* (`NFR-2.3`).
  - **AC-011**: Given user membuka **`Hari Ini (Semua Workspace)`**, Then seluruh task aktif dengan `due_date <= hari ini lokal` dari *Kuliah* maupun *Bekerja* tampil dan masing-masing menampilkan label + warna asal workspace (`US-2.2`).
  - **AC-012**: Given user mencoba menghapus List `Inbox`, Then aksi ditolak/disembunyikan dan service mengembalikan `ErrInboxProtected` (`FR-2.2`).
  - **AC-013**: Given user drag-and-drop mengurutkan ulang List di Sidebar, Then urutan bertahan setelah aplikasi di-restart dan hanya 1 baris `lists.rank` yang diperbarui di SQLite.

### MOD-05 — Integrasi Shell Sidebar Navigasi, Tema WCAG AA & Benchmark Performa
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin Sidebar yang dapat dilipat (*collapsible*), bersih, kontrasnya nyaman di Light & Dark mode, serta menyediakan akses cepat ke Fokus/Pomodoro dan Pengaturan.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Wiring tunggal (*single composition root*) di `main.go`: `db` → concrete stores (`WorkspaceStore`, `ListStore`, `SettingsStore`) → feature services (`workspace.Service`, `list.Service`, `settings.Service`) → UI shell state (`ui.Signal` / `ui.SignalFunc` / `ui.Memo`).
    - Pastikan semua operasi baca/tulis DB dipicu di luar rendering binding (gunakan handler + goroutine + `c.Post(...)` atau reload terbatasi bila perlu agar main thread tidak block; ikuti `mygo skills get maintenance`).
  - [x] **Frontend & UI**:
    - Susun Sidebar (`FR-2.4`) secara tegas menjadi 5 blok:
      1. **Workspace Switcher** (dengan badge overdue workspace lain) + tombol collapse/expand sidebar (`«` / `»`).
      2. **Smart Lists** (`Inbox`, `Hari Ini`, `Selesai`) + **`Hari Ini (Semua)`**.
      3. **LISTS** (hanya nama + counter + `+` + drag reorder).
      4. **TAGS** (read-only daftar tag workspace aktif; empty state `"Belum ada tag — hadir di Fase 3"`).
      5. Footer: tautan cepat **Pomodoro / Fokus** (placeholder ramah sampai Fase 5), **Pengaturan** (dialog tema Light/Dark/System), dan tombol cepat toggle tema.
    - Sidebar *collapsible* (`FR-2.6`): saat terlipat (`sidebar_collapsed = true`), tampilkan rail ringkas / tombol expand sehingga area utama melebar penuh.
    - **Audit WCAG 2.2 AA otomatis (`internal/theme/theme_test.go`):**
      - Implementasikan rumus relative luminance sRGB resmi W3C (`0.2126*R + 0.7152*G + 0.0722*B`, threshold `0.04045`, `contrast = (L1+0.05)/(L2+0.05)`).
      - Uji pasangan utama di `Light()` dan `Dark()`: `Text/Background`, `Text/Surface`, `TextMuted/Background`, `TextMuted/Surface`, `AccentText/Accent` wajib **≥ 4.5:1** (`NFR-2.2`).
  - [x] **Pengujian End-to-End & Benchmark (`NFR-2.1`, `NFR-2.3`)**:
    - Unit test `internal/workspace`, `internal/list`, `internal/settings` dengan repository fake (consumer-side) + integration test SQLite nyata (`t.TempDir()`).
    - Benchmark / performance test dengan **2.000 task** lintas 3 workspace (verifikasi p95 query + switch workspace/list ≤ 150 ms).
    - UI test `main_test.go` dengan `ui.NewTester`: switch workspace, buat workspace baru + auto-Inbox, verifikasi badge overdue, verifikasi `global_today`, toggle tema & collapse sidebar, pastikan `tt.Untracked()` dan `tt.StaticEffects()` kosong, serta **0 teks login** (`US-1.1` tetap lulus!).
- **Acceptance Criteria**:
  - **AC-014**: Given `internal/theme/theme_test.go` dijalankan, Then seluruh pasangan warna teks utama & sekunder pada Light & Dark mode lolos rasio **≥ 4.5:1** (tanpa pembulatan, mis. `4.499` dianggap gagal).
  - **AC-015**: Given dataset uji 2.000 task lokal, When perpindahan workspace dan Smart List/List diukur (p95), Then waktu eksekusi **≤ 150 ms**.
  - **AC-016**: Given `main_test.go` dijalankan via `ui.NewTester`, Then `tt.Untracked()` dan `tt.StaticEffects()` kosong, dan seluruh skenario `US-2.1`–`US-2.3` lulus.
  - **AC-017**: Tidak ada file view/UI (`*_view.go`, `main.go` view methods) yang mengimpor `github.com/egoist/mygo/plugins/sqlite`, dan tidak ada file view di `internal/workspace` / `internal/list` yang mengimpor `internal/sqlite` (`NFR-1.1`).

---

# 5. Kontrak Data & Interface Utama (Referensi Implementasi)

```go
// internal/workspace/service.go (consumer-side interface — NFR-1.1)
type Repository interface {
    ListActive(ctx context.Context) ([]Workspace, error)
    GetByID(ctx context.Context, id string) (Workspace, error)
    CreateWithInbox(ctx context.Context, w Workspace, inbox InboxSeed) error
    Update(ctx context.Context, w Workspace) error
    UpdateRank(ctx context.Context, id, rank, updatedAt string) error
    ArchiveOrDelete(ctx context.Context, id string, hardDelete bool, archivedAt string) error
    CountDueByWorkspace(ctx context.Context, todayISO string) (map[string]int, error)
}
```

```go
// internal/list/service.go (consumer-side interface — NFR-1.1)
type Repository interface {
    ListActiveByWorkspace(ctx context.Context, workspaceID string) ([]ListWithCount, error)
    GetByID(ctx context.Context, workspaceID, listID string) (List, error)
    Create(ctx context.Context, l List) error
    Update(ctx context.Context, l List) error
    UpdateRank(ctx context.Context, workspaceID, listID, rank, updatedAt string) error
    Delete(ctx context.Context, workspaceID, listID string) error
    CountActiveTasksInList(ctx context.Context, workspaceID, listID string) (int, error)
    GetSmartCounts(ctx context.Context, workspaceID, todayISO string) (SmartCounts, error)
    ListTasksForView(ctx context.Context, filter TaskViewFilter) ([]TaskSummary, error)
    ListTagsByWorkspace(ctx context.Context, workspaceID string) ([]TagSummary, error)
}
```

```go
// internal/settings/service.go (consumer-side interface — NFR-1.1)
type Repository interface {
    Get(ctx context.Context, key string) (valueJSON string, found bool, err error)
    Set(ctx context.Context, key, valueJSON, updatedAt string) error
}
```

**Aturan query tanggal lokal (`todayISO`):**
- Selalu gunakan format **`YYYY-MM-DD`** dari jam lokal perangkat: `time.Now().Format("2006-01-02")`.
- Perbandingan leksikografis `due_date <= ?` aman untuk format ISO `YYYY-MM-DD`.

---

# 6. Dependency, Urutan Pengerjaan & Risiko

- **Urutan Eksekusi Wajib (MOD-01 → MOD-05)**:
  1. **MOD-01**: Migrasi `0002_phase2_indexes.sql` + concrete stores di `internal/sqlite/` + test constraint & `EXPLAIN QUERY PLAN`.
  2. **MOD-02**: Paket `internal/settings/` + test validasi & persistensi `app_settings`.
  3. **MOD-03**: Paket `internal/workspace/` (model, repo interface, service, view switcher + modal CRUD/konfirmasi) + unit/integration tests.
  4. **MOD-04**: Paket `internal/list/` (model, repo interface, service, view Smart Lists + Lists + global Today + tag preview read-only) + unit/integration tests.
  5. **MOD-05**: Wiring di `main.go`, Sidebar *collapsible*, dialog Pengaturan, audit kontras `internal/theme/theme_test.go`, benchmark 2.000 task, dan `ui.NewTester` tests di `main_test.go`.
- **Blokir & Dependensi**:
  - MOD-03 & MOD-04 bergantung pada MOD-01 (`internal/sqlite` stores & migrasi `0002`).
  - MOD-05 bergantung pada MOD-02, MOD-03, dan MOD-04.
  - **Fase 3 (Task, Detail Pane & Multi-Tag)** akan langsung membangun di atas `workspace`, `list`, dan `settings` dari spec ini.
- **Potensi Risiko Teknis & Mitigasi**:
  1. **Stale async signal saat berpindah workspace cepat:** Jika user mengklik *Kuliah* lalu cepat pindah ke *Bekerja*, hasil query goroutine lama bisa menimpa tampilan *Bekerja*. **Mitigasi:** gunakan *request generation counter* (`reqID`) saat mem-post hasil ke signal di `c.Post(...)`, abaikan hasil bila `reqID` sudah usang.
  2. **Partial index tidak terpakai oleh SQLite:** Sesuai dokumentasi resmi SQLite, klausa `WHERE` query wajib cocok literal dengan klausa `WHERE` partial index (`deleted_at IS NULL AND is_completed = 0 AND due_date IS NOT NULL`, dengan perbandingan `due_date <= ?`). **Mitigasi:** verifikasi dengan `EXPLAIN QUERY PLAN` di unit test.
  3. **Kontras warna `TextMuted` atau tombol tidak mencapai 4.5:1 di Dark/Light mode:** **Mitigasi:** automated test WCAG 2.2 luminance di `internal/theme/theme_test.go` langsung menggagalkan CI/test bila < 4.5.
  4. **Delete workspace aktif meninggalkan UI tanpa konteks:** **Mitigasi:** `Service.ArchiveOrDelete` selalu mengembalikan workspace fallback aktif & otomatis memperbarui `last_active_workspace_id` di `app_settings`.
  5. **Race condition saat menulis `app_settings`:** **Mitigasi:** `plugins/sqlite` sudah menserialisasi operasi koneksi secara aman antar goroutine; jalankan `go test -race` untuk memverifikasi shared state Go bila memungkinkan (tanpa cgo jika toolchain terbatas, pastikan semua update signal hanya lewat `c.Post` di main thread).

---

# 7. Strategi Verifikasi & Definition of Done (DoD)

Spec `03` ditandai `Done` di [docs/spec/README.md](../README.md) apabila seluruh kriteria berikut lulus (`exit code 0`):

```powershell
go vet ./...
go tool mygo vet .
$env:CGO_ENABLED="0"; go test -v ./...
go tool mygo build
```

Ditambah verifikasi manual/tercatat:
- Uji visual singkat (`go tool mygo dev`): buat 2 workspace (*Kuliah* & *Bekerja*), verifikasi auto-`Inbox`, pindah workspace, toggle `Light / Dark / System`, lipat/buka Sidebar, dan restart app untuk memastikan seluruh state persisten.
- Semua guardrail **Spec `02`** (`NFR-1.1` & `US-1.1`) tetap lulus.

---

# 8. Referensi
- [PRD Dokeenly App v1.1](../../PRD.md) (`FR-2.1`–`FR-2.6`, `NFR-2.1`–`NFR-2.3`, `US-2.1`–`US-2.3`)
- [Spec 01 — Setup & Dependencies](../01-phase-0-setup-and-dependencies/PHASE_0_SETUP_AND_DEPENDENCIES_SPEC.md)
- [Spec 02 — Auth Deferred & `NFR-1.1`](../02-phase-1-auth-deferred/PHASE_1_AUTH_DEFERRED_SPEC.md)
- [SQLite Official Docs — Partial Indexes](https://www.sqlite.org/partialindex.html)
- [SQLite Official Docs — Query Planning](https://www.sqlite.org/queryplanner.html)
- [W3C WCAG 2.2 — Contrast (Minimum) 1.4.3](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum)
- [MyGo Docs — `ui.Popover` & Overlays](https://github.com/egoist/mygo/blob/main/docs/ui/overlays.md)
- [MyGo Docs — `ui.Dialog`](https://github.com/egoist/mygo/blob/main/docs/ui/dialog.md)
- [MyGo Docs — `ui.List` & `Reorder`](https://github.com/egoist/mygo/blob/main/docs/ui/list.md)
- [MyGo Docs — Styling & `SetThemes`](https://github.com/egoist/mygo/blob/main/docs/ui/styling.md)
