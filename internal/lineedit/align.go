// Package lineedit holds what the format-preserving edit paths of cns and cmd share.
package lineedit

import (
	"bytes"
	"io"
	"strings"
)

// maxAlignCells bounds the LCS table (n*m cells) of align.
const maxAlignCells = 4_000_000

// Pair is a baseline item I and the edited item J it is paired with; -1 on one side means no partner.
type Pair struct{ I, J int }

// Align pairs n baseline items with m edited items: an LCS under eq gives
// the anchors; unmatched runs between anchors are paired positionally; the
// surplus is {i,-1} (deleted) or {-1,j} (inserted). Result is in edited order.
func Align(n, m int, eq func(i, j int) bool) []Pair {
	var anchors []Pair
	// above this size the table would take too much memory: the items are paired by position
	if n*m <= maxAlignCells {
		l := make([][]int, n+1)
		for i := range l {
			l[i] = make([]int, m+1)
		}
		for i := n - 1; i >= 0; i-- {
			for j := m - 1; j >= 0; j-- {
				if eq(i, j) {
					l[i][j] = l[i+1][j+1] + 1
				} else {
					l[i][j] = max(l[i+1][j], l[i][j+1])
				}
			}
		}
		for i, j := 0, 0; i < n && j < m; {
			switch {
			case eq(i, j) && l[i][j] == l[i+1][j+1]+1:
				anchors = append(anchors, Pair{i, j})
				i, j = i+1, j+1
			case l[i+1][j] >= l[i][j+1]:
				i++
			default:
				j++
			}
		}
	}
	anchors = append(anchors, Pair{n, m})

	var out []Pair
	i, j := 0, 0
	for _, a := range anchors {
		for ; i < a.I && j < a.J; i, j = i+1, j+1 {
			out = append(out, Pair{i, j})
		}
		for ; i < a.I; i++ {
			out = append(out, Pair{i, -1})
		}
		for ; j < a.J; j++ {
			out = append(out, Pair{-1, j})
		}
		if a.I < n {
			out = append(out, a)
			i, j = i+1, j+1
		}
	}
	return out
}

// Render writes with fn and returns the text without its last line ending.
func Render(fn func(w io.Writer) error) (string, error) {
	var buf bytes.Buffer
	if err := fn(&buf); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
