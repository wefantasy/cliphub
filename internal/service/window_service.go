package service

// WindowService exposes main window visibility controls to the Wails frontend.
type WindowService struct {
	c *Container
}

// HideWindow hides the main application window.
func (s *WindowService) HideWindow() error {
	s.c.HideWindow()
	return nil
}

// ShowWindow shows and focuses the main application window.
func (s *WindowService) ShowWindow() error {
	s.c.ShowWindow()
	return nil
}
