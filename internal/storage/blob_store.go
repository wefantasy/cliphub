package storage

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const blobsSubdir = "blobs"

// BlobStore manages binary image assets and generated thumbnails under <dataDir>/blobs/.
type BlobStore struct {
	baseDir string
}

// NewBlobStore creates a BlobStore rooted at <dataDir>/blobs and ensures the directory exists.
func NewBlobStore(dataDir string) (*BlobStore, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("storage: dataDir must not be empty")
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("storage: resolve dataDir: %w", err)
	}
	baseDir := filepath.Join(absDataDir, blobsSubdir)
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create blobs directory: %w", err)
	}
	return &BlobStore{baseDir: baseDir}, nil
}

// BaseDir returns the absolute path to the blobs directory.
func (s *BlobStore) BaseDir() string {
	return s.baseDir
}

// ResolvePath validates and resolves a relative blob path within the blobs directory.
// It rejects empty paths, absolute paths, and any path traversal escaping baseDir.
func (s *BlobStore) ResolvePath(relPath string) (string, error) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" {
		return "", errors.New("storage: blob path is empty")
	}
	if filepath.IsAbs(trimmed) ||
		filepath.VolumeName(trimmed) != "" ||
		strings.HasPrefix(trimmed, "/") ||
		strings.HasPrefix(trimmed, `\`) ||
		hasWindowsDrivePrefix(trimmed) {
		return "", fmt.Errorf("storage: blob path %q must be relative", relPath)
	}
	cleaned := filepath.Clean(filepath.FromSlash(trimmed))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("storage: invalid blob path %q", relPath)
	}
	full := filepath.Join(s.baseDir, cleaned)
	rel, err := filepath.Rel(s.baseDir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("storage: blob path %q escapes base directory", relPath)
	}
	return full, nil
}

// SaveImage stores the primary image bytes and optional thumbnail bytes under YYYY-MM/<id>.<ext>
// and returns their relative paths (forward-slash normalized for cross-platform DB portability).
func (s *BlobStore) SaveImage(id string, createdAt time.Time, imageBytes []byte, thumbBytes []byte, ext string) (imageRelPath string, thumbRelPath string, err error) {
	safeID, err := sanitizeBlobID(id)
	if err != nil {
		return "", "", err
	}
	if len(imageBytes) == 0 && len(thumbBytes) == 0 {
		return "", "", errors.New("storage: cannot save empty image and thumbnail")
	}

	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	monthDir := createdAt.UTC().Format("2006-01")
	targetDir := filepath.Join(s.baseDir, monthDir)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", "", fmt.Errorf("storage: create blob month dir: %w", err)
	}

	normExt := normalizeImageExt(ext)

	if len(imageBytes) > 0 {
		rel := filepath.ToSlash(filepath.Join(monthDir, safeID+normExt))
		full, err := s.ResolvePath(rel)
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(full, imageBytes, 0o644); err != nil {
			return "", "", fmt.Errorf("storage: write image blob: %w", err)
		}
		imageRelPath = rel
	}

	if len(thumbBytes) > 0 {
		rel := filepath.ToSlash(filepath.Join(monthDir, safeID+"_thumb.png"))
		full, err := s.ResolvePath(rel)
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(full, thumbBytes, 0o644); err != nil {
			return "", "", fmt.Errorf("storage: write thumbnail blob: %w", err)
		}
		thumbRelPath = rel
	}

	return imageRelPath, thumbRelPath, nil
}

// ReadBytes reads the raw bytes of a stored blob given its relative path.
func (s *BlobStore) ReadBytes(relPath string) ([]byte, error) {
	full, err := s.ResolvePath(relPath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, fmt.Errorf("storage: read blob %q: %w", relPath, err)
	}
	return data, nil
}

// ReadDataURI reads a stored blob and encodes it as a base64 data URI (e.g. data:image/png;base64,...).
func (s *BlobStore) ReadDataURI(relPath string) (string, error) {
	data, err := s.ReadBytes(relPath)
	if err != nil {
		return "", err
	}
	mimeType := mimeFromExt(filepath.Ext(relPath))
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// Exists reports whether a blob exists on disk at the given relative path.
func (s *BlobStore) Exists(relPath string) bool {
	full, err := s.ResolvePath(relPath)
	if err != nil {
		return false
	}
	info, err := os.Stat(full)
	return err == nil && !info.IsDir()
}

// Delete removes one or more stored blob files by relative path.
// Empty paths and non-existent files are ignored; empty month subdirectories are pruned.
func (s *BlobStore) Delete(relPaths ...string) error {
	var firstErr error
	parentDirs := make(map[string]struct{})
	for _, rel := range relPaths {
		if strings.TrimSpace(rel) == "" {
			continue
		}
		full, err := s.ResolvePath(rel)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
			if firstErr == nil {
				firstErr = fmt.Errorf("storage: remove blob %q: %w", rel, err)
			}
			continue
		}
		dir := filepath.Dir(full)
		if dir != s.baseDir {
			parentDirs[dir] = struct{}{}
		}
	}
	for dir := range parentDirs {
		// Remove directory only if empty; ignore errors when non-empty.
		_ = os.Remove(dir)
	}
	return firstErr
}

func sanitizeBlobID(id string) (string, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return "", errors.New("storage: blob id must not be empty")
	}
	for _, r := range trimmed {
		isSafe := (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_'
		if !isSafe {
			return "", fmt.Errorf("storage: invalid character %q in blob id", r)
		}
	}
	return trimmed, nil
}

func normalizeImageExt(ext string) string {
	clean := strings.ToLower(strings.TrimSpace(ext))
	clean = strings.TrimPrefix(clean, ".")
	switch clean {
	case "", "png":
		return ".png"
	case "jpg", "jpeg":
		return ".jpg"
	case "gif":
		return ".gif"
	case "webp":
		return ".webp"
	case "bmp":
		return ".bmp"
	case "tif", "tiff":
		return ".tiff"
	default:
		return ".png"
	}
}

func mimeFromExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"
	default:
		return ""
	}
}

func hasWindowsDrivePrefix(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z'))
}
