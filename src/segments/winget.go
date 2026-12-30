package segments

import (
	"math"
	"strings"
	"unicode"

	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"golang.org/x/text/width"
)

// Id and Available are two words in Korean, joining them keeps every column header a single word.
var koreanHeaders = strings.NewReplacer("장치 ID", "장치xID", "사용 가능", "사용x가능")

type WinGet struct {
	Base

	Updates     []WinGetPackage
	UpdateCount int
}

type WinGetPackage struct {
	Name      string
	ID        string
	Current   string
	Available string
}

func (w *WinGet) Template() string {
	return " \uf409 {{ .UpdateCount }} "
}

func (w *WinGet) Enabled() bool {
	if w.env.GOOS() != runtime.WINDOWS {
		return false
	}

	if !w.env.HasCommand("winget") {
		return false
	}

	output, err := w.env.RunCommand("winget", "upgrade")
	if err != nil {
		return false
	}

	w.Updates = w.parseWinGetOutput(output)
	w.UpdateCount = len(w.Updates)

	return w.UpdateCount > 0
}

func (w *WinGet) parseWinGetOutput(output string) []WinGetPackage {
	var packages []WinGetPackage
	var columnIndices []int

	lines := strings.Split(output, "\n")

	for i, line := range lines {
		if isSeparator(line) {
			columnIndices = tableColumns(lines, i)
			continue
		}

		// The header of a following table is not a package
		if i+1 < len(lines) && isSeparator(lines[i+1]) {
			continue
		}

		pkg, ok := parsePackage(line, columnIndices)
		if !ok {
			continue
		}

		packages = append(packages, pkg)
	}

	return packages
}

// winget prints packages that require explicit targeting in a table of their own, with its own column widths.
func tableColumns(lines []string, separatorIndex int) []int {
	if separatorIndex == 0 {
		return nil
	}

	columnIndices := findColumnIndices(koreanHeaders.Replace(lines[separatorIndex-1]))

	// We need at least 4 columns: Name, Id, Version, Available
	if len(columnIndices) < 4 {
		return nil
	}

	// Without a Source column, Available runs to the end of the line
	if len(columnIndices) == 4 {
		columnIndices = append(columnIndices, math.MaxInt)
	}

	return columnIndices
}

func isSeparator(line string) bool {
	line = strings.TrimSpace(line)
	return strings.Contains(line, "---") && strings.Trim(line, "-") == "" ||
		strings.Contains(line, "───") && strings.Trim(line, "─") == ""
}

func parsePackage(line string, columnIndices []int) (WinGetPackage, bool) {
	// Lines that are too short to contain all fields are not packages
	if len(columnIndices) == 0 || cellCount(line) < columnIndices[3] {
		return WinGetPackage{}, false
	}

	var fields [4]string
	for i := range fields {
		field := extractField(line, columnIndices[i], columnIndices[i+1])

		// winget puts a space between columns, the localized sentences around the tables ignore them
		if i < 3 && !strings.HasSuffix(field, " ") {
			return WinGetPackage{}, false
		}

		fields[i] = strings.TrimSpace(field)
	}

	pkg := WinGetPackage{Name: fields[0], ID: fields[1], Current: fields[2], Available: fields[3]}

	// Package IDs never contain a space
	if pkg.Name == "" || pkg.ID == "" || strings.Contains(pkg.ID, " ") {
		return WinGetPackage{}, false
	}

	return pkg, true
}

func findColumnIndices(headerLine string) []int {
	var allIndices []int
	prevWasLetter := false
	column := 0

	for _, char := range headerLine {
		isLetter := unicode.IsLetter(char)

		if isLetter && !prevWasLetter {
			// Found transition from non-letter to letter - this is a column start
			allIndices = append(allIndices, column)
		}

		prevWasLetter = isLetter
		column += cellWidth(char)
	}

	// Get the last 5 column positions (Name, Id, Version, Available, Source)
	// This handles cases where there's garbage before the actual header
	if len(allIndices) < 5 {
		return allIndices
	}

	lastFive := allIndices[len(allIndices)-5:]

	// Make all positions relative to the first column position
	firstColPos := lastFive[0]
	relativeIndices := make([]int, len(lastFive))
	for i, pos := range lastFive {
		relativeIndices[i] = pos - firstColPos
	}

	return relativeIndices
}

func extractField(line string, startIndex, endIndex int) string {
	var field strings.Builder
	column := 0

	for _, char := range line {
		if column >= endIndex {
			break
		}

		if column >= startIndex {
			field.WriteRune(char)
		}

		column += cellWidth(char)
	}

	return field.String()
}

func cellCount(line string) int {
	count := 0
	for _, char := range line {
		count += cellWidth(char)
	}

	return count
}

// winget lines its columns up in terminal cells, and wide characters such as CJK take two cells.
func cellWidth(char rune) int {
	// Combining marks and joiners share the cell of the character before them
	if unicode.In(char, unicode.Mn, unicode.Me, unicode.Cf) {
		return 0
	}

	switch width.LookupRune(char).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	default:
		return 1
	}
}
