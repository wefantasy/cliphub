package domain

import "time"

// CommandKind defines the execution category of a user-defined command.
type CommandKind string

const (
	CommandKindSnippet  CommandKind = "snippet"
	CommandKindTemplate CommandKind = "template"
	CommandKindScript   CommandKind = "script"
	CommandKindAction   CommandKind = "action"
)

// ScriptLang identifies the language/runtime for script commands.
type ScriptLang string

const (
	ScriptLangShell       ScriptLang = "shell"
	ScriptLangPowerShell  ScriptLang = "powershell"
	ScriptLangAppleScript ScriptLang = "applescript"
	ScriptLangPython      ScriptLang = "python"
	ScriptLangJavaScript  ScriptLang = "javascript"
)

// ActionKind identifies the built-in action performed by an action command.
type ActionKind string

const (
	ActionKindOpenURL      ActionKind = "open_url"
	ActionKindLaunchApp    ActionKind = "launch_app"
	ActionKindHTTP         ActionKind = "http"
	ActionKindSimulateKeys ActionKind = "simulate_keys"
)

// TriggerType defines how a command can be invoked.
type TriggerType string

const (
	TriggerTypeHotkey          TriggerType = "hotkey"
	TriggerTypeClipboardChange TriggerType = "clipboard_change"
	TriggerTypeKeywordRewrite  TriggerType = "keyword_rewrite"
	TriggerTypeManual          TriggerType = "manual"
)

// TriggerRule configures an automatic or shortcut trigger attached to a command.
type TriggerRule struct {
	ID           string        `json:"id"`
	Type         TriggerType   `json:"type"`
	Enabled      bool          `json:"enabled"`
	Hotkey       string        `json:"hotkey,omitempty"`
	Keyword      string        `json:"keyword,omitempty"`
	Pattern      string        `json:"pattern,omitempty"`
	ContentTypes []ContentType `json:"contentTypes,omitempty"`
	SourceApps   []string      `json:"sourceApps,omitempty"`
	AutoPaste    bool          `json:"autoPaste"`
}

// FormFieldType specifies the UI control type for parameterized command inputs.
type FormFieldType string

const (
	FormFieldText     FormFieldType = "text"
	FormFieldTextarea FormFieldType = "textarea"
	FormFieldSelect   FormFieldType = "select"
	FormFieldNumber   FormFieldType = "number"
	FormFieldCheckbox FormFieldType = "checkbox"
	FormFieldDate     FormFieldType = "date"
)

// FormField describes an interactive placeholder variable prompted before command execution.
type FormField struct {
	Name         string        `json:"name"`
	Label        string        `json:"label"`
	Type         FormFieldType `json:"type"`
	DefaultValue string        `json:"defaultValue,omitempty"`
	Placeholder  string        `json:"placeholder,omitempty"`
	Required     bool          `json:"required"`
	Options      []string      `json:"options,omitempty"`
}

// Command represents a reusable snippet, template, script, or system action.
type Command struct {
	ID             string            `json:"id"`
	FolderID       string            `json:"folderId,omitempty"`
	Name           string            `json:"name"`
	Description    string            `json:"description,omitempty"`
	Icon           string            `json:"icon,omitempty"`
	Kind           CommandKind       `json:"kind"`
	Content        string            `json:"content,omitempty"`
	ScriptLang     ScriptLang        `json:"scriptLang,omitempty"`
	RuntimeMode    string            `json:"runtimeMode,omitempty"`
	ActionKind     ActionKind        `json:"actionKind,omitempty"`
	ActionTarget   string            `json:"actionTarget,omitempty"`
	ActionMethod   string            `json:"actionMethod,omitempty"`
	ActionHeaders  map[string]string `json:"actionHeaders,omitempty"`
	ActionBody     string            `json:"actionBody,omitempty"`
	WorkingDir     string            `json:"workingDir,omitempty"`
	TimeoutSeconds int               `json:"timeoutSeconds,omitempty"`
	Fields         []FormField       `json:"fields,omitempty"`
	Triggers       []TriggerRule     `json:"triggers,omitempty"`
	OutputMode     string            `json:"outputMode,omitempty"`
	Tags           []string          `json:"tags,omitempty"`
	Enabled        bool              `json:"enabled"`
	Pinned         bool              `json:"pinned"`
	SortOrder      int               `json:"sortOrder"`
	UseCount       int               `json:"useCount"`
	LastUsedAt     *time.Time        `json:"lastUsedAt,omitempty"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

// CommandFolder organizes commands hierarchically in the UI.
type CommandFolder struct {
	ID        string    `json:"id"`
	ParentID  string    `json:"parentId,omitempty"`
	Name      string    `json:"name"`
	Icon      string    `json:"icon,omitempty"`
	Color     string    `json:"color,omitempty"`
	SortOrder int       `json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ExecutionStatus describes the terminal outcome of running a command.
type ExecutionStatus string

const (
	ExecutionStatusSuccess   ExecutionStatus = "success"
	ExecutionStatusError     ExecutionStatus = "error"
	ExecutionStatusTimeout   ExecutionStatus = "timeout"
	ExecutionStatusCancelled ExecutionStatus = "cancelled"
)

// ExecutionResult captures the immediate output and diagnostics of a command run.
type ExecutionResult struct {
	CommandID  string            `json:"commandId"`
	Status     ExecutionStatus   `json:"status"`
	Output     string            `json:"output,omitempty"`
	Error      string            `json:"error,omitempty"`
	ExitCode   int               `json:"exitCode"`
	DurationMs int64             `json:"durationMs"`
	Variables  map[string]string `json:"variables,omitempty"`
	ExecutedAt time.Time         `json:"executedAt"`
}

// ExecutionLog persists an audit record for a command execution.
type ExecutionLog struct {
	ID            string          `json:"id"`
	CommandID     string          `json:"commandId"`
	CommandName   string          `json:"commandName"`
	TriggerType   TriggerType     `json:"triggerType"`
	Status        ExecutionStatus `json:"status"`
	InputPreview  string          `json:"inputPreview,omitempty"`
	OutputPreview string          `json:"outputPreview,omitempty"`
	Error         string          `json:"error,omitempty"`
	ExitCode      int             `json:"exitCode"`
	DurationMs    int64           `json:"durationMs"`
	CreatedAt     time.Time       `json:"createdAt"`
}
