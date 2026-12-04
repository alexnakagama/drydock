package components

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// Outcome is the result of a key handled by a dialog.
type Outcome int

const (
	// Pending means the dialog is still open.
	Pending Outcome = iota
	// Accepted means the user submitted the prompt or confirmed the dialog.
	Accepted
	// Cancelled means the user dismissed the dialog.
	Cancelled
)

// Prompt is a single-line text prompt: Enter submits, Esc cancels.
type Prompt struct {
	title string
	input textinput.Model
}

// NewPrompt returns a focused prompt with the given title and placeholder,
// and the command that starts its cursor.
func NewPrompt(title, placeholder string) (Prompt, tea.Cmd) {
	// The placeholder is cleaned like every other shown text, so the width
	// measured for it is the width rendered.
	p := Prompt{title: title, input: NewInput("> ", Clean(placeholder))}
	StyleField(&p.input)
	return p, p.input.Focus()
}

// SetMaxWidth sizes the prompt's input for a dialog at most maxWidth cells
// wide. The input scrolls its text as it is edited, which needs its width
// before keys reach it, so call this when the prompt opens and whenever the
// terminal is resized.
func (p *Prompt) SetMaxWidth(maxWidth int) {
	FitInput(&p.input, p.inputWidth(p.inner(maxWidth)))
}

// FitInput sets in's width and scrolls its text so the cursor is visible
// within it. The input only adjusts its scroll window as the cursor moves,
// so after a width change the window is rebuilt: from the start of the
// text, then forward to the cursor.
func FitInput(in *textinput.Model, width int) {
	in.SetWidth(width)
	pos := in.Position()
	in.CursorStart()
	in.SetCursor(pos)
}

// promptTitleGap is how much wider than its title a prompt's content must
// be for the title to fit on the top edge: EdgeLine leaves a title w - 7
// cells on an edge w cells wide, and w is the content width plus
// dialogChrome.
const promptTitleGap = 7 - dialogChrome

// inner returns the content width of the prompt's dialog: wide enough for
// its title on the top edge and for the input's prompt and placeholder,
// within the dialog width bounds.
func (p Prompt) inner(maxWidth int) int {
	content := max(
		ansi.StringWidth(Clean(p.title))+promptTitleGap,
		ansi.StringWidth(p.input.Prompt)+ansi.StringWidth(Clean(p.input.Placeholder)),
	)
	return dialogWidth(content, maxWidth)
}

// inputWidth returns the width of the input's text area in a dialog of the
// given content width: what is left after the prompt and the cursor cell.
func (p Prompt) inputWidth(inner int) int {
	return max(inner-ansi.StringWidth(p.input.Prompt)-1, 1)
}

// Restyle applies the current Styles to the prompt's input, after a
// palette change.
func (p *Prompt) Restyle() { StyleField(&p.input) }

// Value returns the text typed so far, with surrounding spaces removed.
func (p Prompt) Value() string { return strings.TrimSpace(p.input.Value()) }

// Update handles msg and reports whether the prompt was submitted or
// cancelled.
func (p Prompt) Update(msg tea.Msg) (Prompt, Outcome, tea.Cmd) {
	if kmsg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(kmsg, keys.Input.Submit):
			return p, Accepted, nil
		case key.Matches(kmsg, keys.Input.Cancel):
			return p, Cancelled, nil
		}
	}
	var cmd tea.Cmd
	p.input, cmd = UpdateInput(p.input, msg)
	return p, Pending, cmd
}

// View renders the prompt as a dialog at most maxWidth cells wide, three
// lines tall, as a box drawn in the accent color: the title on the top edge,
// shortened with an ellipsis when it does not fit, the input as a field on
// the keycap background across the content width, and the keys (enter to
// apply, esc to cancel) as keycaps on the bottom edge.
func (p Prompt) View(maxWidth int) string {
	inner := p.inner(maxWidth)
	if w := p.inputWidth(inner); w != p.input.Width() {
		// Not sized for this width yet (see SetMaxWidth): size this copy.
		FitInput(&p.input, w)
	}
	// textinput pads a placeholder by rune count from its cell width, which
	// leaves NUL bytes after a double-width placeholder; none may reach the
	// terminal.
	field := Truncate(strings.ReplaceAll(p.input.View(), "\x00", ""), inner)
	if pad := inner - ansi.StringWidth(field); pad > 0 {
		field += Styles.DialogField.Render(strings.Repeat(" ", pad))
	}

	w := inner + dialogChrome
	border := Styles.DialogBorder
	return dialogBox(w, []string{field},
		EdgeLine(w, "╭", "╮", Clean(p.title), "", false, border, Styles.FrameTitle),
		EdgeLine(w, "╰", "╯", "", edgeKeys(w, keys.Input.Submit, keys.Input.Cancel), true, border, border),
		border)
}

// Confirm is a confirmation dialog for a destructive action: only `y`
// confirms, and every other key cancels.
type Confirm struct {
	title string
	body  []string
}

// NewConfirm returns a confirmation dialog. title names the action and body
// describes what it affects, one entry per line; both are untrusted and are
// cleaned before rendering.
func NewConfirm(title string, body ...string) Confirm {
	return Confirm{title: title, body: body}
}

// Update handles a key: `y` confirms, any other key cancels. Messages other
// than key presses leave the dialog open.
func (c Confirm) Update(msg tea.Msg) Outcome {
	kmsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return Pending
	}
	if key.Matches(kmsg, keys.Confirm.Yes) {
		return Accepted
	}
	return Cancelled
}

// maxConfirmLines bounds the body of a confirmation dialog, in lines, so a
// long list (for example many containers) cannot push the dialog's keys off
// screen.
const maxConfirmLines = 12

// MaxConfirmLines is the number of body lines a confirmation dialog shows
// at most. Callers listing many items size the list with ConfirmLines to
// leave room for what must stay visible.
const MaxConfirmLines = maxConfirmLines

// ConfirmLines returns how many body lines entries take in a confirmation
// dialog at its widest, which it is whenever an entry is that long and the
// terminal is wide enough. On a narrower terminal they may take more.
func ConfirmLines(entries []string) int {
	n := 0
	for _, e := range entries {
		n += len(wrapText(Clean(e), maxDialogWidth-dialogChrome))
	}
	return n
}

// maxConfirmTitleLines bounds the title of a confirmation dialog, in lines.
const maxConfirmTitleLines = 2

// confirmLabel is the label on a confirmation's top edge. The warning sign
// marks the dialog as destructive without color too; U+26A0 without a
// variation selector is drawn one cell wide, in text presentation.
const confirmLabel = "⚠ confirm"

// View renders the dialog at most maxWidth cells wide, as a box drawn in the
// error color that marks a destructive action: confirmLabel on the top edge,
// the question in bold, a blank line and the body when there is one, and the
// keys (y to confirm, esc to cancel) as keycaps on the bottom edge. Body
// entries that list affected items (see isItem) are drawn in the normal text
// color and the other entries, notes and counts, muted.
//
// The question and body wrap at spaces, so what the action does and what it
// affects are never cut off; a single word wider than the dialog (such as a
// long image reference) is shortened in the middle, keeping both ends, which
// are what tell similar names apart.
func (c Confirm) View(maxWidth int) string {
	title := Clean(c.title)
	// Each body entry takes at least one line, so only the first
	// maxConfirmLines entries can be shown, and only they are measured.
	shown := make([]string, min(len(c.body), maxConfirmLines))
	content := ansi.StringWidth(title)
	for i := range shown {
		shown[i] = Clean(c.body[i])
		content = max(content, ansi.StringWidth(shown[i]))
	}
	inner := dialogWidth(content, maxWidth)

	var lines []string
	for _, l := range confirmTitle(title, inner) {
		lines = append(lines, Styles.DialogTitle.Render(l))
	}
	if len(c.body) > 0 {
		lines = append(lines, "")
	}
	body, owner := confirmBodyLines(shown, len(c.body), inner)
	for i, l := range body {
		// Styled after wrapping and truncation, so widths were measured on
		// the plain text.
		if owner[i] < 0 || !isItem(shown[owner[i]]) {
			l = Styles.DialogNote.Render(l)
		}
		lines = append(lines, l)
	}

	w := inner + dialogChrome
	border := Styles.ConfirmBorder
	return dialogBox(w, lines,
		EdgeLine(w, "╭", "╮", confirmLabel, "", false, border, border.Bold(true)),
		EdgeLine(w, "╰", "╯", "", edgeKeys(w, keys.Confirm.Yes, keys.Input.Cancel), true, border, border),
		border)
}

// dialogBox draws a dialog w cells wide: the top edge, each content line
// between the sides in border, fitted to the content width with a cell of
// padding on each side, and the bottom edge. A full reset ends each content
// line, so no style reaches the side.
func dialogBox(w int, lines []string, top, bottom string, border lipgloss.Style) string {
	side := border.Render("│")
	out := make([]string, 0, len(lines)+2)
	out = append(out, top)
	for _, l := range lines {
		out = append(out, side+" "+Fit(l, w-dialogChrome)+ansi.ResetStyle+" "+side)
	}
	out = append(out, bottom)
	return strings.Join(out, "\n")
}

// isItem reports whether a cleaned confirmation body entry lists an affected
// item (a container, image, volume or network), as opposed to a note.
//
// The views follow a convention: an entry that lists an item is indented by
// two spaces ("  old  exited"), and a note is not ("Their volumes are
// kept."). The one exception is a count of entries left out ("  … and 4
// more"), which a bulk delete indents like its items but which is a note.
// The convention only decides a line's color, never its text.
func isItem(entry string) bool {
	return strings.HasPrefix(entry, "  ") &&
		!strings.HasPrefix(strings.TrimLeft(entry, " "), moreLead)
}

// confirmTitle returns the lines of a confirmation's cleaned title, wrapped
// to width and capped at maxConfirmTitleLines; text past the cap is cut
// with an ellipsis.
func confirmTitle(title string, width int) []string {
	lines := wrapText(title, width)
	if len(lines) <= maxConfirmTitleLines {
		return lines
	}
	last := maxConfirmTitleLines - 1
	lines[last] = Truncate(lines[last]+" "+strings.Join(lines[last+1:], " "), width)
	return lines[:maxConfirmTitleLines]
}

// moreLead starts the line that counts entries left out of a list.
const moreLead = "… and "

// confirmBodyLines returns the lines of a confirmation's body, each at most
// width cells wide: the cleaned entries wrapped by wrapText. total is the
// number of body entries, of which entries are the first. When the lines
// exceed maxConfirmLines, the last line shown counts the entries left out or
// shown only in part. For each line, owner holds the index in entries of the
// entry it belongs to, or -1 for the line counting the entries left out.
func confirmBodyLines(entries []string, total, width int) (lines []string, owner []int) {
	for i, e := range entries {
		for _, l := range wrapText(e, width) {
			lines = append(lines, l)
			owner = append(owner, i)
		}
	}
	if len(lines) <= maxConfirmLines && len(entries) == total {
		return lines, owner
	}
	keep := min(len(lines), maxConfirmLines-1)
	// Entries cut short count as left out: the first is the entry of the
	// first line dropped, or the entry after the last line kept.
	first := len(entries)
	if keep < len(lines) {
		first = owner[keep]
	}
	more := Truncate(moreLead+itoa(total-first)+" more", width)
	return append(lines[:keep], more), append(owner[:keep], -1)
}

// wrapText wraps cleaned text s at spaces into lines at most width cells
// wide. A line still wider than width, a single long word, is shortened in
// the middle by TruncateMiddle.
func wrapText(s string, width int) []string {
	lines := strings.Split(ansi.Wordwrap(s, width, ""), "\n")
	for i, l := range lines {
		lines[i] = TruncateMiddle(l, width)
	}
	return lines
}

// dialogChrome is the width taken by a dialog's sides and the cell of
// padding inside each.
const dialogChrome = 4

// Bounds on a dialog's total width, border included.
const (
	minDialogWidth = 40
	maxDialogWidth = 60
)

// dialogWidth returns the content width of a dialog whose widest content
// line is content cells: the total width is fitted to the content, clamped
// to [minDialogWidth, maxDialogWidth] and then to maxWidth, the terminal
// width. The result is at least 1, so on a terminal narrower than
// dialogChrome+1 cells the dialog is wider than the terminal; the screen
// compositor clips it there.
func dialogWidth(content, maxWidth int) int {
	total := min(max(content+dialogChrome, minDialogWidth), maxDialogWidth, maxWidth)
	return max(total-dialogChrome, 1)
}
