package liquidclass

import (
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Messages use an unframed transcript, with material on the bubble, prompt
// and attachments. The scroll state and tail-follow policy belong to baseui.
func Chat(id string, state *ui.ScrollState, children ...*ui.Element) *ui.Element {
	return Frost(ui.Chat(id, state, children...).Gap(12))
}
func MessageScroller(id string, state *ui.ScrollState, children ...*ui.Element) *ui.Element {
	return Frost(ui.MessageScroller(id, state, children...).Padding(10).Gap(14).OverlayScrollbars(true).AutoHideScrollbars(true))
}
func Message(id, author string, end bool, children ...*ui.Element) *ui.Element {
	return Frost(ui.Message(id, author, end, children...).Gap(6))
}
func Marker(id, label string) *ui.Element {
	return Frost(ui.Marker(id, label).Gap(14))
}
func Bubble(id, text string) *ui.Element {
	return Frost(ui.Bubble(id, text).CornerRadius(18).Padding(14))
}
func AIMessage(id, role, text string, o ui.AIMessageOptions) *ui.Element {
	return Frost(ui.AIMessage(id, role, text, o).Gap(6))
}
func Item(id, title, description string, actions ...*ui.Element) *ui.Element {
	return Frost(ui.Item(id, title, description, actions...).CornerRadius(18).Padding(14))
}
func Attachment(id, name, description string, status ui.AttachmentStatus, remove func()) *ui.Element {
	return Frost(ui.Attachment(id, name, description, status, remove).CornerRadius(18).Padding(12))
}
func InlineCitation(id, label string, source ui.Source, open func(string)) *ui.Element {
	return Frost(ui.InlineCitation(id, label, source, open))
}
func Context(id string, usage ui.ContextUsage) *ui.Element {
	return Frost(ui.Context(id, usage))
}
func ModelSelector(id string, state *ui.ModelSelectorState, models []ui.ModelOption, change func(string, string), optionsOverride ...ui.ModelSelectorOptions) *ui.Element {
	return choices(ui.ModelSelector(id, state, models, change, optionsOverride...).Gap(10))
}
func PromptInput(id string, state *ui.PromptInputState, o ui.PromptInputOptions) *ui.Element {
	return Frost(ui.PromptInput(id, state, o).CornerRadius(24).Padding(14).Gap(10))
}
func Suggestion(id, prompt string, choose func(string)) *ui.Element {
	return Frost(ui.Suggestion(id, prompt, choose).CornerRadius(20).Height(40).ButtonPadding(16))
}

// Keep one pane around each disclosure rather than drawing a separate
// surface for every line, log entry or step inside an expanded task.
func disclosurePanel(e *ui.Element) *ui.Element {
	return dataPanel(e).Gap(8).Padding(12)
}
func Sources(id string, sources []ui.Source, state *ui.DisclosureState, open func(string)) *ui.Element {
	return disclosurePanel(ui.Sources(id, sources, state, open))
}
func Task(id, title string, status ui.AIStatus, steps []ui.AIStep, state *ui.DisclosureState) *ui.Element {
	return disclosurePanel(ui.Task(id, title, status, steps, state))
}
func Tool(id string, run ui.ToolRun, state *ui.DisclosureState) *ui.Element {
	return disclosurePanel(ui.Tool(id, run, state))
}
func Trace(id, title string, state *ui.DisclosureState, children ...*ui.Element) *ui.Element {
	return disclosurePanel(ui.Trace(id, title, state, children...))
}
func Subagent(id string, run ui.SubagentRun, state *ui.DisclosureState) *ui.Element {
	return disclosurePanel(ui.Subagent(id, run, state))
}
func Reasoning(id, text string, running bool, duration time.Duration, state *ui.DisclosureState) *ui.Element {
	return disclosurePanel(ui.Reasoning(id, text, running, duration, state))
}
func ChainOfThought(id, title string, state *ui.DisclosureState, steps []ui.AIStep) *ui.Element {
	return disclosurePanel(ui.ChainOfThought(id, title, state, steps))
}
func Queue(id string, steps []ui.AIStep, state *ui.QueueState) *ui.Element {
	return disclosurePanel(ui.Queue(id, steps, state))
}
func TestResults(id string, suites []ui.TestSuite, state *ui.TestResultsState) *ui.Element {
	return disclosurePanel(ui.TestResults(id, suites, state))
}
func Terminal(id string, output ui.TerminalOutput, scroll *ui.ScrollState, options ...ui.TerminalOptions) *ui.Element {
	return dataPanel(ui.Terminal(id, output, scroll, options...)).Padding(14)
}
func Checkpoint(id, label string, restore func()) *ui.Element {
	return dataPanel(ui.Checkpoint(id, label, restore)).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
}
func Plan(id, title, description string, steps []ui.AIStep) *ui.Element {
	return Frost(ui.Plan(id, title, description, steps).CornerRadius(20).Padding(18).Gap(10))
}
func StackTrace(id, message string, frames []ui.StackFrame, open func(ui.StackFrame)) *ui.Element {
	return Frost(ui.StackTrace(id, message, frames, open).CornerRadius(20).Padding(16).Gap(8))
}
func Confirmation(id, title, description string, state *ui.ConfirmationState, decide func(bool)) *ui.Element {
	return Frost(ui.Confirmation(id, title, description, state, decide).CornerRadius(22).Padding(18).Gap(12))
}
func Questionnaire(id string, questions []ui.Question, state *ui.QuestionnaireState, submit func()) *ui.Element {
	return Frost(ui.Questionnaire(id, questions, state, submit).CornerRadius(22).Padding(18).Gap(12))
}
