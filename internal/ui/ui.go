package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xi0/coderoom-ai/internal/browser"
	"github.com/xi0/coderoom-ai/internal/common"
	"github.com/xi0/coderoom-ai/internal/wire"
)

var (
	webSocket            *browser.WebSocket
	onlyWhiteSpace       = regexp.MustCompile("^\\s*$")
	providerModelMatch   = regexp.MustCompile("^([0-9]+)/([0-9]+)$")
	providerModelIDMatch = regexp.MustCompile("^([^/]+)/(.+)$")

	// submitHotkey holds the currently active key combination that submits the
	// prompt. It is applied when the settings are loaded and updated whenever
	// the global settings are saved.
	submitHotkey = wire.SubmitHotkeyEnter

	// predefinedPrompts holds the prompts configured in the global settings. It
	// is filled from the init message and refreshed whenever the global settings
	// are saved, so that the dialog opened by the button at the left end of the
	// prompt input always offers the current prompts.
	predefinedPrompts []wire.PredefinedPrompt

	// draggedPredefinedPrompt holds the prompt entry currently being dragged in
	// the global settings dialog, or nil when no drag is in progress. It is set
	// on dragstart and cleared on dragend so that the dragover handler knows
	// which entry to move under the pointer.
	draggedPredefinedPrompt *browser.Object
)

func butterbar(message string, isSuccess bool) {
	doc := browser.Document()
	bar := doc.GetElementByID("butterbar")

	bar.RemoveClass("hidden")
	bar.RemoveClass("success")
	bar.RemoveClass("error")

	if isSuccess {
		bar.AddClass("success")
	} else {
		bar.AddClass("error")
	}

	bar.TextContent(message)

	// Hide the butterbar after 3 seconds
	go func() {
		time.Sleep(3 * time.Second)
		bar.AddClass("hidden")
	}()
}

func init() {
	doc := browser.Document()

	// Add handlers for main controls

	modeToggle := doc.GetElementByID("mode-toggle")
	modeToggle.AddClickHandler(toggleMode)

	resetSessionButton := doc.GetElementByID("reset-session-btn")
	resetSessionButton.AddClickHandler(resetSession)

	themeToggle := doc.GetElementByID("theme-toggle")
	themeToggle.AddClickHandler(toggleTheme)

	settingsToggle := doc.GetElementByID("settings-toggle")
	settingsToggle.AddClickHandler(toggleSettings)
	doc.AddClickHandler(hideSettings)

	settingsMenu := doc.GetElementByID("settings-menu")
	menuButtons := settingsMenu.GetElementsByTagName("button")
	menuButtons[0].AddClickHandler(globalSettings)
	menuButtons[1].AddClickHandler(projectSettings)

	// Add handlers for prompt input

	promptInput := doc.GetElementByID("prompt-input")
	promptInput.AddInputHandler(adjustPromptHeight)
	promptInput.AddKeyDownHandler(handlePromptKeyDown)

	// Show the default submit hotkey in the prompt placeholder until the
	// backend reports the configured hotkey.
	applySubmitHotkey(wire.SubmitHotkeyEnter)

	sendButton := doc.GetElementByID("send-btn")
	sendButton.AddClickHandler(submitPrompt)

	// Add handlers for the predefined prompts dialog

	predefinedPromptsButton := doc.GetElementByID("predefined-prompts-btn")
	predefinedPromptsButton.AddClickHandler(showPredefinedPrompts)

	predefinedPromptsCancelButton := doc.GetElementByID("predefined-prompts-cancel-btn")
	predefinedPromptsCancelButton.AddClickHandler(hidePredefinedPrompts)

	// Add handlers for settings dialogs

	saveGlobalSettingsButton := doc.GetElementByID("save-global-settings-btn")
	saveGlobalSettingsButton.AddClickHandler(saveGlobalSettings)

	addProviderBtn := doc.GetElementByID("add-provider-btn")
	addProviderBtn.AddClickHandler(addProvider)

	addPredefinedPromptBtn := doc.GetElementByID("add-predefined-prompt-btn")
	addPredefinedPromptBtn.AddClickHandler(addPredefinedPrompt)

	// Dragging a predefined prompt's handle reorders the entries in the list.
	// The drop target handlers live on the list itself so that the pointer may
	// also be released in the gaps between entries.
	predefinedPromptsList := doc.GetElementByID("predefined-prompts-list")
	predefinedPromptsList.AddDragOverHandler(handlePredefinedPromptDragOver)
	predefinedPromptsList.AddDropHandler(handlePredefinedPromptDrop)

	// Tab switching inside the global settings dialog
	tabs := doc.GetElementsByClassName("settings-tab")
	for _, tab := range tabs {
		tab.AddClickHandler(selectSettingsTab)
	}

	saveProjectSettingsButton := doc.GetElementByID("save-project-settings-btn")
	saveProjectSettingsButton.AddClickHandler(saveProjectSettings)

	buildProjectBlockPolicy := doc.GetElementByID("build-project-block-policy")
	buildProjectBlockPolicy.AddChangeHandler(changeBlockPolicy)

	runTestsBlockPolicy := doc.GetElementByID("run-tests-block-policy")
	runTestsBlockPolicy.AddChangeHandler(changeBlockPolicy)

	buildProjectAddBlockingBtn := doc.GetElementByID("build-project-add-blocking-btn")
	buildProjectAddBlockingBtn.AddClickHandler(addBlockingFile)

	runTestsAddBlockingBtn := doc.GetElementByID("run-tests-add-blocking-btn")
	runTestsAddBlockingBtn.AddClickHandler(addBlockingFile)

	// Add handler for connection lost dialog

	lostConnectionButton := doc.GetElementByID("connection-lost").GetElementsByTagName("button")[0]
	lostConnectionButton.AddClickHandler(resetSessionNoConfirmation)

	go initDone()
}

func initDone() {
	webSocket = browser.NewWebSocket(
		browser.MessageHandlers{
			Close:            handleClose,
			Init:             handleInit,
			AllowDirMessage:  handleAllowDirMessage,
			SystemMessage:    handleSystemMessage,
			ReasoningMessage: handleReasoningMessage,
			ErrorMessage:     handleErrorMessage,
			ToolMessage:      handleToolMessage,
			ProposalMessage:  handleProposalMessage,
			OptionsMessage:   handleOptionsMessage,
			BlockedMessage:   handleBlockedMessage,
			FilesMessage:     handleFilesMessage,
			UpdateProgress:   handleUpdateProgress,
			ContextUsage:     handleContextUsage,
			WorkDone:         handleWorkDone,
			EnablePrompt:     handleEnablePrompt,
		},
	)
}

func toggleMode(this, e *browser.Object) any {
	e.PreventDefault()

	mode := this.GetAttribute("data-mode")
	var modeLabel string

	if mode == "modify" {
		mode = "inspect"
		modeLabel = "Inspection only"
	} else {
		mode = "modify"
		modeLabel = "Modifications allowed"
	}

	this.SetAttribute("data-mode", mode)
	this.SetAttribute("aria-label", fmt.Sprintf("Modification mode: %s", modeLabel))
	this.SetAttribute("title", fmt.Sprintf("Modification mode: %s", modeLabel))

	return nil
}

func resetSession(this, e *browser.Object) any {
	if browser.Confirm("Are you sure that you want to reset the session?") {
		browser.Document().Location().Reload()
	}

	return nil
}

func resetSessionNoConfirmation(this, e *browser.Object) any {
	browser.Document().Location().Reload()

	return nil
}

func toggleTheme(this, e *browser.Object) any {
	e.PreventDefault()

	documentElement := browser.DocumentElement()
	theme := documentElement.GetAttribute("data-theme")

	if theme == "dark" {
		theme = "light"
	} else {
		theme = "dark"
	}

	documentElement.SetAttribute("data-theme", theme)

	go saveTheme(theme)

	return nil
}

func saveTheme(theme string) {
	values := url.Values{}
	if theme == "dark" {
		values.Set("dark_theme", "1")
	} else {
		values.Set("dark_theme", "0")
	}

	location := browser.Document().Location()
	url := fmt.Sprintf("%s//%s/settings/global/theme", location.Protocol, location.Host)

	resp, err := http.DefaultClient.PostForm(url, values)

	if err != nil {
		fmt.Printf("PostForm(): %v\n", err)
		return
	}

	if resp.StatusCode == http.StatusOK {
		return
	}

	fmt.Printf("Post to URL %q failed with status %q\n", url, resp.Status)
}

// applyVerbosity actuates the configured verbosity level by setting the
// matching CSS class on the document element, mirroring how the theme is set
// via the data-theme attribute. Messages opt out of a level through the
// corresponding "verbosity-hide-<level>" class (see styles.css).
func applyVerbosity(verbosity string) {
	if !wire.ValidVerbosity(verbosity) {
		verbosity = wire.VerbosityMedium
	}

	documentElement := browser.DocumentElement()
	documentElement.RemoveClass("verbosity-" + wire.VerbosityMinimal)
	documentElement.RemoveClass("verbosity-" + wire.VerbosityMedium)
	documentElement.RemoveClass("verbosity-" + wire.VerbosityHigh)
	documentElement.AddClass("verbosity-" + verbosity)
}

// Prompt placeholder texts that mention the hotkeys active in each mode.
const (
	promptPlaceholderEnter     = "Type your prompt here... Enter submits, Shift+Enter adds a newline"
	promptPlaceholderCtrlEnter = "Type your prompt here... Ctrl+Enter submits, Enter adds a newline"
)

// applySubmitHotkey actuates the configured submit hotkey by storing it for the
// key handler and mentioning it in the prompt placeholder, so the user can see
// which combination submits and which one adds a newline.
func applySubmitHotkey(hotkey string) {
	if !wire.ValidSubmitHotkey(hotkey) {
		hotkey = wire.SubmitHotkeyEnter
	}

	submitHotkey = hotkey

	placeholder := promptPlaceholderEnter
	if hotkey == wire.SubmitHotkeyCtrlEnter {
		placeholder = promptPlaceholderCtrlEnter
	}

	prompt := browser.Document().GetElementByID("prompt-input")
	prompt.SetAttribute("placeholder", placeholder)
}

// handlePromptKeyDown submits the prompt when the configured submit hotkey is
// pressed and leaves all other key presses (including the newline combination)
// to the textarea.
func handlePromptKeyDown(this, e *browser.Object) any {
	if e.Key() != "Enter" {
		return nil
	}

	var submit bool
	if submitHotkey == wire.SubmitHotkeyCtrlEnter {
		submit = e.CtrlKey()
	} else {
		submit = !e.ShiftKey()
	}

	if !submit {
		return nil
	}

	return submitPrompt(this, e)
}

func toggleSettings(this, e *browser.Object) any {
	e.StopPropagation()

	doc := browser.Document()
	menu := doc.GetElementByID("settings-menu")
	menu.ToggleClass("hidden")

	return nil
}

func hideSettings(this, e *browser.Object) any {
	doc := browser.Document()
	menu := doc.GetElementByID("settings-menu")

	if !menu.HasClass("hidden") {
		menu.AddClass("hidden")
	}

	return nil
}

func globalSettings(this, e *browser.Object) any {
	doc := browser.Document()
	dialog := doc.GetElementByID("global-settings")
	dialog.ShowModal()

	// Always open the dialog on the Settings tab, regardless of which tab was
	// active the last time the dialog was shown.
	showSettingsTab("settings")

	go loadGlobalSettings()

	return nil
}

func loadGlobalSettings() {
	doc := browser.Document()

	location := browser.Document().Location()
	url := fmt.Sprintf("%s//%s/settings/global", location.Protocol, location.Host)

	resp, err := http.DefaultClient.Get(url)
	if err != nil {
		fmt.Printf("Get(): %v\n", err)
		return
	}

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Get from URL %q failed with status %q\n", url, resp.Status)
		return
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("io.ReadAll(): %v", err)
		return
	}

	var settings wire.GlobalSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		fmt.Printf("JSON unmarshal error: %v\n", err)
		return
	}

	// Set auto-open
	autoOpen := doc.GetElementByID("auto-open-select")
	if settings.AutoOpen != nil {
		autoOpen.SetValue(*settings.AutoOpen)
	} else {
		autoOpen.SetValue("")
	}

	// Set default modifications checkbox
	defaultModCheckbox := doc.GetElementByID("default-modifications")
	if settings.DefaultModifications {
		defaultModCheckbox.SetChecked(true)
	} else {
		defaultModCheckbox.SetChecked(false)
	}

	// Set verbosity level
	verbositySelect := doc.GetElementByID("verbosity-select")
	if wire.ValidVerbosity(settings.Verbosity) {
		verbositySelect.SetValue(settings.Verbosity)
	} else {
		verbositySelect.SetValue(wire.VerbosityMedium)
	}

	// Set submit hotkey
	submitHotkeySelect := doc.GetElementByID("submit-hotkey-select")
	if wire.ValidSubmitHotkey(settings.SubmitHotkey) {
		submitHotkeySelect.SetValue(settings.SubmitHotkey)
	} else {
		submitHotkeySelect.SetValue(wire.SubmitHotkeyEnter)
	}

	// Render providers
	renderProviders(settings.Providers)

	// Render allowed directories
	renderAllowedDirs(settings.AllowedDirs)

	// Render predefined prompts
	renderPredefinedPrompts(settings.PredefinedPrompts)
}

func saveGlobalSettings(this, e *browser.Object) any {
	doc := browser.Document()
	dialog := doc.GetElementByID("global-settings")

	// Get auto-open
	autoOpenValue := doc.GetElementByID("auto-open-select").GetValue()
	var autoOpen *string
	if autoOpenValue != "" {
		autoOpen = &autoOpenValue
	}

	// Get default modifications setting
	defaultModCheckbox := doc.GetElementByID("default-modifications")
	defaultModifications := defaultModCheckbox.GetChecked()

	// Get verbosity level
	verbosity := doc.GetElementByID("verbosity-select").GetValue()
	if !wire.ValidVerbosity(verbosity) {
		verbosity = wire.VerbosityMedium
	}

	// Get submit hotkey
	submitHotkeyValue := doc.GetElementByID("submit-hotkey-select").GetValue()
	if !wire.ValidSubmitHotkey(submitHotkeyValue) {
		submitHotkeyValue = wire.SubmitHotkeyEnter
	}

	// Get dark theme from document element
	documentElement := browser.DocumentElement()
	theme := documentElement.GetAttribute("data-theme")
	darkTheme := theme == "dark"

	// Collect providers
	providers, err := collectProviders()
	if err != nil {
		butterbar("Global settings NOT saved", false)
		return nil
	}

	// Collect allowed directories
	allowedDirs := collectAllowedDirs()

	// Collect predefined prompts
	predefinedPrompts = collectPredefinedPrompts()

	settings := wire.GlobalSettings{
		AutoOpen:             autoOpen,
		DefaultModifications: defaultModifications,
		DarkTheme:            darkTheme,
		Verbosity:            verbosity,
		SubmitHotkey:         submitHotkeyValue,
		Providers:            providers,
		AllowedDirs:          allowedDirs,
		PredefinedPrompts:    predefinedPrompts,
	}

	jsonData, err := json.Marshal(settings)
	if err != nil {
		fmt.Printf("JSON marshal error: %v\n", err)
		butterbar("Global settings NOT saved", false)
		return nil
	}

	location := browser.Document().Location()
	url := fmt.Sprintf("%s//%s/settings/global", location.Protocol, location.Host)

	go func() {
		resp, err := http.DefaultClient.Post(url, "application/json", bytes.NewBuffer(jsonData))
		if err != nil {
			fmt.Printf("Post(): %v\n", err)
			butterbar("Global settings NOT saved", false)
			return
		}

		if resp.StatusCode == http.StatusOK {
			butterbar("Global settings saved", true)
			dialog.Close()
			applyVerbosity(verbosity)
			applySubmitHotkey(submitHotkeyValue)
			populateProviderModelSelect(&providers)
			updatePredefinedPromptsButton()
		} else {
			butterbar("Global settings NOT saved", false)
		}
	}()

	return nil
}

// selectSettingsTab switches the visible panel in the global settings dialog.
// The mapping between the tab and its panel comes from the data-tab attribute,
// which names the matching panel id suffix ("settings-panel-<id>").
func selectSettingsTab(this, e *browser.Object) any {
	id := this.GetAttribute("data-tab")
	if id == "" {
		return nil
	}

	showSettingsTab(id)

	return nil
}

// showSettingsTab activates the tab identified by id and shows its matching
// panel while hiding all other tabs and panels. It is used both when the user
// clicks a tab and when the dialog is opened (to reset to the Settings tab).
func showSettingsTab(id string) {
	doc := browser.Document()

	// Deactivate every tab and hide every panel.
	tabs := doc.GetElementsByClassName("settings-tab")
	for _, tab := range tabs {
		if tab.GetAttribute("data-tab") == id {
			tab.AddClass("active")
		} else {
			tab.RemoveClass("active")
		}
	}

	panels := doc.GetElementsByClassName("settings-panel")
	for _, panel := range panels {
		panel.AddClass("hidden")
	}

	// Activate the requested tab and show its panel.
	doc.GetElementByID("settings-panel-" + id).RemoveClass("hidden")
}

func projectSettings(this, e *browser.Object) any {
	doc := browser.Document()
	dialog := doc.GetElementByID("project-settings")
	dialog.ShowModal()

	go loadProjectSettings()

	return nil
}

func loadProjectSettings() {
	doc := browser.Document()

	location := browser.Document().Location()
	url := fmt.Sprintf("%s//%s/settings/project", location.Protocol, location.Host)

	resp, err := http.DefaultClient.Get(url)
	if err != nil {
		fmt.Printf("Get(): %v\n", err)
		return
	}

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Get from URL %q failed with status %q\n", url, resp.Status)
		return
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("io.ReadAll(): %v", err)
		return
	}

	var settings wire.ProjectSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		fmt.Printf("JSON unmarshal error: %v\n", err)
		return
	}

	projectName := doc.GetElementByID("project-name-input")
	projectName.SetValue(settings.Name)

	renderTool("build-project", settings.BuildProjectTool)
	renderTool("run-tests", settings.RunTestsTool)
}

func renderTool(prefix string, settings *wire.ToolSettings) {
	doc := browser.Document()
	input := doc.GetElementByID(fmt.Sprintf("%s-input", prefix))
	blockPolicy := doc.GetElementByID(fmt.Sprintf("%s-block-policy", prefix))
	blockFilelist := doc.GetElementByID(fmt.Sprintf("%s-block-filelist", prefix))
	formGroup := blockFilelist.ClosestByClassName("form-group")

	// Start with an empty list; the patterns are added below when the policy is
	// set to "list".
	renderBlockingFiles(prefix, nil)

	if settings != nil {
		input.SetValue(settings.Command)
		if len(settings.BlockingFiles) == 0 {
			blockPolicy.SetValue("none")
			formGroup.AddClass("hidden")
		} else if len(settings.BlockingFiles) == 1 && settings.BlockingFiles[0] == "*" {
			blockPolicy.SetValue("any")
			formGroup.AddClass("hidden")
		} else {
			blockPolicy.SetValue("list")
			formGroup.RemoveClass("hidden")
			renderBlockingFiles(prefix, settings.BlockingFiles)
		}
	} else {
		input.SetValue("")
		blockPolicy.SetValue("any")
		formGroup.AddClass("hidden")
	}
}

func saveProjectSettings(this, e *browser.Object) any {
	doc := browser.Document()
	dialog := doc.GetElementByID("project-settings")

	projectName := doc.GetElementByID("project-name-input")

	settings := wire.ProjectSettings{
		Name: projectName.GetValue(),
	}

	settings.BuildProjectTool = collectTool("build-project")
	settings.RunTestsTool = collectTool("run-tests")

	jsonData, err := json.Marshal(settings)
	if err != nil {
		fmt.Printf("JSON marshal error: %v\n", err)
		butterbar("Project settings NOT saved", false)
		return nil
	}

	location := browser.Document().Location()
	url := fmt.Sprintf("%s//%s/settings/project", location.Protocol, location.Host)

	go func() {
		resp, err := http.DefaultClient.Post(url, "application/json", bytes.NewBuffer(jsonData))
		if err != nil {
			fmt.Printf("Post(): %v\n", err)
			butterbar("Project settings NOT saved", false)
			return
		}

		if resp.StatusCode == http.StatusOK {
			butterbar("Project settings saved", true)
			dialog.Close()

			name := doc.GetElementByID("project-name")
			name.TextContent(projectName.GetValue())
		} else {
			butterbar("Project settings NOT saved", false)
		}
	}()

	return nil
}

func collectTool(prefix string) *wire.ToolSettings {
	doc := browser.Document()
	input := doc.GetElementByID(fmt.Sprintf("%s-input", prefix))
	blockPolicy := doc.GetElementByID(fmt.Sprintf("%s-block-policy", prefix))
	blockFilelist := doc.GetElementByID(fmt.Sprintf("%s-block-filelist", prefix))

	if onlyWhiteSpace.MatchString(input.GetValue()) {
		return nil
	}

	settings := &wire.ToolSettings{
		Command: input.GetValue(),
	}

	if blockPolicy.GetValue() == "any" {
		settings.BlockingFiles = []string{"*"}
	} else if blockPolicy.GetValue() == "none" {
		settings.BlockingFiles = []string{}
	} else {
		items := blockFilelist.GetElementsByClassName("blocking-file-item")

		for _, item := range items {
			inputs := item.GetElementsByClassName("blocking-file-pattern")
			if len(inputs) == 0 {
				continue
			}

			pattern := strings.TrimSpace(inputs[0].GetValue())
			if pattern != "" {
				settings.BlockingFiles = append(settings.BlockingFiles, pattern)
			}
		}
	}

	return settings
}

func changeBlockPolicy(this, e *browser.Object) any {
	doc := browser.Document()
	id := this.GetAttribute("id")

	formGroup := doc.GetElementByID(strings.TrimSuffix(id, "-policy") + "-filelist").ClosestByClassName("form-group")
	if this.GetValue() == "list" {
		formGroup.RemoveClass("hidden")
	} else {
		formGroup.AddClass("hidden")
	}

	return nil
}

// =============================================
// Blocking Files Helper Functions
// =============================================

func renderBlockingFiles(prefix string, patterns []string) {
	doc := browser.Document()
	list := doc.GetElementByID(fmt.Sprintf("%s-block-filelist", prefix))
	list.RemoveChildren()

	for _, pattern := range patterns {
		list.Append(createBlockingFileElement(pattern))
	}
}

func createBlockingFileElement(pattern string) *browser.Object {
	patternInput := browser.Input(
		[]string{"blocking-file-pattern"},
		browser.InputTypeText,
		pattern,
	)
	patternInput.SetAttribute("placeholder", "e.g. src/*.go")

	testBtn := browser.Button(
		[]string{"secondary-btn"},
		browser.Text("Test"),
	)
	testBtn.AddClickHandler(testBlockingFile)

	deleteBtn := browser.Button(
		[]string{"delete-btn"},
		browser.Text("Delete"),
	)
	deleteBtn.AddClickHandler(deleteBlockingFile)

	header := browser.Div(
		[]string{"blocking-file-header"},
		patternInput,
		testBtn,
		deleteBtn,
	)

	results := browser.Div(
		[]string{"blocking-file-results", "hidden"},
	)

	return browser.Div(
		[]string{"blocking-file-item"},
		header,
		results,
	)
}

func addBlockingFile(this, e *browser.Object) any {
	e.PreventDefault()

	id := this.GetAttribute("id")
	prefix := strings.TrimSuffix(id, "-add-blocking-btn")

	doc := browser.Document()
	list := doc.GetElementByID(fmt.Sprintf("%s-block-filelist", prefix))

	item := createBlockingFileElement("")
	list.Append(item)

	input := item.GetElementsByClassName("blocking-file-pattern")[0]
	input.Focus()

	return nil
}

func deleteBlockingFile(this, e *browser.Object) any {
	e.PreventDefault()

	item := this.ClosestByClassName("blocking-file-item")
	if item == nil {
		return nil
	}

	input := item.GetElementsByClassName("blocking-file-pattern")[0]
	pattern := input.GetValue()

	if !browser.Confirm(fmt.Sprintf("Are you sure you want to delete the pattern %q?", pattern)) {
		return nil
	}

	item.Remove()

	return nil
}

func testBlockingFile(this, e *browser.Object) any {
	e.PreventDefault()

	item := this.ClosestByClassName("blocking-file-item")
	if item == nil {
		return nil
	}

	input := item.GetElementsByClassName("blocking-file-pattern")[0]
	pattern := input.GetValue()

	results := item.GetElementsByClassName("blocking-file-results")[0]
	results.RemoveClass("hidden")
	results.TextContent("Testing...")

	request := wire.BlockingFilesRequest{
		Pattern: pattern,
	}

	jsonData, err := json.Marshal(request)
	if err != nil {
		fmt.Printf("JSON marshal error: %v\n", err)
		results.TextContent("Unable to test pattern.")
		return nil
	}

	location := browser.Document().Location()
	url := fmt.Sprintf("%s//%s/settings/project/blocking-files", location.Protocol, location.Host)

	go func() {
		resp, err := http.DefaultClient.Post(url, "application/json", bytes.NewBuffer(jsonData))
		if err != nil {
			fmt.Printf("Post(): %v\n", err)
			results.TextContent(fmt.Sprintf("Request failed: %v", err))
			return
		}

		if resp.StatusCode != http.StatusOK {
			results.TextContent(fmt.Sprintf("Request failed with status %q", resp.Status))
			return
		}

		data, err := io.ReadAll(resp.Body)
		if err != nil {
			fmt.Printf("io.ReadAll(): %v\n", err)
			results.TextContent("Unable to read response.")
			return
		}

		var response wire.BlockingFilesResponse
		if err := json.Unmarshal(data, &response); err != nil {
			fmt.Printf("JSON unmarshal error: %v\n", err)
			results.TextContent("Unable to parse response.")
			return
		}

		renderBlockingFileResults(results, response)
	}()

	return nil
}

func renderBlockingFileResults(results *browser.Object, response wire.BlockingFilesResponse) {
	if response.Error != "" {
		results.TextContent(fmt.Sprintf("Error: %s", response.Error))
		return
	}

	if len(response.Files) == 0 {
		results.TextContent("No files match this pattern.")
		return
	}

	results.TextContent(strings.Join(response.Files, "\n"))
}

func adjustPromptHeight(this, e *browser.Object) any {
	this.Style().Height("auto")
	this.Style().Height(fmt.Sprintf("%dpx", min(this.ScrollHeight(), 200)))

	doc := browser.Document()
	workingMessage := doc.GetElementByID("working-message")
	workingMessage.ScrollIntoView()

	return nil
}

// =============================================
// Predefined Prompts Dialog
// =============================================

// setPromptEnabled enables or disables the prompt input together with the
// button that opens the predefined prompts dialog. Both are enabled and
// disabled together because a selected prompt is only useful while the prompt
// can be submitted. It returns the prompt input element.
func setPromptEnabled(enabled bool) *browser.Object {
	doc := browser.Document()

	prompt := doc.GetElementByID("prompt-input")
	prompt.Disabled(!enabled)

	button := doc.GetElementByID("predefined-prompts-btn")
	button.Disabled(!enabled)

	return prompt
}

// selectablePredefinedPrompts returns the configured predefined prompts that
// have a non-empty prompt text. Prompts without text cannot be inserted into
// the prompt input and are therefore left out of the selection dialog.
func selectablePredefinedPrompts() []wire.PredefinedPrompt {
	var prompts []wire.PredefinedPrompt

	for _, prompt := range predefinedPrompts {
		if onlyWhiteSpace.MatchString(prompt.Prompt) {
			continue
		}

		prompts = append(prompts, prompt)
	}

	return prompts
}

// updatePredefinedPromptsButton shows the button that opens the predefined
// prompts dialog when at least one prompt is configured and hides it otherwise.
func updatePredefinedPromptsButton() {
	button := browser.Document().GetElementByID("predefined-prompts-btn")

	if len(selectablePredefinedPrompts()) == 0 {
		button.AddClass("hidden")
	} else {
		button.RemoveClass("hidden")
	}
}

// showPredefinedPrompts renders the configured prompts and opens the selection
// dialog. It does not open an empty dialog when no prompt is configured.
func showPredefinedPrompts(this, e *browser.Object) any {
	e.PreventDefault()

	prompts := selectablePredefinedPrompts()
	if len(prompts) == 0 {
		return nil
	}

	renderPredefinedPromptChoices(prompts)

	dialog := browser.Document().GetElementByID("predefined-prompts-dialog")
	dialog.ShowModal()

	return nil
}

// hidePredefinedPrompts closes the predefined prompts dialog without inserting
// a prompt.
func hidePredefinedPrompts(this, e *browser.Object) any {
	e.PreventDefault()

	browser.Document().GetElementByID("predefined-prompts-dialog").Close()

	return nil
}

// renderPredefinedPromptChoices fills the list inside the predefined prompts
// dialog with one selectable entry per prompt.
func renderPredefinedPromptChoices(prompts []wire.PredefinedPrompt) {
	list := browser.Document().GetElementByID("predefined-prompts-dialog-list")
	list.RemoveChildren()

	for _, prompt := range prompts {
		list.Append(createPredefinedPromptChoice(prompt))
	}
}

// createPredefinedPromptChoice builds one entry of the predefined prompts
// dialog. Its title is shown on its own line, followed by a one-line preview of
// the prompt and, when the prompt is submitted right away after being picked,
// an "Instant submit" badge. The prompt text and the instant submit flag are
// carried as data attributes so that the click handler does not have to look
// them up again.
func createPredefinedPromptChoice(prompt wire.PredefinedPrompt) *browser.Object {
	children := []*browser.Object{
		browser.Span(
			[]string{"predefined-prompt-choice-title"},
			browser.Text(displayPredefinedPromptTitle(prompt.Title)),
		),
		browser.Span(
			[]string{"predefined-prompt-choice-prompt"},
			browser.Text(strings.TrimSpace(prompt.Prompt)),
		),
	}

	if prompt.InstantSubmit {
		children = append(
			children,
			browser.Span(
				[]string{"predefined-prompt-instant-submit-badge"},
				browser.Text("Instant submit"),
			),
		)
	}

	choice := browser.Button(
		[]string{"predefined-prompt-choice"},
		children...,
	)
	choice.SetAttribute("data-prompt", prompt.Prompt)
	choice.SetAttribute("data-instant-submit", strconv.FormatBool(prompt.InstantSubmit))
	choice.AddClickHandler(choosePredefinedPrompt)

	return choice
}

// choosePredefinedPrompt copies the selected prompt into the prompt input and
// closes the dialog afterwards. If the prompt has instant submit enabled, it is
// submitted right away.
func choosePredefinedPrompt(this, e *browser.Object) any {
	e.PreventDefault()

	text := this.GetAttribute("data-prompt")
	instantSubmit := this.GetAttribute("data-instant-submit") == "true"

	doc := browser.Document()
	doc.GetElementByID("predefined-prompts-dialog").Close()

	prompt := doc.GetElementByID("prompt-input")
	prompt.SetValue(text)
	adjustPromptHeight(prompt, e)

	if instantSubmit {
		return submitPrompt(prompt, e)
	}

	prompt.Focus()

	return nil
}

// =============================================

func submitPrompt(this, e *browser.Object) any {
	e.PreventDefault()

	doc := browser.Document()
	prompt := doc.GetElementByID("prompt-input")

	text := prompt.GetValue()
	if onlyWhiteSpace.MatchString(text) {
		return nil
	}

	setPromptEnabled(false)
	addMessage(userMessage(text))
	prompt.SetValue("")

	wrapper := doc.GetElementsByClassName("input-wrapper")[0]
	wrapper.RemoveClass("focus")

	adjustPromptHeight(prompt, e)

	modeToggle := doc.GetElementByID("mode-toggle")
	mode := modeToggle.GetAttribute("data-mode")

	modifications := false
	if mode == "modify" {
		modifications = true
	}

	var providerID, modelID string
	dropdown := doc.GetElementByID("provider-model-select")
	m := providerModelIDMatch.FindStringSubmatch(dropdown.GetValue())
	if m != nil {
		providerID = m[1]
		modelID = m[2]
	}

	message := wire.FrontendMessage{
		Prompt: &wire.PromptMessage{
			Modifications: modifications,
			Prompt:        text,
			ProviderID:    providerID,
			ModelID:       modelID,
		},
	}

	err := webSocket.Send(message)
	if err != nil {
		fmt.Printf("webSocket.Send(): %v", err)
	}

	progress := doc.GetElementByID("working-progress")
	progress.Style().Width(fmt.Sprintf("%d%%", 0))

	workingMessage := doc.GetElementByID("working-message")
	textElement := workingMessage.GetElementsByClassName("message-text")[0]
	textElement.TextContent("Working...")

	workingMessage.RemoveClass("hidden")
	workingMessage.ScrollIntoView()

	return nil
}

// =============================================

func handleClose(wasError bool) {
	doc := browser.Document()
	setPromptEnabled(false)
	wrapper := doc.GetElementsByClassName("input-wrapper")[0]
	wrapper.RemoveClass("focus")

	dialog := doc.GetElementByID("connection-lost")
	p := dialog.GetElementsByTagName("p")[0]

	text := "Connection lost"
	if wasError {
		text += " due to error"
	}

	p.TextContent(text)

	dialog.ShowModal()
}

func handleInit(message *wire.InitMessage) {
	doc := browser.Document()
	button := doc.GetElementByID("mode-toggle")
	mode := button.GetAttribute("data-mode")
	var modeLabel string

	if message.Modifications {
		mode = "modify"
		modeLabel = "Modifications allowed"
	} else {
		mode = "inspect"
		modeLabel = "Inspection only"
	}

	button.SetAttribute("data-mode", mode)
	button.SetAttribute("aria-label", fmt.Sprintf("Modification mode: %s", modeLabel))
	button.SetAttribute("title", fmt.Sprintf("Modification mode: %s", modeLabel))

	if !message.DarkTheme {
		documentElement := browser.DocumentElement()
		theme := documentElement.GetAttribute("data-theme")
		theme = "light"
		documentElement.SetAttribute("data-theme", theme)
	}

	applyVerbosity(message.Verbosity)
	applySubmitHotkey(message.SubmitHotkey)

	name := doc.GetElementByID("project-name")
	name.TextContent(message.ProjectName)

	dir := doc.GetElementByID("project-dir")
	dir.TextContent(message.ProjectDir)

	populateProviderModelSelect(&message.Providers)

	// Remember the configured prompts and show the button that opens them, so
	// they can be picked without opening the global settings dialog.
	predefinedPrompts = message.PredefinedPrompts
	updatePredefinedPromptsButton()
}

func populateProviderModelSelect(providers *[]wire.ProviderSettings) {
	doc := browser.Document()
	dropdown := doc.GetElementByID("provider-model-select")
	dropdown.RemoveChildren()

	if len(*providers) == 0 {
		dropdown.Append(browser.Option("", "No providers configured ()", true))
		return
	}

	for _, p := range *providers {
		pm := common.ProvidersMap[p.ProviderID][p.ModelID]

		dropdown.Append(browser.Option(
			fmt.Sprintf("%s/%s", p.ProviderID, p.ModelID),
			fmt.Sprintf("%s / %s", pm.ProviderName, pm.ModelName),
			p.Default,
		))
	}
}

func handleAllowDirMessage(dir string) {
	addMessage(allowDirMessage(dir, sendAllowDir))
}

func sendAllowDir(allow bool) {
	webSocket.Send(wire.FrontendMessage{
		AllowDir: &allow,
	})
}

func handleSystemMessage(markdown string) {
	addMessage(systemMessage(markdown))
}

func handleReasoningMessage(markdown string) {
	addMessage(reasoningMessage(markdown))
}

func handleErrorMessage(message *wire.ErrorMessage) {
	addMessage(errorMessage(message.Text, sendRetry))
}

func sendRetry() {
	retry := true

	webSocket.Send(wire.FrontendMessage{
		Retry: &retry,
	})
}

func handleToolMessage(message *wire.ToolMessage) {
	addMessage(toolMessage(message))
}

func handleProposalMessage(markdown string) {
	addMessage(proposalMessage(markdown, sendConfirmation))
}

func sendConfirmation(confirmation bool) {
	webSocket.Send(wire.FrontendMessage{
		Confirmation: &confirmation,
	})
}

func handleOptionsMessage(message *wire.OptionsMessage) {
	addMessage(optionsMessage(message.Description, message.Options, sendChosenOption))
}

func sendChosenOption(option int) {
	webSocket.Send(wire.FrontendMessage{
		ChosenOption: &option,
	})
}

func handleBlockedMessage(message *wire.BlockedMessage) {
	addMessage(blockedMessage(message.Action, message.Filenames, sendConfirmation))
}

func handleFilesMessage(message *wire.FilesMessage) {
	addMessage(filesMessage(message))
}

func handleUpdateProgress(message *wire.ProgressMessage) {
	doc := browser.Document()

	progress := doc.GetElementByID("working-progress")
	progress.Style().Width(fmt.Sprintf("%d%%", message.Percent))

	workingMessage := doc.GetElementByID("working-message")
	text := workingMessage.GetElementsByClassName("message-text")[0]
	text.TextContent(message.Text)
}

// contextUsageHighThreshold is the usage percentage (inclusive) from which the
// context window usage indicator is shown in a warning (red) color, because the
// context window is about to be exhausted.
const contextUsageHighThreshold = 90

// handleContextUsage updates the context window usage indicator. The label
// shows the used percentage and the background is driven by the
// --context-usage-progress custom property, which acts as a progress bar. The
// fill is clamped to 100% so that usage beyond the context window does not
// overflow the bar, while the label still reports the real percentage. The
// token counts (used and limit) are exposed through the element's title, which
// browsers show on hover.
//
// When the usage reaches contextUsageHighThreshold the indicator additionally
// gets the "context-usage-high" class (see styles.css), which switches the bar
// and the label to a red color. The class is removed again if a later report
// drops below the threshold.
func handleContextUsage(usage *wire.ContextUsage) {
	if usage == nil || usage.Limit <= 0 {
		return
	}

	doc := browser.Document()
	indicator := doc.GetElementByID("context-usage")

	percent := usage.Percent()

	fill := percent
	if fill < 0 {
		fill = 0
	}
	if fill > 100 {
		fill = 100
	}

	if percent >= contextUsageHighThreshold {
		indicator.AddClass("context-usage-high")
	} else {
		indicator.RemoveClass("context-usage-high")
	}

	indicator.TextContent(fmt.Sprintf("Context window used: %d%%", percent))
	indicator.Style().SetProperty("--context-usage-progress", fmt.Sprintf("%d%%", fill))
	indicator.SetAttribute("title", fmt.Sprintf(
		"Context usage: %d / %d tokens (%d%%)",
		usage.Used,
		usage.Limit,
		percent,
	))
	indicator.RemoveClass("hidden")
}

func handleWorkDone() {
	doc := browser.Document()

	workingMessage := doc.GetElementByID("working-message")
	workingMessage.AddClass("hidden")
}

func handleEnablePrompt() {
	doc := browser.Document()

	wrapper := doc.GetElementsByClassName("input-wrapper")[0]
	wrapper.AddClass("focus")

	prompt := setPromptEnabled(true)
	prompt.Focus()
}

// =============================================
// Global Settings Helper Functions
// =============================================

func renderProviders(providers []wire.ProviderSettings) {
	doc := browser.Document()
	providersList := doc.GetElementByID("providers-list")
	providersList.RemoveChildren()

	for i, provider := range providers {
		providerItem := createProviderElement(provider, i)
		providersList.Append(providerItem)
	}
}

func createProviderElement(provider wire.ProviderSettings, index int) *browser.Object {
	var providerInfoProvider, providerInfoModel string
	var providerOptions []browser.SelectOption

	if provider.ProviderID == "" && provider.ModelID == "" {
		providerOptions = append(
			providerOptions,
			browser.SelectOption{
				Value: "",
				Text:  "Please select Provider / Model",
			},
		)
	}

	for i, p := range common.Providers {
		for j, m := range p.Models {
			if (provider.ProviderID == "" && provider.ModelID == "") || (provider.ProviderID == p.ProviderID && provider.ModelID == m.ModelID) {
				providerOptions = append(
					providerOptions,
					browser.SelectOption{
						Value: fmt.Sprintf("%d/%d", i, j),
						Text:  fmt.Sprintf("%s / %s", p.Name, m.Name),
					},
				)
			}
			if provider.ProviderID == p.ProviderID && provider.ModelID == m.ModelID {
				providerInfoProvider = p.Name
				providerInfoModel = m.Name
			}
		}
	}

	providerInfo := browser.Div(
		[]string{"provider-info"},
		browser.Div(
			[]string{"provider-name"},
			browser.Text(providerInfoProvider),
		),
		browser.Div(
			[]string{"provider-model"},
			browser.Text(providerInfoModel),
		),
	)

	if provider.Default {
		providerInfo.Append(
			browser.Span(
				[]string{"provider-default-badge"},
				browser.Text("Default"),
			),
		)
	}

	editBtn := browser.Button(
		nil,
		browser.Text("Edit"),
	)
	editBtn.AddClickHandler(toggleProviderEdit)

	providerActions := browser.Div(
		[]string{"provider-actions"},
		editBtn,
	)

	providerHeader := browser.Div(
		[]string{"provider-header"},
		providerInfo,
		providerActions,
	)

	providerDropdown := browser.Div(
		[]string{"form-group"},
		browser.Label(
			nil,
			browser.Text("Provider / Model"),
		),
		browser.Select(
			[]string{"provider-model-dropdown"},
			providerOptions,
		),
	)

	defaultCheckbox := browser.Input(
		[]string{"provider-default-checkbox"},
		browser.InputTypeCheckbox,
		fmt.Sprintf("%d", index),
	)
	if provider.Default {
		defaultCheckbox.SetChecked(true)
	}

	cancelBtn := browser.Button(
		[]string{"secondary-btn"},
		browser.Text("Cancel"),
	)
	cancelBtn.AddClickHandler(toggleProviderEdit)

	saveBtn := browser.Button(
		nil,
		browser.Text("Save"),
	)
	saveBtn.AddClickHandler(saveProvider)

	deleteBtn := browser.Button(
		[]string{"delete-btn"},
		browser.Text("Delete"),
	)
	deleteBtn.AddClickHandler(deleteProvider)

	// Create API key input with toggle button
	apiKeyInput := browser.Input(
		[]string{"api-key-input"},
		browser.InputTypePassword,
		provider.APIKey,
	)

	togglePasswordBtn := browser.Button(
		[]string{"toggle-password-btn"},
		browser.HTML(`<svg class="eye-icon eye-open" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg><svg class="eye-icon eye-closed" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/><line x1="1" y1="1" x2="23" y2="23"/></svg>`),
	)
	togglePasswordBtn.AddClickHandler(togglePasswordVisibility)

	apiKeyWrapper := browser.Div(
		[]string{"api-key-wrapper"},
		apiKeyInput,
		togglePasswordBtn,
	)

	editSection := browser.Div(
		[]string{"provider-edit-section"},
		providerDropdown,
		browser.Div(
			[]string{"form-group"},
			browser.Label(
				nil,
				browser.Text("API Key"),
			),
			apiKeyWrapper,
		),
		browser.Label(
			[]string{"checkbox-label"},
			defaultCheckbox,
			browser.Span(
				nil,
				browser.Text(" Set as default provider"),
			),
		),
		browser.Div(
			[]string{"provider-edit-actions"},
			cancelBtn,
			saveBtn,
			deleteBtn,
		),
	)
	editSection.SetAttribute("data-index", fmt.Sprintf("%d", index))

	providerItem := browser.Div(
		[]string{"provider-item"},
		providerHeader,
		editSection,
	)
	providerItem.SetAttribute("data-index", fmt.Sprintf("%d", index))

	return providerItem
}

func toggleProviderEdit(this, e *browser.Object) any {
	doc := browser.Document()

	providerItem := this.ClosestByClassName("provider-item")
	if providerItem == nil {
		return nil
	}

	index := providerItem.GetAttribute("data-index")

	providersList := doc.GetElementByID("providers-list")

	var editSection *browser.Object

	editSections := providersList.GetElementsByClassName("provider-edit-section")
	for _, es := range editSections {
		if es.GetAttribute("data-index") == index {
			editSection = es
		}
	}
	if editSection == nil {
		return nil
	}

	providerActions := providerItem.GetElementsByClassName("provider-actions")[0]
	buttons := providerActions.GetElementsByTagName("button")

	providerEditActions := editSection.GetElementsByClassName("provider-edit-actions")[0]
	buttons = append(buttons, providerEditActions.GetElementsByTagName("button")[0])

	inputs := providerItem.GetElementsByTagName("input")

	expand := false
	if !editSection.HasClass("expanded") {
		expand = true
		editSection.AddClass("expanded")
	} else {
		if providerItem.GetAttribute("data-new") == "true" {
			providerItem.Remove()
			return nil
		}

		editSection.RemoveClass("expanded")
	}

	for _, input := range inputs {
		if expand {
			saveInputValue(input)
		} else {
			restoreInputValue(input)
		}
	}

	for _, button := range buttons {
		if expand {
			button.TextContent("Cancel")
		} else {
			button.TextContent("Edit")
		}
	}

	return nil
}

func togglePasswordVisibility(this, e *browser.Object) any {
	// Find the api-key-input in the same wrapper
	apiKeyWrapper := this.ClosestByClassName("api-key-wrapper")
	if apiKeyWrapper == nil {
		return nil
	}

	apiKeyInputs := apiKeyWrapper.GetElementsByClassName("api-key-input")
	if len(apiKeyInputs) == 0 {
		return nil
	}

	apiKeyInput := apiKeyInputs[0]
	currentType := apiKeyInput.GetAttribute("type")

	// Toggle between password and text
	if currentType == browser.InputTypePassword {
		apiKeyInput.SetAttribute("type", browser.InputTypeText)
		this.AddClass("showing")
	} else {
		apiKeyInput.SetAttribute("type", browser.InputTypePassword)
		this.RemoveClass("showing")
	}

	return nil
}

func saveInputValue(input *browser.Object) {
	// Text areas have no type attribute but expose their value the same way as
	// text inputs, so save them as if they were plain text fields.
	if input.TagName() == "TEXTAREA" {
		input.SetAttribute("data-saved", input.GetValue())
		return
	}

	switch input.GetAttribute("type") {
	case browser.InputTypeText:
		input.SetAttribute("data-saved", input.GetValue())
	case browser.InputTypePassword:
		input.SetAttribute("data-saved", input.GetValue())
	case browser.InputTypeCheckbox:
		checked := "false"
		if input.GetChecked() {
			checked = "true"
		}
		input.SetAttribute("data-saved", checked)
	default:
		fmt.Printf("saveInputValue() does not handle input type %q\n", input.GetAttribute("type"))
	}
}

func restoreInputValue(input *browser.Object) {
	// See saveInputValue: text areas are handled like text inputs.
	if input.TagName() == "TEXTAREA" {
		input.SetValue(input.GetAttribute("data-saved"))
		return
	}

	switch input.GetAttribute("type") {
	case browser.InputTypeText:
		input.SetValue(input.GetAttribute("data-saved"))
	case browser.InputTypePassword:
		input.SetValue(input.GetAttribute("data-saved"))
	case browser.InputTypeCheckbox:
		checked := false
		if input.GetAttribute("data-saved") == "true" {
			checked = true
		}
		input.SetChecked(checked)
	default:
		fmt.Printf("saveInputValue() does not handle input type %q\n", input.GetAttribute("type"))
	}
}

func saveProvider(this, e *browser.Object) any {
	doc := browser.Document()
	providerItem := this.ClosestByClassName("provider-item")
	if providerItem == nil {
		return nil
	}

	providerItem.RemoveAttribute("data-new")

	// Get input values

	providerModelDropdown := providerItem.GetElementsByClassName("provider-model-dropdown")[0]
	defaultCheckbox := providerItem.GetElementsByClassName("provider-default-checkbox")[0]

	m := providerModelMatch.FindStringSubmatch(providerModelDropdown.GetValue())
	if m == nil {
		browser.Alert("No provider selected!")
		return nil
	}
	providerIndex, err := strconv.Atoi(m[1])
	if err != nil {
		fmt.Printf("Int could not be parsed: %q\n", m[1])
		return nil
	}
	provider := common.Providers[providerIndex]

	modelIndex, err := strconv.Atoi(m[2])
	if err != nil {
		fmt.Printf("Int could not be parsed: %q\n", m[2])
		return nil
	}
	model := provider.Models[modelIndex]

	/*
		providerID := providerIDInput.GetValue()
		modelID := modelIDInput.GetValue()
	*/
	isDefault := defaultCheckbox.GetChecked()

	// Update provider info display
	providerName := providerItem.GetElementsByClassName("provider-name")[0]
	providerModel := providerItem.GetElementsByClassName("provider-model")[0]
	providerName.TextContent(provider.Name)
	providerModel.TextContent(model.Name)

	// Remove existing default badge
	existingBadges := providerItem.GetElementsByClassName("provider-default-badge")
	if len(existingBadges) > 0 {
		existingBadges[0].Remove()
	}

	// Add default badge if applicable
	if isDefault {
		// Remove default from all other providers
		allDefaultCheckboxes := doc.GetElementsByClassName("provider-default-checkbox")
		for i := 0; i < len(allDefaultCheckboxes); i++ {
			checkbox := allDefaultCheckboxes[i]
			if checkbox.GetValue() != defaultCheckbox.GetValue() {
				checkbox.SetChecked(false)
			}
		}

		// Remove all existing default badges
		allBadges := doc.GetElementsByClassName("provider-default-badge")
		for i := 0; i < len(allBadges); i++ {
			allBadges[i].Remove()
		}

		// Add badge to this provider
		providerInfo := providerItem.GetElementsByClassName("provider-info")[0]
		providerInfo.Append(
			browser.Span(
				[]string{"provider-default-badge"},
				browser.Text("Default"),
			),
		)
	}

	// Close edit section
	editSection := providerItem.GetElementsByClassName("provider-edit-section")[0]
	editSection.RemoveClass("expanded")

	// Update edit button text
	providerActions := providerItem.GetElementsByClassName("provider-actions")[0]
	editBtn := providerActions.GetElementsByTagName("button")[0]
	if editBtn != nil {
		editBtn.TextContent("Edit")
	}

	return nil
}

func deleteProvider(this, e *browser.Object) any {
	providerItem := this.ClosestByClassName("provider-item")
	if providerItem == nil {
		return nil
	}

	providerName := providerItem.GetElementsByClassName("provider-name")[0]
	providerID := providerName.GetTextContent()

	if !browser.Confirm(fmt.Sprintf("Are you sure you want to delete provider \"%s\"?", providerID)) {
		return nil
	}

	providerItem.Remove()
	return nil
}

func addProvider(this, e *browser.Object) any {
	doc := browser.Document()
	providersList := doc.GetElementByID("providers-list")

	// Create a new empty provider
	newProvider := wire.ProviderSettings{
		ProviderID: "",
		ModelID:    "",
		APIKey:     "",
		Default:    false,
	}

	// Count existing providers to get next index
	existingProviders := providersList.GetElementsByClassName("provider-item")
	index := len(existingProviders)

	providerItem := createProviderElement(newProvider, index)
	providerItem.SetAttribute("data-new", "true")
	providersList.Append(providerItem)

	// Automatically expand the edit section for the new provider
	editSection := providerItem.GetElementsByClassName("provider-edit-section")[0]
	if editSection != nil {
		editSection.AddClass("expanded")
	}

	return nil
}

func renderAllowedDirs(dirs []string) {
	doc := browser.Document()
	dirsList := doc.GetElementByID("allowed-dirs-list")
	dirsList.RemoveChildren()

	for _, dir := range dirs {
		dirItem := createDirElement(dir)
		dirsList.Append(dirItem)
	}
}

func createDirElement(dir string) *browser.Object {
	deleteBtn := browser.Button(
		nil,
		browser.Text("Delete"),
	)
	deleteBtn.AddClickHandler(deleteDirectory)

	return browser.Div(
		[]string{"dir-item"},
		browser.Div(
			[]string{"dir-name"},
			browser.Text(dir),
		),
		deleteBtn,
	)
}

func deleteDirectory(this, e *browser.Object) any {
	e.PreventDefault()
	dirItem := this.ClosestByClassName("dir-item")
	if dirItem == nil {
		return nil
	}

	dirName := dirItem.GetElementsByClassName("dir-name")[0]
	dirPath := dirName.GetTextContent()

	if !browser.Confirm(fmt.Sprintf("Are you sure you want to delete directory \"%s\"?", dirPath)) {
		return nil
	}

	dirItem.Remove()
	return nil
}

func collectProviders() ([]wire.ProviderSettings, error) {
	doc := browser.Document()
	providersList := doc.GetElementByID("providers-list")
	providerItems := providersList.GetElementsByClassName("provider-item")

	var providers []wire.ProviderSettings

	for i := 0; i < len(providerItems); i++ {
		item := providerItems[i]

		providerModelDropdown := item.GetElementsByClassName("provider-model-dropdown")[0]
		m := providerModelMatch.FindStringSubmatch(providerModelDropdown.GetValue())
		if m == nil {
			browser.Alert("No provider selected!")
			return nil, fmt.Errorf("no provider selected (%d)", i)
		}

		providerIndex, err := strconv.Atoi(m[1])
		if err != nil {
			fmt.Printf("Int could not be parsed: %q\n", m[1])
			return nil, fmt.Errorf("int could not be parsed: %q", m[1])
		}
		provider := common.Providers[providerIndex]

		modelIndex, err := strconv.Atoi(m[2])
		if err != nil {
			fmt.Printf("Int could not be parsed: %q\n", m[2])
			return nil, fmt.Errorf("int could not be parsed: %q", m[2])
		}
		model := provider.Models[modelIndex]

		apiKeyInput := item.GetElementsByClassName("api-key-input")[0]
		defaultCheckbox := item.GetElementsByClassName("provider-default-checkbox")[0]

		wireProvider := wire.ProviderSettings{
			ProviderID: provider.ProviderID,
			ModelID:    model.ModelID,
			APIKey:     apiKeyInput.GetValue(),
			Default:    defaultCheckbox.GetChecked(),
		}
		providers = append(providers, wireProvider)
	}

	return providers, nil
}

func collectAllowedDirs() []string {
	doc := browser.Document()
	dirsList := doc.GetElementByID("allowed-dirs-list")
	dirItems := dirsList.GetElementsByClassName("dir-item")

	var dirs []string

	for i := 0; i < len(dirItems); i++ {
		item := dirItems[i]
		dirName := item.GetElementsByClassName("dir-name")[0]
		dirs = append(dirs, dirName.GetTextContent())
	}

	return dirs
}

// =============================================
// Predefined Prompts Helper Functions
// =============================================

func renderPredefinedPrompts(prompts []wire.PredefinedPrompt) {
	doc := browser.Document()
	list := doc.GetElementByID("predefined-prompts-list")
	list.RemoveChildren()

	for _, prompt := range prompts {
		item := createPredefinedPromptElement(prompt)
		list.Append(item)
	}
}

// createPredefinedPromptDragHandle builds the grip icon that makes a predefined
// prompt entry draggable. Only the handle is draggable, so selecting text in the
// title input and the prompt textarea keeps working as usual.
func createPredefinedPromptDragHandle() *browser.Object {
	handle := browser.Span(
		[]string{"predefined-prompt-drag-handle"},
		browser.HTML(`<svg viewBox="0 0 24 24" width="16" height="16" fill="currentColor" aria-hidden="true"><circle cx="9" cy="6" r="1.5"/><circle cx="15" cy="6" r="1.5"/><circle cx="9" cy="12" r="1.5"/><circle cx="15" cy="12" r="1.5"/><circle cx="9" cy="18" r="1.5"/><circle cx="15" cy="18" r="1.5"/></svg>`),
	)
	handle.SetAttribute("draggable", "true")
	handle.SetAttribute("title", "Drag to reorder")
	handle.SetAttribute("aria-label", "Drag to reorder")
	handle.AddDragStartHandler(startPredefinedPromptDrag)
	handle.AddDragEndHandler(endPredefinedPromptDrag)

	return handle
}

// createPredefinedPromptElement builds one expandable entry for a predefined
// prompt. Its layout mirrors a provider entry: a header shows the title (and a
// preview of the prompt) together with an "Edit" button that expands the entry.
// The expanded edit section holds the editable title, prompt and instant submit
// fields along with Cancel, Save and Delete actions.
func createPredefinedPromptElement(prompt wire.PredefinedPrompt) *browser.Object {
	titleInput := browser.Input(
		[]string{"predefined-prompt-title"},
		browser.InputTypeText,
		prompt.Title,
	)

	promptTextarea := browser.Textarea(
		[]string{"predefined-prompt-prompt"},
		prompt.Prompt,
	)

	instantSubmitCheckbox := browser.Checkbox(
		[]string{"predefined-prompt-instant-submit"},
		"",
		prompt.InstantSubmit,
	)

	// Header information. The title is shown as its own line and the prompt as
	// a one-line preview, matching how a provider shows its name and model.
	titleDisplay := browser.Div(
		[]string{"predefined-prompt-title-display"},
	)
	promptPreview := browser.Div(
		[]string{"predefined-prompt-preview"},
	)
	instantSubmitBadge := browser.Span(
		[]string{"predefined-prompt-instant-submit-badge"},
		browser.Text("Instant submit"),
	)
	updatePredefinedPromptInfo(titleDisplay, promptPreview, instantSubmitBadge, prompt.Title, prompt.Prompt, prompt.InstantSubmit)

	info := browser.Div(
		[]string{"predefined-prompt-info"},
		titleDisplay,
		promptPreview,
		instantSubmitBadge,
	)

	editBtn := browser.Button(
		[]string{"predefined-prompt-edit-btn"},
		browser.Text("Edit"),
	)
	editBtn.AddClickHandler(togglePredefinedPromptEdit)

	actions := browser.Div(
		[]string{"predefined-prompt-actions"},
		editBtn,
	)

	header := browser.Div(
		[]string{"predefined-prompt-header"},
		createPredefinedPromptDragHandle(),
		info,
		actions,
	)

	cancelBtn := browser.Button(
		[]string{"secondary-btn"},
		browser.Text("Cancel"),
	)
	cancelBtn.AddClickHandler(togglePredefinedPromptEdit)

	saveBtn := browser.Button(
		nil,
		browser.Text("Save"),
	)
	saveBtn.AddClickHandler(savePredefinedPrompt)

	deleteBtn := browser.Button(
		[]string{"delete-btn"},
		browser.Text("Delete"),
	)
	deleteBtn.AddClickHandler(deletePredefinedPrompt)

	editSection := browser.Div(
		[]string{"predefined-prompt-edit-section"},
		browser.Div(
			[]string{"form-group"},
			browser.Label(
				nil,
				browser.Text("Title"),
			),
			titleInput,
		),
		browser.Div(
			[]string{"form-group"},
			browser.Label(
				nil,
				browser.Text("Prompt"),
			),
			promptTextarea,
		),
		browser.Label(
			[]string{"checkbox-label"},
			instantSubmitCheckbox,
			browser.Span(
				nil,
				browser.Text(" Instant submit"),
			),
		),
		browser.Div(
			[]string{"predefined-prompt-edit-actions"},
			cancelBtn,
			saveBtn,
			deleteBtn,
		),
	)

	return browser.Div(
		[]string{"predefined-prompt-item"},
		header,
		editSection,
	)
}

// displayPredefinedPromptTitle returns the text shown for a predefined prompt
// in the collapsed header. An empty title gets a placeholder so the entry still
// reads as a prompt card.
func displayPredefinedPromptTitle(title string) string {
	if strings.TrimSpace(title) == "" {
		return "(untitled)"
	}

	return title
}

// updatePredefinedPromptInfo refreshes the header of a predefined prompt entry
// from the given values. The preview is hidden when the prompt is empty and the
// instant submit badge is only shown when the option is enabled.
func updatePredefinedPromptInfo(titleDisplay, preview, badge *browser.Object, title, prompt string, instantSubmit bool) {
	titleDisplay.TextContent(displayPredefinedPromptTitle(title))

	if onlyWhiteSpace.MatchString(prompt) {
		preview.TextContent("")
		preview.AddClass("hidden")
	} else {
		preview.TextContent(prompt)
		preview.RemoveClass("hidden")
	}

	if instantSubmit {
		badge.RemoveClass("hidden")
	} else {
		badge.AddClass("hidden")
	}
}

// addPredefinedPrompt appends a new, empty prompt entry to the list, expands
// it and focuses the title input so it can be filled in right away.
func addPredefinedPrompt(this, e *browser.Object) any {
	doc := browser.Document()
	list := doc.GetElementByID("predefined-prompts-list")

	item := createPredefinedPromptElement(wire.PredefinedPrompt{})
	item.SetAttribute("data-new", "true")
	list.Append(item)

	// Automatically expand the edit section for the new prompt and reflect the
	// expanded state on the Edit button.
	editSection := item.GetElementsByClassName("predefined-prompt-edit-section")[0]
	editSection.AddClass("expanded")

	editBtn := item.GetElementsByClassName("predefined-prompt-edit-btn")[0]
	if editBtn != nil {
		editBtn.TextContent("Cancel")
	}

	item.GetElementsByClassName("predefined-prompt-title")[0].Focus()

	return nil
}

// startPredefinedPromptDrag remembers the prompt entry being dragged, marks it
// so the user can see which entry moves and sets up the drag payload. Firefox
// refuses to start a drag unless some data is set, so a token is stored even
// though the dragged entry itself is tracked in draggedPredefinedPrompt.
func startPredefinedPromptDrag(this, e *browser.Object) any {
	item := this.ClosestByClassName("predefined-prompt-item")
	if item == nil {
		return nil
	}

	draggedPredefinedPrompt = item
	item.AddClass("dragging")

	if dataTransfer := e.DataTransfer(); dataTransfer != nil {
		dataTransfer.SetData("text/plain", "")
		dataTransfer.SetEffectAllowed("move")
	}

	return nil
}

// endPredefinedPromptDrag clears the drag state once the drag operation ends,
// whether or not the entry was actually dropped.
func endPredefinedPromptDrag(this, e *browser.Object) any {
	if draggedPredefinedPrompt != nil {
		draggedPredefinedPrompt.RemoveClass("dragging")
		draggedPredefinedPrompt = nil
	}

	return nil
}

// handlePredefinedPromptDragOver moves the dragged entry under the pointer, so
// the list previews the new order while dragging. The entry is inserted before
// the first entry whose vertical midpoint is below the pointer and after the
// last entry otherwise. preventDefault is required for the browser to allow a
// drop at all.
func handlePredefinedPromptDragOver(this, e *browser.Object) any {
	if draggedPredefinedPrompt == nil {
		return nil
	}

	e.PreventDefault()

	if dataTransfer := e.DataTransfer(); dataTransfer != nil {
		dataTransfer.SetDropEffect("move")
	}

	list := this
	items := list.GetElementsByClassName("predefined-prompt-item")
	pointerY := e.ClientY()

	var target *browser.Object
	insertBeforeTarget := false

	for _, item := range items {
		// The dragged entry is ignored so that hovering over it does not move
		// it around; its neighbours decide where it belongs.
		if item.Equal(draggedPredefinedPrompt) {
			continue
		}

		target = item
		rect := item.BoundingClientRect()
		if pointerY < rect.Top+rect.Height/2 {
			insertBeforeTarget = true
			break
		}
		insertBeforeTarget = false
	}

	if target == nil {
		return nil
	}

	if insertBeforeTarget {
		list.InsertBefore(draggedPredefinedPrompt, target)
		return nil
	}

	if next := target.NextSibling(); next != nil {
		list.InsertBefore(draggedPredefinedPrompt, next)
	} else {
		list.Append(draggedPredefinedPrompt)
	}

	return nil
}

// handlePredefinedPromptDrop finishes the drag operation. The new order is
// already applied by the dragover handler, so dropping only clears the drag
// state. The order is persisted together with the other settings when the user
// presses Save, because collectPredefinedPrompts reads the entries in DOM order.
func handlePredefinedPromptDrop(this, e *browser.Object) any {
	if draggedPredefinedPrompt == nil {
		return nil
	}

	e.PreventDefault()

	if dataTransfer := e.DataTransfer(); dataTransfer != nil {
		dataTransfer.SetDropEffect("move")
	}

	draggedPredefinedPrompt.RemoveClass("dragging")
	draggedPredefinedPrompt = nil

	return nil
}

// togglePredefinedPromptEdit expands or collapses the edit section of a
// predefined prompt entry, mirroring toggleProviderEdit. Cancelling an entry
// that was added but never saved removes it again, and cancelling an existing
// entry restores the values that were present when it was expanded.
func togglePredefinedPromptEdit(this, e *browser.Object) any {
	item := this.ClosestByClassName("predefined-prompt-item")
	if item == nil {
		return nil
	}

	editSection := item.GetElementsByClassName("predefined-prompt-edit-section")[0]
	if editSection == nil {
		return nil
	}

	editBtn := item.GetElementsByClassName("predefined-prompt-edit-btn")[0]

	inputs := item.GetElementsByClassName("predefined-prompt-title")
	inputs = append(inputs, item.GetElementsByClassName("predefined-prompt-prompt")...)
	inputs = append(inputs, item.GetElementsByClassName("predefined-prompt-instant-submit")...)

	expand := false
	if !editSection.HasClass("expanded") {
		expand = true
		editSection.AddClass("expanded")
	} else {
		if item.GetAttribute("data-new") == "true" {
			item.Remove()
			return nil
		}

		editSection.RemoveClass("expanded")
	}

	for _, input := range inputs {
		if expand {
			saveInputValue(input)
		} else {
			restoreInputValue(input)
		}
	}

	if editBtn != nil {
		if expand {
			editBtn.TextContent("Cancel")
		} else {
			editBtn.TextContent("Edit")
		}
	}

	return nil
}

// savePredefinedPrompt applies the edited values to the collapsed header and
// closes the edit section, matching saveProvider.
func savePredefinedPrompt(this, e *browser.Object) any {
	item := this.ClosestByClassName("predefined-prompt-item")
	if item == nil {
		return nil
	}

	item.RemoveAttribute("data-new")

	title := item.GetElementsByClassName("predefined-prompt-title")[0].GetValue()
	prompt := item.GetElementsByClassName("predefined-prompt-prompt")[0].GetValue()
	instantSubmit := item.GetElementsByClassName("predefined-prompt-instant-submit")[0].GetChecked()

	titleDisplay := item.GetElementsByClassName("predefined-prompt-title-display")[0]
	preview := item.GetElementsByClassName("predefined-prompt-preview")[0]
	badge := item.GetElementsByClassName("predefined-prompt-instant-submit-badge")[0]
	updatePredefinedPromptInfo(titleDisplay, preview, badge, title, prompt, instantSubmit)

	// Close the edit section and reset the Edit button label.
	editSection := item.GetElementsByClassName("predefined-prompt-edit-section")[0]
	editSection.RemoveClass("expanded")

	editBtn := item.GetElementsByClassName("predefined-prompt-edit-btn")[0]
	if editBtn != nil {
		editBtn.TextContent("Edit")
	}

	return nil
}

func deletePredefinedPrompt(this, e *browser.Object) any {
	e.PreventDefault()

	item := this.ClosestByClassName("predefined-prompt-item")
	if item == nil {
		return nil
	}

	title := item.GetElementsByClassName("predefined-prompt-title")[0].GetValue()
	if title == "" {
		title = item.GetElementsByClassName("predefined-prompt-title-display")[0].GetTextContent()
	}

	if !browser.Confirm(fmt.Sprintf("Are you sure you want to delete the prompt %q?", title)) {
		return nil
	}

	item.Remove()
	return nil
}

func collectPredefinedPrompts() []wire.PredefinedPrompt {
	doc := browser.Document()
	list := doc.GetElementByID("predefined-prompts-list")
	items := list.GetElementsByClassName("predefined-prompt-item")

	var prompts []wire.PredefinedPrompt

	for i := 0; i < len(items); i++ {
		item := items[i]

		title := item.GetElementsByClassName("predefined-prompt-title")[0].GetValue()
		prompt := item.GetElementsByClassName("predefined-prompt-prompt")[0].GetValue()
		instantSubmit := item.GetElementsByClassName("predefined-prompt-instant-submit")[0].GetChecked()

		prompts = append(prompts, wire.PredefinedPrompt{
			Title:         title,
			Prompt:        prompt,
			InstantSubmit: instantSubmit,
		})
	}

	return prompts
}
