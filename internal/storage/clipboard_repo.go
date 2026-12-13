package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/wefantasy/cliphub/internal/domain"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("storage: record not found")

const timeLayout = "2006-01-02T15:04:05.000000000Z"

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

func formatNullTime(t *time.Time) sql.NullString {
	if t == nil || t.IsZero() {
		return sql.NullString{}
	}
	return sql.NullString{String: formatTime(*t), Valid: true}
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(timeLayout, s); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func parseNullTime(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid || ns.String == "" {
		return nil, nil
	}
	t, err := parseTime(ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ClipboardRepo provides persistence, FTS5 search, pruning, and statistics for clipboard items.
type ClipboardRepo struct {
	db    *DB
	blobs *BlobStore
}

// NewClipboardRepo constructs a ClipboardRepo backed by db and optional blobs store.
func NewClipboardRepo(db *DB, blobs *BlobStore) *ClipboardRepo {
	return &ClipboardRepo{
		db:    db,
		blobs: blobs,
	}
}

// Save persists a ClipboardItem. When deduplicate is true and an existing item shares the
// same non-empty ContentHash, the existing item's updated_at and use_count are bumped instead
// of creating a duplicate row.
func (r *ClipboardRepo) Save(ctx context.Context, item domain.ClipboardItem, deduplicate bool) (domain.ClipboardItem, error) {
	now := time.Now().UTC()
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = now
	} else {
		item.CreatedAt = item.CreatedAt.UTC()
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	} else {
		item.UpdatedAt = item.UpdatedAt.UTC()
	}
	if item.ContentKind == "" {
		item.ContentKind = domain.ContentKindPlain
	}

	if deduplicate && item.ContentHash != "" {
		existing, err := r.findByHash(ctx, item.ContentHash)
		if err == nil {
			bumpTime := now
			if item.UpdatedAt.After(bumpTime) {
				bumpTime = item.UpdatedAt
			}
			newUseCount := existing.UseCount + 1
			srcApp := existing.SourceApp
			srcAppName := existing.SourceAppName
			srcTitle := existing.SourceTitle
			if item.SourceApp != "" {
				srcApp = item.SourceApp
			}
			if item.SourceAppName != "" {
				srcAppName = item.SourceAppName
			}
			if item.SourceTitle != "" {
				srcTitle = item.SourceTitle
			}

			imgPath := existing.ImagePath
			thumbPath := existing.ThumbnailPath
			var unusedBlobs []string
			if imgPath == "" && item.ImagePath != "" {
				imgPath = item.ImagePath
			} else if item.ImagePath != "" && item.ImagePath != imgPath {
				unusedBlobs = append(unusedBlobs, item.ImagePath)
			}
			if thumbPath == "" && item.ThumbnailPath != "" {
				thumbPath = item.ThumbnailPath
			} else if item.ThumbnailPath != "" && item.ThumbnailPath != thumbPath {
				unusedBlobs = append(unusedBlobs, item.ThumbnailPath)
			}

			_, err = r.db.sql.ExecContext(ctx, `
				UPDATE clipboard_items
				SET updated_at = ?,
					use_count = ?,
					last_used_at = ?,
					source_app = ?,
					source_app_name = ?,
					source_title = ?,
					image_path = ?,
					thumbnail_path = ?
				WHERE id = ?
			`,
				formatTime(bumpTime),
				newUseCount,
				formatTime(bumpTime),
				srcApp,
				srcAppName,
				srcTitle,
				imgPath,
				thumbPath,
				existing.ID,
			)
			if err != nil {
				return domain.ClipboardItem{}, fmt.Errorf("storage: deduplicate clipboard item: %w", err)
			}

			if r.blobs != nil && len(unusedBlobs) > 0 {
				_ = r.blobs.Delete(unusedBlobs...)
			}

			return r.GetByID(ctx, existing.ID)
		} else if !errors.Is(err, ErrNotFound) {
			return domain.ClipboardItem{}, err
		}
	}

	filesJSON, err := marshalJSONOrDefault(item.Files, "[]")
	if err != nil {
		return domain.ClipboardItem{}, fmt.Errorf("storage: marshal files: %w", err)
	}

	_, err = r.db.sql.ExecContext(ctx, `
		INSERT INTO clipboard_items (
			id, content_type, content_kind, text_content, html_content, rtf_content,
			image_path, thumbnail_path, image_width, image_height, image_format,
			files_json, preview, content_hash, byte_size, char_count, line_count,
			source_app, source_app_name, source_title, pinned, favorite,
			use_count, last_used_at, created_at, updated_at, expires_at
		) VALUES (
			?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?
		)
	`,
		item.ID,
		string(item.ContentType),
		string(item.ContentKind),
		item.TextContent,
		item.HTMLContent,
		item.RTFContent,
		item.ImagePath,
		item.ThumbnailPath,
		item.ImageWidth,
		item.ImageHeight,
		item.ImageFormat,
		filesJSON,
		item.Preview,
		item.ContentHash,
		item.ByteSize,
		item.CharCount,
		item.LineCount,
		item.SourceApp,
		item.SourceAppName,
		item.SourceTitle,
		boolToInt(item.Pinned),
		boolToInt(item.Favorite),
		item.UseCount,
		formatNullTime(item.LastUsedAt),
		formatTime(item.CreatedAt),
		formatTime(item.UpdatedAt),
		formatNullTime(item.ExpiresAt),
	)
	if err != nil {
		return domain.ClipboardItem{}, fmt.Errorf("storage: insert clipboard item: %w", err)
	}

	return r.GetByID(ctx, item.ID)
}

func (r *ClipboardRepo) findByHash(ctx context.Context, contentHash string) (domain.ClipboardItem, error) {
	row := r.db.sql.QueryRowContext(ctx, clipboardSelectColumns+`
		FROM clipboard_items ci
		WHERE ci.content_hash = ?
		ORDER BY ci.updated_at DESC, ci.created_at DESC
		LIMIT 1
	`, contentHash)
	return scanClipboardItem(row)
}

// GetByID retrieves a single ClipboardItem by its ID. Returns ErrNotFound if missing.
func (r *ClipboardRepo) GetByID(ctx context.Context, id string) (domain.ClipboardItem, error) {
	row := r.db.sql.QueryRowContext(ctx, clipboardSelectColumns+`
		FROM clipboard_items ci
		WHERE ci.id = ?
	`, id)
	return scanClipboardItem(row)
}

// List queries clipboard items matching filter, ordered with pinned items first then newest updated/created.
func (r *ClipboardRepo) List(ctx context.Context, filter domain.ClipboardFilter) ([]domain.ClipboardItem, error) {
	whereSQL, joinSQL, args := buildClipboardFilterSQL(filter)

	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	query := clipboardSelectColumns + `
		FROM clipboard_items ci
		` + joinSQL + `
		` + whereSQL + `
		ORDER BY ci.pinned DESC, ci.updated_at DESC, ci.created_at DESC, ci.rowid DESC
		LIMIT ? OFFSET ?
	`
	args = append(args, limit, offset)

	rows, err := r.db.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("storage: list clipboard items: %w", err)
	}
	defer rows.Close()

	var items []domain.ClipboardItem
	for rows.Next() {
		item, err := scanClipboardItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: iterate clipboard items: %w", err)
	}
	if items == nil {
		items = []domain.ClipboardItem{}
	}
	return items, nil
}

// Count returns the total number of clipboard items matching filter.
func (r *ClipboardRepo) Count(ctx context.Context, filter domain.ClipboardFilter) (int64, error) {
	whereSQL, joinSQL, args := buildClipboardFilterSQL(filter)
	query := `SELECT COUNT(*) FROM clipboard_items ci ` + joinSQL + ` ` + whereSQL

	var count int64
	if err := r.db.sql.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("storage: count clipboard items: %w", err)
	}
	return count, nil
}

// Delete removes a single clipboard item and its associated blobs.
func (r *ClipboardRepo) Delete(ctx context.Context, id string) error {
	var imgPath, thumbPath string
	err := r.db.sql.QueryRowContext(ctx, `SELECT image_path, thumbnail_path FROM clipboard_items WHERE id = ?`, id).Scan(&imgPath, &thumbPath)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("storage: lookup clipboard item for delete: %w", err)
	}

	if _, err := r.db.sql.ExecContext(ctx, `DELETE FROM clipboard_items WHERE id = ?`, id); err != nil {
		return fmt.Errorf("storage: delete clipboard item: %w", err)
	}

	if r.blobs != nil {
		_ = r.blobs.Delete(imgPath, thumbPath)
	}
	return nil
}

// DeleteMany removes multiple clipboard items by ID and cleans up their blobs.
func (r *ClipboardRepo) DeleteMany(ctx context.Context, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}

	placeholders, args := inClausePlaceholders(ids)

	rows, err := r.db.sql.QueryContext(ctx, `SELECT image_path, thumbnail_path FROM clipboard_items WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return 0, fmt.Errorf("storage: query blobs for delete many: %w", err)
	}
	var blobPaths []string
	for rows.Next() {
		var img, thumb string
		if err := rows.Scan(&img, &thumb); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("storage: scan blob paths: %w", err)
		}
		if img != "" {
			blobPaths = append(blobPaths, img)
		}
		if thumb != "" {
			blobPaths = append(blobPaths, thumb)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("storage: iterate blob paths: %w", err)
	}
	_ = rows.Close()

	res, err := r.db.sql.ExecContext(ctx, `DELETE FROM clipboard_items WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return 0, fmt.Errorf("storage: delete many clipboard items: %w", err)
	}
	deleted, _ := res.RowsAffected()

	if r.blobs != nil && len(blobPaths) > 0 {
		_ = r.blobs.Delete(blobPaths...)
	}
	return deleted, nil
}

// ClearHistory deletes clipboard history items while optionally preserving pinned and/or favorite items,
// and cleans up orphaned blobs.
func (r *ClipboardRepo) ClearHistory(ctx context.Context, keepPinned bool, keepFavorites bool) (int64, error) {
	where := buildProtectionExclusionSQL(keepPinned, keepFavorites)
	return r.deleteWhere(ctx, where)
}

// SetPinned updates the pinned state of a clipboard item.
func (r *ClipboardRepo) SetPinned(ctx context.Context, id string, pinned bool) error {
	res, err := r.db.sql.ExecContext(ctx, `
		UPDATE clipboard_items SET pinned = ?, updated_at = ? WHERE id = ?
	`, boolToInt(pinned), formatTime(time.Now().UTC()), id)
	if err != nil {
		return fmt.Errorf("storage: set pinned: %w", err)
	}
	return ensureRowAffected(res)
}

// SetFavorite updates the favorite state of a clipboard item.
func (r *ClipboardRepo) SetFavorite(ctx context.Context, id string, favorite bool) error {
	res, err := r.db.sql.ExecContext(ctx, `
		UPDATE clipboard_items SET favorite = ?, updated_at = ? WHERE id = ?
	`, boolToInt(favorite), formatTime(time.Now().UTC()), id)
	if err != nil {
		return fmt.Errorf("storage: set favorite: %w", err)
	}
	return ensureRowAffected(res)
}

// IncrementUseCount increments use_count and updates last_used_at for an item.
func (r *ClipboardRepo) IncrementUseCount(ctx context.Context, id string) error {
	now := formatTime(time.Now().UTC())
	res, err := r.db.sql.ExecContext(ctx, `
		UPDATE clipboard_items SET use_count = use_count + 1, last_used_at = ?, updated_at = ? WHERE id = ?
	`, now, now, id)
	if err != nil {
		return fmt.Errorf("storage: increment use count: %w", err)
	}
	return ensureRowAffected(res)
}

// Prune removes expired/aged-out items and trims excess items beyond MaxItems,
// honoring KeepPinned and KeepFavorites, and deletes orphaned blob files.
func (r *ClipboardRepo) Prune(ctx context.Context, retention domain.RetentionSettings) (int64, error) {
	var totalDeleted int64
	now := time.Now().UTC()
	protWhere := buildProtectionExclusionSQL(retention.KeepPinned, retention.KeepFavorites)

	// 1. Delete explicitly expired items (not protected).
	expiredWhere := "expires_at IS NOT NULL AND expires_at <= ?"
	if protWhere != "" {
		expiredWhere += " AND " + protWhere
	}
	n, err := r.deleteWhere(ctx, expiredWhere, formatTime(now))
	if err != nil {
		return totalDeleted, err
	}
	totalDeleted += n

	// 2. Enforce MaxAgeDays.
	if retention.MaxAgeDays > 0 {
		cutoff := now.AddDate(0, 0, -retention.MaxAgeDays)
		ageWhere := "created_at < ?"
		if protWhere != "" {
			ageWhere += " AND " + protWhere
		}
		n, err := r.deleteWhere(ctx, ageWhere, formatTime(cutoff))
		if err != nil {
			return totalDeleted, err
		}
		totalDeleted += n
	}

	// 3. Enforce MaxItems.
	if retention.MaxItems > 0 {
		var totalCount int64
		if err := r.db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM clipboard_items`).Scan(&totalCount); err != nil {
			return totalDeleted, fmt.Errorf("storage: count items for prune: %w", err)
		}
		if totalCount > int64(retention.MaxItems) {
			excess := totalCount - int64(retention.MaxItems)
			selectQuery := `SELECT id FROM clipboard_items`
			if protWhere != "" {
				selectQuery += ` WHERE ` + protWhere
			}
			selectQuery += ` ORDER BY updated_at ASC, created_at ASC, rowid ASC LIMIT ?`

			rows, err := r.db.sql.QueryContext(ctx, selectQuery, excess)
			if err != nil {
				return totalDeleted, fmt.Errorf("storage: select excess items for prune: %w", err)
			}
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					_ = rows.Close()
					return totalDeleted, fmt.Errorf("storage: scan excess item id: %w", err)
				}
				ids = append(ids, id)
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return totalDeleted, fmt.Errorf("storage: iterate excess items: %w", err)
			}
			_ = rows.Close()

			if len(ids) > 0 {
				n, err := r.DeleteMany(ctx, ids)
				if err != nil {
					return totalDeleted, err
				}
				totalDeleted += n
			}
		}
	}

	return totalDeleted, nil
}

// Stats computes aggregate metrics across all stored clipboard items.
func (r *ClipboardRepo) Stats(ctx context.Context) (domain.ClipboardStats, error) {
	stats := domain.ClipboardStats{
		ByContentType: make(map[domain.ContentType]int64),
		ByContentKind: make(map[domain.ContentKind]int64),
	}

	if err := r.db.sql.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(pinned), 0),
			COALESCE(SUM(favorite), 0),
			COALESCE(SUM(byte_size), 0)
		FROM clipboard_items
	`).Scan(&stats.TotalItems, &stats.PinnedCount, &stats.FavoriteCount, &stats.TotalBytes); err != nil {
		return stats, fmt.Errorf("storage: query clipboard summary stats: %w", err)
	}

	typeRows, err := r.db.sql.QueryContext(ctx, `SELECT content_type, COUNT(*) FROM clipboard_items GROUP BY content_type`)
	if err != nil {
		return stats, fmt.Errorf("storage: query stats by content_type: %w", err)
	}
	for typeRows.Next() {
		var ct string
		var cnt int64
		if err := typeRows.Scan(&ct, &cnt); err != nil {
			_ = typeRows.Close()
			return stats, fmt.Errorf("storage: scan content_type stat: %w", err)
		}
		stats.ByContentType[domain.ContentType(ct)] = cnt
	}
	if err := typeRows.Err(); err != nil {
		_ = typeRows.Close()
		return stats, fmt.Errorf("storage: iterate content_type stats: %w", err)
	}
	_ = typeRows.Close()

	kindRows, err := r.db.sql.QueryContext(ctx, `SELECT content_kind, COUNT(*) FROM clipboard_items GROUP BY content_kind`)
	if err != nil {
		return stats, fmt.Errorf("storage: query stats by content_kind: %w", err)
	}
	for kindRows.Next() {
		var ck string
		var cnt int64
		if err := kindRows.Scan(&ck, &cnt); err != nil {
			_ = kindRows.Close()
			return stats, fmt.Errorf("storage: scan content_kind stat: %w", err)
		}
		stats.ByContentKind[domain.ContentKind(ck)] = cnt
	}
	if err := kindRows.Err(); err != nil {
		_ = kindRows.Close()
		return stats, fmt.Errorf("storage: iterate content_kind stats: %w", err)
	}
	_ = kindRows.Close()

	appRows, err := r.db.sql.QueryContext(ctx, `
		SELECT source_app, source_app_name, COUNT(*) AS cnt
		FROM clipboard_items
		WHERE source_app != '' OR source_app_name != ''
		GROUP BY source_app, source_app_name
		ORDER BY cnt DESC
		LIMIT 10
	`)
	if err != nil {
		return stats, fmt.Errorf("storage: query top source apps: %w", err)
	}
	for appRows.Next() {
		var s domain.AppUsageStat
		if err := appRows.Scan(&s.App, &s.AppName, &s.Count); err != nil {
			_ = appRows.Close()
			return stats, fmt.Errorf("storage: scan app usage stat: %w", err)
		}
		stats.TopSourceApps = append(stats.TopSourceApps, s)
	}
	if err := appRows.Err(); err != nil {
		_ = appRows.Close()
		return stats, fmt.Errorf("storage: iterate app usage stats: %w", err)
	}
	_ = appRows.Close()

	return stats, nil
}

func (r *ClipboardRepo) deleteWhere(ctx context.Context, whereClause string, args ...any) (int64, error) {
	selectSQL := `SELECT image_path, thumbnail_path FROM clipboard_items`
	deleteSQL := `DELETE FROM clipboard_items`
	if whereClause != "" {
		selectSQL += ` WHERE ` + whereClause
		deleteSQL += ` WHERE ` + whereClause
	}

	rows, err := r.db.sql.QueryContext(ctx, selectSQL, args...)
	if err != nil {
		return 0, fmt.Errorf("storage: query blobs for delete: %w", err)
	}
	var blobPaths []string
	for rows.Next() {
		var img, thumb string
		if err := rows.Scan(&img, &thumb); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("storage: scan blob paths: %w", err)
		}
		if img != "" {
			blobPaths = append(blobPaths, img)
		}
		if thumb != "" {
			blobPaths = append(blobPaths, thumb)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("storage: iterate blob paths: %w", err)
	}
	_ = rows.Close()

	res, err := r.db.sql.ExecContext(ctx, deleteSQL, args...)
	if err != nil {
		return 0, fmt.Errorf("storage: delete clipboard items: %w", err)
	}
	deleted, _ := res.RowsAffected()

	if r.blobs != nil && len(blobPaths) > 0 {
		_ = r.blobs.Delete(blobPaths...)
	}
	return deleted, nil
}

func buildProtectionExclusionSQL(keepPinned, keepFavorites bool) string {
	var parts []string
	if keepPinned {
		parts = append(parts, "pinned = 0")
	}
	if keepFavorites {
		parts = append(parts, "favorite = 0")
	}
	return strings.Join(parts, " AND ")
}

func buildClipboardFilterSQL(filter domain.ClipboardFilter) (whereSQL string, joinSQL string, args []any) {
	var conditions []string

	if q := strings.TrimSpace(filter.Query); q != "" {
		if ftsQuery, ok := buildSafeFTS5Query(q); ok {
			joinSQL = `JOIN clipboard_fts fts ON fts.rowid = ci.rowid`
			conditions = append(conditions, `clipboard_fts MATCH ?`)
			args = append(args, ftsQuery)
		} else {
			pattern := "%" + escapeLike(q) + "%"
			conditions = append(conditions, `(
				LOWER(ci.preview) LIKE LOWER(?) ESCAPE '\' OR
				LOWER(ci.text_content) LIKE LOWER(?) ESCAPE '\' OR
				LOWER(ci.source_app_name) LIKE LOWER(?) ESCAPE '\'
			)`)
			args = append(args, pattern, pattern, pattern)
		}
	}

	if len(filter.ContentTypes) > 0 {
		strs := make([]string, len(filter.ContentTypes))
		for i, ct := range filter.ContentTypes {
			strs[i] = string(ct)
		}
		ph, phArgs := inClausePlaceholders(strs)
		conditions = append(conditions, `ci.content_type IN (`+ph+`)`)
		args = append(args, phArgs...)
	}

	if len(filter.ContentKinds) > 0 {
		strs := make([]string, len(filter.ContentKinds))
		for i, ck := range filter.ContentKinds {
			strs[i] = string(ck)
		}
		ph, phArgs := inClausePlaceholders(strs)
		conditions = append(conditions, `ci.content_kind IN (`+ph+`)`)
		args = append(args, phArgs...)
	}

	if src := strings.TrimSpace(filter.SourceApp); src != "" {
		conditions = append(conditions, `(ci.source_app = ? OR ci.source_app_name = ?)`)
		args = append(args, src, src)
	}

	if filter.PinnedOnly {
		conditions = append(conditions, `ci.pinned = 1`)
	}
	if filter.FavoriteOnly {
		conditions = append(conditions, `ci.favorite = 1`)
	}
	if filter.StartTime != nil && !filter.StartTime.IsZero() {
		conditions = append(conditions, `ci.created_at >= ?`)
		args = append(args, formatTime(*filter.StartTime))
	}
	if filter.EndTime != nil && !filter.EndTime.IsZero() {
		conditions = append(conditions, `ci.created_at <= ?`)
		args = append(args, formatTime(*filter.EndTime))
	}

	if len(conditions) > 0 {
		whereSQL = "WHERE " + strings.Join(conditions, " AND ")
	}
	return whereSQL, joinSQL, args
}

// buildSafeFTS5Query converts arbitrary user input into a valid FTS5 MATCH expression
// by quoting every term (escaping double quotes) so operators/punctuation cannot cause
// syntax errors. Returns false if the query contains no alphanumeric/Unicode word characters.
func buildSafeFTS5Query(raw string) (string, bool) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return "", false
	}

	var terms []string
	for _, f := range fields {
		cleaned := strings.ReplaceAll(f, `"`, "")
		if !containsWordRune(cleaned) {
			// Pure punctuation query falls back to LIKE so symbols can still match.
			return "", false
		}
		quoted := `"` + cleaned + `"`
		// Append prefix wildcard when the term ends with a letter or digit so instant search matches prefixes.
		if endsWithWordRune(cleaned) {
			quoted += "*"
		}
		terms = append(terms, quoted)
	}
	if len(terms) == 0 {
		return "", false
	}
	return strings.Join(terms, " "), true
}

func containsWordRune(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func endsWithWordRune(s string) bool {
	var last rune
	for _, r := range s {
		last = r
	}
	return unicode.IsLetter(last) || unicode.IsDigit(last)
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

const clipboardSelectColumns = `
	SELECT
		ci.id, ci.content_type, ci.content_kind, ci.text_content, ci.html_content, ci.rtf_content,
		ci.image_path, ci.thumbnail_path, ci.image_width, ci.image_height, ci.image_format,
		ci.files_json, ci.preview, ci.content_hash, ci.byte_size, ci.char_count, ci.line_count,
		ci.source_app, ci.source_app_name, ci.source_title, ci.pinned, ci.favorite,
		ci.use_count, ci.last_used_at, ci.created_at, ci.updated_at, ci.expires_at
`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanClipboardItem(s rowScanner) (domain.ClipboardItem, error) {
	var item domain.ClipboardItem
	var contentType, contentKind string
	var filesJSON string
	var pinned, favorite int
	var lastUsedAt, expiresAt sql.NullString
	var createdAt, updatedAt string

	err := s.Scan(
		&item.ID,
		&contentType,
		&contentKind,
		&item.TextContent,
		&item.HTMLContent,
		&item.RTFContent,
		&item.ImagePath,
		&item.ThumbnailPath,
		&item.ImageWidth,
		&item.ImageHeight,
		&item.ImageFormat,
		&filesJSON,
		&item.Preview,
		&item.ContentHash,
		&item.ByteSize,
		&item.CharCount,
		&item.LineCount,
		&item.SourceApp,
		&item.SourceAppName,
		&item.SourceTitle,
		&pinned,
		&favorite,
		&item.UseCount,
		&lastUsedAt,
		&createdAt,
		&updatedAt,
		&expiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ClipboardItem{}, ErrNotFound
	}
	if err != nil {
		return domain.ClipboardItem{}, fmt.Errorf("storage: scan clipboard item: %w", err)
	}

	item.ContentType = domain.ContentType(contentType)
	item.ContentKind = domain.ContentKind(contentKind)
	item.Pinned = pinned != 0
	item.Favorite = favorite != 0

	if filesJSON != "" && filesJSON != "[]" {
		if err := json.Unmarshal([]byte(filesJSON), &item.Files); err != nil {
			return domain.ClipboardItem{}, fmt.Errorf("storage: unmarshal files_json: %w", err)
		}
	}

	var parseErr error
	if item.LastUsedAt, parseErr = parseNullTime(lastUsedAt); parseErr != nil {
		return domain.ClipboardItem{}, fmt.Errorf("storage: parse last_used_at: %w", parseErr)
	}
	if item.ExpiresAt, parseErr = parseNullTime(expiresAt); parseErr != nil {
		return domain.ClipboardItem{}, fmt.Errorf("storage: parse expires_at: %w", parseErr)
	}
	if item.CreatedAt, parseErr = parseTime(createdAt); parseErr != nil {
		return domain.ClipboardItem{}, fmt.Errorf("storage: parse created_at: %w", parseErr)
	}
	if item.UpdatedAt, parseErr = parseTime(updatedAt); parseErr != nil {
		return domain.ClipboardItem{}, fmt.Errorf("storage: parse updated_at: %w", parseErr)
	}

	return item, nil
}

func inClausePlaceholders(values []string) (string, []any) {
	ph := make([]string, len(values))
	args := make([]any, len(values))
	for i, v := range values {
		ph[i] = "?"
		args[i] = v
	}
	return strings.Join(ph, ", "), args
}

func marshalJSONOrDefault(v any, emptyDefault string) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	s := string(data)
	if s == "null" {
		return emptyDefault, nil
	}
	return s, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func ensureRowAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("storage: check rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
