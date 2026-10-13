package sdlc

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
)

func ttyBox(title string, body []string, width int) []string {
	inner := max(1, width-4)
	border := "┌─ " + ttyFit(ttyClean(title), max(1, width-5))
	border += strings.Repeat("─", max(0, width-1-utf8.RuneCountInString(border))) + "┐"
	lines := []string{border}
	for _, line := range body {
		var content string
		if styled, ok := strings.CutPrefix(line, ttyPrestyled); ok {
			content = ttyFit(styled, inner)
		} else {
			content = ttyFit(ttySafeLine(line), inner)
		}
		lines = append(lines, "│ "+content+strings.Repeat(" ", max(0, inner-app.TextWidth(content)))+" │")
	}
	lines = append(lines, "└"+strings.Repeat("─", width-2)+"┘")
	return lines
}

// ttyWrapPreserve wraps visual text without collapsing code indentation or
// diff markers. The caller scrolls the resulting visual rows.

func ttyWrapPreserve(raw string, width int) []string {
	line := ttySafeLine(raw)
	if width < 1 {
		return []string{""}
	}
	if utf8.RuneCountInString(line) <= width {
		return []string{line}
	}
	indent := ""
	for _, r := range line {
		if r != ' ' {
			break
		}
		indent += " "
	}
	if len(indent) >= width/2 {
		indent = "  "
	}
	continuation := indent
	if strings.HasPrefix(strings.TrimSpace(line), "┃ ") {
		continuation += "┃ "
	}
	if utf8.RuneCountInString(continuation) >= width {
		continuation = ""
	}
	var out []string
	runes := []rune(line)
	prefix := []rune(continuation)
	for len(runes) > width {
		cut := width
		for i := width; i > width/2; i-- {
			if unicode.IsSpace(runes[i-1]) {
				cut = i
				break
			}
		}
		out = append(out, string(runes[:cut]))
		runes = runes[cut:]
		for len(runes) > 0 && runes[0] == ' ' {
			runes = runes[1:]
		}
		runes = append(append([]rune(nil), prefix...), runes...)
	}
	return append(out, string(runes))
}

func ttyFrame(lines []string, width, height int) string {
	// Leave the last terminal row untouched to avoid an automatic scroll.
	limit := max(1, height-1)
	if len(lines) > limit {
		footer := lines[len(lines)-1]
		lines = append(append([]string{}, lines[:limit-2]...), "… more activity in saved logs", footer)
	}
	for i := range lines {
		lines[i] = ttyFit(lines[i], width)
	}
	return strings.Join(lines, "\r\n")
}

func ttyWrapLabel(label, value string, width, maxLines int) []string {
	value = ttyClean(value)
	if width <= len(label)+8 || utf8.RuneCountInString(label+value) <= width {
		return []string{label + value}
	}
	var lines []string
	for len(value) > 0 && len(lines) < maxLines {
		prefix := label
		if len(lines) > 0 {
			prefix = strings.Repeat(" ", utf8.RuneCountInString(label))
		}
		limit := width - utf8.RuneCountInString(prefix)
		runes := []rune(value)
		if len(runes) <= limit {
			lines = append(lines, prefix+value)
			break
		}
		cut := limit
		for cut > limit/2 && !unicode.IsSpace(runes[cut]) {
			cut--
		}
		if cut <= limit/2 {
			cut = limit
		}
		part := strings.TrimSpace(string(runes[:cut]))
		if len(lines) == maxLines-1 {
			lines = append(lines, prefix+ttyFit(part+"…", limit))
			break
		}
		lines = append(lines, prefix+part)
		value = strings.TrimSpace(string(runes[cut:]))
	}
	return lines
}

func ttyStyleLine(line string) string {
	style := func(code, s string) string { return code + s + app.ANSIReset }
	if strings.HasPrefix(line, "SDLC  ") {
		if before, after, ok := strings.Cut(line, "  ·  "); ok {
			status := after
			code := app.ANSICyan
			if strings.Contains(status, "paused") || strings.Contains(status, "failed") {
				code = app.ANSIYellow
			} else if strings.Contains(status, "done") {
				code = app.ANSIGreen
			}
			return style(app.ANSIBold, before) + "  ·  " + style(code, status)
		}
	}
	if after, ok := strings.CutPrefix(line, "┌─ "); ok {
		content := after
		at := strings.Index(content, " · ")
		if at < 0 {
			at = strings.Index(content, "─")
			if at < 0 {
				at = len(content)
			}
		}
		code := app.ANSICyan
		if strings.Contains(content, "working") {
			code = app.ANSIGreen
		}
		return style(app.ANSIDim, "┌─ ") + style(code, content[:at]) + style(app.ANSIDim, content[at:])
	}
	if strings.HasPrefix(line, "└") {
		return style(app.ANSIDim, line)
	}
	if after, ok := strings.CutPrefix(line, "│ "); ok {
		content := after
		right := ""
		if strings.HasSuffix(content, " │") {
			content = content[:len(content)-len(" │")]
			right = style(app.ANSIDim, " │")
		}
		if strings.Contains(content, "\x1b[") {
			// Detail rows arrive highlighted by watchDetailRows.
			return style(app.ANSIDim, "│ ") + content + right
		}
		code := ""
		trimmed := strings.TrimSpace(content)
		switch {
		case strings.HasPrefix(trimmed, "Error:"), strings.HasPrefix(trimmed, "stderr:"):
			code = app.ANSIRed
		case strings.HasPrefix(content, "Now  "):
			code = app.ANSICyan
		case strings.HasPrefix(content, "History  "):
			code = app.ANSIYellow
		case strings.HasPrefix(content, "› "):
			code = app.ANSICyan
		case strings.HasPrefix(content, "Recent  "):
			code = app.ANSIDim
		case strings.HasPrefix(content, "Agent result"), strings.HasPrefix(content, "Result  "):
			code = app.ANSIGreen
		case strings.HasPrefix(content, "Tool result"), strings.HasPrefix(content, "Files changed"), strings.HasPrefix(content, "Files being edited"), strings.HasPrefix(content, "Edit · "), strings.HasPrefix(content, "Write · "):
			code = app.ANSIYellow
		}
		if code != "" {
			content = style(code, content)
		}
		return style(app.ANSIDim, "│ ") + content + right
	}
	for _, label := range []string{"Task  ", "Budget  ", "Children  ", "DECISIONS", "Usage  "} {
		if strings.HasPrefix(line, label) {
			return style(app.ANSIDim, label) + line[len(label):]
		}
	}
	if strings.HasPrefix(line, "PAUSED  ") {
		return style(app.ANSIYellow, "PAUSED  ") + line[len("PAUSED  "):]
	}
	for _, label := range []string{"NEXT  ", "GUIDANCE  "} {
		if strings.HasPrefix(line, label) {
			return style(app.ANSICyan, label) + line[len(label):]
		}
	}
	if strings.HasPrefix(line, "  ") && strings.Contains(line, " · ") {
		content := strings.TrimLeft(line, " ")
		kindAt := strings.Index(content, "  ")
		outcomeAt := strings.Index(content, " · ")
		if kindAt >= 0 && outcomeAt > kindAt+2 {
			choiceStart := len(line) - len(content) + kindAt + 2
			choice := content[kindAt+2 : outcomeAt]
			code := ""
			switch choice {
			case "failed":
				code = app.ANSIRed
			case "pass":
				code = app.ANSIGreen
			}
			if code != "" {
				return style(app.ANSIDim, line[:choiceStart]) + style(code, choice) + style(app.ANSIDim, line[choiceStart+len(choice):])
			}
		}
		return style(app.ANSIDim, line)
	}
	return line
}

// ttyFit clips to width visible runes. SGR sequences are zero-width, so a
// pre-styled row is cut on its text and closed with a reset.

func ttyFit(s string, width int) string {
	if width < 1 {
		return ""
	}
	if app.TextWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	styled, seen := false, 0
	for i := 0; i < len(s); {
		if loc := []int(nil); s[i] == '\x1b' {
			loc = app.ANSISGR.FindStringIndex(s[i:])
			if loc != nil && loc[0] == 0 {
				b.WriteString(s[i : i+loc[1]])
				i += loc[1]
				styled = true
				continue
			}
		}
		if seen == width-1 {
			break
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r)
		i += size
		seen++
	}
	b.WriteString("…")
	if styled {
		b.WriteString(app.ANSIReset)
	}
	return b.String()
}

func ttyClean(s string) string {
	return strings.Join(strings.Fields(ttySafeLine(s)), " ")
}

func ttySafeLine(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == ']' {
			i += 2
			for i < len(s) && s[i] != '\a' && (s[i] != '\x1b' || i+1 >= len(s) || s[i+1] != '\\') {
				i++
			}
			if i < len(s) && s[i] == '\x1b' {
				i += 2
			} else if i < len(s) {
				i++
			}
			continue
		}
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < '@' || s[i] > '~') {
				i++
			}
			if i < len(s) {
				i++
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == '\t' {
			b.WriteString("    ")
		} else if unicode.IsControl(r) {
			b.WriteRune(' ')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func watchDraftTail(draft string, width int) string {
	runes := []rune(draft)
	if width < 4 || len(runes) <= width {
		return draft
	}
	return "…" + string(runes[len(runes)-width+1:])
}
