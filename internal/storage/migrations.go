package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type migration struct {
	version int
	name    string
	up      func(ctx context.Context, tx *sql.Tx) error
}

var migrations = []migration{
	{
		version: 1,
		name:    "initial_schema",
		up:      migrateV1,
	},
	{
		version: 2,
		name:    "remove_clipboard_tags_and_note",
		up:      migrateV2,
	},
}

// Migrate applies any unapplied schema migrations in order.
func (db *DB) Migrate(ctx context.Context) error {
	if _, err := db.sql.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at TEXT NOT NULL
		);
	`); err != nil {
		return fmt.Errorf("storage: create schema_migrations: %w", err)
	}

	applied := make(map[int]bool)
	rows, err := db.sql.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("storage: query schema_migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return fmt.Errorf("storage: scan migration version: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("storage: iterate migration versions: %w", err)
	}
	_ = rows.Close()

	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		tx, err := db.sql.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("storage: begin migration %d (%s): %w", m.version, m.name, err)
		}
		if err := m.up(ctx, tx); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("storage: apply migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
			m.version,
			m.name,
			time.Now().UTC().Format(time.RFC3339Nano),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("storage: record migration %d (%s): %w", m.version, m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("storage: commit migration %d (%s): %w", m.version, m.name, err)
		}
	}

	return nil
}

// SchemaVersion returns the highest applied migration version.
func (db *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v sql.NullInt64
	if err := db.sql.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("storage: query schema version: %w", err)
	}
	if !v.Valid {
		return 0, nil
	}
	return int(v.Int64), nil
}

func migrateV1(ctx context.Context, tx *sql.Tx) error {
	stmts := []string{
		`CREATE TABLE clipboard_items (
			id              TEXT PRIMARY KEY,
			content_type    TEXT NOT NULL,
			content_kind    TEXT NOT NULL,
			text_content    TEXT NOT NULL DEFAULT '',
			html_content    TEXT NOT NULL DEFAULT '',
			rtf_content     TEXT NOT NULL DEFAULT '',
			image_path      TEXT NOT NULL DEFAULT '',
			thumbnail_path  TEXT NOT NULL DEFAULT '',
			image_width     INTEGER NOT NULL DEFAULT 0,
			image_height    INTEGER NOT NULL DEFAULT 0,
			image_format    TEXT NOT NULL DEFAULT '',
			files_json      TEXT NOT NULL DEFAULT '[]',
			preview         TEXT NOT NULL DEFAULT '',
			content_hash    TEXT NOT NULL DEFAULT '',
			byte_size       INTEGER NOT NULL DEFAULT 0,
			char_count      INTEGER NOT NULL DEFAULT 0,
			line_count      INTEGER NOT NULL DEFAULT 0,
			source_app      TEXT NOT NULL DEFAULT '',
			source_app_name TEXT NOT NULL DEFAULT '',
			source_title    TEXT NOT NULL DEFAULT '',
			pinned          INTEGER NOT NULL DEFAULT 0,
			favorite        INTEGER NOT NULL DEFAULT 0,
			tags_json       TEXT NOT NULL DEFAULT '[]',
			note            TEXT NOT NULL DEFAULT '',
			use_count       INTEGER NOT NULL DEFAULT 0,
			last_used_at    TEXT,
			created_at      TEXT NOT NULL,
			updated_at      TEXT NOT NULL,
			expires_at      TEXT
		);`,
		`CREATE INDEX idx_clipboard_items_created_at ON clipboard_items(created_at DESC);`,
		`CREATE INDEX idx_clipboard_items_updated_at ON clipboard_items(updated_at DESC);`,
		`CREATE INDEX idx_clipboard_items_content_hash ON clipboard_items(content_hash);`,
		`CREATE INDEX idx_clipboard_items_content_type ON clipboard_items(content_type);`,
		`CREATE INDEX idx_clipboard_items_pinned ON clipboard_items(pinned);`,
		`CREATE INDEX idx_clipboard_items_favorite ON clipboard_items(favorite);`,
		`CREATE INDEX idx_clipboard_items_source_app ON clipboard_items(source_app);`,

		`CREATE VIRTUAL TABLE clipboard_fts USING fts5(
			preview,
			text_content,
			note,
			tags_json,
			source_app_name,
			content='clipboard_items',
			content_rowid='rowid',
			tokenize='unicode61'
		);`,
		`CREATE TRIGGER clipboard_items_ai AFTER INSERT ON clipboard_items BEGIN
			INSERT INTO clipboard_fts(rowid, preview, text_content, note, tags_json, source_app_name)
			VALUES (new.rowid, new.preview, new.text_content, new.note, new.tags_json, new.source_app_name);
		END;`,
		`CREATE TRIGGER clipboard_items_ad AFTER DELETE ON clipboard_items BEGIN
			INSERT INTO clipboard_fts(clipboard_fts, rowid, preview, text_content, note, tags_json, source_app_name)
			VALUES ('delete', old.rowid, old.preview, old.text_content, old.note, old.tags_json, old.source_app_name);
		END;`,
		`CREATE TRIGGER clipboard_items_au AFTER UPDATE ON clipboard_items BEGIN
			INSERT INTO clipboard_fts(clipboard_fts, rowid, preview, text_content, note, tags_json, source_app_name)
			VALUES ('delete', old.rowid, old.preview, old.text_content, old.note, old.tags_json, old.source_app_name);
			INSERT INTO clipboard_fts(rowid, preview, text_content, note, tags_json, source_app_name)
			VALUES (new.rowid, new.preview, new.text_content, new.note, new.tags_json, new.source_app_name);
		END;`,

		`CREATE TABLE command_folders (
			id         TEXT PRIMARY KEY,
			parent_id  TEXT REFERENCES command_folders(id) ON DELETE SET NULL,
			name       TEXT NOT NULL,
			icon       TEXT NOT NULL DEFAULT '',
			color      TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX idx_command_folders_parent_sort ON command_folders(parent_id, sort_order, name);`,

		`CREATE TABLE commands (
			id                  TEXT PRIMARY KEY,
			folder_id           TEXT REFERENCES command_folders(id) ON DELETE SET NULL,
			name                TEXT NOT NULL,
			description         TEXT NOT NULL DEFAULT '',
			icon                TEXT NOT NULL DEFAULT '',
			kind                TEXT NOT NULL,
			content             TEXT NOT NULL DEFAULT '',
			script_lang         TEXT NOT NULL DEFAULT '',
			runtime_mode        TEXT NOT NULL DEFAULT '',
			action_kind         TEXT NOT NULL DEFAULT '',
			action_target       TEXT NOT NULL DEFAULT '',
			action_method       TEXT NOT NULL DEFAULT '',
			action_headers_json TEXT NOT NULL DEFAULT '{}',
			action_body         TEXT NOT NULL DEFAULT '',
			working_dir         TEXT NOT NULL DEFAULT '',
			timeout_seconds     INTEGER NOT NULL DEFAULT 0,
			fields_json         TEXT NOT NULL DEFAULT '[]',
			triggers_json       TEXT NOT NULL DEFAULT '[]',
			output_mode         TEXT NOT NULL DEFAULT '',
			tags_json           TEXT NOT NULL DEFAULT '[]',
			enabled             INTEGER NOT NULL DEFAULT 1,
			pinned              INTEGER NOT NULL DEFAULT 0,
			sort_order          INTEGER NOT NULL DEFAULT 0,
			use_count           INTEGER NOT NULL DEFAULT 0,
			last_used_at        TEXT,
			created_at          TEXT NOT NULL,
			updated_at          TEXT NOT NULL
		);`,
		`CREATE INDEX idx_commands_folder_sort ON commands(folder_id, pinned DESC, sort_order, name);`,
		`CREATE INDEX idx_commands_kind ON commands(kind);`,
		`CREATE INDEX idx_commands_enabled ON commands(enabled);`,

		`CREATE TABLE execution_logs (
			id             TEXT PRIMARY KEY,
			command_id     TEXT NOT NULL,
			command_name   TEXT NOT NULL,
			trigger_type   TEXT NOT NULL,
			status         TEXT NOT NULL,
			input_preview  TEXT NOT NULL DEFAULT '',
			output_preview TEXT NOT NULL DEFAULT '',
			error          TEXT NOT NULL DEFAULT '',
			exit_code      INTEGER NOT NULL DEFAULT 0,
			duration_ms    INTEGER NOT NULL DEFAULT 0,
			created_at     TEXT NOT NULL
		);`,
		`CREATE INDEX idx_execution_logs_created_at ON execution_logs(created_at DESC);`,
		`CREATE INDEX idx_execution_logs_command_id ON execution_logs(command_id);`,

		`CREATE TABLE app_settings (
			id            INTEGER PRIMARY KEY CHECK (id = 1),
			settings_json TEXT NOT NULL,
			updated_at    TEXT NOT NULL
		);`,
	}

	for _, stmt := range stmts {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("exec %q: %w", truncateSQL(stmt, 80), err)
		}
	}
	return nil
}

func migrateV2(ctx context.Context, tx *sql.Tx) error {
	stmts := []string{
		`DROP TRIGGER IF EXISTS clipboard_items_ai;`,
		`DROP TRIGGER IF EXISTS clipboard_items_ad;`,
		`DROP TRIGGER IF EXISTS clipboard_items_au;`,
		`DROP TABLE IF EXISTS clipboard_fts;`,
		`ALTER TABLE clipboard_items DROP COLUMN tags_json;`,
		`ALTER TABLE clipboard_items DROP COLUMN note;`,
		`CREATE VIRTUAL TABLE clipboard_fts USING fts5(
			preview,
			text_content,
			source_app_name,
			content='clipboard_items',
			content_rowid='rowid',
			tokenize='unicode61'
		);`,
		`CREATE TRIGGER clipboard_items_ai AFTER INSERT ON clipboard_items BEGIN
			INSERT INTO clipboard_fts(rowid, preview, text_content, source_app_name)
			VALUES (new.rowid, new.preview, new.text_content, new.source_app_name);
		END;`,
		`CREATE TRIGGER clipboard_items_ad AFTER DELETE ON clipboard_items BEGIN
			INSERT INTO clipboard_fts(clipboard_fts, rowid, preview, text_content, source_app_name)
			VALUES ('delete', old.rowid, old.preview, old.text_content, old.source_app_name);
		END;`,
		`CREATE TRIGGER clipboard_items_au AFTER UPDATE ON clipboard_items BEGIN
			INSERT INTO clipboard_fts(clipboard_fts, rowid, preview, text_content, source_app_name)
			VALUES ('delete', old.rowid, old.preview, old.text_content, old.source_app_name);
			INSERT INTO clipboard_fts(rowid, preview, text_content, source_app_name)
			VALUES (new.rowid, new.preview, new.text_content, new.source_app_name);
		END;`,
		`INSERT INTO clipboard_fts(clipboard_fts) VALUES('rebuild');`,
	}

	for _, stmt := range stmts {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("exec %q: %w", truncateSQL(stmt, 80), err)
		}
	}
	return nil
}

func truncateSQL(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
