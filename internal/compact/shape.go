package compact

import (
	"regexp"
	"strings"
)

var (
	gitDiffStatRE = regexp.MustCompile(`^\s+(.+?)\s+\|\s+(\d+)\s+([+-]+)\s*$`)
	grepStyleRE   = regexp.MustCompile(`^(.+?)(?::(\d+))?:(.+)$`)
	lsLongRE      = regexp.MustCompile(`^[-drwxlstSugT.@+]+\s+`)
	treeLineRE    = regexp.MustCompile("^[|\\\\`\\-\\s]*[|`\\\\]")
)

func fraction(lines []string, pred func(string) bool, frac float64) bool {
	n := 0
	for _, l := range lines {
		if pred(l) {
			n++
		}
	}
	return float64(n) >= float64(len(lines))*frac
}

func shapeGitDiff(lines []string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, "diff --git ") || strings.HasPrefix(l, "@@ ") || strings.HasPrefix(l, "@@\t") || gitDiffStatRE.MatchString(l) {
			return true
		}
	}
	return false
}

func shapeGrep(lines []string) bool {
	return len(lines) >= 3 && fraction(lines, grepStyleRE.MatchString, 0.7)
}

func shapePathList(lines []string) bool {
	var nonEmpty []string
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			nonEmpty = append(nonEmpty, l)
		}
	}
	// "./x" and "/x" both contain "/".
	return len(nonEmpty) >= 5 && fraction(nonEmpty, func(l string) bool { return strings.Contains(l, "/") }, 0.8)
}

func shapeTree(lines []string) bool {
	return len(lines) >= 5 && fraction(lines, treeLineRE.MatchString, 0.5)
}

func shapeLSLong(lines []string) bool {
	return len(lines) >= 5 && fraction(lines, lsLongRE.MatchString, 0.6)
}

// detectSourceShape names a source-output family from output shape alone. It
// is only consulted when the command is empty, so that unlabeled diff, grep,
// path-list, tree and ls output is never shortened. Ambiguous shapes return
// "" (as ralph does).
func detectSourceShape(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	lines := splitLines(text)
	var hits []string
	for _, d := range []struct {
		family string
		fn     func([]string) bool
	}{
		{FamilyGitDiff, shapeGitDiff},
		{FamilyGrep, shapeGrep},
		{FamilyTree, shapeTree},
		{FamilyLS, shapeLSLong},
		{FamilyFind, shapePathList},
	} {
		if d.fn(lines) {
			hits = append(hits, d.family)
		}
	}
	if len(hits) == 1 {
		return hits[0]
	}
	return ""
}
