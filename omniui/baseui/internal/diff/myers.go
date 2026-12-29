package diff

import (
	"math"
	"slices"
)

// A diagonal run represents all the unchanged lines between two edits.
type matchRun struct{ old, next, length int }

// myersRuns records only the d+1 reachable diagonals at edit distance d.
// Index i represents i deletions and d-i insertions. The trace is bounded
// independently of line count and long unchanged runs take one entry each.
func myersRuns(a, b []string) ([]matchRun, bool) {
	limit := min(512, len(a)+len(b))
	if len(a)-len(b) > limit || len(b)-len(a) > limit || len(a) > math.MaxInt32-limit {
		return nil, false
	}
	var trace [513][]int32
	var block []int32
	work := 0
	for d := 0; d <= limit; d++ {
		// Allocate in bands of 32 diagonals. A sparse diff never pays
		// for the maximum distance or for one allocation per frontier.
		if len(block) == 0 {
			rows := min(32, limit-d+1)
			block = make([]int32, rows*(2*d+rows+1)/2)
		}
		line := block[:d+1]
		block = block[d+1:]
		trace[d] = line
		for i := 0; i <= d; i++ {
			work++
			if work > 8_000_000 {
				return nil, false
			}
			x := 0
			if d > 0 {
				previous := trace[d-1]
				if i > 0 && (i == d || previous[i-1] >= previous[i]) {
					x = int(previous[i-1]) + 1
				} else {
					x = int(previous[i])
				}
			}
			y := x + d - 2*i
			for x < len(a) && y < len(b) && a[x] == b[y] {
				x++
				y++
				work++
				if work > 8_000_000 {
					return nil, false
				}
			}
			line[i] = int32(x)
			if x < len(a) || y < len(b) {
				continue
			}
			return backtrack(trace[:d+1], i, x, y), true
		}
	}
	return nil, false
}

func backtrack(trace [][]int32, i, x, y int) []matchRun {
	runs := make([]matchRun, 0, len(trace))
	for d := len(trace) - 1; d > 0; d-- {
		prev := trace[d-1]
		if i > 0 && (i == d || prev[i-1] >= prev[i]) {
			i--
		}
		px := int(prev[i])
		py := px + d - 1 - 2*i
		if n := min(x-px, y-py); n > 0 {
			runs = append(runs, matchRun{x - n, y - n, n})
		}
		x, y = px, py
	}
	if x > 0 {
		runs = append(runs, matchRun{0, 0, x})
	}
	slices.Reverse(runs)
	return runs
}

// sparseRuns handles large edit distances when the number of matching
// line pairs is small. For each old line, visit equal new lines backwards
// so the increasing subsequence cannot use one old line twice. The pair
// budget prevents repetitive inputs from causing quadratic work.
func sparseRuns(a, b []string) ([]matchRun, bool) {
	const limit = 250_000
	if len(a) > limit || len(b) > limit {
		return nil, false
	}
	heads := make(map[string]int, len(b))
	prev := make([]int, len(b))
	for j, s := range b {
		prev[j] = heads[s]
		heads[s] = j + 1
	}
	type pair struct{ old, next, parent int32 }
	pairs := make([]pair, 0, len(b))
	ends, tails := make([]int, 0, min(len(a), len(b))), make([]int, 0, min(len(a), len(b)))
	work := 0
	for i, s := range a {
		for at := heads[s]; at != 0; at = prev[at-1] {
			work++
			if work > limit {
				return nil, false
			}
			j := at - 1
			pos, exact := slices.BinarySearch(ends, j)
			if exact {
				continue
			}
			parent := -1
			if pos > 0 {
				parent = tails[pos-1]
			}
			node := len(pairs)
			pairs = append(pairs, pair{int32(i), int32(j), int32(parent)})
			if pos == len(ends) {
				ends = append(ends, j)
				tails = append(tails, node)
			} else {
				ends[pos], tails[pos] = j, node
			}
		}
	}
	if len(tails) == 0 {
		return nil, false
	}
	runs := make([]matchRun, 0, min(len(tails), len(a)+len(b)-2*len(tails)+1))
	for node := tails[len(tails)-1]; node >= 0; {
		p := pairs[node]
		x, y := int(p.old), int(p.next)
		if n := len(runs); n > 0 && x+1 == runs[n-1].old && y+1 == runs[n-1].next {
			runs[n-1].old, runs[n-1].next = x, y
			runs[n-1].length++
		} else {
			runs = append(runs, matchRun{x, y, 1})
		}
		node = int(p.parent)
	}
	slices.Reverse(runs)
	return runs, true
}
