package domain

import "time"

// ContentType represents the primary clipboard representation of an item.
type ContentType string

const (
	ContentTypeText  ContentType = "text"
	ContentTypeHTML  ContentType = "html"
	ContentTypeRTF   ContentType = "rtf"
	ContentTypeImage ContentType = "image"
	ContentTypeFiles ContentType = "files"
)

// ContentKind represents the semantic classification detected for a clipboard item.
type ContentKind string

const (
	ContentKindPlain ContentKind = "plain"
	ContentKindURL   ContentKind = "url"
	ContentKindColor ContentKind = "color"
	ContentKindJSON  ContentKind = "json"
	ContentKindCode  ContentKind = "code"
	ContentKindEmail ContentKind = "email"
	ContentKindPath  ContentKind = "path"
	// ContentKindImagePath marks a text item that is the path of a local image file.
	ContentKindImagePath ContentKind = "image_path"
	ContentKindMarkdown  ContentKind = "markdown"
	ContentKindXML       ContentKind = "xml"
	ContentKindPhone     ContentKind = "phone"
)

// FileEntry describes a single file or directory captured from a file-list clipboard operation.
type FileEntry struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	IsDir    bool   `json:"isDir"`
	Ext      string `json:"ext,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

// ClipboardItem represents a persisted clipboard history entry across all supported formats.
type ClipboardItem struct {
	ID            string      `json:"id"`
	ContentType   ContentType `json:"contentType"`
	ContentKind   ContentKind `json:"contentKind"`
	TextContent   string      `json:"textContent,omitempty"`
	HTMLContent   string      `json:"htmlContent,omitempty"`
	RTFContent    string      `json:"rtfContent,omitempty"`
	ImagePath     string      `json:"imagePath,omitempty"`
	ThumbnailPath string      `json:"thumbnailPath,omitempty"`
	ImageWidth    int         `json:"imageWidth,omitempty"`
	ImageHeight   int         `json:"imageHeight,omitempty"`
	ImageFormat   string      `json:"imageFormat,omitempty"`
	Files         []FileEntry `json:"files,omitempty"`
	Preview       string      `json:"preview"`
	ContentHash   string      `json:"contentHash"`
	ByteSize      int64       `json:"byteSize"`
	CharCount     int         `json:"charCount"`
	LineCount     int         `json:"lineCount"`
	SourceApp     string      `json:"sourceApp,omitempty"`
	SourceAppName string      `json:"sourceAppName,omitempty"`
	SourceTitle   string      `json:"sourceTitle,omitempty"`
	Pinned        bool        `json:"pinned"`
	Favorite      bool        `json:"favorite"`
	UseCount      int         `json:"useCount"`
	LastUsedAt    *time.Time  `json:"lastUsedAt,omitempty"`
	CreatedAt     time.Time   `json:"createdAt"`
	UpdatedAt     time.Time   `json:"updatedAt"`
	ExpiresAt     *time.Time  `json:"expiresAt,omitempty"`
}

// ClipboardFilter specifies query criteria for searching and paging clipboard history.
type ClipboardFilter struct {
	Query        string        `json:"query,omitempty"`
	ContentTypes []ContentType `json:"contentTypes,omitempty"`
	ContentKinds []ContentKind `json:"contentKinds,omitempty"`
	SourceApp    string        `json:"sourceApp,omitempty"`
	PinnedOnly   bool          `json:"pinnedOnly,omitempty"`
	FavoriteOnly bool          `json:"favoriteOnly,omitempty"`
	StartTime    *time.Time    `json:"startTime,omitempty"`
	EndTime      *time.Time    `json:"endTime,omitempty"`
	Limit        int           `json:"limit,omitempty"`
	Offset       int           `json:"offset,omitempty"`
}

// AppUsageStat summarizes clipboard capture frequency for a single source application.
type AppUsageStat struct {
	App     string `json:"app"`
	AppName string `json:"appName"`
	Count   int64  `json:"count"`
}

// ClipboardStats provides aggregate metrics over stored clipboard history.
type ClipboardStats struct {
	TotalItems    int64                 `json:"totalItems"`
	PinnedCount   int64                 `json:"pinnedCount"`
	FavoriteCount int64                 `json:"favoriteCount"`
	TotalBytes    int64                 `json:"totalBytes"`
	ByContentType map[ContentType]int64 `json:"byContentType"`
	ByContentKind map[ContentKind]int64 `json:"byContentKind"`
	TopSourceApps []AppUsageStat        `json:"topSourceApps,omitempty"`
}
