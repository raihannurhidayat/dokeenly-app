# Product Requirements Document (PRD): Dokeenly App (MVP)

| Atribut | Nilai |
| :--- | :--- |
| **Nama Produk** | Dokeenly App |
| **Versi Dokumen** | v1.1 (Tech Stack & Arsitektur Dikunci — Acuan Development MVP) |
| **Tanggal** | 28 Desember 2026 |
| **Status** | Ready for Fase 0 Spec & Scaffolding |
| **Referensi Produk** | TickTick (baseline UX & alur kerja) dengan kustomisasi personal |
| **Target Pengguna** | Single-user personal (pemilik proyek) |
| **Target Platform** | **Native Desktop** (Windows utama; macOS & Linux didukung oleh MyGo) |
| **Autentikasi (MVP)** | **Tidak ada** (single-user lokal; disiapkan agar extensible di v2) |
| **Tech Stack & Arsitektur** | **MyGo Native UI** (`github.com/egoist/mygo`, Pure Go, *no cgo*, Direct3D 11/Metal/OpenGL) + **SQLite lokal** (*zero-cgo*) + **`fracdex`** — pola **Package-by-Feature** |
| **Bahasa UI Default** | Bahasa Indonesia (dengan dukungan **Light / Dark mode**) |

---

## 1. Executive Summary (Ringkasan Eksekutif)

- **Problem Statement:** TickTick memiliki fitur produktivitas lengkap, tetapi menggunakan hierarki `Folder → List → Section → Task → Subtask` dengan **tag global** dan **tanpa workspace terisolasi**. Akibatnya, tugas dan tag dari domain yang berbeda (mis. *Kuliah*, *Bekerja*, *Pribadi*) mudah bercampur atau terduplikasi, serta fitur-fitur lanjutan di luar kebutuhan harian menambah kompleksitas antarmuka.
- **Proposed Solution:** Membangun **Dokeenly App**, aplikasi *task management* personal yang ringan dan terkustomisasi dengan fondasi **Workspace terisolasi**, navigasi **Sidebar berbasis List**, **dual view List ↔ Kanban** dengan kelompok kustom yang sinkron, **multi-tag per workspace** (filter `AND`/`OR`), serta **Pomodoro & Stopwatch** terintegrasi yang persisten lintas navigasi.
- **Success Criteria (KPI Utama MVP):**
  1. **Zero cross-workspace leak:** 0% kebocoran task maupun tag antar workspace pada seluruh query, filter, dan tampilan.
  2. **Performa interaksi:** perpindahan workspace/list, switch List ↔ Kanban, dan filter multi-tag tampil dalam **≤ 150 ms (p95)** untuk dataset hingga 2.000 task.
  3. **Efisiensi reorder Kanban/List:** drag-and-drop 1 kartu antar/dalam kelompok hanya menulis **1 baris** (`rank` + `section_id`) pada layer penyimpanan.
  4. **Akurasi Pomodoro:** selisih waktu timer **≤ 1 detik** setelah aplikasi di-*minimize*/latar belakang 15 menit, aplikasi di-*restart*, atau perangkat *sleep*.
  5. **Stabilitas penggunaan harian:** ≥ 99% aksi CRUD task/section/tag/sesi fokus berhasil tersimpan tanpa error runtime selama uji pakai 14 hari berturut-turut.

---

## 2. Latar Belakang, Masalah & Temuan Riset

### 2.1 Konteks Masalah
Pemilik membutuhkan satu aplikasi *task management* personal yang menggabungkan kenyamanan alur kerja TickTick (tampilan 3 kolom, Kanban berbasis *section*, multi-tag di sidebar, dan Pomodoro terhubung ke task), namun **didesain khusus untuk memisahkan konteks hidup** secara tegas tanpa distraksi fitur kolaborasi tim yang tidak diperlukan.

### 2.2 Ringkasan Riset Referensi (Exa & Context7)
1. **Keterbatasan isolasi di TickTick:** Berdasarkan [TickTick Help Center](https://help.ticktick.com/articles/7055782309420597248) dan ulasan independen [ProjectManagementCenter](https://www.projectmanagement.center/reviews/ticktick-review), TickTick tidak menyediakan *workspace* terisolasi; tag berlaku global dan kolaborasi hanya dilakukan per *shared list*.
2. **Trade-off isolasi workspace:** Dokumentasi [Hule Docs](https://docs.hule-do.com/recipes/personal-and-work-together) mencatat dua konsekuensi pemisahan workspace ketat—tag tidak dibagi dan pengguna berisiko melewatkan tenggat di workspace lain jika tidak ada tampilan gabungan harian. Pola [Yipadoo Docs](https://yipadoo.com/docs/get-started/find-your-way-around/) memitigasinya lewat *workspace switcher* ber-*badge* dan opsi tampilan gabungan *"All places"*. → **Keputusan Dokeenly:** isolasi ketat per workspace + *badge overdue* di switcher + satu view opsional **"Hari Ini (Semua Workspace)"**.
3. **List ↔ Kanban sebagai satu sumber data:** Di [TickTick Kanban View](https://help.ticktick.com/articles/7055782353376903168) dan [Group & Sort](https://help.ticktick.com/articles/7056594711640801280), Kanban bukan modul terpisah melainkan mode tampilan dari List yang sama berbasis *sections* (kelompok kustom).
4. **Fractional Indexing untuk reorder 1 baris:** Studi rekayasa dari [Figma](https://madebyevan.com/figma/realtime-editing-of-ordered-sequences/), [ElectricSQL/Linearlite](https://electric.ax/blog/2023/10/12/linerlite-local-first-with-react), dan [Rezee](https://rezee.app/blog/fractional-indexing-drag-reorder) membuktikan penyimpanan urutan sebagai string leksikografis (`rank`) memungkinkan perpindahan kartu hanya memperbarui **1 baris**. Di Go, ini diimplementasikan dengan pustaka resmi **`roci.dev/fracdex`** (repo: `github.com/rocicorp/fracdex`, pure Go, base62).
5. **Timer Pomodoro tahan *sleep* & *restart*:** Berdasarkan prinsip di [PomoGrove](https://pomogrove.app/blog/timer-that-survives-tab-throttling/), timer wajib menyimpan *wall-clock timestamp* (`endTime` absolut) secara sinkron—bukan mengandalkan hitungan tick. Karena Dokeenly berjalan sebagai aplikasi **native desktop (MyGo)**, masalah *tab throttling* browser tereliminasi; pemulihan state tetap dijamin saat app ditutup/di-*restart* atau perangkat *sleep*.
6. **Keunikan tag per workspace:** Pola `UNIQUE(workspace_id, normalized_name)` pada SQLite (berbasis normalisasi lowercase/trim, sejalan dengan panduan [Drizzle ORM SQLite](https://github.com/drizzle-team/drizzle-orm-docs/blob/main/src/content/docs/guides/unique-case-insensitive-email.mdx)) efektif mencegah duplikasi tag seperti `Urgent` vs `urgent` dalam satu workspace sekaligus mengizinkan nama sama di workspace berbeda.
7. **Tech Stack Native (MyGo):** Dokumentasi resmi [MyGo](https://mygo.run/) dan [`egoist/mygo`](https://github.com/egoist/mygo/) menyediakan antarmuka **Native UI (`package ui`)** berbasis *signals* yang digambar langsung di GPU tanpa webview (~7 MB binary, ~44 MB RAM, 0% CPU idle, pure Go *no cgo*), API desktop lengkap (`Dialog`, `Notification`, `audio`, `Tray`, `Theme`), `ui.NewTester` untuk pengujian tanpa window, serta plugin resmi [`plugins/sqlite`](https://mygo.run/docs/plugins/sqlite). Renderer Markdown bawaannya juga digambar di GPU (bukan DOM HTML), sehingga risiko XSS dari script HTML mentah tereliminasi.

---

## 3. Tujuan Produk, Target Pengguna & Non-Goals

### 3.1 Tujuan Produk
1. Memisahkan konteks pekerjaan (*Kuliah*, *Bekerja*, *Pribadi*, dll.) sehingga daftar tugas, List, dan Tag tidak bercampur atau duplikat.
2. Menyediakan alur navigasi cepat via Sidebar yang bersih (hanya Workspace, Smart Lists minimal, Lists, dan Tags—tanpa memenuhi sidebar dengan daftar task).
3. Memungkinkan pengguna melihat dan mengelola task dalam format **List** maupun **Kanban** dengan kelompok kustom yang sepenuhnya dapat diubah sesuai kebutuhan tiap List.
4. Menyediakan **Pomodoro & Stopwatch** yang selalu mudah diakses (baik bebas maupun tertaut ke task) tanpa mengganggu alur navigasi antar List/Workspace.

### 3.2 Target Pengguna (Persona)
- **Nama Persona:** *Owner / Power User Personal* (mahasiswa dan/atau pekerja yang menangani banyak konteks harian sekaligus).
- **Konteks Penggunaan:** Berpindah konteks antara tugas *Kuliah*, pekerjaan *Bekerja*, dan urusan pribadi dari **desktop pribadi** (Windows utama; macOS/Linux didukung), sering melakukan pencatatan cepat, pengelompokan visual (Kanban), filter lintas list dengan multi-tag, dan sesi fokus terukur (Pomodoro).
- **Kebutuhan Utama:** Bebas gangguan, zero setup login pada MVP, UI Bahasa Indonesia yang mendukung *Light/Dark mode*, dan struktur data yang rapi serta mudah di-backup.

### 3.3 Non-Goals (Eksplisit DI LUAR Cakupan MVP)
Agar timeline MVP tetap fokus dan terkendali, fitur berikut **tidak dibangun** di v1.0:
- Autentikasi multi-user, manajemen akun, RBAC, dan kolaborasi/shared list.
- Level **Folder** di dalam Workspace (hierarki MVP cukup `Workspace → List → Section → Task → Subtask`).
- Pemindahan task/list lintas workspace (ditunda; lihat Risiko & Roadmap).
- Auto-complete task saat kartu dipindahkan ke kolom Kanban tertentu (status selesai tetap checkbox manual).
- Calendar View, Timeline/Gantt View, Eisenhower Matrix, Habit Tracker, dan Countdown.
- Nested tags (2 level seperti TickTick).
- Recurring tasks kompleks dan *full NLP date parsing* berbasis AI.
- Cloud sync real-time multi-device dan aplikasi mobile native.

---

## 4. AI System Requirements

- **Status pada MVP:** **Tidak berlaku (N/A)** — MVP Dokeenly berfokus penuh pada core produktivitas deterministik (Workspace, Lists, Dual View List/Kanban, Tags, Pomodoro) tanpa ketergantungan API/model AI.
- **Kandidat v2:** NLP quick-add date/time parsing atau ringkasan produktivitas mingguan berbasis riwayat `focus_sessions`.

---

## 5. Arsitektur & Alur Sistem

> **Tech Stack Terkunci:** **MyGo Native UI** (`github.com/egoist/mygo`, Pure Go, *no cgo*), **SQLite lokal** (`github.com/egoist/mygo/plugins/sqlite`, *zero-cgo*), **`github.com/google/uuid`** (UUIDv7), dan **`roci.dev/fracdex`**, diorganisasi dengan pola **Package-by-Feature** di bawah `internal/`.

### 5.1 Diagram Arsitektur Utama

```mermaid
flowchart TD
    UI["MyGo Native UI — package ui GPU (Sidebar, Workspace Switcher, List/Kanban, Detail Pane, Mini Focus Bar)"]
    Timer["Focus Engine — internal/focus (Wall-Clock Timestamp + time.Ticker + Recovery)"]
    AuthGate["Auth Layer: Dilewati di MVP (Single-User Lokal)"]
    Features["Feature Packages (internal/workspace, list, board, task, tag, backup)"]
    Repo["Repository Interface (didefinisikan di paket consumer — siap owner_id v2)"]
    DB["SQLite Lokal — internal/sqlite (zero-cgo + embedded migrations/*.sql)"]
    Platform["OS Wrappers — internal/platform (mygo.Dialog, Notification, audio, Tray)"]

    UI --> Features
    UI --> Timer
    Features --> AuthGate
    AuthGate --> Repo
    Repo --> DB
    DB --> Repo
    Repo --> Features
    Features --> UI
    Timer --> Platform
    Timer --> UI
    Timer -.->|"Simpan snapshot sinkron saat start/pause/stop"| DB
```

### 5.2 Alur Interaksi Inti (Workspace → Filter Tag → Kanban Reorder → Pomodoro)

```mermaid
sequenceDiagram
    actor U as User
    participant UI as MyGo Native UI
    participant Svc as Feature Service (internal/*)
    participant DB as SQLite Lokal (internal/sqlite)
    participant T as Focus Engine (internal/focus)

    U->>UI: Pilih Workspace "Kuliah"
    UI->>Svc: Muat Lists, Tags, & Badge Workspace lain
    Svc->>DB: Query data terfilter workspace_id = "kuliah"
    DB-->>Svc: Data terisolasi
    Svc-->>UI: Update Signals -> Render Sidebar (Lists + Tags) & List aktif

    U->>UI: Pilih Multi-Tag ("#uts", "#prioritas") mode AND
    UI->>Svc: Query tasks (workspace_id + semua tag terpilih)
    Svc->>DB: Filter JOIN task_tags (HAVING count = 2)
    DB-->>Svc: Daftar task cocok
    Svc-->>UI: Render hasil lintas List di Tag View

    U->>UI: Switch ke Kanban & drag kartu ke kolom "Sedang Dikerjakan"
    UI->>UI: Optimistic move (simpan snapshot untuk rollback Esc/error)
    UI->>Svc: Hitung rank fractional baru (fracdex) & update section_id
    Svc->>DB: UPDATE 1 baris task (section_id, rank)
    DB-->>Svc: OK (atau rollback otomatis jika gagal)

    U->>UI: Klik "Mulai Pomodoro" pada task terpilih
    UI->>T: Set mode=pomodoro, endTime=time.Now()+25m, task_id
    T->>DB: Persist active timer state & catat mulai sesi
    Note over T: Saat app di-restart / sleep, sisa waktu dihitung ulang dari time.Now()
    T-->>UI: Update Mini Focus Bar & picu OS Notification + audio saat habis
    T->>DB: Simpan baris selesai ke focus_sessions (idempotent)
```

### 5.3 Keputusan Autentikasi pada Arsitektur
- **MVP:** Tanpa autentikasi. Seluruh panggilan dari view langsung masuk ke service paket fitur tanpa pemeriksaan sesi/JWT.
- **Kesiapan v2:** Akses data dibungkus di balik interface *Repository* pada masing-masing paket pemakai (*idiomatic Go*) dan diimplementasikan di layer SQLite. Seluruh entitas akar (`WORKSPACE`) siap menerima kolom `owner_id` jika autentikasi multi-device ditambahkan di kemudian hari.

### 5.4 Struktur Folder Resmi (**Package-by-Feature** / Vertical Slice)
Mengikuti pedoman resmi Go ([`go.dev/doc/modules/layout`](https://go.dev/doc/modules/layout)) dan template [`mygo init -template native`](https://github.com/egoist/mygo/blob/main/docs/cli.md):

```text
dokeenly-app/
├── main.go                    # Entrypoint tipis: init DB, wiring fitur, window, tray, App.Run()
├── main_test.go               # Smoke / integration test shell UI (ui.NewTester)
├── go.mod                     # Termasuk directive `tool` untuk `go tool mygo dev/build`
├── go.sum
├── mygo.json                  # Konfigurasi MyGo (nama, identifier, versi; tanpa Bun/TS)
│
├── resources/                 # Aset non-Go yang di-bundle otomatis oleh MyGo
│   ├── icon.png               # Ikon aplikasi 1024×1024 PNG
│   ├── tray.png               # Ikon System Tray (opsional)
│   └── sounds/                # Efek suara selesai Pomodoro (.wav)
│
├── docs/
│   ├── AGENTS.md
│   ├── PRD.md
│   └── spec/                  # Tracker README.md & subfolder bernomor NN-<slug>/
│
└── internal/                  # Privat (dienforce compiler Go; tanpa pkg/ atau cmd/)
    ├── workspace/             # Workspace CRUD, switcher, badge overdue (model, repo, service, view)
    ├── list/                  # List & Smart Lists (Inbox, Hari Ini, Selesai, Hari Ini global)
    ├── board/                 # Section kustom & Dual View List ↔ Kanban (fracdex + rollback)
    ├── task/                  # Task, Subtask, Detail Pane (Markdown/richtext), Trash & Undo
    ├── tag/                   # Tag terisolasi per workspace & filter multi-tag AND/OR
    ├── focus/                 # Pomodoro/Stopwatch wall-clock, Mini Focus Bar, focus_sessions
    ├── backup/                # Ekspor/Impor JSON & validasi versi skema
    │
    ├── sqlite/                # Infrastruktur bersama: open DB, pragmas, embedded migrations/*.sql
    ├── platform/              # Wrapper tipis OS API: Dialog, Notification, audio, Tray
    └── theme/                 # Token warna Light/Dark (c.SetThemes) & style UI bersama
```

**Aturan anti-*circular import*:** Interface selalu didefinisikan di paket **pemakai (*consumer*)**, bukan di paket penyedia, dan tidak membuat folder `pkg/`, `cmd/` (hingga ada > 1 binary), `src/`, maupun `utils/`.

---

## 6. Skema Data / ERD

> Tidak ada entitas `USER`, `SESSION`, atau `ACCOUNT` karena MVP berjalan **tanpa autentikasi (single-user lokal)**. Skema ini diimplementasikan di **SQLite lokal** melalui `internal/sqlite/migrations/*.sql` yang di-embed ke dalam binary Go (`//go:embed`).

```mermaid
erDiagram
    WORKSPACE ||--o{ LIST : "memiliki"
    WORKSPACE ||--o{ TAG : "mengisolasi"
    WORKSPACE ||--o{ TASK : "menaungi"
    WORKSPACE ||--o{ FOCUS_SESSION : "mencatat"
    LIST ||--o{ SECTION : "memiliki"
    LIST ||--o{ TASK : "berisi"
    SECTION ||--o{ TASK : "mengelompokkan (opsional)"
    TASK ||--o{ SUBTASK : "memiliki"
    TASK ||--o{ TASK_TAG : "memiliki"
    TAG ||--o{ TASK_TAG : "ditautkan_ke"
    TASK ||--o{ FOCUS_SESSION : "ditautkan_ke (opsional)"

    WORKSPACE {
        string id PK
        string name
        string icon
        string color
        boolean is_default
        string rank
        datetime archived_at
        datetime created_at
        datetime updated_at
    }

    LIST {
        string id PK
        string workspace_id FK
        string name
        string icon
        string color
        boolean is_inbox
        string default_view
        string rank
        datetime archived_at
        datetime created_at
        datetime updated_at
    }

    SECTION {
        string id PK
        string list_id FK
        string name
        string color
        string rank
        datetime created_at
        datetime updated_at
    }

    TASK {
        string id PK
        string workspace_id FK
        string list_id FK
        string section_id FK "nullable"
        string title
        text description_md
        string priority "none | low | medium | high"
        date due_date "nullable"
        string due_time "nullable HH:mm"
        boolean is_completed
        datetime completed_at "nullable"
        string rank
        datetime deleted_at "nullable (soft delete)"
        datetime created_at
        datetime updated_at
    }

    SUBTASK {
        string id PK
        string task_id FK
        string title
        boolean is_completed
        string rank
        datetime created_at
        datetime updated_at
    }

    TAG {
        string id PK
        string workspace_id FK
        string name
        string normalized_name "lowercase trimmed"
        string color
        string rank
        datetime created_at
        datetime updated_at
    }

    TASK_TAG {
        string task_id PK, FK
        string tag_id PK, FK
        datetime created_at
    }

    FOCUS_SESSION {
        string id PK
        string workspace_id FK
        string task_id FK "nullable"
        string mode "pomodoro | stopwatch"
        integer target_duration_sec "nullable"
        integer actual_duration_sec
        datetime started_at
        datetime ended_at "nullable"
        string status "running | paused | completed | cancelled"
        text note "nullable"
        datetime created_at
    }

    APP_SETTINGS {
        string key PK
        text value_json
        datetime updated_at
    }
```

### Invarian & Aturan Integritas Data Wajib
1. **Keunikan tag per workspace (case-insensitive):** `UNIQUE(workspace_id, normalized_name)`. Tag `"Urgent"` dan `"urgent"` tidak boleh ganda dalam satu workspace, tetapi diizinkan ada masing-masing satu di workspace *Kuliah* dan *Bekerja*.
2. **Isolasi relasi silang:** `task.workspace_id` wajib sama dengan `list.workspace_id`. Pada `TASK_TAG`, `task.workspace_id` wajib sama dengan `tag.workspace_id` (divalidasi di Domain Service / trigger DB).
3. **Inbox tunggal per workspace:** Setiap `WORKSPACE` otomatis memiliki tepat 1 `LIST` dengan `is_inbox = true` yang tidak dapat dihapus.
4. **Perilaku hapus `SECTION`:** Menghapus kelompok kustom memindahkan task di dalamnya menjadi `section_id = null` (*"Tanpa Kelompok"*), **bukan** menghapus task.
5. **Perilaku hapus `TAG`:** Menghapus tag menghapus relasi di `TASK_TAG`, **bukan** menghapus task terkait.
6. **Soft delete `TASK`:** Menghapus task mengisi `deleted_at` agar mendukung fitur *Undo* dan *Trash* sebelum hapus permanen.
7. **Urutan deterministik (`rank`):** Semua query pengurutan manual memakai `ORDER BY rank ASC, created_at ASC` (tie-breaker jika dua nilai `rank` kebetulan sama).
8. **Pengaturan global (`APP_SETTINGS`):** Menyimpan tema (`light`/`dark`/`system`), durasi default Pomodoro (mis. fokus 25 mnt, istirahat pendek 5 mnt, istirahat panjang 15 mnt tiap 4 siklus), preferensi suara/notifikasi, mode filter tag terakhir (`and`/`or`), dan `last_active_workspace_id`.

---

## 7. Fase Pengembangan & Requirement Fungsional / Non-Fungsional

### Fase 0 — Setup Project & Environment (P0)
> Belum ada fitur bisnis di fase ini. Prasyarat minor sebelum scaffold: **pilih driver SQLite final** (`mygo/plugins/sqlite` vs `modernc.org/sqlite`) dan **konfirmasi opsional `lobe-mygo`**.

- **Requirement Fungsional:**
  - `FR-0.1`: Mengonfirmasi detail final dependency (`mygo/plugins/sqlite` vs `modernc.org/sqlite`, serta `package ui` murni vs `github.com/lobehub/lobe-mygo`).
  - `FR-0.2`: Menginisiasi proyek dengan `mygo init -template native`, struktur folder **Package-by-Feature** (`internal/`), konfigurasi `mygo.json`, `go.mod` (tool directive `mygo`), dan aset ikon di `resources/`.
  - `FR-0.3`: Menyiapkan paket `internal/theme/` (tipografi, spacing, palet warna Light & Dark mode via `c.SetThemes`) dan shell layout 3-kolom kosong.
  - `FR-0.4`: Menyiapkan `internal/sqlite/` dengan pragma (`foreign_keys = ON`, busy timeout), runner migrasi skema ber-versi (`//go:embed migrations/*.sql`), dan seed data contoh opsional untuk pengembangan.
  - `FR-0.5`: Menyiapkan verifikasi dasar Go & MyGo (`go vet ./...`, `go test ./...`, `go tool mygo build`).
- **Requirement Non-Fungsional:**
  - `NFR-0.1`: Perintah `go vet ./...`, `go test ./...`, dan `go tool mygo build` berjalan bersih (`exit code 0`) tanpa *cgo* dan tanpa warning kritis.
  - `NFR-0.2`: Tidak ada secret/credential di-hardcode di repositori; file database lokal & artefak build terdaftar di `.gitignore`.

### Fase 1 — Autentikasi *(DILEWATI / Deferred pada MVP)*
- **Status:** **Skipped secara eksplisit** sesuai keputusan pemilik proyek (aplikasi bersifat *single-user* lokal untuk MVP).
- **Alasan:** Menghindari overhead kompleksitas login, session management, reset password, dan hosting auth pada fase awal agar pengembangan langsung terfokus pada alur produktivitas inti.
- **Requirement Non-Fungsional (Kesiapan v2):**
  - `NFR-1.1`: Semua operasi baca/tulis data melewati interface *Repository* (didefinisikan di paket fitur pemakai) sehingga penambahan lapisan autentikasi dan isolasi `owner_id` di v2 tidak mengharuskan penulisan ulang logika UI.

### Fase 2 — Fondasi Data, Workspace & Sidebar Navigation (P0)
- **Requirement Fungsional:**
  - `FR-2.1`: CRUD Workspace (buat, edit nama/ikon/warna, urutkan, arsipkan/hapus dengan konfirmasi berlapis; minimal 1 workspace aktif selalu ada).
  - `FR-2.2`: Pembuatan workspace baru otomatis membuat 1 List `Inbox` default (`is_inbox = true`) yang tidak bisa dihapus.
  - `FR-2.3`: **Workspace Switcher** di bagian atas Sidebar yang menampilkan nama workspace aktif, daftar workspace lain, serta **badge jumlah task overdue/jatuh tempo hari ini** pada masing-masing workspace.
  - `FR-2.4`: **Sidebar navigasi** menampilkan hanya: (a) Workspace Switcher, (b) Smart Lists minimal per workspace (`Inbox`, `Hari Ini`, `Selesai`) + 1 view global opsional **"Hari Ini (Semua Workspace)"**, (c) daftar **Lists** (bukan daftar task), dan (d) daftar **Tags** milik workspace aktif + tombol aksi menuju **Pomodoro / Fokus** & **Pengaturan**.
  - `FR-2.5`: CRUD List di dalam workspace aktif (buat, rename, ikon/warna, atur `default_view` List/Kanban, reorder, hapus dengan konfirmasi; task di dalam List tampil dengan indikator *counter* jumlah task aktif).
  - `FR-2.6`: Toggle tema **Light / Dark mode** dan Sidebar *collapsible* (persisten via `APP_SETTINGS`).
- **Requirement Non-Fungsional:**
  - `NFR-2.1`: Perpindahan workspace/list selesai dirender **≤ 150 ms (p95)** untuk 2.000 task lokal.
  - `NFR-2.2`: Kontras warna Light & Dark mode memenuhi standar **WCAG AA (≥ 4.5:1)** untuk teks utama dan sekunder.
  - `NFR-2.3`: Seluruh query pada Smart List/Lists/Tags terisolasi ketat oleh `workspace_id`, kecuali view eksplisit *"Hari Ini (Semua Workspace)"* yang menampilkan label asal workspace di setiap task.

### Fase 3 — Manajemen Task, Detail Pane & Multi-Tag (P0)
- **Requirement Fungsional:**
  - `FR-3.1`: CRUD Task cepat (*inline add* di List/Section maupun tombol *Quick Add*), mencakup atribut: `title`, `description_md` (Markdown ringan), `priority` (`none`/`low`/`medium`/`high`), `due_date`, `due_time` opsional, `is_completed` (checkbox manual), dan `list_id`.
  - `FR-3.2`: **Task Detail Pane** (layout 3 kolom di layar desktop, drawer/panel di layar sempit): edit seluruh atribut task, pratinjau/edit catatan Markdown, kelola Subtask/Checklist, kelola multi-tag, dan tombol **"Mulai Pomodoro"** langsung untuk task tersebut.
  - `FR-3.3`: CRUD Subtask/Checklist 1 level (tambah, toggle selesai, ubah judul, reorder, hapus) lengkap dengan indikator progres pada kartu task (mis. `2/5`).
  - `FR-3.4`: **Soft delete & Undo**: menandai selesai atau menghapus task memunculkan toast *Undo* (durasi 5 detik). Task terhapus masuk ke tampilan *Sampah (Trash)* untuk dipulihkan atau dihapus permanen.
  - `FR-3.5`: CRUD **Tag** terisolasi per workspace (buat dari sidebar atau *inline* `#tag` saat mengetik judul task, edit nama/warna, hapus tag tanpa menghapus task). Validasi menolak duplikasi nama *case-insensitive* dalam workspace yang sama.
  - `FR-3.6`: **Multi-tag per task** & **Tag View di Sidebar**: klik 1 atau lebih tag di sidebar membuka tampilan task lintas List dalam workspace aktif yang terfilter berdasarkan tag terpilih.
  - `FR-3.7`: **Filter multi-tag `AND` / `OR`**: default menggunakan logika **`AND`** (task memiliki *semua* tag terpilih) disertai *toggle* eksplisit ke **`OR`** (task memiliki *salah satu* tag terpilih), serta tombol *"Reset Filter"*.
  - `FR-3.8`: Pencarian task berdasarkan kata kunci (judul & deskripsi) di dalam workspace aktif (dengan opsi perluasan ke semua workspace).
- **Requirement Non-Fungsional:**
  - `NFR-3.1`: Catatan Markdown di Task Detail Pane dirender secara native GPU (`richtext.Editor` / komponen Markdown MyGo, bukan DOM HTML) sehingga bebas risiko XSS; skema tautan tetap divalidasi (`http`/`https`).
  - `NFR-3.2`: Filter multi-tag dan pencarian teks mengembalikan hasil dalam **≤ 150 ms (p95)** pada 2.000 task.
  - `NFR-3.3`: Validasi skema input wajib dijalankan sebelum penulisan data (judul task/tag tidak kosong, batas panjang karakter wajar).

### Fase 4 — Dual View List ↔ Kanban & Kelompok Kustom (P0)
- **Requirement Fungsional:**
  - `FR-4.1`: Toggle instan **List View ↔ Kanban View** pada setiap List (termasuk penyimpanan preferensi tampilan default per List).
  - `FR-4.2`: CRUD **Kelompok Kustom (`SECTION`)** spesifik per List (buat, rename, pilih warna aksen opsional, reorder urutan kolom/kelompok, hapus kelompok). List baru dapat langsung dipakai tanpa section (task masuk kelompok *"Tanpa Kelompok"*).
  - `FR-4.3`: Menghapus `SECTION` memindahkan semua task di dalamnya ke `section_id = null` (*"Tanpa Kelompok"*) dengan pesan konfirmasi yang jelas (menyebut jumlah task terdampak).
  - `FR-4.4`: **Drag-and-Drop** task: (a) reorder urutan task di dalam kelompok yang sama, (b) memindahkan task antar kelompok kustom (baik di Kanban maupun List View), dan (c) reorder urutan kelompok/kolom itu sendiri.
  - `FR-4.5`: Perilaku **completion terpisah dari kolom**: memindahkan kartu ke kolom mana pun (termasuk kolom bernama *"Done"* / *"Selesai"*) **tidak** otomatis mengubah `is_completed`; status selesai tetap dikendalikan oleh checkbox manual.
  - `FR-4.6`: Tambah task langsung di dalam kolom/kelompok tertentu melalui tombol `+ Tambah task` di tiap kelompok.
- **Requirement Non-Fungsional:**
  - `NFR-4.1`: Setiap operasi drag-and-drop 1 task hanya menulis **1 baris** (`section_id`, `rank`) memakai *fractional indexing*; jika operasi penyimpanan gagal atau drag dibatalkan (`Esc`), UI melakukan **rollback otomatis** ke snapshot sebelumnya.
  - `NFR-4.2`: Drag-and-drop mendukung **aksesibilitas keyboard** dasar dan feedback visual target drop yang jelas di Light & Dark mode.
  - `NFR-4.3`: Berpindah List ↔ Kanban tidak memicu kehilangan filter aktif (pencarian/tag) maupun posisi scroll kelompok secara merusak.

### Fase 5 — Pomodoro & Focus Engine (P0)
- **Requirement Fungsional:**
  - `FR-5.1`: Dua mode fokus: **Pomodoro** (countdown: default fokus 25 mnt, istirahat pendek 5 mnt, istirahat panjang 15 mnt setelah 4 siklus — seluruh durasi dapat dikustomisasi) dan **Stopwatch** (count-up tanpa batas).
  - `FR-5.2`: Sesi fokus dapat dimulai **bebas (tanpa task)** maupun **tertaut ke task tertentu** (dari halaman Fokus, menu aksi task, atau tombol di Task Detail Pane).
  - `FR-5.3`: Kontrol sesi lengkap: Mulai, Jeda (*Pause*), Lanjutkan (*Resume*), Lewati istirahat (*Skip*), Selesaikan lebih awal, Batalkan, dan +5 mnt waktu tambahan (*Extra Time*).
  - `FR-5.4`: **Mini Focus Bar persisten** yang tetap tampil dan aktif saat user berpindah antar List, View (List/Kanban), Tag View, atau Workspace.
  - `FR-5.5`: **Ketahanan *minimize*, *restart* & *sleep*:** state timer aktif menyimpan timestamp wall-clock (`endTime` untuk Pomodoro / `startedAt` + akumulasi jeda untuk Stopwatch) secara sinkron ke SQLite. Saat aplikasi dibuka ulang atau perangkat bangun dari *sleep*, timer melanjutkan sisa waktu akurat atau otomatis menyelesaikan sesi yang terlewat.
  - `FR-5.6`: **Focus Note** singkat untuk mencatat ide/catatan distraksi selama sesi berlangsung dan menyimpannya pada baris `FOCUS_SESSION`.
  - `FR-5.7`: **Riwayat `focus_sessions`** dasar (daftar sesi selesai/dibatalkan beserta tanggal, mode, durasi aktual, workspace, dan task tertaut jika ada).
  - `FR-5.8`: **Notifikasi OS, Audio & System Tray:** suara selesai (opsional mute) melalui `package audio` MyGo + notifikasi desktop native (`mygo.NewNotification` dengan `OnClick` fokus ke window utama) + *fallback* toast in-app jika notifikasi ditolak OS. Dukungan ikon System Tray (`mygo.NewTray`) bersifat opsional.
- **Requirement Non-Fungsional:**
  - `NFR-5.1`: Drift tampilan waktu **≤ 1 detik** dibandingkan jam sistem setelah aplikasi di-*minimize* 15 menit, perangkat *sleep*, atau aplikasi di-*restart*.
  - `NFR-5.2`: Jika aplikasi ditutup/crash tepat saat waktu habis, sesi dicatat tepat **1 kali** (idempotent) dan tidak menimbulkan duplikasi record di `focus_sessions`.

### Fase 6 — Polishing, Backup & Kesiapan Rilis MVP (P1)
- **Requirement Fungsional:**
  - `FR-6.1`: Shortcut keyboard produktivitas dasar (Quick Add task, fokus pencarian, toggle sidebar, tutup Detail Pane via `Esc`).
  - `FR-6.2`: *Empty states* informatif berbahasa Indonesia untuk Workspace baru, List kosong, hasil filter tag nihil, dan riwayat Fokus kosong.
  - `FR-6.3`: **Ekspor & Impor Backup JSON** seluruh data lokal (`encoding/json` + native file picker `mygo.Dialog.Open` / `mygo.Dialog.Save`) mencakup seluruh entitas beserta validasi versi skema sebelum impor.
  - `FR-6.4`: Layout jendela desktop adaptif: lebar `≥ 1024px` menampilkan 3 kolom penuh; lebar jendela sempit (`< 1024px`) mengubah Detail Pane menjadi overlay drawer.
- **Requirement Non-Fungsional:**
  - `NFR-6.1`: Aksesibilitas native lolos pengujian **Windows Narrator/NVDA** (label, peran elemen, urutan fokus keyboard) dan verifikasi pohon aksesibilitas melalui **`ui.NewTester`** pada view List, Kanban, dan Fokus.
  - `NFR-6.2`: Ekspor & impor ulang file backup JSON untuk 2.000 task mempertahankan 100% integritas relasi dan urutan `rank` (round-trip test lolos).

---

## 8. User Stories & Acceptance Criteria

### Fase 0 — Setup Project & Environment
- **US-0.1:** Sebagai developer/pemilik proyek, saya ingin fondasi repo dan environment terkonfigurasi rapi sesuai stack yang disepakati, agar pengembangan fitur bisnis dapat berjalan cepat dan konsisten.
  - **AC:**
    - Keputusan stack final (**MyGo Native UI + SQLite + `fracdex`**) dan struktur **Package-by-Feature** tertulis di `AGENTS.md` dan `PRD.md`.
    - Project dapat dijalankan dengan `go tool mygo dev` dan seluruh perintah `go vet ./...`, `go test ./...`, serta `go tool mygo build` lulus (`exit code 0`).
    - Token tema Light & Dark mode serta inisialisasi migrasi SQLite terverifikasi tanpa error.

### Fase 1 — Autentikasi *(Dilewati di MVP)*
- **US-1.1:** Sebagai pengguna tunggal lokal, saya ingin langsung masuk ke ruang kerja Dokeenly tanpa layar login, agar pencatatan tugas terasa instan.
  - **AC:**
    - Membuka aplikasi langsung menampilkan workspace aktif terakhir (atau workspace default pada pembukaan pertama) dalam ≤ 1 detik tanpa prompt autentikasi.
    - Tidak ada tabel/endpoint auth di MVP, dan seluruh akses data tetap terpusat di *Repository/Storage Adapter*.

### Fase 2 — Workspace & Sidebar Navigation
- **US-2.1:** Sebagai pengguna, saya ingin membuat workspace terpisah (mis. *Kuliah* dan *Bekerja*) dan berpindah antar keduanya dari sidebar, agar tugas dan konteks tidak bercampur.
  - **AC:**
    - Saat workspace *Kuliah* dibuat, List `Inbox` default otomatis tersedia.
    - Berpindah dari *Kuliah* ke *Bekerja* memperbarui daftar Lists dan Tags di sidebar dalam ≤ 150 ms; 0 task/tag *Kuliah* muncul di *Bekerja*.
    - Workspace switcher menampilkan badge jumlah task *overdue*/jatuh tempo hari ini untuk workspace yang sedang tidak aktif.
- **US-2.2:** Sebagai pengguna, saya ingin mengakses view opsional *"Hari Ini (Semua Workspace)"*, agar tidak ada tenggat penting yang terlewat di workspace lain.
  - **AC:**
    - View tersebut menampilkan semua task aktif dengan `due_date <= hari ini` dari seluruh workspace, masing-masing diberi label/warna asal workspace.
- **US-2.3:** Sebagai pengguna, saya ingin mengelola List di sidebar (tanpa menampilkan task individual di sidebar), agar navigasi tetap ringkas dan terfokus.
  - **AC:**
    - Sidebar menampilkan nama List + *counter* task aktif, bukan daftar judul task.
    - User dapat membuat, mengubah nama/warna/ikon, mengurutkan, dan menghapus List (kecuali `Inbox`).

### Fase 3 — Manajemen Task, Detail Pane & Multi-Tag
- **US-3.1:** Sebagai pengguna, saya ingin menambahkan dan mengedit detail task lengkap (catatan Markdown, subtask, prioritas, tenggat waktu, multi-tag) melalui panel detail, agar seluruh konteks tugas tersimpan rapi.
  - **AC:**
    - Klik task membuka Detail Pane di kolom ke-3 (jendela lebar) tanpa berpindah halaman.
    - Perubahan judul, deskripsi Markdown, prioritas, tanggal, dan checklist tersimpan persisten setelah aplikasi di-*restart*.
    - Teks Markdown yang berisi tag HTML/script mentah dirender sebagai teks biasa (tanpa eksekusi kode).
- **US-3.2:** Sebagai pengguna, saya ingin memberi beberapa tag pada satu task dan memfilternya dari sidebar dengan mode `AND`/`OR`, agar saya bisa mengelompokkan task lintas List tanpa mencampur tag antar workspace.
  - **AC:**
    - Membuat tag `"Urgent"` lalu mencoba membuat `"urgent"` di workspace yang sama ditolak dengan pesan validasi yang jelas; membuat `"urgent"` di workspace lain **diizinkan**.
    - Mengetik `#nama_tag` saat tambah task menawarkan tag eksisting di workspace aktif atau membuat tag baru.
    - Memilih 2 tag di sidebar dalam mode `AND` (default) hanya menampilkan task yang memiliki **keduanya**; mengubah toggle ke `OR` menampilkan task yang memiliki **minimal salah satunya**.
    - Menghapus tag dari sidebar menghilangkan tag dari task terkait tanpa menghapus task tersebut.
- **US-3.3:** Sebagai pengguna, saya ingin melihat toast *Undo* saat menyelesaikan atau menghapus task, agar kesalahan klik dapat dibatalkan dengan aman.
  - **AC:**
    - Toast *Undo* muncul selama 5 detik; klik *Undo* mengembalikan task ke status dan `section_id` semula.
    - Task terhapus dapat ditemukan dan dipulihkan dari *Sampah (Trash)*.

### Fase 4 — Dual View List ↔ Kanban & Kelompok Kustom
- **US-4.1:** Sebagai pengguna, saya ingin membuat kelompok kustom (mis. *"Belum Mulai"*, *"Dikerjakan"*, *"Review"*) di sebuah List dan beralih antara List View dan Kanban View tanpa kehilangan struktur, agar saya bisa memilih cara kerja visual sesuai jenis tugas.
  - **AC:**
    - Kelompok kustom yang dibuat di List View langsung muncul sebagai kolom di Kanban View dengan nama, warna, dan urutan yang sama (dan sebaliknya).
    - List A dan List B dapat memiliki susunan kelompok kustom yang sepenuhnya berbeda.
- **US-4.2:** Sebagai pengguna, saya ingin menggeser (*drag-and-drop*) kartu task antar/dalam kelompok serta menggeser urutan kelompok itu sendiri, agar prioritas dan progres mudah diatur ulang.
  - **AC:**
    - Hasil drag-and-drop bertahan setelah aplikasi di-*restart* dan hanya memperbarui 1 baris data task di SQLite untuk perpindahan kartu.
    - Menekan `Esc` atau terjadi kegagalan simpan mengembalikan posisi kartu ke keadaan semula (rollback).
    - Memindahkan kartu ke kolom bernama *"Selesai"* **tidak** mencentang `is_completed` secara otomatis.
    - Menghapus sebuah kelompok kustom menampilkan jumlah task di dalamnya dan memindahkannya ke *"Tanpa Kelompok"* (`section_id = null`) alih-alih menghapusnya.

### Fase 5 — Pomodoro & Focus Engine
- **US-5.1:** Sebagai pengguna, saya ingin menjalankan timer Pomodoro (atau Stopwatch) baik bebas maupun tertaut ke sebuah task, dan tetap melihatnya saat berpindah List/Workspace, agar fokus saya tidak terputus.
  - **AC:**
    - User dapat memulai Pomodoro tanpa memilih task maupun dari tombol *"Mulai Pomodoro"* di task tertentu.
    - Mini Focus Bar tetap menampilkan hitung mundur/maju akurat saat user berpindah List, switch List ↔ Kanban, dan berganti Workspace.
    - Setelah aplikasi di-*minimize* 15 menit, perangkat *sleep*, atau aplikasi di-*restart*, selisih waktu terhadap jam dinding sistem ≤ 1 detik.
    - Saat sesi selesai, tercatat tepat 1 entri baru di `focus_sessions` lengkap dengan durasi aktual, mode, `workspace_id`, `task_id` (jika ada), dan `note` (jika diisi).
    - Notifikasi desktop native (`mygo.NewNotification`) & suara (`package audio`) muncul saat waktu habis; jika notifikasi OS ditolak/gagal, notifikasi tetap tampil sebagai toast in-app tanpa crash.

### Fase 6 — Polishing, Backup & Kesiapan Rilis MVP
- **US-6.1:** Sebagai pengguna lokal tanpa cloud sync, saya ingin mengekspor dan mengimpor backup data JSON, agar seluruh task dan riwayat fokus saya aman.
  - **AC:**
    - File JSON hasil ekspor memuat seluruh entitas aplikasi beserta nomor versi skema.
    - Mengimpor file JSON valid memulihkan 100% data dan relasi; file rusak/tidak valid ditolak tanpa menimpa data yang sudah ada.
    - Audit aksesibilitas native pada view utama (List, Kanban, Fokus) lolos cek **Windows Narrator/NVDA** dan test `ui.NewTester`.

---

## 9. Metrik Keberhasilan (KPI)

| Kategori | Indikator (KPI) | Target MVP | Cara Pengukuran |
| :--- | :--- | :--- | :--- |
| **Integritas Data** | Kebocoran task/tag lintas workspace | **0 kasus (0%)** | Uji otomatis isolasi query & E2E multi-workspace |
| **Integritas Data** | Duplikasi tag *case-insensitive* per workspace | **0 kasus (0%)** | Constraint DB + unit test validasi tag |
| **Performa** | Waktu muat perpindahan Workspace / List / Filter / Switch View | **≤ 150 ms (p95)** (2.000 task) | Benchmark Go + `ui.NewTester` (`Stats`) |
| **Efisiensi Storage** | Jumlah baris ditulis saat reorder 1 kartu di Kanban/List | **1 baris** | Inspeksi query SQLite pada integration test |
| **Reliabilitas Timer** | Akurasi drift timer setelah *minimize* 15 mnt / *restart* / *sleep* | **≤ 1 detik** | Simulasi clock / test manual & otomatis |
| **Reliabilitas Timer** | Duplikasi record `focus_sessions` saat app tutup tepat di 00:00 | **0 duplikasi** | Integration test idempotency boot recovery |
| **Aksesibilitas** | Kepatuhan screen reader & navigasi keyboard (List, Kanban, Fokus) | **Lolos cek** | Windows Narrator/NVDA + test `ui.NewTester` |
| **Produk / Adopsi Pribadi** | Retensi pemakaian harian selama masa evaluasi awal | **≥ 10 dari 14 hari** aktif | Log aktivitas `tasks` & `focus_sessions` |
| **Produk / Fokus** | Persentase sesi Pomodoro yang berhasil tersimpan utuh | **≥ 99%** | Rasio sesi tanpa error terhadap total sesi dimulai |

---

## 10. Risiko, Asumsi & Ketergantungan

### 10.1 Risiko Utama & Mitigasi

| Risiko | Dampak | Mitigasi |
| :--- | :--- | :--- |
| **Framework MyGo masih sangat baru** (dibuat September 2026) — potensi *breaking changes* API antar rilis | Sedang–Tinggi | Pin versi module di `go.mod`, bungkus akses OS API di `internal/platform/` & DB di `internal/sqlite/`, serta lakukan PoC kecil (Kanban 2 kolom + DnD `fracdex` + SQLite di Windows) di awal Fase 0. |
| **Kehilangan data lokal (single-user tanpa cloud sync)** | Tinggi | Sediakan ekspor/impor backup JSON sejak Fase 6 + konfirmasi hapus permanen + *soft delete* (`Trash`). |
| **Blind spot tenggat antar workspace** akibat isolasi ketat | Sedang | Mitigasi dengan *badge overdue* di switcher + view opsional *"Hari Ini (Semua Workspace)"*. |
| **Gangguan *sleep*/crash saat timer aktif atau notifikasi OS dibisukan** | Sedang | Gunakan arsitektur *wall-clock timestamp* (`endTime`), sinkronisasi SQLite pada tiap transisi state, serta suara (`audio`) dan toast in-app sebagai fallback wajib. |
| **Kompleksitas *fractional indexing*** (string `rank` memanjang atau bertabrakan setelah ratusan reorder di celah sama) | Rendah–Sedang | Gunakan pustaka teruji `github.com/rocicorp/fracdex` (base62) + `created_at` tie-breaker + fungsi *rebalance* opsional per section jika panjang string > 32 karakter. |
| **Overlap fitur dengan TickTick** memicu *scope creep* | Sedang | Disiplin pada daftar *Non-Goals* bagian 3.3; tolak fitur v2 (Calendar, Habit, Eisenhower, dll.) hingga seluruh Fase 0–6 MVP stabil. |

### 10.2 Asumsi yang Digunakan
1. Penggunaan MVP berfokus pada **1 pengguna (single-user)** di **desktop pribadi** (Windows utama; macOS/Linux didukung MyGo).
2. Zona waktu mengikuti jam sistem lokal perangkat pengguna (`time.Now()` dan tanggal lokal untuk *Hari Ini* / *Overdue*).
3. Setiap List baru dimulai dalam *List View* secara default (dapat diubah ke *Kanban View* per List).
4. Subtask pada MVP dibatasi **1 level** (checklist di dalam task), bukan pohon tak terbatas.

### 10.3 Keputusan Final Scaffolding Fase 0
1. **Driver SQLite final:** **`github.com/egoist/mygo/plugins/sqlite`** (bawaan MyGo, *zero-cgo*, dibungkus di `internal/sqlite/`).
2. **UI Kit:** murni **`package ui`** bawaan MyGo (`github.com/lobehub/lobe-mygo` ditolak untuk MVP karena masih menarget MyGo `v0.10.0` dan belum mendukung string bawaan Bahasa Indonesia).

---

## 11. Timeline, Prioritas & Roadmap

> Estimasi durasi bersifat indikatif untuk pengembangan solo/paruh waktu dan mengikuti urutan dependensi Fase 0 → Fase 6.

| Fase | Prioritas | Estimasi Indikatif | Output Utama |
| :--- | :--- | :--- | :--- |
| **Fase 0 — Setup Project & Environment** | P0 | 2–3 hari | `mygo init -template native`, struktur Package-by-Feature, Light/Dark theme, migrasi SQLite & PoC DnD |
| **Fase 1 — Autentikasi** | *Skipped* | 0 hari | Dilewati eksplisit untuk MVP (*single-user* lokal) |
| **Fase 2 — Workspace & Sidebar Navigation** | P0 | 4–6 hari | Workspace switcher + badge, Smart Lists minimal, CRUD List, Tema |
| **Fase 3 — Task, Detail Pane & Multi-Tag** | P0 | 6–9 hari | CRUD Task/Subtask, Markdown, Tag terisolasi, filter `AND`/`OR`, Search, Undo/Trash |
| **Fase 4 — Dual View List ↔ Kanban** | P0 | 5–7 hari | Kelompok kustom `SECTION`, drag-and-drop 1-row `rank`, rollback |
| **Fase 5 — Pomodoro & Focus Engine** | P0 | 4–6 hari | Pomodoro/Stopwatch timestamp-based, Mini Focus Bar, `focus_sessions`, Notifikasi |
| **Fase 6 — Polishing, Backup & Rilis MVP** | P1 | 3–5 hari | Shortcuts, empty states, Backup/Restore JSON, audit A11y & uji E2E |
| **Total Estimasi MVP (v1.0)** | — | **~3,5–5 minggu** | Aplikasi MVP siap pakai harian |

### Roadmap Pasca-MVP
- **v1.1 (Penyempurnaan Harian):** Statistik fokus mingguan/bulanan dari `focus_sessions`, *quick capture* `#tag` & tanggal sederhana, *Smart Grouping* (by Prioritas/Tanggal/Tag), dan notifikasi desktop lokal untuk `due_time`.
- **v2.0 (Ekspansi & Multi-Device):** Autentikasi opsional + cloud sync antar perangkat, **Folder** di dalam Workspace, Calendar View & Timeline View, Eisenhower Matrix, Habit Tracker, Countdown, serta Nested Tags 2 level.

---

## 12. Referensi & Sumber Riset
- [How to Manage Numerous Tasks — TickTick Help Center](https://help.ticktick.com/articles/7055782309420597248)
- [Kanban View: Categorize and Manage Tasks — TickTick Help Center](https://help.ticktick.com/articles/7055782353376903168)
- [Manage Tasks with Group & Sort — TickTick Help Center](https://help.ticktick.com/articles/7056594711640801280)
- [Manage Tasks with Tags — TickTick Help Center](https://help.ticktick.com/articles/7055782255804809216)
- [How to Start Focus? — TickTick Help Center](https://help.ticktick.com/articles/7055782010496745472)
- [TickTick Review: Free vs Premium and Shared Lists — ProjectManagementCenter](https://www.projectmanagement.center/reviews/ticktick-review)
- [Keep personal and work tasks together — Hule Docs](https://docs.hule-do.com/recipes/personal-and-work-together)
- [Find your way around — Yipadoo Docs](https://yipadoo.com/docs/get-started/find-your-way-around/)
- [Realtime Editing of Ordered Sequences — Made by Evan (Figma)](https://madebyevan.com/figma/realtime-editing-of-ordered-sequences/)
- [Linearlite: Local-first App with ElectricSQL — Electric Blog](https://electric.ax/blog/2023/10/12/linerlite-local-first-with-react)
- [Drag a card, write one row — Rezee](https://rezee.app/blog/fractional-indexing-drag-reorder)
- [Building a Web Timer That Survives Tab Throttling and Refreshes — PomoGrove](https://pomogrove.app/blog/timer-that-survives-tab-throttling/)
- [Notification API: Reminders That Survive a Tab Switch — iKit Blog](https://ikit.app/blog/notification-api-tab-switch-reminders)
- [SQLite Unique Case-Insensitive Index Guide — Drizzle ORM Docs](https://github.com/drizzle-team/drizzle-orm-docs/blob/main/src/content/docs/guides/unique-case-insensitive-email.mdx)
- [Multiple Sortable Lists Guide — @dnd-kit Docs](https://dndkit.com/react/guides/multiple-sortable-lists/)
- [MyGo — Desktop apps in Go, with native UI or a web frontend](https://mygo.run/)
- [egoist/mygo — GitHub Repository](https://github.com/egoist/mygo/)
- [Native UI · MyGo Docs](https://mygo.run/docs/ui)
- [SQLite Plugin · MyGo Docs](https://mygo.run/docs/plugins/sqlite)
- [The mygo CLI · MyGo Docs](https://github.com/egoist/mygo/blob/main/docs/cli.md)
- [Lobe MyGo — UI Kit for MyGo Native UI](https://github.com/lobehub/lobe-mygo)
- [rocicorp/fracdex — Go Fractional Indexing](https://github.com/rocicorp/fracdex/blob/main/fracdex.go)
- [Organizing a Go module — Go Official Documentation](https://go.dev/doc/modules/layout)
- [How to organize a Go project without over-engineering it — Roger Bosch](https://oshy.tech/en/blog/go-project-structure/)
