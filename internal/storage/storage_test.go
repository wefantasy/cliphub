package storage

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/runner"
)

func openTestStorage(t *testing.T) (*DB, *BlobStore, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatalf("Open(%q) error = %v", dir, err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	blobs, err := NewBlobStore(dir)
	if err != nil {
		t.Fatalf("NewBlobStore(%q) error = %v", dir, err)
	}
	return db, blobs, dir
}

func TestDBAndMigrations(t *testing.T) {
	db, _, dir := openTestStorage(t)
	ctx := context.Background()

	if db.DataDir() != dir {
		t.Fatalf("DataDir() = %q, want %q", db.DataDir(), dir)
	}
	if _, err := os.Stat(filepath.Join(dir, dbFileName)); err != nil {
		t.Fatalf("expected db file to exist: %v", err)
	}

	ver, err := db.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion error = %v", err)
	}
	if ver != 2 {
		t.Fatalf("SchemaVersion = %d, want 2", ver)
	}

	// Re-running Migrate must be idempotent.
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("re-run Migrate error = %v", err)
	}

	// Verify WAL, foreign_keys, and busy_timeout pragmas.
	var journalMode string
	if err := db.SQL().QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode error = %v", err)
	}
	if strings.ToLower(journalMode) != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var fk int
	if err := db.SQL().QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatalf("PRAGMA foreign_keys error = %v", err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}

	var busy int
	if err := db.SQL().QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busy); err != nil {
		t.Fatalf("PRAGMA busy_timeout error = %v", err)
	}
	if busy != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", busy)
	}
}

func TestBlobStoreOperationsAndPathSafety(t *testing.T) {
	_, blobs, _ := openTestStorage(t)
	ts := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	pngHeader := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3}
	thumbBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 4, 5}

	imgRel, thumbRel, err := blobs.SaveImage("item-123", ts, pngHeader, thumbBytes, "png")
	if err != nil {
		t.Fatalf("SaveImage error = %v", err)
	}
	if imgRel != "2026-11/item-123.png" {
		t.Fatalf("imgRel = %q, want 2026-11/item-123.png", imgRel)
	}
	if thumbRel != "2026-11/item-123_thumb.png" {
		t.Fatalf("thumbRel = %q, want 2026-11/item-123_thumb.png", thumbRel)
	}
	if !blobs.Exists(imgRel) || !blobs.Exists(thumbRel) {
		t.Fatalf("expected saved blobs to exist")
	}

	gotBytes, err := blobs.ReadBytes(imgRel)
	if err != nil {
		t.Fatalf("ReadBytes error = %v", err)
	}
	if string(gotBytes) != string(pngHeader) {
		t.Fatalf("ReadBytes mismatch")
	}

	dataURI, err := blobs.ReadDataURI(thumbRel)
	if err != nil {
		t.Fatalf("ReadDataURI error = %v", err)
	}
	wantPrefix := "data:image/png;base64,"
	if !strings.HasPrefix(dataURI, wantPrefix) {
		t.Fatalf("dataURI = %q, want prefix %q", dataURI, wantPrefix)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURI, wantPrefix))
	if err != nil || string(decoded) != string(thumbBytes) {
		t.Fatalf("decoded dataURI mismatch: err=%v", err)
	}

	// Path traversal / unsafe ID checks.
	for _, bad := range []string{"", "../etc/passwd", "/abs/path.png", `\abs\path.png`, `C:\abs\path.png`, "C:rel.png", "2026-11/../../secret"} {
		if _, err := blobs.ResolvePath(bad); err == nil {
			t.Fatalf("expected ResolvePath(%q) to fail", bad)
		}
	}
	if _, _, err := blobs.SaveImage("../evil", ts, pngHeader, nil, "png"); err == nil {
		t.Fatalf("expected SaveImage with traversal ID to fail")
	}

	if err := blobs.Delete(imgRel, thumbRel); err != nil {
		t.Fatalf("Delete error = %v", err)
	}
	if blobs.Exists(imgRel) || blobs.Exists(thumbRel) {
		t.Fatalf("expected blobs to be deleted")
	}
}

func TestClipboardRepoSaveDedupAndUpdates(t *testing.T) {
	db, blobs, _ := openTestStorage(t)
	repo := NewClipboardRepo(db, blobs)
	ctx := context.Background()

	t1 := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	item1, err := repo.Save(ctx, domain.ClipboardItem{
		ContentType:   domain.ContentTypeText,
		ContentKind:   domain.ContentKindURL,
		TextContent:   "https://example.com/docs?q=1",
		Preview:       "https://example.com/docs?q=1",
		ContentHash:   "hash-url-1",
		ByteSize:      28,
		CharCount:     28,
		LineCount:     1,
		SourceApp:     "com.apple.Safari",
		SourceAppName: "Safari",
		CreatedAt:     t1,
		UpdatedAt:     t1,
	}, true)
	if err != nil {
		t.Fatalf("Save item1 error = %v", err)
	}

	// Duplicate save with deduplicate=true should update existing row instead of inserting.
	t2 := t1.Add(5 * time.Minute)
	deduped, err := repo.Save(ctx, domain.ClipboardItem{
		ContentType:   domain.ContentTypeText,
		ContentKind:   domain.ContentKindURL,
		TextContent:   "https://example.com/docs?q=1",
		Preview:       "https://example.com/docs?q=1",
		ContentHash:   "hash-url-1",
		SourceApp:     "com.google.Chrome",
		SourceAppName: "Chrome",
		CreatedAt:     t2,
		UpdatedAt:     t2,
	}, true)
	if err != nil {
		t.Fatalf("Save deduped error = %v", err)
	}
	if deduped.ID != item1.ID {
		t.Fatalf("deduped.ID = %q, want %q", deduped.ID, item1.ID)
	}
	if deduped.UseCount != 1 {
		t.Fatalf("deduped.UseCount = %d, want 1", deduped.UseCount)
	}
	if !deduped.UpdatedAt.After(t1) {
		t.Fatalf("expected UpdatedAt (%v) > t1 (%v)", deduped.UpdatedAt, t1)
	}

	cnt, err := repo.Count(ctx, domain.ClipboardFilter{})
	if err != nil || cnt != 1 {
		t.Fatalf("Count = %d (err=%v), want 1", cnt, err)
	}

	// Saving with deduplicate=false creates a second row.
	_, err = repo.Save(ctx, domain.ClipboardItem{
		ContentType: domain.ContentTypeText,
		ContentKind: domain.ContentKindURL,
		TextContent: "https://example.com/docs?q=1",
		Preview:     "https://example.com/docs?q=1",
		ContentHash: "hash-url-1",
		CreatedAt:   t2.Add(time.Minute),
		UpdatedAt:   t2.Add(time.Minute),
	}, false)
	if err != nil {
		t.Fatalf("Save non-dedup error = %v", err)
	}
	if cnt, _ := repo.Count(ctx, domain.ClipboardFilter{}); cnt != 2 {
		t.Fatalf("Count = %d, want 2", cnt)
	}

	// Pin, Favorite, IncrementUseCount.
	if err := repo.SetPinned(ctx, item1.ID, true); err != nil {
		t.Fatalf("SetPinned error = %v", err)
	}
	if err := repo.SetFavorite(ctx, item1.ID, true); err != nil {
		t.Fatalf("SetFavorite error = %v", err)
	}
	if err := repo.IncrementUseCount(ctx, item1.ID); err != nil {
		t.Fatalf("IncrementUseCount error = %v", err)
	}

	got, err := repo.GetByID(ctx, item1.ID)
	if err != nil {
		t.Fatalf("GetByID error = %v", err)
	}
	if !got.Pinned || !got.Favorite || got.UseCount != 2 || got.LastUsedAt == nil {
		t.Fatalf("unexpected updated item: %+v", got)
	}

	if err := repo.SetPinned(ctx, "missing-id", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing SetPinned, got %v", err)
	}
}

func TestClipboardRepoFTSSearchAndFilters(t *testing.T) {
	db, blobs, _ := openTestStorage(t)
	repo := NewClipboardRepo(db, blobs)
	ctx := context.Background()

	base := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	items := []domain.ClipboardItem{
		{
			ID:            "c1",
			ContentType:   domain.ContentTypeText,
			ContentKind:   domain.ContentKindCode,
			TextContent:   `func helloWorld() { return "C++" }`,
			Preview:       `func helloWorld() { return "C++" }`,
			ContentHash:   "h1",
			ByteSize:      34,
			SourceApp:     "com.microsoft.VSCode",
			SourceAppName: "VS Code",
			CreatedAt:     base,
			UpdatedAt:     base,
		},
		{
			ID:            "c2",
			ContentType:   domain.ContentTypeHTML,
			ContentKind:   domain.ContentKindURL,
			TextContent:   "https://cliphub.dev/search?q=alpha&tag=beta",
			HTMLContent:   "<a href='https://cliphub.dev'>link</a>",
			Preview:       "https://cliphub.dev/search?q=alpha&tag=beta",
			ContentHash:   "h2",
			ByteSize:      80,
			SourceApp:     "com.apple.Safari",
			SourceAppName: "Safari",
			Pinned:        true,
			CreatedAt:     base.Add(time.Minute),
			UpdatedAt:     base.Add(time.Minute),
		},
		{
			ID:            "c3",
			ContentType:   domain.ContentTypeFiles,
			ContentKind:   domain.ContentKindPath,
			Preview:       "report---final.pdf",
			ContentHash:   "h3",
			ByteSize:      120,
			Files:         []domain.FileEntry{{Path: "/tmp/report---final.pdf", Name: "report---final.pdf", Size: 120}},
			SourceApp:     "com.apple.finder",
			SourceAppName: "Finder",
			Favorite:      true,
			CreatedAt:     base.Add(2 * time.Minute),
			UpdatedAt:     base.Add(2 * time.Minute),
		},
	}
	for _, it := range items {
		if _, err := repo.Save(ctx, it, false); err != nil {
			t.Fatalf("Save(%s) error = %v", it.ID, err)
		}
	}

	// Normal FTS5 prefix search + sourceApp search.
	res, err := repo.List(ctx, domain.ClipboardFilter{Query: "hello"})
	if err != nil || len(res) != 1 || res[0].ID != "c1" {
		t.Fatalf("FTS 'hello' = %+v, err=%v", res, err)
	}
	res, err = repo.List(ctx, domain.ClipboardFilter{Query: "Safari"})
	if err != nil || len(res) != 1 || res[0].ID != "c2" {
		t.Fatalf("FTS sourceAppName search = %+v, err=%v", res, err)
	}

	// Special-character queries must never trigger FTS5 syntax errors.
	specialQueries := []string{
		`C++`,
		`"unclosed quote`,
		`https://cliphub.dev/search?q=alpha&tag=beta`,
		`AND OR NOT (foo*)`,
		`---`,
		`a:b ^$[]{}`,
	}
	for _, q := range specialQueries {
		if _, err := repo.List(ctx, domain.ClipboardFilter{Query: q}); err != nil {
			t.Fatalf("special query %q failed: %v", q, err)
		}
	}
	res, err = repo.List(ctx, domain.ClipboardFilter{Query: "---"})
	if err != nil || len(res) != 1 || res[0].ID != "c3" {
		t.Fatalf("LIKE fallback '---' = %+v, err=%v", res, err)
	}

	// Update sourceAppName via dedup Save and verify FTS trigger synced.
	if _, err := repo.Save(ctx, domain.ClipboardItem{
		ContentType:   domain.ContentTypeHTML,
		ContentKind:   domain.ContentKindURL,
		TextContent:   "https://cliphub.dev/search?q=alpha&tag=beta",
		Preview:       "https://cliphub.dev/search?q=alpha&tag=beta",
		ContentHash:   "h2",
		SourceAppName: "Firefox",
		UpdatedAt:     base.Add(3 * time.Minute),
	}, true); err != nil {
		t.Fatalf("dedup Save error = %v", err)
	}
	res, err = repo.List(ctx, domain.ClipboardFilter{Query: "Firefox"})
	if err != nil || len(res) != 1 || res[0].ID != "c2" {
		t.Fatalf("FTS after update trigger = %+v, err=%v", res, err)
	}

	// Filter combinations.
	res, err = repo.List(ctx, domain.ClipboardFilter{
		ContentTypes: []domain.ContentType{domain.ContentTypeHTML},
		PinnedOnly:   true,
	})
	if err != nil || len(res) != 1 || res[0].ID != "c2" {
		t.Fatalf("filter by type+pinned = %+v, err=%v", res, err)
	}
	res, err = repo.List(ctx, domain.ClipboardFilter{SourceApp: "Finder", FavoriteOnly: true})
	if err != nil || len(res) != 1 || res[0].ID != "c3" {
		t.Fatalf("filter by sourceApp+favorite = %+v, err=%v", res, err)
	}

	// Time window filter.
	start := base.Add(30 * time.Second)
	end := base.Add(90 * time.Second)
	cnt, err := repo.Count(ctx, domain.ClipboardFilter{StartTime: &start, EndTime: &end})
	if err != nil || cnt != 1 {
		t.Fatalf("time window count = %d (err=%v), want 1", cnt, err)
	}

	// Delete item and ensure FTS trigger removed it.
	if err := repo.Delete(ctx, "c2"); err != nil {
		t.Fatalf("Delete(c2) error = %v", err)
	}
	res, err = repo.List(ctx, domain.ClipboardFilter{Query: "portal"})
	if err != nil || len(res) != 0 {
		t.Fatalf("expected 0 results after delete, got %d (err=%v)", len(res), err)
	}
}

func TestClipboardRepoPruneClearAndStats(t *testing.T) {
	db, blobs, _ := openTestStorage(t)
	repo := NewClipboardRepo(db, blobs)
	ctx := context.Background()

	now := time.Now().UTC()
	saveWithBlob := func(id string, created time.Time, pinned, fav bool, app string) {
		imgRel, thumbRel, err := blobs.SaveImage(id, created, []byte("img-"+id), []byte("thumb-"+id), "png")
		if err != nil {
			t.Fatalf("SaveImage(%s) error = %v", id, err)
		}
		_, err = repo.Save(ctx, domain.ClipboardItem{
			ID:            id,
			ContentType:   domain.ContentTypeImage,
			ContentKind:   domain.ContentKindPlain,
			ImagePath:     imgRel,
			ThumbnailPath: thumbRel,
			ImageWidth:    100,
			ImageHeight:   100,
			ImageFormat:   "png",
			Preview:       "Image " + id,
			ContentHash:   "hash-" + id,
			ByteSize:      1024,
			SourceApp:     app,
			SourceAppName: app,
			Pinned:        pinned,
			Favorite:      fav,
			CreatedAt:     created,
			UpdatedAt:     created,
		}, false)
		if err != nil {
			t.Fatalf("Save(%s) error = %v", id, err)
		}
	}

	saveWithBlob("old-unpinned", now.AddDate(0, 0, -40), false, false, "AppA")
	saveWithBlob("old-pinned", now.AddDate(0, 0, -40), true, false, "AppA")
	saveWithBlob("recent-fav", now.Add(-3*time.Hour), false, true, "AppB")
	saveWithBlob("recent-1", now.Add(-2*time.Hour), false, false, "AppB")
	saveWithBlob("recent-2", now.Add(-1*time.Hour), false, false, "AppC")

	// Stats before prune.
	stats, err := repo.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats error = %v", err)
	}
	if stats.TotalItems != 5 || stats.PinnedCount != 1 || stats.FavoriteCount != 1 || stats.TotalBytes != 5*1024 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if stats.ByContentType[domain.ContentTypeImage] != 5 {
		t.Fatalf("ByContentType = %+v", stats.ByContentType)
	}

	// Prune with MaxAgeDays=30 and MaxItems=3, keeping pinned and favorites.
	deleted, err := repo.Prune(ctx, domain.RetentionSettings{
		MaxItems:      3,
		MaxAgeDays:    30,
		KeepPinned:    true,
		KeepFavorites: true,
	})
	if err != nil {
		t.Fatalf("Prune error = %v", err)
	}
	// old-unpinned deleted by age; then 4 remain -> recent-1 (oldest unprotected) deleted by MaxItems=3.
	if deleted != 2 {
		t.Fatalf("Prune deleted = %d, want 2", deleted)
	}
	if blobs.Exists(fmt.Sprintf("%s/old-unpinned.png", now.AddDate(0, 0, -40).Format("2006-01"))) {
		t.Fatalf("expected old-unpinned blob to be removed")
	}
	if blobs.Exists(fmt.Sprintf("%s/recent-1.png", now.Add(-2*time.Hour).Format("2006-01"))) {
		t.Fatalf("expected recent-1 blob to be removed")
	}
	if !blobs.Exists(fmt.Sprintf("%s/old-pinned.png", now.AddDate(0, 0, -40).Format("2006-01"))) {
		t.Fatalf("expected old-pinned blob to remain")
	}

	// ClearHistory keeping pinned & favorites should only delete recent-2.
	cleared, err := repo.ClearHistory(ctx, true, true)
	if err != nil {
		t.Fatalf("ClearHistory error = %v", err)
	}
	if cleared != 1 {
		t.Fatalf("ClearHistory cleared = %d, want 1", cleared)
	}
	remaining, _ := repo.Count(ctx, domain.ClipboardFilter{})
	if remaining != 2 {
		t.Fatalf("remaining after ClearHistory = %d, want 2", remaining)
	}

	// ClearHistory keeping nothing removes everything including blobs.
	clearedAll, err := repo.ClearHistory(ctx, false, false)
	if err != nil || clearedAll != 2 {
		t.Fatalf("ClearHistory(false,false) = %d (err=%v), want 2", clearedAll, err)
	}
}

func TestCommandRepoCRUDSeedAndImportExport(t *testing.T) {
	db, _, _ := openTestStorage(t)
	repo := NewCommandRepo(db)
	ctx := context.Background()

	// Seed defaults twice to verify idempotency.
	if err := repo.SeedDefaults(ctx); err != nil {
		t.Fatalf("SeedDefaults(1) error = %v", err)
	}
	if err := repo.SeedDefaults(ctx); err != nil {
		t.Fatalf("SeedDefaults(2) error = %v", err)
	}

	folders, err := repo.ListFolders(ctx)
	if err != nil {
		t.Fatalf("ListFolders error = %v", err)
	}
	if len(folders) != 4 {
		t.Fatalf("seeded folders = %d, want 4", len(folders))
	}

	cmds, err := repo.ListCommands(ctx, "")
	if err != nil {
		t.Fatalf("ListCommands error = %v", err)
	}
	if len(cmds) < 6 {
		t.Fatalf("seeded commands = %d, want >= 6", len(cmds))
	}

	// Verify all 4 CommandKinds are represented in seeded commands.
	kinds := make(map[domain.CommandKind]bool)
	for _, c := range cmds {
		kinds[c.Kind] = true
	}
	for _, wantKind := range []domain.CommandKind{
		domain.CommandKindSnippet,
		domain.CommandKindTemplate,
		domain.CommandKindScript,
		domain.CommandKindAction,
	} {
		if !kinds[wantKind] {
			t.Fatalf("seeded commands missing kind %q", wantKind)
		}
	}

	// Folder CRUD.
	customFolder, err := repo.CreateFolder(ctx, domain.CommandFolder{
		Name:      "Custom",
		ParentID:  folders[0].ID,
		Icon:      "star",
		Color:     "#ef4444",
		SortOrder: 10,
	})
	if err != nil {
		t.Fatalf("CreateFolder error = %v", err)
	}
	customFolder.Name = "Custom Renamed"
	updatedFolder, err := repo.UpdateFolder(ctx, customFolder)
	if err != nil || updatedFolder.Name != "Custom Renamed" {
		t.Fatalf("UpdateFolder = %+v, err=%v", updatedFolder, err)
	}

	// Command CRUD.
	createdCmd, err := repo.CreateCommand(ctx, domain.Command{
		FolderID:       customFolder.ID,
		Name:           "My HTTP Hook",
		Description:    "Posts clipboard",
		Kind:           domain.CommandKindAction,
		ActionKind:     domain.ActionKindHTTP,
		ActionTarget:   "https://example.org/hook",
		ActionMethod:   "POST",
		ActionHeaders:  map[string]string{"X-Test": "1"},
		ActionBody:     `{"text":"{{clipboard}}"}`,
		TimeoutSeconds: 5,
		Fields: []domain.FormField{
			{Name: "token", Label: "Token", Type: domain.FormFieldText, Required: true},
		},
		Triggers: []domain.TriggerRule{
			{ID: "t1", Type: domain.TriggerTypeHotkey, Enabled: true, Hotkey: "Alt+1"},
		},
		Tags:    []string{"http", "custom"},
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateCommand error = %v", err)
	}
	if createdCmd.ActionHeaders["X-Test"] != "1" || len(createdCmd.Fields) != 1 || len(createdCmd.Triggers) != 1 {
		t.Fatalf("unexpected created command fields: %+v", createdCmd)
	}

	if err := repo.IncrementCommandUse(ctx, createdCmd.ID); err != nil {
		t.Fatalf("IncrementCommandUse error = %v", err)
	}
	createdCmd.Name = "My Updated Hook"
	updatedCmd, err := repo.UpdateCommand(ctx, createdCmd)
	if err != nil || updatedCmd.Name != "My Updated Hook" || updatedCmd.UseCount != 1 {
		t.Fatalf("UpdateCommand = %+v, err=%v", updatedCmd, err)
	}

	inFolder, err := repo.ListCommands(ctx, customFolder.ID)
	if err != nil || len(inFolder) != 1 || inFolder[0].ID != createdCmd.ID {
		t.Fatalf("ListCommands(customFolder) = %+v, err=%v", inFolder, err)
	}

	// Export & Import into a fresh DB.
	bundleBytes, err := repo.ExportCommands(ctx)
	if err != nil {
		t.Fatalf("ExportCommands error = %v", err)
	}

	db2, _, _ := openTestStorage(t)
	repo2 := NewCommandRepo(db2)
	imported, err := repo2.ImportCommands(ctx, bundleBytes)
	if err != nil {
		t.Fatalf("ImportCommands error = %v", err)
	}
	if imported != len(cmds)+1 {
		t.Fatalf("ImportCommands = %d, want %d", imported, len(cmds)+1)
	}
	gotImported, err := repo2.GetCommand(ctx, createdCmd.ID)
	if err != nil || gotImported.Name != "My Updated Hook" || gotImported.FolderID != customFolder.ID {
		t.Fatalf("GetCommand after import = %+v, err=%v", gotImported, err)
	}

	// Deleting folder clears folder_id on commands via ON DELETE SET NULL.
	if err := repo.DeleteFolder(ctx, customFolder.ID); err != nil {
		t.Fatalf("DeleteFolder error = %v", err)
	}
	afterFolderDelete, err := repo.GetCommand(ctx, createdCmd.ID)
	if err != nil || afterFolderDelete.FolderID != "" {
		t.Fatalf("expected FolderID cleared after DeleteFolder, got %q (err=%v)", afterFolderDelete.FolderID, err)
	}

	if err := repo.DeleteCommand(ctx, createdCmd.ID); err != nil {
		t.Fatalf("DeleteCommand error = %v", err)
	}
	if _, err := repo.GetCommand(ctx, createdCmd.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after DeleteCommand, got %v", err)
	}
}

func TestLogRepoAndSettingsRepo(t *testing.T) {
	db, _, _ := openTestStorage(t)
	logRepo := NewLogRepo(db)
	settingsRepo := NewSettingsRepo(db)
	ctx := context.Background()

	// Settings default fallback when unset.
	def, err := settingsRepo.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings default error = %v", err)
	}
	if def.Hotkeys.ToggleWindow != "Alt+X" || def.Paste.DefaultBehavior != domain.CopyOnly || def.Retention.MaxItems != 1000 || !def.Appearance.CompactMode {
		t.Fatalf("unexpected default settings: %+v", def)
	}

	def.Appearance.Theme = domain.ThemeDark
	def.Privacy.IncognitoMode = true
	def.Privacy.IgnoredApps = append(def.Privacy.IgnoredApps, "com.example.secret")
	saved, err := settingsRepo.SaveSettings(ctx, def)
	if err != nil {
		t.Fatalf("SaveSettings error = %v", err)
	}
	reloaded, err := settingsRepo.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings reload error = %v", err)
	}
	if reloaded.Appearance.Theme != domain.ThemeDark || !reloaded.Privacy.IncognitoMode || saved.UpdatedAt.IsZero() {
		t.Fatalf("unexpected reloaded settings: %+v", reloaded)
	}

	// Execution logs CRUD + PruneLogs.
	now := time.Now().UTC()
	entries := []domain.ExecutionLog{
		{
			ID:            "log-old",
			CommandID:     "cmd-1",
			CommandName:   "Cmd 1",
			TriggerType:   domain.TriggerTypeManual,
			Status:        domain.ExecutionStatusSuccess,
			InputPreview:  "abc",
			OutputPreview: "ABC",
			DurationMs:    12,
			CreatedAt:     now.AddDate(0, 0, -20),
		},
		{
			ID:          "log-2",
			CommandID:   "cmd-1",
			CommandName: "Cmd 1",
			TriggerType: domain.TriggerTypeHotkey,
			Status:      domain.ExecutionStatusError,
			Error:       "boom",
			ExitCode:    1,
			DurationMs:  25,
			CreatedAt:   now.Add(-2 * time.Minute),
		},
		{
			ID:            "log-3",
			CommandID:     "cmd-2",
			CommandName:   "Cmd 2",
			TriggerType:   domain.TriggerTypeKeywordRewrite,
			Status:        domain.ExecutionStatusSuccess,
			OutputPreview: "clean",
			DurationMs:    4,
			CreatedAt:     now.Add(-1 * time.Minute),
		},
	}
	for _, e := range entries {
		if _, err := logRepo.AppendLog(ctx, e); err != nil {
			t.Fatalf("AppendLog(%s) error = %v", e.ID, err)
		}
	}

	allLogs, err := logRepo.ListLogs(ctx, "", 10, 0)
	if err != nil || len(allLogs) != 3 || allLogs[0].ID != "log-3" {
		t.Fatalf("ListLogs = %+v, err=%v", allLogs, err)
	}
	cmd1Logs, err := logRepo.ListLogs(ctx, "cmd-1", 10, 0)
	if err != nil || len(cmd1Logs) != 2 {
		t.Fatalf("ListLogs(cmd-1) = %+v, err=%v", cmd1Logs, err)
	}

	pruned, err := logRepo.PruneLogs(ctx, 1, 10)
	if err != nil {
		t.Fatalf("PruneLogs error = %v", err)
	}
	if pruned != 2 {
		t.Fatalf("PruneLogs deleted = %d, want 2", pruned)
	}
	afterPrune, _ := logRepo.ListLogs(ctx, "", 10, 0)
	if len(afterPrune) != 1 || afterPrune[0].ID != "log-3" {
		t.Fatalf("expected only log-3 after prune, got %+v", afterPrune)
	}

	if err := logRepo.ClearLogs(ctx); err != nil {
		t.Fatalf("ClearLogs error = %v", err)
	}
	afterClear, _ := logRepo.ListLogs(ctx, "", 10, 0)
	if len(afterClear) != 0 {
		t.Fatalf("expected 0 logs after ClearLogs, got %d", len(afterClear))
	}
}

func TestSeededCommandsCompatibleWithRunner(t *testing.T) {
	db, _, _ := openTestStorage(t)
	repo := NewCommandRepo(db)
	ctx := context.Background()

	if err := repo.SeedDefaults(ctx); err != nil {
		t.Fatalf("SeedDefaults error = %v", err)
	}

	cmds, err := repo.ListCommands(ctx, "")
	if err != nil {
		t.Fatalf("ListCommands error = %v", err)
	}

	validModes := map[string]bool{
		"":        true,
		"paste":   true,
		"copy":    true,
		"rewrite": true,
		"notify":  true,
		"none":    true,
	}
	byID := make(map[string]domain.Command, len(cmds))
	for _, cmd := range cmds {
		byID[cmd.ID] = cmd
		if !validModes[cmd.OutputMode] {
			t.Fatalf("command %q has unsupported OutputMode %q", cmd.ID, cmd.OutputMode)
		}
		if cmd.Kind == domain.CommandKindSnippet && strings.Contains(cmd.Content, "{{") {
			t.Fatalf("snippet command %q unexpectedly contains template syntax: %q", cmd.ID, cmd.Content)
		}
	}

	r := runner.NewRunner(nil, nil, nil, nil)

	tests := []struct {
		id         string
		clipboard  string
		formValues map[string]string
		wantExact  string
		wantSubstr string
	}{
		{
			id:        "cmd-clean-tracking-url",
			clipboard: "https://example.com/path?utm_source=x&keep=1&fbclid=abc&gclid=xyz#frag",
			wantExact: "https://example.com/path?keep=1#frag",
		},
		{
			id:        "cmd-format-json",
			clipboard: `{"b":2,"a":1}`,
			wantExact: "{\n  \"b\": 2,\n  \"a\": 1\n}",
		},
		{
			id:        "cmd-markdown-code-fence",
			clipboard: "fmt.Println(\"hi\")",
			wantExact: "```\nfmt.Println(\"hi\")\n```",
		},
		{
			id:         "cmd-runtime-note-template",
			clipboard:  "body",
			formValues: map[string]string{"title": "Standup", "priority": "High"},
			wantSubstr: "# Standup",
		},
		{
			id:         "cmd-pr-review-checklist",
			wantSubstr: "Review Checklist",
		},
	}

	for _, tc := range tests {
		cmd, ok := byID[tc.id]
		if !ok {
			t.Fatalf("missing seeded command %q", tc.id)
		}
		res, err := r.Execute(ctx, runner.ExecutionRequest{
			Command:       cmd,
			ClipboardText: tc.clipboard,
			FormValues:    tc.formValues,
			DryRun:        true,
		})
		if err != nil {
			t.Fatalf("Execute(%q) error = %v (result=%+v)", tc.id, err, res)
		}
		if res.Status != domain.ExecutionStatusSuccess {
			t.Fatalf("Execute(%q) status = %q, error = %q", tc.id, res.Status, res.Error)
		}
		if tc.wantExact != "" && res.Output != tc.wantExact {
			t.Fatalf("Execute(%q) output = %q, want %q", tc.id, res.Output, tc.wantExact)
		}
		if tc.wantSubstr != "" && !strings.Contains(res.Output, tc.wantSubstr) {
			t.Fatalf("Execute(%q) output = %q, want substring %q", tc.id, res.Output, tc.wantSubstr)
		}
	}
}
