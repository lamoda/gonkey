// Package diff formats differences between ordered string slices.
package diff

import (
	"fmt"
	"strings"
)

const maxLCSCells = 1_000_000

// Slices returns a line-by-line diff from expected to actual. Unchanged rows
// start with a space, removed rows with '-', and added rows with '+'.
func Slices(expected, actual []string) string {
	var out strings.Builder
	write := func(prefix byte, value string) {
		out.WriteByte(prefix)
		_, _ = fmt.Fprintf(&out, "%q\n", value)
	}

	n, m := len(expected), len(actual)
	if n != 0 && m != 0 && n+1 <= maxLCSCells/(m+1) {
		lcs := make([][]int, n+1)
		for i := range lcs {
			lcs[i] = make([]int, m+1)
		}
		for i := n - 1; i >= 0; i-- {
			for j := m - 1; j >= 0; j-- {
				switch {
				case expected[i] == actual[j]:
					lcs[i][j] = lcs[i+1][j+1] + 1
				case lcs[i+1][j] >= lcs[i][j+1]:
					lcs[i][j] = lcs[i+1][j]
				default:
					lcs[i][j] = lcs[i][j+1]
				}
			}
		}

		i, j := 0, 0
		for i < n && j < m {
			switch {
			case expected[i] == actual[j]:
				write(' ', expected[i])
				i++
				j++
			case lcs[i+1][j] >= lcs[i][j+1]:
				write('-', expected[i])
				i++
			default:
				write('+', actual[j])
				j++
			}
		}
		for ; i < n; i++ {
			write('-', expected[i])
		}
		for ; j < m; j++ {
			write('+', actual[j])
		}
	} else {
		for _, value := range expected {
			write('-', value)
		}
		for _, value := range actual {
			write('+', value)
		}
	}

	return strings.TrimSuffix(out.String(), "\n")
}
