package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const dbFileName = "cliphub.db"

// DB wraps the SQLite database connection and associated data directory.
type DB struct {
	sql     *sql.DB
	dataDir string
	dbPath  string
}

// Open initializes or opens the ClipHub SQLite database under dataDir,
// configures SQLite pragmas, and runs pending schema migrations.
func Open(dataDir string) (*DB, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("storage: dataDir must not be empty")
	}
	absDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("storage: resolve dataDir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create dataDir: %w", err)
	}
	return openInternal(absDir, filepath.Join(absDir, dbFileName))
}

// OpenInMemory opens an in-memory SQLite database (useful for tests)
// backed by tempDir for blob storage.
func OpenInMemory(tempDir string) (*DB, error) {
	if strings.TrimSpace(tempDir) == "" {
		return nil, errors.New("storage: tempDir must not be empty")
	}
	absDir, err := filepath.Abs(tempDir)
	if err != nil {
		return nil, fmt.Errorf("storage: resolve tempDir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create tempDir: %w", err)
	}
	return openInternal(absDir, ":memory:")
}

func openInternal(dataDir, dbPath string) (*DB, error) {
	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("storage: open sqlite: %w", err)
	}

	// SQLite handles concurrent access cleanly when serialized through a single
	// connection inside the desktop process, preventing SQLITE_BUSY across goroutines
	// and ensuring connection-scoped PRAGMAs stay active.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("storage: apply %q: %w", p, err)
		}
	}

	db := &DB{
		sql:     sqlDB,
		dataDir: dataDir,
		dbPath:  dbPath,
	}

	if err := db.Migrate(context.Background()); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}

	return db, nil
}

// SQL returns the underlying *sql.DB handle.
func (db *DB) SQL() *sql.DB {
	return db.sql
}

// DataDir returns the root directory containing the database and blobs.
func (db *DB) DataDir() string {
	return db.dataDir
}

// DBPath returns the path to the SQLite database file (or ":memory:").
func (db *DB) DBPath() string {
	return db.dbPath
}

// Close closes the underlying SQLite connection.
func (db *DB) Close() error {
	if db == nil || db.sql == nil {
		return nil
	}
	return db.sql.Close()
}
