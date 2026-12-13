package service

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/runner"
	"github.com/wefantasy/cliphub/internal/storage"
	"github.com/wefantasy/cliphub/internal/template"
)

// CommandService exposes command CRUD, form extraction, execution, testing, logs, and import/export.
type CommandService struct {
	c *Container
}

// ListFolders returns all configured command folders.
func (s *CommandService) ListFolders() ([]domain.CommandFolder, error) {
	folders, err := s.c.cmdRepo.ListFolders(context.Background())
	if err != nil {
		return nil, err
	}
	if folders == nil {
		folders = []domain.CommandFolder{}
	}
	return folders, nil
}

// SaveFolder creates or updates a command folder.
func (s *CommandService) SaveFolder(folder domain.CommandFolder) (*domain.CommandFolder, error) {
	ctx := context.Background()
	var saved domain.CommandFolder
	var err error
	if strings.TrimSpace(folder.ID) == "" {
		saved, err = s.c.cmdRepo.CreateFolder(ctx, folder)
	} else {
		saved, err = s.c.cmdRepo.UpdateFolder(ctx, folder)
		if errors.Is(err, storage.ErrNotFound) {
			saved, err = s.c.cmdRepo.CreateFolder(ctx, folder)
		}
	}
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// DeleteFolder deletes a command folder by ID.
func (s *CommandService) DeleteFolder(id string) error {
	return s.c.cmdRepo.DeleteFolder(context.Background(), id)
}

// ListCommands returns all saved commands.
func (s *CommandService) ListCommands() ([]domain.Command, error) {
	cmds, err := s.c.cmdRepo.ListCommands(context.Background(), "")
	if err != nil {
		return nil, err
	}
	if cmds == nil {
		cmds = []domain.Command{}
	}
	return cmds, nil
}

// SaveCommand creates or updates a command and reloads the automation engine & hotkeys.
func (s *CommandService) SaveCommand(cmd domain.Command) (*domain.Command, error) {
	ctx := context.Background()
	var saved domain.Command
	var err error
	if strings.TrimSpace(cmd.ID) == "" {
		saved, err = s.c.cmdRepo.CreateCommand(ctx, cmd)
	} else {
		saved, err = s.c.cmdRepo.UpdateCommand(ctx, cmd)
		if errors.Is(err, storage.ErrNotFound) {
			saved, err = s.c.cmdRepo.CreateCommand(ctx, cmd)
		}
	}
	if err != nil {
		return nil, err
	}

	s.reloadAutomation(ctx)
	return &saved, nil
}

// DeleteCommand deletes a command by ID and reloads the automation engine & hotkeys.
func (s *CommandService) DeleteCommand(id string) error {
	ctx := context.Background()
	if err := s.c.cmdRepo.DeleteCommand(ctx, id); err != nil {
		return err
	}
	s.reloadAutomation(ctx)
	return nil
}

// ExtractFormFields inspects cmd for explicit fields and {{input:...}} placeholders.
func (s *CommandService) ExtractFormFields(cmd domain.Command) ([]domain.FormField, error) {
	fields := template.ExtractFormFields(cmd)
	if fields == nil {
		fields = []domain.FormField{}
	}
	return fields, nil
}

// ExecuteCommand runs the persisted command identified by id with the supplied form values.
func (s *CommandService) ExecuteCommand(id string, formValues map[string]string) (*domain.ExecutionResult, error) {
	ctx := context.Background()
	cmd, err := s.c.cmdRepo.GetCommand(ctx, id)
	if err != nil {
		return nil, err
	}

	clipText, clipHTML, sourceApp := s.c.currentClipboardContext(ctx)
	res, execErr := s.c.runner.Execute(ctx, runner.ExecutionRequest{
		Command:       cmd,
		ClipboardText: clipText,
		ClipboardHTML: clipHTML,
		FormValues:    formValues,
		TriggerType:   domain.TriggerTypeManual,
		SourceApp:     sourceApp,
	})
	if res != nil && res.Status == domain.ExecutionStatusSuccess {
		_ = s.c.cmdRepo.IncrementCommandUse(ctx, cmd.ID)
	}
	if res != nil {
		return res, nil
	}
	return nil, execErr
}

// TestCommand performs a dry-run execution of cmd against sampleClipboard without side effects or audit logs.
func (s *CommandService) TestCommand(cmd domain.Command, formValues map[string]string, sampleClipboard string) (*domain.ExecutionResult, error) {
	ctx := context.Background()
	res, err := s.c.runner.Execute(ctx, runner.ExecutionRequest{
		Command:       cmd,
		ClipboardText: sampleClipboard,
		FormValues:    formValues,
		TriggerType:   domain.TriggerTypeManual,
		DryRun:        true,
	})
	if res != nil {
		return res, nil
	}
	return nil, err
}

// ListExecutionLogs returns recent command execution audit logs.
func (s *CommandService) ListExecutionLogs(limit int) ([]domain.ExecutionLog, error) {
	logs, err := s.c.logRepo.ListLogs(context.Background(), "", limit, 0)
	if err != nil {
		return nil, err
	}
	if logs == nil {
		logs = []domain.ExecutionLog{}
	}
	return logs, nil
}

// ClearExecutionLogs deletes all stored execution audit logs.
func (s *CommandService) ClearExecutionLogs() error {
	return s.c.logRepo.ClearLogs(context.Background())
}

// ExportCommandsJSON exports all folders and commands as a portable JSON bundle string.
func (s *CommandService) ExportCommandsJSON() (string, error) {
	data, err := s.c.cmdRepo.ExportCommands(context.Background())
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ImportCommandsJSON imports folders and commands from a JSON bundle string and reloads automation rules.
func (s *CommandService) ImportCommandsJSON(raw string) (int, error) {
	ctx := context.Background()
	count, err := s.c.cmdRepo.ImportCommands(ctx, []byte(raw))
	if err != nil {
		return 0, err
	}
	s.reloadAutomation(ctx)
	return count, nil
}

func (s *CommandService) reloadAutomation(ctx context.Context) {
	if s.c.autoEngine == nil {
		return
	}
	if err := s.c.autoEngine.ReloadCommands(ctx); err != nil {
		log.Printf("cliphub: reload automation commands: %v", err)
	}
}
