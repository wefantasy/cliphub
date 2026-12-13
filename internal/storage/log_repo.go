package storage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/wefantasy/cliphub/internal/domain"
)

// LogRepo provides persistence and pruning for command ExecutionLog records.
type LogRepo struct {
	db *DB
}

// NewLogRepo constructs a LogRepo backed by db.
func NewLogRepo(db *DB) *LogRepo {
	return &LogRepo{db: db}
}

// AppendLog inserts a new ExecutionLog entry.
func (r *LogRepo) AppendLog(ctx context.Context, entry domain.ExecutionLog) (domain.ExecutionLog, error) {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	} else {
		entry.CreatedAt = entry.CreatedAt.UTC()
	}

	_, err := r.db.sql.ExecContext(ctx, `
		INSERT INTO execution_logs (
			id, command_id, command_name, trigger_type, status,
			input_preview, output_preview, error, exit_code, duration_ms, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		entry.ID,
		entry.CommandID,
		entry.CommandName,
		string(entry.TriggerType),
		string(entry.Status),
		entry.InputPreview,
		entry.OutputPreview,
		entry.Error,
		entry.ExitCode,
		entry.DurationMs,
		formatTime(entry.CreatedAt),
	)
	if err != nil {
		return domain.ExecutionLog{}, fmt.Errorf("storage: insert execution log: %w", err)
	}
	return entry, nil
}

// ListLogs returns execution logs ordered newest first.
// If commandID is non-empty, only logs for that command are returned.
func (r *LogRepo) ListLogs(ctx context.Context, commandID string, limit int, offset int) ([]domain.ExecutionLog, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	query := `
		SELECT id, command_id, command_name, trigger_type, status,
			input_preview, output_preview, error, exit_code, duration_ms, created_at
		FROM execution_logs
	`
	var args []any
	if strings.TrimSpace(commandID) != "" {
		query += `WHERE command_id = ? `
		args = append(args, commandID)
	}
	query += `ORDER BY created_at DESC, rowid DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := r.db.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("storage: list execution logs: %w", err)
	}
	defer rows.Close()

	var logs []domain.ExecutionLog
	for rows.Next() {
		var entry domain.ExecutionLog
		var triggerType, status, createdAt string
		if err := rows.Scan(
			&entry.ID,
			&entry.CommandID,
			&entry.CommandName,
			&triggerType,
			&status,
			&entry.InputPreview,
			&entry.OutputPreview,
			&entry.Error,
			&entry.ExitCode,
			&entry.DurationMs,
			&createdAt,
		); err != nil {
			return nil, fmt.Errorf("storage: scan execution log: %w", err)
		}
		entry.TriggerType = domain.TriggerType(triggerType)
		entry.Status = domain.ExecutionStatus(status)
		t, err := parseTime(createdAt)
		if err != nil {
			return nil, fmt.Errorf("storage: parse log created_at: %w", err)
		}
		entry.CreatedAt = t
		logs = append(logs, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: iterate execution logs: %w", err)
	}
	if logs == nil {
		logs = []domain.ExecutionLog{}
	}
	return logs, nil
}

// ClearLogs removes all execution logs.
func (r *LogRepo) ClearLogs(ctx context.Context) error {
	if _, err := r.db.sql.ExecContext(ctx, `DELETE FROM execution_logs`); err != nil {
		return fmt.Errorf("storage: clear execution logs: %w", err)
	}
	return nil
}

// PruneLogs deletes execution logs older than maxAgeDays and trims oldest logs beyond maxLogs.
func (r *LogRepo) PruneLogs(ctx context.Context, maxLogs int, maxAgeDays int) (int64, error) {
	var deleted int64
	if maxAgeDays > 0 {
		cutoff := time.Now().UTC().AddDate(0, 0, -maxAgeDays)
		res, err := r.db.sql.ExecContext(ctx, `DELETE FROM execution_logs WHERE created_at < ?`, formatTime(cutoff))
		if err != nil {
			return 0, fmt.Errorf("storage: prune logs by age: %w", err)
		}
		n, _ := res.RowsAffected()
		deleted += n
	}

	if maxLogs > 0 {
		res, err := r.db.sql.ExecContext(ctx, `
			DELETE FROM execution_logs
			WHERE id IN (
				SELECT id FROM execution_logs
				ORDER BY created_at DESC, rowid DESC
				LIMIT -1 OFFSET ?
			)
		`, maxLogs)
		if err != nil {
			return deleted, fmt.Errorf("storage: prune logs by count: %w", err)
		}
		n, _ := res.RowsAffected()
		deleted += n
	}
	return deleted, nil
}
