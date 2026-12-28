---
title: Fase 1 — Autentikasi (Dilewati / Deferred di MVP & Kesiapan Seam v2)
version: 1.0
date_created: 2026-12-28
last_updated: 2026-12-28
owner: Dokeenly App Owner
phase: 1
order: 2
status: done
tags: [architecture, auth-deferred, repository-pattern, readiness, phase-1]
---

# PHASE_1_AUTH_DEFERRED_SPEC.md

> **Urutan Tracking:** `02` (`docs/spec/02-phase-1-auth-deferred/`)
> **Status Fase pada PRD:** **Skipped / Deferred secara eksplisit di MVP** (hanya memuat kontrak arsitektur `NFR-1.1` & `US-1.1` untuk kesiapan v2)
> **Sumber Acuan:** [docs/PRD.md](../../PRD.md) (v1.1 — Bagian 5.3, Fase 1 baris 335–339, `US-1.1` baris 417–421, Timeline baris 532) & [docs/AGENTS.md](../../AGENTS.md)

---

# 1. Konteks & Visi Produk

- **Tentang Aplikasi**: **Dokeenly App** adalah aplikasi *task management* personal bergaya **TickTick** berbasis **Native Desktop** (MyGo Native UI, pure Go, *zero-cgo*) untuk penggunaan tunggal lokal (*single-user*).
- **Keputusan Fase 1 (ADR Ringkas)**:
  - **Keputusan:** Autentikasi **tidak dibangun** pada MVP v1.0 (0 tabel `users`/`sessions`/`accounts`, 0 layar login, 0 middleware JWT/session, **0 package/dependency eksternal baru**).
  - **Alasan:** Menghindari overhead kompleksitas registrasi, login, reset password, penyimpanan sesi, dan hosting autentikasi pada fase awal sehingga pengerjaan langsung berfokus pada alur produktivitas inti (Workspace, List/Kanban, Tag, Pomodoro).
  - **Kompromi & Mitigasi Kesiapan v2:** Seluruh akses data wajib melalui interface *Repository* yang didefinisikan di paket fitur pemakai (*consumer-side interfaces*) dan menerima `context.Context` sejak awal, sehingga jika autentikasi multi-user / `owner_id` ditambahkan di v2, logika UI tidak perlu ditulis ulang.
- **Tujuan & Sasaran (Fase 1)**:
  1. Mendokumentasikan kontrak arsitektur **`NFR-1.1`** (Repository seam di paket pemakai + parameter `context.Context` konsisten).
  2. Mendokumentasikan dan memverifikasi **`US-1.1`** (boot langsung ke ruang kerja dalam **≤ 1 detik** tanpa layar/prompt login).
  3. Menyediakan cetak biru migrasi SQLite untuk penambahan `owner_id` pada v2 (termasuk batasan resmi `ALTER TABLE ADD COLUMN` di SQLite) **tanpa** mencemari skema MVP.
- **Target Pengguna (User Personas)**:
  - **Owner / Single-User Lokal**: Satu-satunya aktor pada MVP v1.0; langsung mengakses workspace lokal tanpa autentikasi.
  - **Developer / Agent Eksekutor**: Mengikuti kontrak *guardrails* di spec ini saat membangun Fase 2–6 agar kode tetap *extensible* ke v2.

### Definisi & Istilah Penting
- **Consumer-Side Interface**: Pola idiomatik Go di mana *interface* didefinisikan oleh paket yang **memakai** dependency (bukan paket implementasi/provider), dengan ukuran minimal (*minimal viable interface*).
- **Repository Seam**: Batas arsitektural antara domain service/UI fitur dan implementasi penyimpanan (`internal/sqlite`), yang menjadi titik sisip alami untuk filter `owner_id` atau verifikasi sesi di v2.
- **Principal Context (v2)**: Nilai identitas pengguna/pemilik yang nantinya dapat dibawa melalui `context.Context` pada v2 tanpa mengubah signature method Repository.
- **Deferred (Ditunda)**: Sengaja tidak diimplementasikan pada MVP v1.0 sesuai Non-Goals PRD bagian 3.3, namun tetap dicatat sebagai fase bernomor urut agar pelacakan spec tetap runtun.

---

# 2. Matriks Otorisasi & Hak Akses Fitur (RBAC)

Pada MVP v1.0 **tidak ada multi-role maupun RBAC** karena tidak ada layar login atau tabel akun. Tabel berikut memetakan kondisi MVP saat ini dan ruang perluasan (*extension point*) di v2:

| Modul / Fitur | Deskripsi Singkat | Aktor yang Berhak Mengakses | Hak Akses (CRUD / Read Only / Specific Scope) | Route / Endpoint Scope |
|---|---|---|---|---|
| **Auth / Login / Session / Account** | Registrasi, login, logout, reset password, RBAC | *Tidak ada di MVP (Skipped)* | **N/A — Tidak diimplementasikan** | Tidak ada route/window login |
| **Seluruh Modul Workspace, List, Section, Task, Subtask, Tag, Focus, Backup** | Akses penuh ke data lokal di perangkat pemilik | Owner (Single-User Lokal) | Full CRUD (tanpa pemeriksaan sesi/JWT) | In-process Go Service → Repository Interface → SQLite lokal (`mygo.PathUserData`) |
| **Perluasan v2 (`owner_id` & Principal)** | Filter kepemilikan data per user saat cloud sync / multi-account diaktifkan | Owner / Authenticated User *(v2 Roadmap)* | Scoped by `owner_id` via `context.Context` *(ditunda)* | Seam `internal/<feature>` Repository + `main.go` wiring |

---

# 3. Audit Package & Dependency (Fase 1)

| Kategori | Daftar Package | Status | Alasan |
|---|---|---|---|
| **Package Eksternal Baru (`go get`)** | *(Tidak ada — 0 dependency)* | **Tidak Diperlukan** | Autentikasi dilewati di MVP; tidak perlu bcrypt/argon2/JWT/OAuth SDK |
| **Built-in MyGo yang Dirujuk** | `github.com/egoist/mygo` (`App.WhenReady`, `NewWindow`, `App.Path(mygo.PathUserData)`) | Sudah terpasang (Fase 0) | Memastikan boot langsung ke window utama tanpa layar auth & lokasi DB lokal |
| **Standard Library Go** | `context`, `time`, `testing` | Built-in Go | Kontrak `context.Context` di seluruh Repository/Service & benchmark startup `US-1.1` |

> **Larangan Eksplisit di MVP:** Jangan memasang library auth (`golang.org/x/crypto/bcrypt`, JWT, OAuth, dsb.) selama status Fase 1 masih *Skipped/Deferred*.

---

# 4. Breakdown Pekerjaan Teknis (Epic & Task)

> **Catatan eksekusi:** Tidak ada UI form login maupun tabel SQL baru yang dibangun. Tugas di bawah berupa **kontrak arsitektur, pola kode, dan test penjaga (*guardrail tests*)** yang diterapkan saat/setelah Fase 0 selesai dan wajib dipatuhi pada Fase 2–6.

### MOD-01 — Kebijakan No-Auth Baseline & Zero Auth Schema
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai pengguna tunggal lokal, saya ingin langsung masuk ke ruang kerja Dokeenly tanpa layar login maupun setup akun, agar pencatatan tugas terasa instan.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Pastikan tidak ada tabel `users`, `sessions`, `accounts`, `roles`, atau kolom `owner_id` / `password_hash` di migrasi MVP (`internal/sqlite/migrations/0001_initial_schema.sql`).
    - Pastikan tidak ada package auth/session/middleware JWT di `internal/` maupun `go.mod`.
  - [x] **Frontend & UI**:
    - Pastikan `main.go` di dalam `mygo.App.WhenReady(...)` langsung membuka window utama Dokeenly (menggunakan `StateKey: "main"` dan `Content: ui.View(...)`), tanpa gerbang/modal/screen login.
- **Acceptance Criteria**:
  - **AC-001**: Given database baru maupun lama dibuka, When query `SELECT name FROM sqlite_master WHERE type='table'` dijalankan, Then tidak terdapat tabel `users`, `sessions`, `accounts`, atau `roles`.
  - **AC-002**: Given aplikasi dijalankan dari awal (cold start), When `mygo.App.WhenReady` selesai dieksekusi, Then window utama langsung tampil tanpa prompt kredensial dalam **≤ 1 detik** (`US-1.1`).

### MOD-02 — Kontrak Consumer-Side Repository Seam (`NFR-1.1`)
- **Aktor Terkait**: Developer / Agent Eksekutor (berlaku untuk Fase 2–6)
- **User Story**:
  > Sebagai developer, saya ingin seluruh paket fitur (`workspace`, `list`, `board`, `task`, `tag`, `focus`, `backup`) mengakses penyimpanan melalui interface *Repository* kecil di paket pemakai dengan parameter `context.Context`, sehingga penambahan autentikasi dan isolasi `owner_id` di v2 tidak mengharuskan penulisan ulang logika UI.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Tetapkan konvensi wajib untuk seluruh paket fitur `internal/<feature>/` (mulai Fase 2):
      1. **Consumer defines the interface**: `type Repository interface { ... }` didefinisikan di paket fitur (bukan di `internal/sqlite/`), mengikuti *Go Wiki CodeReviewComments* & *Google Go Style Guide*.
      2. **Concrete return from provider**: `internal/sqlite` hanya mengembalikan tipe *concrete* struct (mis. `*sqlite.DB` atau adapter `*sqlite.WorkspaceStore`), bukan interface.
      3. **`context.Context` selalu menjadi parameter pertama** pada seluruh method *Repository* dan *Service* (untuk pembatalan query **dan** jalur sisip *principal/owner* di v2).
      4. **Single composition root**: *wiring* antara concrete store SQLite dan feature service dilakukan **hanya** di `main.go`.
      5. **No direct SQLite import in views**: file view/UI di paket fitur **dilarang** mengimpor `internal/sqlite` maupun `github.com/egoist/mygo/plugins/sqlite`.
    - *(Opsional — bukan kewajiban MVP)* Jangan membuat interface kosong/dummy sebelum fitur pemakai (Fase 2) ditulis, sesuai pedoman Go: *"Do not define interfaces before they are used."*
  - [x] **Frontend & UI**:
    - Seluruh handler UI hanya memanggil method **Service** pada paket fitur (atau state controller di view), bukan SQL atau repository secara langsung.
- **Acceptance Criteria**:
  - **AC-003**: Given sebuah paket fitur Fase 2–6 selesai ditulis, When dilakukan pemeriksaan impor, Then tidak ada file view (`*_view.go` / komponen UI) yang mengimpor `internal/sqlite` atau `github.com/egoist/mygo/plugins/sqlite`.
  - **AC-004**: Given setiap method pada `Repository` di paket fitur diperiksa, Then parameter pertamanya adalah `ctx context.Context` dan mengembalikan tipe domain + `error`.
  - **AC-005**: Given ingin menambahkan wrapper otorisasi / filter `owner_id` di v2, Then implementasi baru dapat disisipkan di `main.go` (wrapping repository atau store baru) tanpa mengubah kode UI view.

### MOD-03 — Cetak Biru Migrasi `owner_id` (Referensi v2 — Tidak Dieksekusi di MVP)
- **Aktor Terkait**: Developer (Arsitektur v2)
- **User Story**:
  > Sebagai pemilik proyek, saya ingin jalur migrasi skema dari single-user ke multi-user (`owner_id`) terdokumentasi sejak awal, sehingga jika cloud sync/auth diaktifkan di v2 tidak terjadi kerusakan data lokal.
- **Daftar Pekerjaan**:
  - [x] Dokumentasikan kontrak evolusi skema (tidak membuat file SQL migrasi v2 sekarang):
    - Entitas akar yang akan menerima kolom `owner_id` terlebih dahulu adalah **`workspaces`** (karena `lists`, `tags`, `tasks`, dan `focus_sessions` sudah terikat via `workspace_id`).
    - Pada SQLite, **`ALTER TABLE workspaces ADD COLUMN owner_id TEXT NOT NULL DEFAULT 'local'`** aman dan instan tanpa menulis ulang B-tree lama selama memakai *constant default* non-NULL (bukan `CURRENT_TIMESTAMP`, bukan ekspresi dalam kurung, bukan `UNIQUE`/`PRIMARY KEY`).
    - Jika v2 membutuhkan `FOREIGN KEY REFERENCES users(id)` atau constraint `UNIQUE` baru yang melibatkan `owner_id`, gunakan **prosedur 12 langkah recreate table** resmi dari dokumentasi SQLite (nonaktifkan `foreign_keys`, buat tabel baru, salin data, rename, bangun ulang index/trigger, jalankan `PRAGMA foreign_key_check`, aktifkan lagi `foreign_keys`).
    - Pastikan data lokal eksisting dimigrasikan ke akun pertama pemilik (`owner_id = 'local'` → ID akun terverifikasi) tanpa kehilangan `rank` maupun riwayat `focus_sessions`.
- **Acceptance Criteria**:
  - **AC-006**: Blueprint migrasi `owner_id` tersedia dan mematuhi batasan resmi `ALTER TABLE` SQLite; tidak ada kolom `owner_id` prematur di skema MVP v1.0.

### MOD-04 — Guardrail Verification Tests (`US-1.1` & Anti-Auth Regression)
- **Aktor Terkait**: Owner / Developer
- **User Story**:
  > Sebagai developer, saya ingin tes otomatis memastikan tidak ada regresi layar login maupun tabel auth tersembunyi serta waktu render awal tetap instan, sehingga keputusan MVP tetap terjaga.
- **Daftar Pekerjaan**:
  - [x] **Backend & Database**:
    - Di test suite `internal/sqlite/` (dibangun saat eksekusi Spec `01` atau diverifikasi di Fase 2), tambahkan asersi bahwa tabel `users`, `sessions`, `accounts`, `roles` tidak ada di `sqlite_master`.
  - [x] **Frontend & UI**:
    - Di `main_test.go` (menggunakan `ui.NewTester`), tambahkan asersi:
      - View awal tidak menampilkan teks/form login (`"Login"`, `"Masuk"`, `"Password"`, `"Kata Sandi"`).
      - Durasi inisialisasi view awal + buka DB lokal di temp dir jauh di bawah ambang **≤ 1 detik** (target praktis: < 200 ms).
- **Acceptance Criteria**:
  - **AC-007**: Given unit/UI test guardrail dijalankan via `go test ./...`, Then seluruh asersi `US-1.1` (no auth tables, no login screen, boot ≤ 1 detik) lulus.

---

# 5. Kontrak Pola Arsitektur (Contoh Referensi Go)

Contoh pola **`NFR-1.1`** yang akan dipakai mulai **Fase 2 (`internal/workspace`)** — tidak perlu dibuat sebelum paket fitur tersebut dieksekusi:

```go
// internal/workspace/service.go (consumer mendefinisikan interface minimal)
package workspace

import "context"

type Workspace struct {
    ID        string
    Name      string
    IsDefault bool
    Rank      string
}

type Repository interface {
    ListActive(ctx context.Context) ([]Workspace, error)
    Create(ctx context.Context, w Workspace) error
}

type Service struct {
    repo Repository
}

func NewService(repo Repository) *Service {
    return &Service{repo: repo}
}

func (s *Service) ListActive(ctx context.Context) ([]Workspace, error) {
    return s.repo.ListActive(ctx)
}
```

```go
// Contoh ekstensi v2 (ilustrasi — TIDAK dibuat di MVP):
// Di main.go cukup menyuntikkan principal via context & implementasi Repository
// yang memfilter WHERE owner_id = ?. UI view & Service tidak perlu ditulis ulang.
```

---

# 6. Dependency, Urutan Pengerjaan & Risiko

- **Urutan Eksekusi**:
  1. Spec `01` ([PHASE_0_SETUP_AND_DEPENDENCIES_SPEC.md](../01-phase-0-setup-and-dependencies/PHASE_0_SETUP_AND_DEPENDENCIES_SPEC.md)) sebagai prasyarat fondasi (`internal/sqlite/`, `internal/theme/`, dan shell `main.go`) — saat ini sudah berstatus `Done`.
  2. Verifikasi **MOD-01** & **MOD-04** (cek skema SQLite tanpa tabel auth + cek boot shell tanpa login ≤ 1 detik).
  3. Terapkan kontrak **MOD-02** secara disiplin pada setiap spec fitur berikutnya (`03` Fase 2 → `07` Fase 6).
- **Blokir & Dependensi**:
  - Tidak ada fitur MVP yang terblokir oleh autentikasi.
  - Tidak ada dependency eksternal baru (`0 go get`).
- **Potensi Risiko Teknis & Mitigasi**:
  1. **Risiko *shortcut* akses DB langsung dari UI:** Developer tergoda memanggil `sqlite.DB` dari handler view demi cepat. **Mitigasi:** Review impor saat setiap fase; larang impor `internal/sqlite` di file view.
  2. **Risiko *over-abstraction* interface prematur:** Membuat interface raksasa atau interface di paket provider sebelum digunakan. **Mitigasi:** Ikuti pedoman resmi Go — definisikan interface kecil hanya di paket consumer saat paket fitur benar-benar diimplementasikan.
  3. **Risiko batasan `ALTER TABLE` SQLite saat v2:** Menambahkan `owner_id TEXT NOT NULL` tanpa default atau langsung dengan `REFERENCES users(id)` akan ditolak oleh SQLite. **Mitigasi:** Gunakan konstanta `DEFAULT 'local'` atau prosedur 12 langkah recreate table (lihat MOD-03).
  4. **Risiko keamanan file lokal (tanpa login):** Karena tidak ada enkripsi/login di MVP, siapa pun yang memiliki akses akun OS ke direktori `mygo.PathUserData` dapat membaca file `.db`. **Mitigasi:** Batasi penyimpanan di direktori user OS (`mygo.App.Path(mygo.PathUserData)`) dan pastikan `.gitignore` mengabaikan `*.db`.

---

# 7. Strategi Verifikasi & Definition of Done (DoD)

Spec `02` ditandai `Done` apabila:
1. Tidak ada tabel/dependency/layar autentikasi pada codebase MVP (diverifikasi oleh `go.mod` & query `sqlite_master` di test).
2. Shell utama (`main.go`) langsung terbuka tanpa prompt login dalam ≤ 1 detik (diverifikasi di `main_test.go` / uji lokal).
3. Kontrak `NFR-1.1` (consumer-side `Repository` + `context.Context` pertama) terdokumentasi dan siap diterapkan pada spec Fase 2 berikutnya.
4. Perintah berikut lulus (`exit code 0`):
   ```powershell
   go vet ./...
   go tool mygo vet .
   $env:CGO_ENABLED="0"; go test -v ./...
   ```

---

# 8. Referensi
- [PRD Dokeenly App v1.1](../../PRD.md) (Bagian 5.3, Fase 1, `US-1.1`, Timeline)
- [AGENTS.md](../../AGENTS.md)
- [Go Wiki: Code Review Comments — Interfaces](https://go.dev/wiki/CodeReviewComments)
- [Google Go Style Guide — Best Practices: Interfaces](https://google.github.io/styleguide/go/best-practices.html)
- [SQLite Official Docs — ALTER TABLE](https://sqlite.org/lang_altertable.html)
- [MyGo Docs — App Lifecycle & PathUserData](https://github.com/egoist/mygo/blob/main/docs/app.md)
- [MyGo Docs — Windows (`WhenReady` & `NewWindow`)](https://github.com/egoist/mygo/blob/main/docs/windows.md)
