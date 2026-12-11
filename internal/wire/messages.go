package wire

import "math"

// Messages from the frontend

type FrontendMessage struct {
	Ping         *PingMessage   `json:"ping,omitempty"`
	AllowDir     *bool          `json:"allow_dir,omitempty"`
	Prompt       *PromptMessage `json:"prompt,omitempty"`
	ChosenOption *int           `json:"chosen_option,omitempty"`
	Confirmation *bool          `json:"confirmation,omitempty"`
	Retry        *bool          `json:"retry,omitempty"`
}

type PromptMessage struct {
	Modifications bool   `json:"modifications"`
	Prompt        string `json:"prompt"`
	ProviderID    string `json:"provider_id,omitempty"`
	ModelID       string `json:"model_id,omitempty"`
}

// Messages from the backend

type BackendMessage struct {
	Init             *InitMessage     `json:"init,omitempty"`
	Pong             *PingMessage     `json:"pong,omitempty"`
	AllowDirMessage  *string          `json:"allow_dir,omitempty"`
	SystemMessage    *string          `json:"system_message,omitempty"`
	ReasoningMessage *string          `json:"reasoning_message,omitempty"`
	ErrorMessage     *ErrorMessage    `json:"error_message,omitempty"`
	ToolMessage      *ToolMessage     `json:"tool_message,omitempty"`
	ProposalMessage  *string          `json:"proposal_message,omitempty"`
	OptionsMessage   *OptionsMessage  `json:"options_message,omitempty"`
	BlockedMessage   *BlockedMessage  `json:"blocked_message,omitempty"`
	FilesMessage     *FilesMessage    `json:"files_message,omitempty"`
	UpdateProgress   *ProgressMessage `json:"update_progress,omitempty"`
	ContextUsage     *ContextUsage    `json:"context_usage,omitempty"`
	WorkDone         bool             `json:"work_done"`
	EnablePrompt     bool             `json:"enable_prompt"`
}

// ErrorMessage reports a failure, such as an API call that could not be
// completed. The frontend renders it together with a "Retry" button that lets
// the user retry the failed operation.
type ErrorMessage struct {
	Text string `json:"text,omitempty"`
}

// ContextUsage describes how much of the model's context window is used in the
// current session. Used is the number of tokens currently occupying the
// context and Limit is the model's context window size in tokens.
type ContextUsage struct {
	Used  int `json:"used"`
	Limit int `json:"limit"`
}

// Percent returns the context window usage as a rounded percentage. It returns
// 0 when the limit is unknown or the usage is nil, so callers can safely use it
// to decide whether to show an indicator.
func (c *ContextUsage) Percent() int {
	if c == nil || c.Limit <= 0 {
		return 0
	}

	return int(math.Round(float64(c.Used) / float64(c.Limit) * 100))
}

type InitMessage struct {
	Modifications bool               `json:"modifications"`
	DarkTheme     bool               `json:"dark_theme"`
	Verbosity     string             `json:"verbosity"`
	SubmitHotkey  string             `json:"submit_hotkey"`
	ProjectName   string             `json:"project_name"`
	ProjectDir    string             `json:"project_dir"`
	Providers     []ProviderSettings `json:"providers"`
	// PredefinedPrompts holds the prompts configured in the global settings so
	// that the prompt input can offer them without opening the settings dialog.
	PredefinedPrompts []PredefinedPrompt `json:"predefined_prompts"`
}

type ToolMessage struct {
	Tool        string  `json:"tool"`
	MultipleFmt *string `json:"multiple_fmt,omitempty"`
}

type OptionsMessage struct {
	Description string   `json:"description,omitempty"`
	Options     []string `json:"options,omitempty"`
}

type BlockedMessage struct {
	Action    string   `json:"action,omitempty"`
	Filenames []string `json:"filenames,omitempty"`
}

const (
	FileActionEntireFile   = "entire_file"
	FileActionModifiedFile = "modified_file"
	FileActionDeletedFile  = "deleted_file"
)

type File struct {
	Filename string `json:"filename"`
	Action   string `json:"action"`
	URI      string `json:"uri"`
}

type FilesMessage struct {
	Files []File `json:"files,omitempty"`
}

type ProgressMessage struct {
	Percent int    `json:"percent"`
	Text    string `json:"text"`
}

// Shared messages

type PingMessage struct {
	Seq int64  `json:"seq"`
	TS  string `json:"ts"`
}

// Settings messages

// Verbosity levels control how much detail is shown in the conversation. The
// levels are applied to the frontend as CSS class names on the document
// element and referenced by the "verbosity-hide-*" classes on messages.
const (
	VerbosityMinimal = "minimal"
	VerbosityMedium  = "medium"
	VerbosityHigh    = "high"
)

// ValidVerbosity reports whether v is a known verbosity level.
func ValidVerbosity(v string) bool {
	switch v {
	case VerbosityMinimal, VerbosityMedium, VerbosityHigh:
		return true
	default:
		return false
	}
}

// Submit hotkeys control which key combination submits the prompt. The other
// combination inserts a newline into the prompt input.
const (
	// SubmitHotkeyEnter submits with Enter; Shift+Enter inserts a newline.
	SubmitHotkeyEnter = "enter"
	// SubmitHotkeyCtrlEnter submits with Ctrl+Enter; Enter inserts a newline.
	SubmitHotkeyCtrlEnter = "ctrl_enter"
)

// ValidSubmitHotkey reports whether v is a known submit hotkey.
func ValidSubmitHotkey(v string) bool {
	switch v {
	case SubmitHotkeyEnter, SubmitHotkeyCtrlEnter:
		return true
	default:
		return false
	}
}

type GlobalSettings struct {
	Version              int                `json:"version"`
	AutoOpen             *string            `json:"auto_open,omitempty"`
	DefaultModifications bool               `json:"default_modifications"`
	DarkTheme            bool               `json:"dark_theme"`
	Verbosity            string             `json:"verbosity"`
	SubmitHotkey         string             `json:"submit_hotkey"`
	AllowedDirs          []string           `json:"allowed_dirs"`
	Providers            []ProviderSettings `json:"providers"`
	PredefinedPrompts    []PredefinedPrompt `json:"predefined_prompts"`
}

// PredefinedPrompt is a ready-made prompt the user can configure in the global
// settings and pick from the dialog opened by the button at the left end of the
// prompt input. When InstantSubmit is set, picking the prompt submits it right
// away instead of only copying it into the prompt input.
type PredefinedPrompt struct {
	Title         string `json:"title"`
	Prompt        string `json:"prompt"`
	InstantSubmit bool   `json:"instant_submit"`
}

type ProviderSettings struct {
	ProviderID string `json:"provider_id"`
	ModelID    string `json:"model_id"`
	APIKey     string `json:"api_key,omitempty"`
	Default    bool   `json:"default"`
}

type ProjectSettings struct {
	Version          int           `json:"version"`
	Name             string        `json:"name"`
	BuildProjectTool *ToolSettings `json:"build_project_tool"`
	RunTestsTool     *ToolSettings `json:"run_tests_tool"`
}

type ToolSettings struct {
	Command       string   `json:"command"`
	BlockingFiles []string `json:"blocking_files"`
}

// Requests the list of project files matching a blocking file pattern.

type BlockingFilesRequest struct {
	Pattern string `json:"pattern"`
}

type BlockingFilesResponse struct {
	Files []string `json:"files"`
	Error string   `json:"error,omitempty"`
}

// Response struct for the /edits handler

type EditResponse struct {
	Action  string `json:"action"`
	Content string `json:"content"`
}
