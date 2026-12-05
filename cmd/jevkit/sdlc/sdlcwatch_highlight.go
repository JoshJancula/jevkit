package sdlc

import (
	"strings"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
)

// ttyPrestyled marks rows styled after runtime control bytes are stripped.
const ttyPrestyled = "\x00"
const (
	hlAddBg   = "\x1b[48;5;22m"
	hlDelBg   = "\x1b[48;5;52m"
	hlAddSign = "\x1b[1;92m"
	hlDelSign = "\x1b[1;91m"
	hlHunk    = "\x1b[36m"
)

type watchRowKind int

const (
	rowText watchRowKind = iota
	rowDiffAdd
	rowDiffDel
	rowDiffContext
	rowDiffHunk
	rowDiffFile
)

type watchRow struct {
	kind  watchRowKind
	plain string
}

// watchDetailRows colors diff changes and hunk headers. Source and prose
// remain plain, preserving runtime text without language tokenization.
func watchDetailRows(title string, detail []string, width int, color bool) []watchRow {
	inDiff := strings.Contains(title, "diff")
	var rows []watchRow
	for i, raw := range detail {
		line := ttySafeLine(raw)
		body := strings.TrimPrefix(line, "┃ ")
		kind := rowText
		switch {
		case strings.HasPrefix(body, "diff --git "):
			inDiff, kind = true, rowDiffFile
		case strings.HasPrefix(body, "--- ") && i+1 < len(detail) && strings.HasPrefix(strings.TrimPrefix(ttySafeLine(detail[i+1]), "┃ "), "+++ "):
			inDiff, kind = true, rowDiffFile
		case inDiff && strings.HasPrefix(body, "+++ "):
			kind = rowDiffFile
		case strings.HasPrefix(body, "@@ ") || body == "@@":
			inDiff, kind = true, rowDiffHunk
		case strings.TrimSpace(body) == "```diff":
			inDiff = true
		case inDiff && strings.HasPrefix(body, "+"):
			kind = rowDiffAdd
		case inDiff && strings.HasPrefix(body, "-"):
			kind = rowDiffDel
		case inDiff && strings.HasPrefix(body, " "):
			kind = rowDiffContext
		}
		for _, piece := range ttyWrapPreserve(line, width) {
			if color {
				switch kind {
				case rowDiffAdd, rowDiffDel:
					bg, fg := hlAddBg, hlAddSign
					if kind == rowDiffDel {
						bg, fg = hlDelBg, hlDelSign
					}
					piece = bg + fg + piece + strings.Repeat(" ", max(0, width-app.TextWidth(piece))) + app.ANSIReset
				case rowDiffHunk:
					piece = hlHunk + piece + app.ANSIReset
				}
				piece = ttyPrestyled + piece
			}
			rows = append(rows, watchRow{kind, piece})
		}
	}
	return rows
}
