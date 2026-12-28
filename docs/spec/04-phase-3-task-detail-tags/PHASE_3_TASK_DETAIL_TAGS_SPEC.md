---
title: Fase 3 — Manajemen Task, Detail Pane & Multi-Tag
version: 1.0
date_created: 2026-12-28
last_updated: 2026-12-28
owner: Dokeenly App Owner
phase: 3
order: 4
status: done
tags: [task, subtask, detail-pane, markdown, tag, filter, search, undo, trash, phase-3]
---

# PHASE_3_TASK_DETAIL_TAGS_SPEC.md

> **Urutan Tracking:** `04` (`docs/spec/04-phase-3-task-detail-tags/`)
> **Prasyarat:** Spec `01` (`Done`), Spec `02` (`Done` — kontrak `NFR-1.1`), Spec `03` (`Done` — `workspace`, `list`, `settings`)
> **Sumber Acuan:** [docs/PRD.md](../../PRD.md) (v1.1 — `FR-3.1` s.d. `FR-3.8`, `NFR-3.1` s.d. `NFR-3.3`, `US-3.1` s.d. `US-3.3`, Invarian #1, #2, #5, #6, #7, #8) & [docs/AGENTS.md](../../AGENTS.md)

---

# 1. Konteks & Visi Produk

- **Tentang Aplikasi**: **Dokeenly App** adalah aplikasi *task management* personal bergaya **TickTick** berbasis **Native Desktop** (MyGo Native UI `v1.0.0-beta.17`, pure Go, *zero-cgo*) dengan **Workspace terisolasi**.
- **Tujuan & Sasaran (Fase 3)**:
  1. Menghadirkan **CRUD Task lengkap** (*inline add*, *Quick Add*, prioritas, tenggat `due_date` + `due_time`, checkbox selesai manual) dan **CRUD Subtask/Checklist 1 level** dengan indikator progres (mis. `2/5`).
  2. Menghidupkan **Task Detail Pane** responsif (kolom ke-3 pada lebar `≥ 1024 DIP`, overlay drawer pada `< 1024 DIP`) dengan editor + pratinjau **Markdown native GPU** bebas XSS, multi-tag (`ui.TokenField`), dan hook tombol **"Mulai Pomodoro"**.
  3. Menerapkan **Soft Delete, Trash (Sampah), & Toast Undo 5 detik** saat menyelesaikan atau menghapus task agar klik yang tidak disengaja aman dibatalkan.
  4. Menghadirkan **Tag terisolasi per workspace** (validasi duplikasi *case-insensitive*, parsing *inline* `#tag`), **Tag View di Sidebar**, dan **filter multi-tag `AND` (default) ↔ `OR`** lintas List dalam workspace aktif.
  5. Menyediakan **Pencarian teks** (judul & deskripsi) di workspace aktif dengan opsi perluasan ke semua workspace, memenuhi target **≤ 150 ms (p95)** untuk 2.000 task.
- **Target Pengguna (User Personas)**:
  - **Owner / Power User Personal**: Mencatat tugas harian dengan cepat, memperkaya detail dengan catatan Markdown & checklist, mengelompokkan lintas List memakai multi-tag terisolasi, dan memulihkan tugas yang tidak sengaja terhapus/selesai.

### Definisi & Istilah Penting
- **Relational Division (`AND` Filter)**: Pola query SQL untuk mengambil task yang memiliki **seluruh** tag terpilih (`HAVING COUNT(DISTINCT tag_id) = N`).
- **Soft Delete (`deleted_at`)**: Penghapusan sementara task dengan mengisi kolom timestamp `deleted_at`, tanpa menghapus relasi `section_id`, `subtasks`, atau `task_tags` sehingga *Undo* & *Restore* utuh.
- **Normalized Tag Name**: Nama tag yang diproses `strings.ToLower(strings.TrimSpace(name))` untuk menegakkan `UNIQUE(workspace_id, normalized_name)` (**Invarian #1**).
- **Safe Markdown Link Policy**: Kebijakan validasi pada `markdown.Options.OnLink` yang hanya mengizinkan tautan berskema `http` dan `https`.

---

# 2. Matriks Otorisasi & Hak Akses Fitur (RBAC)

Sesuai keputusan Fase 1 (Spec `02`), MVP berjalan **tanpa autentikasi (single-user lokal)**. Seluruh akses data wajib melewati interface `Repository` di paket consumer dengan `ctx context.Context` sebagai parameter pertama (`NFR-1.1`).

| Modul / Fitur | Deskripsi Singkat | Aktor yang Berhak Mengakses | Hak Akses (CRUD / Read Only / Specific Scope) | Route / Endpoint Scope |
|---|---|---|---|---|
| **Task & Subtask (`internal/task`)** | CRUD Task, Subtask 1-level, completion manual, Soft Delete, Restore, Hapus Permanen, Trash | Owner (Single-User Lokal) | Full CRUD, strictly scoped by `workspace_id` | In-process Service → `task.Repository` → SQLite |
| **Detail Pane & Markdown** | Edit atribut task, pratinjau Markdown native GPU, hook *"Mulai Pomodoro"* | Owner (Single-User Lokal) | Full Edit (tautan dibatasi `http`/`https`) | In-process UI panel (`≥1024` split / `<1024` drawer) |
| **Tags & Filter (`internal/tag`)** | CRUD Tag, attach/detach multi-tag, Tag View, filter `AND`/`OR` | Owner (Single-User Lokal) | Full CRUD, strictly scoped by `workspace_id` (`task.ws == tag.ws`) | In-process Service → `tag.Repository` → SQLite |
| **Pencarian Task (`FR-3.8`)** | Keyword search di judul & `description_md` | Owner (Single-User Lokal) | Read Only (default workspace aktif; opsi eksplisit semua workspace) | In-process Service → SQLite |
| **Tag Filter Mode (`internal/settings`)** | Persistensi mode filter tag terakhir (`and` / `or`) | Owner (Single-User Lokal) | Read / Upsert JSON | `app_settings` key `tag_filter_mode` |

---

# 3. Audit Package & Dependency (Fase 3)

| Kategori | Package | Status | Peran pada Fase 3 |
|---|---|---|---|
| **Package Eksternal Baru (`go get`)** | *(Tidak ada — 0 package baru)* | **Tidak Diperlukan** | Semua kebutuhan sudah terpenuhi dependency Fase 0 |
| **Sudah Terpasang** | `github.com/egoist/mygo/ui` | Terpasang (`v1.0.0-beta.17`) | `ui.TokenField`, `ui.DateInput`, `ui.Checkbox`, `ui.Dialog`, `c.AddToast` / `c.ToastAction`, `ui.Shortcut` (`Esc`) |
| **Sudah Terpasang** | `github.com/egoist/mygo/ui/markdown` | Terpasang (`v1.0.0-beta.17`) | `markdown.View` (render GPU native anti-XSS) + `markdown.Options.OnLink` |
| **Sudah Terpasang** | `github.com/egoist/mygo/plugins/sqlite` | Terpasang (`v1.0.0-beta.17`) | Trigger integritas, multi-tag query, Trash & Search via `internal/sqlite` |
| **Sudah Terpasang** | `roci.dev/fracdex` | Terpasang (`v0.0.0-20241211175510-82d7df79e312`) | Urutan `rank` untuk `TASK`, `SUBTASK`, dan `TAG` |
| **Sudah Terpasang** | `github.com/google/uuid` | Terpasang (`v1.6.0`) | ID primary key **UUIDv7** untuk Task, Subtask, Tag |
| **Standard Library Go** | `context`, `strings`, `net/url`, `time`, `unicode/utf8`, `slices`, `testing` | Built-in Go | Normalisasi tag, validasi URL `http`/`https`, parser `#tag` deterministik, benchmark |

---

# 4. Breakdown Pekerjaan Teknis (Epic & Task)

### MOD-01 — Migrasi Trigger Integritas & Indeks Fase 3 (`internal/sqlite`)
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai pengguna, saya ingin basis data secara ketat mencegah pencampuran task, list, section, dan tag antar workspace, sekaligus menjaga query filter multi-tag, Trash, dan Selesai tetap cepat ≤ 150 ms.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Buat `internal/sqlite/migrations/0003_phase3_integrity_and_tags.sql`:
      - Indeks junction untuk filter multi-tag cepat:
        `CREATE INDEX IF NOT EXISTS idx_task_tags_tag_task ON task_tags (tag_id, task_id);`
      - Partial index untuk Trash & Smart List `Selesai`:
        `CREATE INDEX IF NOT EXISTS idx_tasks_ws_trash ON tasks (workspace_id, deleted_at DESC) WHERE deleted_at IS NOT NULL;`
        `CREATE INDEX IF NOT EXISTS idx_tasks_ws_completed ON tasks (workspace_id, completed_at DESC) WHERE deleted_at IS NULL AND is_completed = 1;`
      - **Trigger integritas lintas tabel (`Invarian #2`):**
        - `trg_tasks_check_list_ws_insert` & `_update`: `RAISE(ABORT, ...)` bila `tasks.workspace_id != lists.workspace_id`.
        - `trg_tasks_check_section_list_insert` & `_update`: `RAISE(ABORT, ...)` bila `NEW.section_id IS NOT NULL` dan `sections.list_id != NEW.list_id`.
        - `trg_task_tags_check_ws_insert` & `_update`: `RAISE(ABORT, ...)` bila `tasks.workspace_id != tags.workspace_id`.
    - Tambahkan concrete store structs di `internal/sqlite/` (`ctx context.Context` parameter pertama, `NFR-1.1`):
      - `task_store.go` (`*sqlite.TaskStore` — CRUD task, subtask, completion, soft delete/restore/purge, trash list, multi-tag query `AND`/`OR`, keyword search).
      - `tag_store.go` (`*sqlite.TagStore` — CRUD tag per workspace, attach/detach/sync `task_tags`, count task aktif per tag).
    - Perbarui `internal/settings/service.go` untuk key `tag_filter_mode` (`"and" | "or"`, default `"and"`, **Invarian #8**).
    - Tambahkan `internal/sqlite/phase3_test.go` untuk menguji semua trigger lintas workspace/list ditolak dengan error SQLite.
  - [x] **Frontend & UI**:
    - Tidak ada UI khusus pada modul ini.
- **Acceptance Criteria**:
  - **AC-001**: Given task milik workspace *Kuliah* dan tag milik workspace *Bekerja*, When `INSERT INTO task_tags` dijalankan, Then SQLite menolak dengan constraint error (`RAISE(ABORT)`).
  - **AC-002**: Given list milik workspace *Bekerja*, When `INSERT INTO tasks` dengan `workspace_id = 'kuliah'` dan `list_id = <list_bekerja>` dijalankan, Then SQLite menolak.
  - **AC-003**: Given migrasi `0003` dijalankan 2 kali berturut-turut, Then bersifat idempotent (0 error).

### MOD-02 — Domain Tag, Parser Inline `#tag` & Multi-Tag Filter (`internal/tag`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin mengelola tag terisolasi per workspace, menambahkan `#tag` langsung saat mengetik judul task, serta memfilter task lintas List di sidebar dengan logika `AND` (default) atau `OR`.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Definisikan `Tag`, `TagWithCount`, `FilterMode` (`FilterAND = "and"`, `FilterOR = "or"`), consumer-side `Repository`, dan `Service` di `internal/tag/`:
      - `NormalizeName(raw string) string` → `strings.ToLower(strings.TrimSpace(raw))` (buang prefix `#` jika ada).
      - `ListByWorkspace(ctx, workspaceID) ([]TagWithCount, error)` — hanya tag milik `workspaceID`, sertakan jumlah task aktif non-deleted.
      - `Create(ctx, workspaceID, name, color)` — validasi non-empty, maks 32 karakter, tanpa spasi/simbol pemisah `#`; tolak duplikasi *case-insensitive* per workspace dengan pesan ramah (`"Tag dengan nama tersebut sudah ada di workspace ini."`).
      - `Update(ctx, workspaceID, tagID, name, color)` — validasi keunikan `normalized_name` dalam workspace.
      - `Delete(ctx, workspaceID, tagID)` — hapus tag + relasi di `task_tags` (**bukan** menghapus task, **Invarian #5**).
      - `EnsureTagsByName(ctx, workspaceID, names []string) ([]Tag, error)` — cari tag eksisting (case-insensitive) atau buat baru jika belum ada (untuk flow `#tag` inline & `TokenField`).
      - `ParseInlineHashtags(rawTitle string) (cleanTitle string, tags []string)` — scanner deterministik yang mengekstrak token `#nama_tag` (awalan kalimat atau didahului whitespace; **abaikan** fragment URL seperti `https://contoh.id#bagian`).
  - [x] **Frontend & UI (`internal/tag/view.go` — tanpa impor `internal/sqlite`)**:
    - Gantikan blok **TAGS** read-only di Sidebar (Fase 2) menjadi **interaktif**:
      - Daftar tag workspace aktif + jumlah task aktif + titik warna + tombol `+ Tag` & aksi `⋮` (Edit nama/warna, Hapus dengan konfirmasi yang menyebut jumlah task terdampak).
      - Klik 1 tag atau beberapa tag untuk multi-select (state disimpan di signal aktif; otomatis di-reset saat berpindah workspace!).
      - Header **Tag View** di area utama menampilkan chip tag terpilih, **toggle eksplisit `AND` / `OR`** (default `AND`, persisten di `settings`), dan tombol **`Reset Filter`**.
- **Acceptance Criteria**:
  - **AC-004**: Given tag `"Urgent"` ada di *Kuliah*, When user mencoba membuat `"urgent"` di *Kuliah*, Then ditolak validasi; When user membuat `"urgent"` di *Bekerja*, Then berhasil (`US-3.2`).
  - **AC-005**: Given input judul `"Kumpul laporan https://kampus.id#bab1 #uts #Prioritas"`, When `ParseInlineHashtags` dijalankan, Then `tags` = `["uts", "Prioritas"]` dan `#bab1` di dalam URL **tidak** ikut diekstrak.
  - **AC-006**: Given Task A punya `[#uts]`, Task B punya `[#uts, #prioritas]`, Task C punya `[#prioritas]`, When filter `[#uts, #prioritas]` aktif dalam mode `AND`, Then hanya Task B tampil; saat diubah ke `OR`, Task A, B, dan C tampil.
  - **AC-007**: Given tag `#uts` dihapus, Then Task A & B tetap utuh tanpa relasi `#uts` (**Invarian #5**).

### MOD-03 — Domain Task, Subtask, Soft Delete, Trash & Search (`internal/task`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin membuat dan memperbarui task beserta subtask 1 level, membatalkan hapus/selesai lewat toast Undo 5 detik, memulihkan task dari Sampah, dan mencari task berdasarkan kata kunci.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Definisikan `Task`, `TaskItem` (proyeksi list dengan `Tags []TagRef`, `SubtaskDone`, `SubtaskTotal`, `ListName`, `WorkspaceName`, `WorkspaceColor`), `Subtask`, `Priority` (`none | low | medium | high`), `ListQuery`, consumer-side `Repository`, dan `Service` di `internal/task/`:
      - **Validasi (`NFR-3.3`):** judul task/subtask wajib non-empty setelah trim (maks 200 karakter), `description_md` maks 50.000 karakter, `priority` valid, `due_date` format `YYYY-MM-DD` atau kosong, `due_time` format `HH:mm` atau kosong.
      - `Create(ctx, input)` — otomatis hitung `rank` via `fracdex.KeyBetween`, terhubung ke `list_id` (dan `section_id` opsional), serta kaitkan tags dari `#tag` / `TokenField` dalam 1 transaksi atomik.
      - `Update(ctx, workspaceID, taskID, patch)` — update atribut task & sinkronisasi `task_tags` (tervalidasi same-workspace).
      - `SetCompleted(ctx, workspaceID, taskID, completed bool) (prevState, error)` — atur `is_completed` & `completed_at` manual; mengembalikan state sebelumnya untuk **Undo**.
      - `SoftDelete(ctx, workspaceID, taskID) error` — isi `deleted_at` (tidak menghapus `section_id`, `subtasks`, atau `task_tags`).
      - `Restore(ctx, workspaceID, taskID) error` — kosongkan `deleted_at`.
      - `DeletePermanent(ctx, workspaceID, taskID) error` & `EmptyTrash(ctx, workspaceID) error` — hapus permanen (`DELETE FROM tasks`).
      - `ListTrash(ctx, workspaceID) ([]TaskItem, error)`.
      - **Subtask CRUD (1 level, `FR-3.3`):** `AddSubtask`, `ToggleSubtask`, `RenameSubtask`, `ReorderSubtask` (`fracdex`), `DeleteSubtask`.
      - **Query Unified (`ListItems`):** mendukung filter berdasarkan `SmartList` (`Inbox`/`Today`/`Completed`/`GlobalToday`), `ListID`, `TagIDs` + `TagFilterMode` (`AND`/`OR`), serta `SearchQuery` + `SearchAllWorkspaces bool` (`FR-3.8`).
        - Escape karakter wildcard SQLite `LIKE` (`\`, `%`, `_`) dengan `ESCAPE '\'`.
  - [x] **Frontend & UI (`internal/task/view.go` — tanpa impor `internal/sqlite`)**:
    - **Quick Add & Inline Add (`FR-3.1`):**
      - Baris *inline add* di atas daftar task (mendukung ketik `#tag` + dropdown saran tag workspace aktif).
      - Tombol / modal **Quick Add** (`Ctrl+N` / tombol `+ Task`) untuk tambah task cepat dari mana saja (bisa pilih List tujuan, prioritas, tanggal, dan tag).
    - **Kartu/Baris Task (List Row):**
      - Checkbox manual (`ui.Checkbox` — terhubung ke `SetCompleted` + **toast Undo 5 detik**), judul, chip **prioritas** berwarna, indikator **tenggat** (merah bila overdue), indikator **progres subtask** (`2/5`), chip **tags**, badge asal workspace (khusus `global_today` / search lintas workspace), dan tombol aksi hapus (memicu soft delete + **toast Undo 5 detik**).
    - **Toast Undo 5 Detik (`FR-3.4`, `US-3.3`):**
      - Verifikasi field durasi pada `ui.Toast` di `github.com/egoist/mygo/ui/toast.go` saat eksekusi agar durasi tepat **5 detik** (`5 * time.Second`; perhatikan `c.ToastAction` default-nya 8 detik, jadi gunakan `c.AddToast(ui.Toast{..., Timeout: 5 * time.Second})` bila field action mendukungnya, atau sesuaikan wrapper).
    - **Tampilan Sampah (Trash):**
      - Link **"Sampah"** di bagian bawah Smart Lists / footer Sidebar (menampilkan counter item terhapus workspace aktif).
      - Tiap item menyediakan tombol **`Pulihkan`** dan **`Hapus Permanen`** (dengan `ui.Dialog` konfirmasi), plus tombol **`Kosongkan Sampah`**.
    - **Search Bar (`FR-3.8`):**
      - Input pencarian di header area utama (atau Sidebar atas) + toggle **"Semua Workspace"**. Debounce ~150 ms sebelum menembak query asinkron dengan request generation counter (`reqID`).
- **Acceptance Criteria**:
  - **AC-008**: Given user menambahkan task via *inline add* dengan `#uts`, Then task tersimpan di List aktif, tag `uts` terbuat/tertaut, dan badge counter List & Smart List di Sidebar langsung terbarui.
  - **AC-009**: Given user mencentang selesai atau menghapus task, Then toast **Undo** tampil selama **5 detik**; klik *Undo* mengembalikan task ke status `is_completed`, `deleted_at`, dan `section_id` semula.
  - **AC-010**: Given task terhapus secara soft delete, When user membuka tampilan *Sampah (Trash)* lalu menekan *Pulihkan*, Then task kembali ke List & `section_id` asalnya beserta subtask dan tag-nya.
  - **AC-011**: Given input pencarian berisi karakter `%` atau `_`, Then pencarian memperlakukannya sebagai literal (bukan wildcard SQLite).
  - **AC-012**: Given 2.000 task lokal, When filter multi-tag `AND`/`OR` dan keyword search dijalankan, Then p95 selesai **≤ 150 ms** (`NFR-3.2`).

### MOD-04 — Task Detail Pane Responsif & Safe Markdown (`internal/task/detail_view.go`)
- **Aktor Terkait**: Owner (Single-User Lokal)
- **User Story**:
  > Sebagai pengguna, saya ingin mengklik sebuah task untuk mengedit seluruh atributnya (catatan Markdown aman, subtask, prioritas, tanggal/waktu, multi-tag) di panel detail samping tanpa berpindah halaman.
- **Daftar Pekerjaan**:
  - [x] **Frontend & UI**:
    - **Layout responsif (`FR-3.2`, `FR-6.4` preview):**
      - Lebar window `≥ 1024 DIP` (`theme.BreakpointWide`): Detail Pane tampil sebagai kolom ke-3 (320–360 DIP).
      - Lebar window `< 1024 DIP`: Detail Pane tampil sebagai overlay drawer di kanan atas area utama dengan backdrop tipis; menekan `Esc` atau tombol `×` menutup drawer.
    - **Isi Detail Pane:**
      1. Header: Checkbox selesai manual, tombol **"Mulai Pomodoro"** (hook `onStartPomodoro(taskID, title)`; di Fase 3 menampilkan toast informatif `"Focus Engine hadir di Fase 5"` sampai disambungkan di Fase 5), tombol Hapus (soft delete), dan tombol tutup `×`.
      2. Judul (inline editable, validasi non-empty) & pemilih List tujuan (dalam workspace aktif saja — **no cross-workspace move**!).
      3. Baris meta: **Prioritas** (`Tidak Ada` / `Rendah` / `Sedang` / `Tinggi`), **Tenggat Tanggal** (`ui.DateInput` + tombol hapus tanggal), dan **Waktu Opsional** (`HH:mm` text input tervalidasi).
      4. **Multi-tag:** `ui.TokenField` dengan saran otomatis dari seluruh tag workspace aktif; menambah string baru otomatis membuat tag baru via `tag.EnsureTagsByName`.
      5. **Catatan Markdown (`NFR-3.1`):** toggle tab **`Edit` ↔ `Pratinjau`**.
         - Mode `Edit`: textarea/multiline input (atau `richtext.Editor` teruji di pinned MyGo) menyimpan ke `description_md`.
         - Mode `Pratinjau`: **`markdown.View(descSignal, &safeOpts)`** dari `github.com/egoist/mygo/ui/markdown`.
         - **`safeOpts.OnLink`**: parse URL via `net/url.Parse`; hanya izinkan skema `http` atau `https` (return `false` agar MyGo membukanya di browser default); skema lain (`javascript:`, `file:`, `data:`, dll.) return `true` + tampilkan toast peringatan agar diblokir aman!
      6. **Subtask / Checklist (1 level):** input `+ Tambah subtask`, daftar baris dengan `ui.Checkbox`, edit judul, drag-reorder (`ui.List` + `Reorder` / tombol naik-turun), tombol hapus, dan header progres `2/5`.
- **Acceptance Criteria**:
  - **AC-013**: Given `description_md` berisi `<script>alert(1)</script>` dan `[klik](javascript:alert(1))`, When mode `Pratinjau` dibuka, Then `<script>` tampil sebagai teks biasa tanpa eksekusi, dan klik tautan `javascript:` diblokir oleh `OnLink` (`NFR-3.1`, `US-3.1`).
  - **AC-014**: Given user mengedit judul, catatan Markdown, prioritas, tanggal, tags, dan subtask di Detail Pane, When aplikasi di-restart, Then seluruh perubahan tetap tersimpan.
  - **AC-015**: Given lebar window dikecilkan menjadi `< 1024 DIP`, When user mengklik sebuah task, Then Detail Pane tampil sebagai overlay drawer dan tertutup saat `Esc` ditekan.

### MOD-05 — Integrasi Shell, Pengujian & Benchmark 2.000 Task
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai developer/pemilik proyek, saya ingin seluruh fitur Fase 3 terhubung bersih ke shell utama (`main.go`), bebas kebocoran lintas workspace, serta lolos seluruh uji otomatis.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Wiring `TaskStore` → `task.Service` dan `TagStore` → `tag.Service` di `main.go` (*single composition root*).
    - Pastikan refresh counter Sidebar (badge overdue workspace switcher, Smart Lists, counter List, counter Tag, counter Trash) tersinkronisasi setiap kali terjadi mutasi task/tag.
    - Pastikan tidak ada file view (`*_view.go` / `view.go`) yang mengimpor `internal/sqlite` atau `mygo/plugins/sqlite` (`NFR-1.1`).
  - [x] **Pengujian**:
    - Unit test `internal/tag/service_test.go` (normalisasi, duplikasi case-insensitive, parser `#tag` + edge case URL).
    - Unit test `internal/task/service_test.go` (validasi input, subtask progress, soft delete/restore, wildcard escape search).
    - Integration test `internal/sqlite/phase3_test.go` (trigger lintas workspace/list, multi-tag `AND`/`OR`, Trash, benchmark **2.000 task** p95 ≤ 150 ms untuk filter multi-tag & keyword search).
    - UI test `main_test.go` via `ui.NewTester`: quick add dengan `#tag`, edit Detail Pane + Markdown preview aman, multi-tag filter toggle `AND`/`OR`, complete/delete + Undo toast, restore dari Trash, cek `tt.Untracked()` dan `tt.StaticEffects()` kosong.
- **Acceptance Criteria**:
  - **AC-016**: Seluruh unit test, integration test, benchmark p95 ≤ 150 ms (2.000 task), `go tool mygo vet .`, dan `CGO_ENABLED=0 go test ./...` lulus (`exit code 0`).
  - **AC-017**: `tt.Untracked()` dan `tt.StaticEffects()` pada `ui.NewTester` kosong; **0 kebocoran** task/tag lintas workspace.

---

# 5. Kontrak Data & Query Referensi

### Multi-Tag Filter `AND` (Default)
```sql
SELECT t.id, t.workspace_id, t.list_id, t.section_id, t.title, t.priority,
       t.due_date, t.due_time, t.is_completed, t.rank
FROM tasks t
JOIN task_tags tt ON tt.task_id = t.id
WHERE t.workspace_id = ?
  AND t.deleted_at IS NULL
  AND tt.tag_id IN (?, ?, ...)
GROUP BY t.id
HAVING COUNT(DISTINCT tt.tag_id) = ?
ORDER BY t.is_completed ASC, t.rank ASC, t.created_at ASC;
```

### Multi-Tag Filter `OR`
```sql
SELECT t.id, t.workspace_id, t.list_id, t.section_id, t.title, t.priority,
       t.due_date, t.due_time, t.is_completed, t.rank
FROM tasks t
WHERE t.workspace_id = ?
  AND t.deleted_at IS NULL
  AND EXISTS (
      SELECT 1 FROM task_tags tt
      WHERE tt.task_id = t.id AND tt.tag_id IN (?, ?, ...)
  )
ORDER BY t.is_completed ASC, t.rank ASC, t.created_at ASC;
```

### Trigger Integritas Lintas Workspace (`0003_phase3_integrity_and_tags.sql`)
```sql
CREATE TRIGGER IF NOT EXISTS trg_task_tags_check_ws_insert
BEFORE INSERT ON task_tags
BEGIN
    SELECT RAISE(ABORT, 'task dan tag harus berada di workspace yang sama')
    WHERE (SELECT workspace_id FROM tasks WHERE id = NEW.task_id)
       != (SELECT workspace_id FROM tags WHERE id = NEW.tag_id);
END;
```

*(Trigger serupa wajib dibuat untuk `BEFORE UPDATE ON task_tags`, `BEFORE INSERT/UPDATE ON tasks` terhadap `lists.workspace_id`, serta `BEFORE INSERT/UPDATE ON tasks` terhadap `sections.list_id` bila `NEW.section_id IS NOT NULL`.)*

---

# 6. Dependency, Urutan Pengerjaan & Risiko

- **Urutan Eksekusi Wajib (MOD-01 → MOD-05)**:
  1. **MOD-01**: Migrasi `0003_phase3_integrity_and_tags.sql` + `TaskStore`, `TagStore` + `settings` key `tag_filter_mode` + trigger tests.
  2. **MOD-02**: Paket `internal/tag/` (model, consumer interface, service, inline `#tag` parser, interactive Sidebar Tags & Tag View `AND`/`OR`).
  3. **MOD-03**: Paket `internal/task/` (model, consumer interface, service CRUD task/subtask/trash/undo/search + list row, Quick Add, Trash view, Search bar).
  4. **MOD-04**: `internal/task/detail_view.go` (Detail Pane responsif, `ui.TokenField`, `ui.DateInput`, safe `markdown.View`, subtask checklist, hook *"Mulai Pomodoro"*).
  5. **MOD-05**: Wiring di `main.go`, sinkronisasi counter Sidebar, benchmark 2.000 task, dan `ui.NewTester` tests.
- **Blokir & Dependensi**:
  - MOD-02 & MOD-03 bergantung pada MOD-01.
  - MOD-04 bergantung pada MOD-02 & MOD-03.
  - **Fase 4 (Dual View List ↔ Kanban)** akan menggunakan `Task` & `TaskItem` beserta `section_id` dan `rank` dari Fase 3 ini.
- **Potensi Risiko Teknis & Mitigasi**:
  1. **Durasi Toast Undo di MyGo:** `c.ToastAction` memiliki durasi default 8 detik, sedangkan PRD menetapkan 5 detik. **Mitigasi:** inspeksi `ui/toast.go` pada versi ter-pin saat eksekusi untuk memakai `c.AddToast` dengan `Timeout: 5 * time.Second`.
  2. **Konflik UX antara *inline `#tag`* & teks biasa:** URL ber-anchor (`https://...#anchor`) atau hashtag kode tidak boleh berubah menjadi tag. **Mitigasi:** regex/scanner ketat yang hanya membaca `#` di awal string atau setelah spasi, diikuti karakter alfanumerik/`_`/`-`.
  3. **Beban reload counter di Sidebar saat mengetik cepat:** **Mitigasi:** debounce search input (~150 ms) dan gunakan *request generation counter* (`reqID`) saat mem-post hasil goroutine ke signal lewat `c.Post`.
  4. **Skala pencarian di masa depan:** `LIKE '%...%'` sangat cepat untuk ≤ 2.000–10.000 task lokal, namun tidak menggunakan B-tree index. **Mitigasi:** uji benchmark 2.000 task di MOD-05; migrasi ke **SQLite FTS5** hanya jika dataset tumbuh jauh melampaui skala personal.
  5. **Peringatan dokumentasi SQLite soal `BEFORE` trigger:** Trigger yang hanya melakukan `SELECT RAISE(ABORT, ...)` (tanpa memodifikasi baris) aman digunakan pada `BEFORE INSERT/UPDATE`.

---

# 7. Strategi Verifikasi & Definition of Done (DoD)

Spec `04` ditandai `Done` di [docs/spec/README.md](../README.md) apabila seluruh kriteria berikut lulus (`exit code 0`):

```powershell
go vet ./...
go tool mygo vet .
$env:CGO_ENABLED="0"; go test -v ./...
go tool mygo build
```

Ditambah verifikasi manual/tercatat:
- Uji visual singkat (`go tool mygo dev`): buat task via inline add dengan `#tag`, buka Detail Pane (uji lebar ≥ 1024 dan < 1024), uji Markdown `<script>` & link `javascript:`, tambah/centang subtask, uji filter multi-tag `AND` ↔ `OR`, uji Undo 5 detik & pulihkan dari Trash, serta restart aplikasi.

---

# 8. Referensi
- [PRD Dokeenly App v1.1](../../PRD.md) (`FR-3.1`–`FR-3.8`, `NFR-3.1`–`NFR-3.3`, `US-3.1`–`US-3.3`)
- [Spec 02 — Auth Deferred & `NFR-1.1`](../02-phase-1-auth-deferred/PHASE_1_AUTH_DEFERRED_SPEC.md)
- [Spec 03 — Workspace & Sidebar Navigation](../03-phase-2-workspace-sidebar/PHASE_2_WORKSPACE_SIDEBAR_SPEC.md)
- [SQLite Official Docs — `CREATE TRIGGER` & `RAISE()`](https://sqlite.org/lang_createtrigger.html)
- [SQLite Official Docs — FTS5 Extension](https://www.sqlite.org/fts5.html)
- [Simon Willison — SQLite Tags Benchmark](https://simonwillison.net/2026/Mar/20/sqlite-tags-benchmark/)
- [MyGo Docs — `ui/markdown` & `OnLink`](https://github.com/egoist/mygo/blob/main/docs/ui/markdown.md)
- [MyGo Docs — `ui.TokenField`](https://github.com/egoist/mygo/blob/main/docs/ui/token-field.md)
- [MyGo Docs — `ui.DateInput`](https://github.com/egoist/mygo/blob/main/docs/ui/date-input.md)
- [MyGo Docs — `ui.Toast` & `c.ToastAction`](https://github.com/egoist/mygo/blob/main/docs/ui/toast.md)
