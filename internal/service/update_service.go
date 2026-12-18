package service

import "context"

// UpdateInfo describes the latest available ClipHub release relative to the running version.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseName    string `json:"releaseName,omitempty"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	PublishedAt    string `json:"publishedAt,omitempty"`
	CheckedAt      string `json:"checkedAt"`
}

// UpdateService exposes release update checks and cached update status to the frontend.
type UpdateService struct {
	c *Container
}

// CheckForUpdates queries GitHub Releases for a newer version, updates cached status,
// and emits an "update:checked" event.
func (s *UpdateService) CheckForUpdates() (*UpdateInfo, error) {
	return s.c.checkForUpdates(context.Background())
}

// GetUpdateStatus returns the most recent successful update check result, or nil if none yet.
func (s *UpdateService) GetUpdateStatus() *UpdateInfo {
	return s.c.getUpdateStatus()
}
