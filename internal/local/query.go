package local

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizeTermOp maps term_op to "and" or "or".
// Empty and whitespace mean and. Any other value is unknown term_op,
// quoting the original argument.
func NormalizeTermOp(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "and":
		return "and", nil
	case "or":
		return "or", nil
	default:
		return "", fmt.Errorf("unknown term_op %s", strconv.Quote(raw))
	}
}

// buildFTSQuery compiles raw into one FTS5 MATCH string.
// A closed ASCII "..." is one phrase unit. Other text splits on Unicode
// whitespace. termOp joins units with AND or OR. This scanner is separate
// from search_file; that tool keeps its own line-substring scan.
func buildFTSQuery(raw, termOp string) (string, error) {
	op, err := NormalizeTermOp(termOp)
	if err != nil {
		return "", err
	}
	units := scanQueryUnits(raw)
	if len(units) == 0 {
		return "", nil
	}
	quoted := make([]string, len(units))
	for i, unit := range units {
		quoted[i] = `"` + strings.ReplaceAll(unit, `"`, `""`) + `"`
	}
	sep := " AND "
	if op == "or" {
		sep = " OR "
	}
	return strings.Join(quoted, sep), nil
}

// scanQueryUnits recognizes phrase and token units before any join.
func scanQueryUnits(query string) []string {
	var units []string
	i := 0
	for i < len(query) {
		i = skipQuerySpace(query, i)
		if i >= len(query) {
			break
		}
		if query[i] == '"' {
			if closeRel := strings.IndexByte(query[i+1:], '"'); closeRel >= 0 {
				interior := query[i+1 : i+1+closeRel]
				i += closeRel + 2
				if strings.TrimSpace(interior) == "" {
					continue
				}
				units = append(units, interior)
				continue
			}
		}
		start := i
		for i < len(query) {
			r, size := utf8.DecodeRuneInString(query[i:])
			if unicode.IsSpace(r) {
				break
			}
			i += size
		}
		field := strings.Trim(query[start:i], "\"'`")
		if field == "" {
			continue
		}
		units = append(units, field)
	}
	return units
}

func skipQuerySpace(s string, i int) int {
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsSpace(r) {
			return i
		}
		i += size
	}
	return i
}
