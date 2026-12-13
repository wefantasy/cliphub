package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/wefantasy/cliphub/internal/domain"
)

// CommandBundle is the portable JSON format produced by ExportCommands and consumed by ImportCommands.
type CommandBundle struct {
	Version    int                    `json:"version"`
	ExportedAt time.Time              `json:"exportedAt"`
	Folders    []domain.CommandFolder `json:"folders"`
	Commands   []domain.Command       `json:"commands"`
}

// CommandRepo provides CRUD, import/export, and default seeding for command folders and commands.
type CommandRepo struct {
	db *DB
}

// NewCommandRepo constructs a CommandRepo backed by db.
func NewCommandRepo(db *DB) *CommandRepo {
	return &CommandRepo{db: db}
}

// CreateFolder creates a new CommandFolder.
func (r *CommandRepo) CreateFolder(ctx context.Context, folder domain.CommandFolder) (domain.CommandFolder, error) {
	if strings.TrimSpace(folder.Name) == "" {
		return domain.CommandFolder{}, errors.New("storage: folder name must not be empty")
	}
	now := time.Now().UTC()
	if folder.ID == "" {
		folder.ID = uuid.NewString()
	}
	if folder.CreatedAt.IsZero() {
		folder.CreatedAt = now
	} else {
		folder.CreatedAt = folder.CreatedAt.UTC()
	}
	if folder.UpdatedAt.IsZero() {
		folder.UpdatedAt = folder.CreatedAt
	} else {
		folder.UpdatedAt = folder.UpdatedAt.UTC()
	}

	_, err := r.db.sql.ExecContext(ctx, `
		INSERT INTO command_folders (id, parent_id, name, icon, color, sort_order, created_at, updated_at)
		VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?)
	`,
		folder.ID,
		folder.ParentID,
		folder.Name,
		folder.Icon,
		folder.Color,
		folder.SortOrder,
		formatTime(folder.CreatedAt),
		formatTime(folder.UpdatedAt),
	)
	if err != nil {
		return domain.CommandFolder{}, fmt.Errorf("storage: insert command folder: %w", err)
	}
	return r.getFolder(ctx, folder.ID)
}

// UpdateFolder updates an existing CommandFolder. Returns ErrNotFound if missing.
func (r *CommandRepo) UpdateFolder(ctx context.Context, folder domain.CommandFolder) (domain.CommandFolder, error) {
	if folder.ID == "" {
		return domain.CommandFolder{}, errors.New("storage: folder id must not be empty")
	}
	if strings.TrimSpace(folder.Name) == "" {
		return domain.CommandFolder{}, errors.New("storage: folder name must not be empty")
	}
	if folder.ParentID == folder.ID {
		return domain.CommandFolder{}, errors.New("storage: folder cannot be its own parent")
	}

	now := time.Now().UTC()
	res, err := r.db.sql.ExecContext(ctx, `
		UPDATE command_folders
		SET parent_id = NULLIF(?, ''), name = ?, icon = ?, color = ?, sort_order = ?, updated_at = ?
		WHERE id = ?
	`,
		folder.ParentID,
		folder.Name,
		folder.Icon,
		folder.Color,
		folder.SortOrder,
		formatTime(now),
		folder.ID,
	)
	if err != nil {
		return domain.CommandFolder{}, fmt.Errorf("storage: update command folder: %w", err)
	}
	if err := ensureRowAffected(res); err != nil {
		return domain.CommandFolder{}, err
	}
	return r.getFolder(ctx, folder.ID)
}

// DeleteFolder deletes a CommandFolder by ID. Child folders and commands have their parent/folder cleared.
func (r *CommandRepo) DeleteFolder(ctx context.Context, id string) error {
	res, err := r.db.sql.ExecContext(ctx, `DELETE FROM command_folders WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: delete command folder: %w", err)
	}
	return ensureRowAffected(res)
}

// ListFolders returns all CommandFolders ordered by sort_order ASC, name ASC.
func (r *CommandRepo) ListFolders(ctx context.Context) ([]domain.CommandFolder, error) {
	rows, err := r.db.sql.QueryContext(ctx, `
		SELECT id, COALESCE(parent_id, ''), name, icon, color, sort_order, created_at, updated_at
		FROM command_folders
		ORDER BY sort_order ASC, name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("storage: list command folders: %w", err)
	}
	defer rows.Close()

	var folders []domain.CommandFolder
	for rows.Next() {
		f, err := scanCommandFolder(rows)
		if err != nil {
			return nil, err
		}
		folders = append(folders, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: iterate command folders: %w", err)
	}
	if folders == nil {
		folders = []domain.CommandFolder{}
	}
	return folders, nil
}

func (r *CommandRepo) getFolder(ctx context.Context, id string) (domain.CommandFolder, error) {
	row := r.db.sql.QueryRowContext(ctx, `
		SELECT id, COALESCE(parent_id, ''), name, icon, color, sort_order, created_at, updated_at
		FROM command_folders
		WHERE id = ?
	`, id)
	return scanCommandFolder(row)
}

func scanCommandFolder(s rowScanner) (domain.CommandFolder, error) {
	var f domain.CommandFolder
	var createdAt, updatedAt string
	err := s.Scan(&f.ID, &f.ParentID, &f.Name, &f.Icon, &f.Color, &f.SortOrder, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CommandFolder{}, ErrNotFound
	}
	if err != nil {
		return domain.CommandFolder{}, fmt.Errorf("storage: scan command folder: %w", err)
	}
	var parseErr error
	if f.CreatedAt, parseErr = parseTime(createdAt); parseErr != nil {
		return domain.CommandFolder{}, fmt.Errorf("storage: parse folder created_at: %w", parseErr)
	}
	if f.UpdatedAt, parseErr = parseTime(updatedAt); parseErr != nil {
		return domain.CommandFolder{}, fmt.Errorf("storage: parse folder updated_at: %w", parseErr)
	}
	return f, nil
}

// CreateCommand persists a new Command.
func (r *CommandRepo) CreateCommand(ctx context.Context, cmd domain.Command) (domain.Command, error) {
	if strings.TrimSpace(cmd.Name) == "" {
		return domain.Command{}, errors.New("storage: command name must not be empty")
	}
	if cmd.Kind == "" {
		return domain.Command{}, errors.New("storage: command kind must not be empty")
	}
	now := time.Now().UTC()
	if cmd.ID == "" {
		cmd.ID = uuid.NewString()
	}
	if cmd.CreatedAt.IsZero() {
		cmd.CreatedAt = now
	} else {
		cmd.CreatedAt = cmd.CreatedAt.UTC()
	}
	if cmd.UpdatedAt.IsZero() {
		cmd.UpdatedAt = cmd.CreatedAt
	} else {
		cmd.UpdatedAt = cmd.UpdatedAt.UTC()
	}

	headersJSON, fieldsJSON, triggersJSON, tagsJSON, err := marshalCommandJSONFields(cmd)
	if err != nil {
		return domain.Command{}, err
	}

	_, err = r.db.sql.ExecContext(ctx, `
		INSERT INTO commands (
			id, folder_id, name, description, icon, kind, content,
			script_lang, runtime_mode, action_kind, action_target, action_method,
			action_headers_json, action_body, working_dir, timeout_seconds,
			fields_json, triggers_json, output_mode, tags_json,
			enabled, pinned, sort_order, use_count, last_used_at, created_at, updated_at
		) VALUES (
			?, NULLIF(?, ''), ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?
		)
	`,
		cmd.ID,
		cmd.FolderID,
		cmd.Name,
		cmd.Description,
		cmd.Icon,
		string(cmd.Kind),
		cmd.Content,
		string(cmd.ScriptLang),
		cmd.RuntimeMode,
		string(cmd.ActionKind),
		cmd.ActionTarget,
		cmd.ActionMethod,
		headersJSON,
		cmd.ActionBody,
		cmd.WorkingDir,
		cmd.TimeoutSeconds,
		fieldsJSON,
		triggersJSON,
		cmd.OutputMode,
		tagsJSON,
		boolToInt(cmd.Enabled),
		boolToInt(cmd.Pinned),
		cmd.SortOrder,
		cmd.UseCount,
		formatNullTime(cmd.LastUsedAt),
		formatTime(cmd.CreatedAt),
		formatTime(cmd.UpdatedAt),
	)
	if err != nil {
		return domain.Command{}, fmt.Errorf("storage: insert command: %w", err)
	}
	return r.GetCommand(ctx, cmd.ID)
}

// UpdateCommand updates an existing Command. Returns ErrNotFound if missing.
func (r *CommandRepo) UpdateCommand(ctx context.Context, cmd domain.Command) (domain.Command, error) {
	if cmd.ID == "" {
		return domain.Command{}, errors.New("storage: command id must not be empty")
	}
	if strings.TrimSpace(cmd.Name) == "" {
		return domain.Command{}, errors.New("storage: command name must not be empty")
	}
	if cmd.Kind == "" {
		return domain.Command{}, errors.New("storage: command kind must not be empty")
	}

	headersJSON, fieldsJSON, triggersJSON, tagsJSON, err := marshalCommandJSONFields(cmd)
	if err != nil {
		return domain.Command{}, err
	}

	now := time.Now().UTC()
	res, err := r.db.sql.ExecContext(ctx, `
		UPDATE commands SET
			folder_id = NULLIF(?, ''),
			name = ?,
			description = ?,
			icon = ?,
			kind = ?,
			content = ?,
			script_lang = ?,
			runtime_mode = ?,
			action_kind = ?,
			action_target = ?,
			action_method = ?,
			action_headers_json = ?,
			action_body = ?,
			working_dir = ?,
			timeout_seconds = ?,
			fields_json = ?,
			triggers_json = ?,
			output_mode = ?,
			tags_json = ?,
			enabled = ?,
			pinned = ?,
			sort_order = ?,
			updated_at = ?
		WHERE id = ?
	`,
		cmd.FolderID,
		cmd.Name,
		cmd.Description,
		cmd.Icon,
		string(cmd.Kind),
		cmd.Content,
		string(cmd.ScriptLang),
		cmd.RuntimeMode,
		string(cmd.ActionKind),
		cmd.ActionTarget,
		cmd.ActionMethod,
		headersJSON,
		cmd.ActionBody,
		cmd.WorkingDir,
		cmd.TimeoutSeconds,
		fieldsJSON,
		triggersJSON,
		cmd.OutputMode,
		tagsJSON,
		boolToInt(cmd.Enabled),
		boolToInt(cmd.Pinned),
		cmd.SortOrder,
		formatTime(now),
		cmd.ID,
	)
	if err != nil {
		return domain.Command{}, fmt.Errorf("storage: update command: %w", err)
	}
	if err := ensureRowAffected(res); err != nil {
		return domain.Command{}, err
	}
	return r.GetCommand(ctx, cmd.ID)
}

// DeleteCommand removes a Command by ID.
func (r *CommandRepo) DeleteCommand(ctx context.Context, id string) error {
	res, err := r.db.sql.ExecContext(ctx, `DELETE FROM commands WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: delete command: %w", err)
	}
	return ensureRowAffected(res)
}

// GetCommand retrieves a Command by ID. Returns ErrNotFound if missing.
func (r *CommandRepo) GetCommand(ctx context.Context, id string) (domain.Command, error) {
	row := r.db.sql.QueryRowContext(ctx, commandSelectColumns+`
		FROM commands
		WHERE id = ?
	`, id)
	return scanCommand(row)
}

// ListCommands returns commands ordered by pinned DESC, sort_order ASC, name ASC.
// If folderID is non-empty, only commands in that folder are returned.
func (r *CommandRepo) ListCommands(ctx context.Context, folderID string) ([]domain.Command, error) {
	query := commandSelectColumns + ` FROM commands `
	var args []any
	if strings.TrimSpace(folderID) != "" {
		query += `WHERE folder_id = ? `
		args = append(args, folderID)
	}
	query += `ORDER BY pinned DESC, sort_order ASC, name ASC`

	rows, err := r.db.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("storage: list commands: %w", err)
	}
	defer rows.Close()

	var cmds []domain.Command
	for rows.Next() {
		cmd, err := scanCommand(rows)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, cmd)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: iterate commands: %w", err)
	}
	if cmds == nil {
		cmds = []domain.Command{}
	}
	return cmds, nil
}

// IncrementCommandUse increments use_count and updates last_used_at for a command.
func (r *CommandRepo) IncrementCommandUse(ctx context.Context, id string) error {
	now := formatTime(time.Now().UTC())
	res, err := r.db.sql.ExecContext(ctx, `
		UPDATE commands SET use_count = use_count + 1, last_used_at = ?, updated_at = ? WHERE id = ?
	`, now, now, id)
	if err != nil {
		return fmt.Errorf("storage: increment command use: %w", err)
	}
	return ensureRowAffected(res)
}

// ExportCommands serializes all command folders and commands into a portable JSON bundle.
func (r *CommandRepo) ExportCommands(ctx context.Context) ([]byte, error) {
	folders, err := r.ListFolders(ctx)
	if err != nil {
		return nil, err
	}
	cmds, err := r.ListCommands(ctx, "")
	if err != nil {
		return nil, err
	}
	bundle := CommandBundle{
		Version:    1,
		ExportedAt: time.Now().UTC(),
		Folders:    folders,
		Commands:   cmds,
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("storage: marshal command bundle: %w", err)
	}
	return data, nil
}

// ImportCommands upserts folders and commands from a JSON bundle produced by ExportCommands.
// Returns the number of imported commands.
func (r *CommandRepo) ImportCommands(ctx context.Context, data []byte) (int, error) {
	var bundle CommandBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return 0, fmt.Errorf("storage: unmarshal command bundle: %w", err)
	}

	tx, err := r.db.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("storage: begin import tx: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	knownFolders := make(map[string]bool)

	// Preload existing folder IDs so commands referencing existing folders remain valid.
	fRows, err := tx.QueryContext(ctx, `SELECT id FROM command_folders`)
	if err != nil {
		return 0, fmt.Errorf("storage: query existing folders: %w", err)
	}
	for fRows.Next() {
		var id string
		if err := fRows.Scan(&id); err != nil {
			_ = fRows.Close()
			return 0, err
		}
		knownFolders[id] = true
	}
	_ = fRows.Close()

	for _, f := range bundle.Folders {
		if strings.TrimSpace(f.Name) == "" {
			continue
		}
		if f.ID == "" {
			f.ID = uuid.NewString()
		}
		knownFolders[f.ID] = true
	}

	// Upsert folders in two passes or with parent check so parent_id FKs are satisfied.
	for _, f := range bundle.Folders {
		if strings.TrimSpace(f.Name) == "" {
			continue
		}
		if f.ID == "" {
			f.ID = uuid.NewString()
		}
		parentID := f.ParentID
		if parentID == f.ID || (parentID != "" && !knownFolders[parentID]) {
			parentID = ""
		}
		created := f.CreatedAt
		if created.IsZero() {
			created = now
		}
		updated := now
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO command_folders (id, parent_id, name, icon, color, sort_order, created_at, updated_at)
			VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				parent_id = excluded.parent_id,
				name = excluded.name,
				icon = excluded.icon,
				color = excluded.color,
				sort_order = excluded.sort_order,
				updated_at = excluded.updated_at
		`,
			f.ID, parentID, f.Name, f.Icon, f.Color, f.SortOrder,
			formatTime(created), formatTime(updated),
		); err != nil {
			return 0, fmt.Errorf("storage: upsert folder %q: %w", f.Name, err)
		}
	}

	imported := 0
	for _, cmd := range bundle.Commands {
		if strings.TrimSpace(cmd.Name) == "" || cmd.Kind == "" {
			continue
		}
		if cmd.ID == "" {
			cmd.ID = uuid.NewString()
		}
		folderID := cmd.FolderID
		if folderID != "" && !knownFolders[folderID] {
			folderID = ""
		}
		created := cmd.CreatedAt
		if created.IsZero() {
			created = now
		}
		updated := now

		headersJSON, fieldsJSON, triggersJSON, tagsJSON, err := marshalCommandJSONFields(cmd)
		if err != nil {
			return 0, err
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO commands (
				id, folder_id, name, description, icon, kind, content,
				script_lang, runtime_mode, action_kind, action_target, action_method,
				action_headers_json, action_body, working_dir, timeout_seconds,
				fields_json, triggers_json, output_mode, tags_json,
				enabled, pinned, sort_order, use_count, last_used_at, created_at, updated_at
			) VALUES (
				?, NULLIF(?, ''), ?, ?, ?, ?, ?,
				?, ?, ?, ?, ?,
				?, ?, ?, ?,
				?, ?, ?, ?,
				?, ?, ?, ?, ?, ?, ?
			)
			ON CONFLICT(id) DO UPDATE SET
				folder_id = excluded.folder_id,
				name = excluded.name,
				description = excluded.description,
				icon = excluded.icon,
				kind = excluded.kind,
				content = excluded.content,
				script_lang = excluded.script_lang,
				runtime_mode = excluded.runtime_mode,
				action_kind = excluded.action_kind,
				action_target = excluded.action_target,
				action_method = excluded.action_method,
				action_headers_json = excluded.action_headers_json,
				action_body = excluded.action_body,
				working_dir = excluded.working_dir,
				timeout_seconds = excluded.timeout_seconds,
				fields_json = excluded.fields_json,
				triggers_json = excluded.triggers_json,
				output_mode = excluded.output_mode,
				tags_json = excluded.tags_json,
				enabled = excluded.enabled,
				pinned = excluded.pinned,
				sort_order = excluded.sort_order,
				updated_at = excluded.updated_at
		`,
			cmd.ID,
			folderID,
			cmd.Name,
			cmd.Description,
			cmd.Icon,
			string(cmd.Kind),
			cmd.Content,
			string(cmd.ScriptLang),
			cmd.RuntimeMode,
			string(cmd.ActionKind),
			cmd.ActionTarget,
			cmd.ActionMethod,
			headersJSON,
			cmd.ActionBody,
			cmd.WorkingDir,
			cmd.TimeoutSeconds,
			fieldsJSON,
			triggersJSON,
			cmd.OutputMode,
			tagsJSON,
			boolToInt(cmd.Enabled),
			boolToInt(cmd.Pinned),
			cmd.SortOrder,
			cmd.UseCount,
			formatNullTime(cmd.LastUsedAt),
			formatTime(created),
			formatTime(updated),
		); err != nil {
			return 0, fmt.Errorf("storage: upsert command %q: %w", cmd.Name, err)
		}
		imported++
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("storage: commit import tx: %w", err)
	}
	return imported, nil
}

// SeedDefaults idempotently seeds default folders and built-in commands demonstrating
// all four command kinds and trigger types.
func (r *CommandRepo) SeedDefaults(ctx context.Context) error {
	now := time.Now().UTC()

	folders := []domain.CommandFolder{
		{
			ID:        "folder-text-formatting",
			Name:      "Text & Formatting",
			Icon:      "type",
			Color:     "#3b82f6",
			SortOrder: 1,
		},
		{
			ID:        "folder-developer-tools",
			Name:      "Developer Tools",
			Icon:      "code",
			Color:     "#8b5cf6",
			SortOrder: 2,
		},
		{
			ID:        "folder-templates-snippets",
			Name:      "Templates & Snippets",
			Icon:      "file-text",
			Color:     "#10b981",
			SortOrder: 3,
		},
		{
			ID:        "folder-automation-rules",
			Name:      "Automation Rules",
			Icon:      "zap",
			Color:     "#f59e0b",
			SortOrder: 4,
		},
	}

	commands := []domain.Command{
		{
			ID:          "cmd-paste-datetime",
			FolderID:    "folder-templates-snippets",
			Name:        "Paste Current Date/Time",
			Description: "Inserts the current date and time in ISO-like format",
			Icon:        "calendar",
			Kind:        domain.CommandKindTemplate,
			Content:     "{{date}} {{time}}",
			OutputMode:  "paste",
			Tags:        []string{"date", "time", "template"},
			Triggers: []domain.TriggerRule{
				{
					ID:        "trg-datetime-manual",
					Type:      domain.TriggerTypeManual,
					Enabled:   true,
					AutoPaste: true,
				},
			},
			Enabled:   true,
			Pinned:    true,
			SortOrder: 1,
		},
		{
			ID:          "cmd-clean-tracking-url",
			FolderID:    "folder-automation-rules",
			Name:        "Clean Tracking Params from URL",
			Description: "Strips utm_*, fbclid, gclid, and mc_cid tracking query parameters from URLs",
			Icon:        "link",
			Kind:        domain.CommandKindScript,
			ScriptLang:  domain.ScriptLangJavaScript,
			RuntimeMode: "embedded",
			Content: `(function () {
  var raw = String(cliphub.clipboard || "").trim();
  var hashIdx = raw.indexOf("#");
  var hash = hashIdx >= 0 ? raw.slice(hashIdx) : "";
  var baseAndQuery = hashIdx >= 0 ? raw.slice(0, hashIdx) : raw;
  var qIdx = baseAndQuery.indexOf("?");
  if (qIdx < 0) return raw;
  var base = baseAndQuery.slice(0, qIdx);
  var query = baseAndQuery.slice(qIdx + 1);
  var strip = { fbclid: true, gclid: true, mc_cid: true, mc_eid: true, ref: true, igshid: true };
  var kept = query.split("&").filter(function (pair) {
    if (!pair) return false;
    var rawKey = pair.split("=")[0] || "";
    var key = rawKey;
    try { key = decodeURIComponent(rawKey); } catch (e) {}
    key = key.toLowerCase();
    return key.indexOf("utm_") !== 0 && !strip[key];
  });
  return base + (kept.length > 0 ? "?" + kept.join("&") : "") + hash;
})();`,
			OutputMode: "rewrite",
			Tags:       []string{"url", "privacy", "cleanup"},
			Triggers: []domain.TriggerRule{
				{
					ID:           "trg-clean-url-rewrite",
					Type:         domain.TriggerTypeKeywordRewrite,
					Enabled:      true,
					Keyword:      "cleanurl",
					Pattern:      `https?://[^\s]+[?&](utm_[^=]+=|fbclid=|gclid=)`,
					ContentTypes: []domain.ContentType{domain.ContentTypeText},
					AutoPaste:    false,
				},
			},
			Enabled:   true,
			SortOrder: 2,
		},
		{
			ID:          "cmd-format-json",
			FolderID:    "folder-developer-tools",
			Name:        "Format JSON",
			Description: "Pretty-prints JSON from the clipboard with 2-space indentation",
			Icon:        "braces",
			Kind:        domain.CommandKindScript,
			ScriptLang:  domain.ScriptLangJavaScript,
			RuntimeMode: "embedded",
			Content:     `JSON.stringify(JSON.parse(cliphub.clipboard), null, 2);`,
			OutputMode:  "paste",
			Tags:        []string{"json", "format", "dev"},
			Triggers: []domain.TriggerRule{
				{
					ID:        "trg-format-json-manual",
					Type:      domain.TriggerTypeManual,
					Enabled:   true,
					AutoPaste: true,
				},
			},
			Enabled:   true,
			SortOrder: 3,
		},
		{
			ID:          "cmd-runtime-note-template",
			FolderID:    "folder-templates-snippets",
			Name:        "Runtime Note Template",
			Description: "Creates a structured markdown note using runtime input fields and clipboard content",
			Icon:        "sticky-note",
			Kind:        domain.CommandKindTemplate,
			Content:     "# {{input:title}}\nDate: {{date}}\nPriority: {{input:priority}}\n\n{{clipboard}}",
			Fields: []domain.FormField{
				{
					Name:        "title",
					Label:       "Title",
					Type:        domain.FormFieldText,
					Placeholder: "Meeting or task title",
					Required:    true,
				},
				{
					Name:         "priority",
					Label:        "Priority",
					Type:         domain.FormFieldSelect,
					DefaultValue: "Medium",
					Options:      []string{"Low", "Medium", "High"},
					Required:     false,
				},
			},
			OutputMode: "paste",
			Tags:       []string{"note", "markdown", "template"},
			Triggers: []domain.TriggerRule{
				{
					ID:        "trg-note-manual",
					Type:      domain.TriggerTypeManual,
					Enabled:   true,
					AutoPaste: true,
				},
			},
			Enabled:   true,
			SortOrder: 4,
		},
		{
			ID:             "cmd-http-ip-lookup",
			FolderID:       "folder-developer-tools",
			Name:           "HTTP IP Lookup",
			Description:    "Queries public IP address via HTTP GET",
			Icon:           "globe",
			Kind:           domain.CommandKindAction,
			ActionKind:     domain.ActionKindHTTP,
			ActionTarget:   "https://api.ipify.org?format=json",
			ActionMethod:   "GET",
			TimeoutSeconds: 10,
			OutputMode:     "copy",
			Tags:           []string{"network", "ip", "http"},
			Triggers: []domain.TriggerRule{
				{
					ID:      "trg-ip-manual",
					Type:    domain.TriggerTypeManual,
					Enabled: true,
				},
			},
			Enabled:   true,
			SortOrder: 5,
		},
		{
			ID:          "cmd-generate-uuid",
			FolderID:    "folder-developer-tools",
			Name:        "Generate UUID",
			Description: "Generates a fresh random UUID v4",
			Icon:        "fingerprint",
			Kind:        domain.CommandKindTemplate,
			Content:     "{{uuid}}",
			OutputMode:  "paste",
			Tags:        []string{"uuid", "id", "dev"},
			Triggers: []domain.TriggerRule{
				{
					ID:        "trg-uuid-manual",
					Type:      domain.TriggerTypeManual,
					Enabled:   true,
					AutoPaste: true,
				},
			},
			Enabled:   true,
			SortOrder: 6,
		},
		{
			ID:          "cmd-markdown-code-fence",
			FolderID:    "folder-text-formatting",
			Name:        "Wrap in Markdown Code Block",
			Description: "Wraps the current clipboard content in a fenced Markdown code block",
			Icon:        "terminal",
			Kind:        domain.CommandKindTemplate,
			Content:     "```\n{{clipboard}}\n```",
			OutputMode:  "paste",
			Tags:        []string{"markdown", "template", "code"},
			Triggers: []domain.TriggerRule{
				{
					ID:        "trg-fence-manual",
					Type:      domain.TriggerTypeManual,
					Enabled:   true,
					AutoPaste: true,
				},
			},
			Enabled:   true,
			SortOrder: 7,
		},
		{
			ID:          "cmd-pr-review-checklist",
			FolderID:    "folder-templates-snippets",
			Name:        "PR Review Checklist",
			Description: "Inserts a static Markdown code review checklist snippet",
			Icon:        "check-square",
			Kind:        domain.CommandKindSnippet,
			Content:     "### Review Checklist\n- [ ] Logic and edge cases verified\n- [ ] Tests added/updated\n- [ ] No unintended side effects",
			OutputMode:  "paste",
			Tags:        []string{"markdown", "snippet", "review"},
			Triggers: []domain.TriggerRule{
				{
					ID:        "trg-checklist-manual",
					Type:      domain.TriggerTypeManual,
					Enabled:   true,
					AutoPaste: true,
				},
			},
			Enabled:   true,
			SortOrder: 8,
		},
	}

	tx, err := r.db.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("storage: begin seed tx: %w", err)
	}
	defer tx.Rollback()

	for _, f := range folders {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO command_folders (id, parent_id, name, icon, color, sort_order, created_at, updated_at)
			VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?)
		`, f.ID, f.ParentID, f.Name, f.Icon, f.Color, f.SortOrder, formatTime(now), formatTime(now)); err != nil {
			return fmt.Errorf("storage: seed folder %q: %w", f.Name, err)
		}
	}

	for _, cmd := range commands {
		headersJSON, fieldsJSON, triggersJSON, tagsJSON, err := marshalCommandJSONFields(cmd)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO commands (
				id, folder_id, name, description, icon, kind, content,
				script_lang, runtime_mode, action_kind, action_target, action_method,
				action_headers_json, action_body, working_dir, timeout_seconds,
				fields_json, triggers_json, output_mode, tags_json,
				enabled, pinned, sort_order, use_count, last_used_at, created_at, updated_at
			) VALUES (
				?, NULLIF(?, ''), ?, ?, ?, ?, ?,
				?, ?, ?, ?, ?,
				?, ?, ?, ?,
				?, ?, ?, ?,
				?, ?, ?, ?, ?, ?, ?
			)
		`,
			cmd.ID,
			cmd.FolderID,
			cmd.Name,
			cmd.Description,
			cmd.Icon,
			string(cmd.Kind),
			cmd.Content,
			string(cmd.ScriptLang),
			cmd.RuntimeMode,
			string(cmd.ActionKind),
			cmd.ActionTarget,
			cmd.ActionMethod,
			headersJSON,
			cmd.ActionBody,
			cmd.WorkingDir,
			cmd.TimeoutSeconds,
			fieldsJSON,
			triggersJSON,
			cmd.OutputMode,
			tagsJSON,
			boolToInt(cmd.Enabled),
			boolToInt(cmd.Pinned),
			cmd.SortOrder,
			cmd.UseCount,
			formatNullTime(cmd.LastUsedAt),
			formatTime(now),
			formatTime(now),
		); err != nil {
			return fmt.Errorf("storage: seed command %q: %w", cmd.Name, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: commit seed tx: %w", err)
	}
	return nil
}

const commandSelectColumns = `
	SELECT
		id, COALESCE(folder_id, ''), name, description, icon, kind, content,
		script_lang, runtime_mode, action_kind, action_target, action_method,
		action_headers_json, action_body, working_dir, timeout_seconds,
		fields_json, triggers_json, output_mode, tags_json,
		enabled, pinned, sort_order, use_count, last_used_at, created_at, updated_at
`

func scanCommand(s rowScanner) (domain.Command, error) {
	var cmd domain.Command
	var kind, scriptLang, actionKind string
	var headersJSON, fieldsJSON, triggersJSON, tagsJSON string
	var enabled, pinned int
	var lastUsedAt sql.NullString
	var createdAt, updatedAt string

	err := s.Scan(
		&cmd.ID,
		&cmd.FolderID,
		&cmd.Name,
		&cmd.Description,
		&cmd.Icon,
		&kind,
		&cmd.Content,
		&scriptLang,
		&cmd.RuntimeMode,
		&actionKind,
		&cmd.ActionTarget,
		&cmd.ActionMethod,
		&headersJSON,
		&cmd.ActionBody,
		&cmd.WorkingDir,
		&cmd.TimeoutSeconds,
		&fieldsJSON,
		&triggersJSON,
		&cmd.OutputMode,
		&tagsJSON,
		&enabled,
		&pinned,
		&cmd.SortOrder,
		&cmd.UseCount,
		&lastUsedAt,
		&createdAt,
		&updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Command{}, ErrNotFound
	}
	if err != nil {
		return domain.Command{}, fmt.Errorf("storage: scan command: %w", err)
	}

	cmd.Kind = domain.CommandKind(kind)
	cmd.ScriptLang = domain.ScriptLang(scriptLang)
	cmd.ActionKind = domain.ActionKind(actionKind)
	cmd.Enabled = enabled != 0
	cmd.Pinned = pinned != 0

	if headersJSON != "" && headersJSON != "{}" {
		if err := json.Unmarshal([]byte(headersJSON), &cmd.ActionHeaders); err != nil {
			return domain.Command{}, fmt.Errorf("storage: unmarshal action_headers_json: %w", err)
		}
	}
	if fieldsJSON != "" && fieldsJSON != "[]" {
		if err := json.Unmarshal([]byte(fieldsJSON), &cmd.Fields); err != nil {
			return domain.Command{}, fmt.Errorf("storage: unmarshal fields_json: %w", err)
		}
	}
	if triggersJSON != "" && triggersJSON != "[]" {
		if err := json.Unmarshal([]byte(triggersJSON), &cmd.Triggers); err != nil {
			return domain.Command{}, fmt.Errorf("storage: unmarshal triggers_json: %w", err)
		}
	}
	if tagsJSON != "" && tagsJSON != "[]" {
		if err := json.Unmarshal([]byte(tagsJSON), &cmd.Tags); err != nil {
			return domain.Command{}, fmt.Errorf("storage: unmarshal tags_json: %w", err)
		}
	}

	var parseErr error
	if cmd.LastUsedAt, parseErr = parseNullTime(lastUsedAt); parseErr != nil {
		return domain.Command{}, fmt.Errorf("storage: parse command last_used_at: %w", parseErr)
	}
	if cmd.CreatedAt, parseErr = parseTime(createdAt); parseErr != nil {
		return domain.Command{}, fmt.Errorf("storage: parse command created_at: %w", parseErr)
	}
	if cmd.UpdatedAt, parseErr = parseTime(updatedAt); parseErr != nil {
		return domain.Command{}, fmt.Errorf("storage: parse command updated_at: %w", parseErr)
	}
	return cmd, nil
}

func marshalCommandJSONFields(cmd domain.Command) (headersJSON, fieldsJSON, triggersJSON, tagsJSON string, err error) {
	headersJSON, err = marshalJSONOrDefault(cmd.ActionHeaders, "{}")
	if err != nil {
		return "", "", "", "", fmt.Errorf("storage: marshal action_headers: %w", err)
	}
	fieldsJSON, err = marshalJSONOrDefault(cmd.Fields, "[]")
	if err != nil {
		return "", "", "", "", fmt.Errorf("storage: marshal fields: %w", err)
	}
	triggersJSON, err = marshalJSONOrDefault(cmd.Triggers, "[]")
	if err != nil {
		return "", "", "", "", fmt.Errorf("storage: marshal triggers: %w", err)
	}
	tagsJSON, err = marshalJSONOrDefault(cmd.Tags, "[]")
	if err != nil {
		return "", "", "", "", fmt.Errorf("storage: marshal tags: %w", err)
	}
	return headersJSON, fieldsJSON, triggersJSON, tagsJSON, nil
}
