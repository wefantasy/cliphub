package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/wefantasy/cliphub/internal/clipboard"
	"github.com/wefantasy/cliphub/internal/domain"
)

// maxPreviewImageBytes bounds how large a local image file may be before it is refused for preview.
const maxPreviewImageBytes = 32 << 20

// ListItemsResult is the paginated response returned by ClipboardService.ListItems.
type ListItemsResult struct {
	Items []domain.ClipboardItem `json:"items"`
	Total int64                  `json:"total"`
}

// ClipboardService exposes clipboard history, paste stack, and incognito operations to the Wails frontend.
type ClipboardService struct {
	c *Container
}

// ListItems queries clipboard history items matching filter along with the total matching count.
func (s *ClipboardService) ListItems(filter domain.ClipboardFilter) (*ListItemsResult, error) {
	ctx := context.Background()
	items, err := s.c.clipRepo.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	total, err := s.c.clipRepo.Count(ctx, filter)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.ClipboardItem{}
	}
	return &ListItemsResult{
		Items: items,
		Total: total,
	}, nil
}

// GetItem returns a single clipboard item by ID.
func (s *ClipboardService) GetItem(id string) (*domain.ClipboardItem, error) {
	item, err := s.c.clipRepo.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// GetImageDataURI returns a base64 data URI for the stored image or thumbnail of item id.
func (s *ClipboardService) GetImageDataURI(id string, thumbnail bool) (string, error) {
	item, err := s.c.clipRepo.GetByID(context.Background(), id)
	if err != nil {
		return "", err
	}
	relPath := item.ImagePath
	if thumbnail {
		if item.ThumbnailPath != "" {
			relPath = item.ThumbnailPath
		}
	} else if relPath == "" {
		relPath = item.ThumbnailPath
	}
	if relPath == "" || s.c.blobs == nil {
		return "", nil
	}
	return s.c.blobs.ReadDataURI(relPath)
}

// GetPathImageDataURI returns a data URI for the local image file an image-path item points at.
// The path is taken from the item's own text (never from the frontend) and only readable image
// files are served; anything else returns an empty string so the UI shows "unavailable".
func (s *ClipboardService) GetPathImageDataURI(id string) (string, error) {
	item, err := s.c.clipRepo.GetByID(context.Background(), id)
	if err != nil {
		return "", err
	}
	var rawPath string
	switch {
	case item.ContentKind == domain.ContentKindImagePath && strings.TrimSpace(item.TextContent) != "":
		rawPath = item.TextContent
	case item.ContentType == domain.ContentTypeFiles && clipboard.IsSingleImageFile(item.Files):
		rawPath = item.Files[0].Path
	default:
		return "", nil
	}
	path := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rawPath), "file://"))
	if path == "" {
		return "", nil
	}
	if !clipboard.IsImageFilePath(path) {
		return "", nil
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", nil
	}
	if info.Size() > maxPreviewImageBytes {
		return "", fmt.Errorf("image file is larger than %d MiB", maxPreviewImageBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	// Only hand the webview renderable raster types it sniffs as images; anything else (TIFF, HEIC,
	// or a mislabelled file) reports unavailable instead of a broken <img>.
	mimeType := http.DetectContentType(data)
	if !strings.HasPrefix(mimeType, "image/") || mimeType == "image/tiff" {
		return "", nil
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// PasteItem activates a clipboard history item according to plainOnly and user paste behavior settings,
// optionally hiding the window before or after the action according to HideAfterAction.
func (s *ClipboardService) PasteItem(id string, plainOnly bool) error {
	ctx := context.Background()
	settings := s.c.clipSvc.GetSettings()

	if settings.Paste.DefaultBehavior == domain.CopyOnly {
		if err := s.c.clipSvc.CopyItem(ctx, id, plainOnly); err != nil {
			return err
		}
		if settings.Paste.HideAfterAction {
			s.c.hideWindowBeforePaste()
		}
		return nil
	}
	if settings.Paste.DefaultBehavior == domain.PastePlainText {
		plainOnly = true
	}

	if settings.Paste.HideAfterAction {
		s.c.hideWindowBeforePaste()
	} else {
		s.c.focusPreviousAppBeforePaste()
	}
	return s.c.clipSvc.PasteItem(ctx, id, plainOnly)
}

// CopyItem copies a clipboard history item onto the OS clipboard without simulating paste.
func (s *ClipboardService) CopyItem(id string, plainOnly bool) error {
	return s.c.clipSvc.CopyItem(context.Background(), id, plainOnly)
}

// SetPinned updates the pinned state of a clipboard item.
func (s *ClipboardService) SetPinned(id string, pinned bool) error {
	return s.c.clipRepo.SetPinned(context.Background(), id, pinned)
}

// SetFavorite updates the favorite state of a clipboard item.
func (s *ClipboardService) SetFavorite(id string, favorite bool) error {
	return s.c.clipRepo.SetFavorite(context.Background(), id, favorite)
}

// DeleteItem deletes a clipboard item by ID and emits "clipboard:deleted".
func (s *ClipboardService) DeleteItem(id string) error {
	if err := s.c.clipRepo.Delete(context.Background(), id); err != nil {
		return err
	}
	s.c.emitEvent("clipboard:deleted", id)
	return nil
}

// ClearHistory deletes clipboard history items while optionally preserving pinned/favorite items,
// and emits "clipboard:cleared".
func (s *ClipboardService) ClearHistory(keepPinned bool, keepFavorites bool) error {
	if _, err := s.c.clipRepo.ClearHistory(context.Background(), keepPinned, keepFavorites); err != nil {
		return err
	}
	s.c.emitEvent("clipboard:cleared")
	return nil
}

// GetStats returns aggregate statistics for stored clipboard history.
func (s *ClipboardService) GetStats() (*domain.ClipboardStats, error) {
	stats, err := s.c.clipRepo.Stats(context.Background())
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

// EnqueueStack appends the referenced clipboard items to the sequential paste stack.
func (s *ClipboardService) EnqueueStack(ids []string) ([]domain.ClipboardItem, error) {
	items, err := s.c.clipSvc.EnqueueStack(context.Background(), ids)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.ClipboardItem{}
	}
	return items, nil
}

// GetStack returns the current items queued in the paste stack.
func (s *ClipboardService) GetStack() ([]domain.ClipboardItem, error) {
	items := s.c.clipSvc.GetStack()
	if items == nil {
		items = []domain.ClipboardItem{}
	}
	return items, nil
}

// PopAndPasteStack pops the next item from the paste queue and pastes it into the foreground app.
func (s *ClipboardService) PopAndPasteStack() (*domain.ClipboardItem, error) {
	s.c.hideWindowBeforePaste()
	return s.c.clipSvc.PopAndPasteStack(context.Background())
}

// ReverseStack reverses the order of items in the paste queue.
func (s *ClipboardService) ReverseStack() ([]domain.ClipboardItem, error) {
	items := s.c.clipSvc.ReverseStack()
	if items == nil {
		items = []domain.ClipboardItem{}
	}
	return items, nil
}

// MoveStackItem moves the item at fromIndex to toIndex within the paste queue.
func (s *ClipboardService) MoveStackItem(fromIndex int, toIndex int) ([]domain.ClipboardItem, error) {
	items, err := s.c.clipSvc.MoveStackItem(fromIndex, toIndex)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.ClipboardItem{}
	}
	return items, nil
}

// RemoveStackItem removes the item at index from the paste queue.
func (s *ClipboardService) RemoveStackItem(index int) ([]domain.ClipboardItem, error) {
	items, err := s.c.clipSvc.RemoveStackItem(index)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.ClipboardItem{}
	}
	return items, nil
}

// ClearStack empties the sequential paste queue.
func (s *ClipboardService) ClearStack() error {
	s.c.clipSvc.ClearStack()
	return nil
}

// MergeAndPaste joins the selected items with separator and pastes the combined text.
func (s *ClipboardService) MergeAndPaste(ids []string, separator string) error {
	s.c.hideWindowBeforePaste()
	return s.c.clipSvc.MergeAndPaste(context.Background(), ids, separator)
}

// GetCurrentClipboardHash returns the content hash currently on the OS clipboard (or "" when unknown/untracked).
func (s *ClipboardService) GetCurrentClipboardHash() string {
	if s.c.clipSvc == nil {
		return ""
	}
	return s.c.clipSvc.CurrentHash()
}

// ToggleIncognito toggles incognito mode and emits "incognito:changed" via the engine observer.
func (s *ClipboardService) ToggleIncognito() (bool, error) {
	return s.c.clipSvc.ToggleIncognito(), nil
}

// GetIncognitoState reports whether incognito mode is currently active.
func (s *ClipboardService) GetIncognitoState() bool {
	return s.c.clipSvc.IsIncognito()
}
