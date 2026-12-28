// Package sqlite mengelola koneksi SQLite lokal (zero-cgo via mygo/plugins/sqlite)
// beserta runner migrasi skema ber-versi yang di-embed ke dalam binary.
package sqlite

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	mygosqlite "github.com/egoist/mygo/plugins/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Type aliases agar paket fitur tidak perlu mengimpor driver MyGo secara langsung.
type (
	Result    = mygosqlite.Result
	Rows      = mygosqlite.Rows
	Statement = mygosqlite.Statement
	Tx        = mygosqlite.Tx
	Error     = mygosqlite.Error
)

// DefaultBusyTimeout adalah waktu tunggu default saat database sedang dikunci koneksi lain.
const DefaultBusyTimeout = 5 * time.Second

// DB membungkus koneksi SQLite lokal aplikasi.
type DB struct {
	conn *mygosqlite.DB
}

// OpenAndMigrate membuka file database SQLite (atau ":memory:"), menerapkan pragma wajib,
// lalu menjalankan seluruh migrasi SQL ber-versi yang belum diterapkan.
func OpenAndMigrate(ctx context.Context, path string) (*DB, error) {
	if path == "" {
		return nil, fmt.Errorf("sqlite: path database tidak boleh kosong")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("sqlite: gagal membuat direktori database: %w", err)
		}
	}

	conn, err := mygosqlite.Open(ctx, path, mygosqlite.OpenOptions{
		BusyTimeout: DefaultBusyTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal membuka database %q: %w", path, err)
	}

	db := &DB{conn: conn}
	if err := db.applyPragmas(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := db.migrate(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return db, nil
}

func (d *DB) applyPragmas(ctx context.Context) error {
	pragmas := []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
	}
	for _, stmt := range pragmas {
		if _, err := d.conn.Execute(ctx, stmt); err != nil {
			return fmt.Errorf("sqlite: gagal menjalankan %q: %w", stmt, err)
		}
	}
	return nil
}

func (d *DB) migrate(ctx context.Context) error {
	const createTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`
	if _, err := d.conn.Execute(ctx, createTable); err != nil {
		return fmt.Errorf("sqlite: gagal menyiapkan tabel schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("sqlite: gagal membaca direktori migrasi: %w", err)
	}

	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)

	for _, name := range files {
		version := strings.TrimSuffix(name, ".sql")
		raw, err := fs.ReadFile(migrationsFS, "migrations/"+name)
		if err != nil {
			return fmt.Errorf("sqlite: gagal membaca migrasi %s: %w", name, err)
		}
		statements := splitSQLStatements(string(raw))
		if len(statements) == 0 {
			continue
		}

		err = d.conn.TransactionFunc(ctx, func(tx *Tx) error {
			rows, err := tx.Query("SELECT 1 FROM schema_migrations WHERE version = ? LIMIT 1", version)
			if err != nil {
				return fmt.Errorf("cek versi %s: %w", version, err)
			}
			if len(rows.Values) > 0 {
				return nil
			}
			for _, stmt := range statements {
				if _, err := tx.Execute(stmt); err != nil {
					return fmt.Errorf("eksekusi migrasi %s gagal: %w", version, err)
				}
			}
			now := time.Now().UTC().Format(time.RFC3339)
			if _, err := tx.Execute(
				"INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)",
				version, now,
			); err != nil {
				return fmt.Errorf("catat versi %s gagal: %w", version, err)
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("sqlite: %w", err)
		}
	}
	return nil
}

// Close menutup koneksi database.
func (d *DB) Close() error {
	if d == nil || d.conn == nil {
		return nil
	}
	return d.conn.Close()
}

// Execute menjalankan 1 statement SQL berparameter.
func (d *DB) Execute(ctx context.Context, sql string, args ...any) (Result, error) {
	return d.conn.Execute(ctx, sql, args...)
}

// Query menjalankan 1 query SELECT/PRAGMA/RETURNING berparameter.
func (d *DB) Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	return d.conn.Query(ctx, sql, args...)
}

// Transaction menjalankan sekumpulan statement dalam satu transaksi atomik.
func (d *DB) Transaction(ctx context.Context, statements []Statement) ([]Result, error) {
	return d.conn.Transaction(ctx, statements)
}

// TransactionFunc menjalankan fungsi Go dalam satu transaksi BEGIN IMMEDIATE.
func (d *DB) TransactionFunc(ctx context.Context, fn func(tx *Tx) error) error {
	return d.conn.TransactionFunc(ctx, fn)
}

// splitSQLStatements memisahkan script SQL menjadi pernyataan tunggal karena
// mygo/plugins/sqlite menolak multi-statement dalam satu pemanggilan Execute.
// Mendukung blok CREATE TRIGGER ... BEGIN ... END; tanpa memecah ';' di dalam body trigger.
func splitSQLStatements(src string) []string {
	var (
		stmts       []string
		buf         strings.Builder
		word        strings.Builder
		inQuote     bool
		inLine      bool
		inBlock     bool
		blockDepth  int
		inTrigger   bool
		sawBeginEnd bool
	)

	checkKeyword := func() {
		if word.Len() == 0 {
			return
		}
		kw := strings.ToUpper(word.String())
		word.Reset()
		switch kw {
		case "TRIGGER":
			upperBuf := strings.ToUpper(strings.TrimSpace(buf.String()))
			if strings.HasPrefix(upperBuf, "CREATE") && blockDepth == 0 {
				inTrigger = true
			}
		case "BEGIN":
			if inTrigger {
				blockDepth++
			}
		case "CASE":
			if inTrigger && blockDepth > 0 {
				blockDepth++
			}
		case "END":
			if inTrigger && blockDepth > 0 {
				blockDepth--
				if blockDepth == 0 {
					sawBeginEnd = true
				}
			}
		}
	}

	flush := func() {
		checkKeyword()
		s := strings.TrimSpace(buf.String())
		buf.Reset()
		blockDepth = 0
		inTrigger = false
		sawBeginEnd = false
		if s != "" {
			stmts = append(stmts, s)
		}
	}

	isIdentChar := func(b byte) bool {
		return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
	}

	for i := 0; i < len(src); i++ {
		ch := src[i]
		var next byte
		if i+1 < len(src) {
			next = src[i+1]
		}

		if inLine {
			if ch == '\n' {
				inLine = false
				buf.WriteByte(ch)
			}
			continue
		}
		if inBlock {
			if ch == '*' && next == '/' {
				inBlock = false
				i++
			}
			continue
		}
		if inQuote {
			buf.WriteByte(ch)
			if ch == '\'' {
				if next == '\'' {
					buf.WriteByte(next)
					i++
				} else {
					inQuote = false
				}
			}
			continue
		}

		if ch == '-' && next == '-' {
			checkKeyword()
			inLine = true
			i++
			continue
		}
		if ch == '/' && next == '*' {
			checkKeyword()
			inBlock = true
			i++
			continue
		}
		if ch == '\'' {
			checkKeyword()
			inQuote = true
			buf.WriteByte(ch)
			continue
		}
		if isIdentChar(ch) {
			word.WriteByte(ch)
			buf.WriteByte(ch)
			continue
		}
		checkKeyword()
		if ch == ';' {
			if inTrigger && !sawBeginEnd {
				buf.WriteByte(ch)
				continue
			}
			flush()
			continue
		}
		buf.WriteByte(ch)
	}
	flush()
	return stmts
}
