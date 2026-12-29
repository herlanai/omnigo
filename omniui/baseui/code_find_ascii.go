package baseui

import (
	"regexp/syntax"
	"strings"
)

// A straight-line ASCII match has a bounded sequence of tests and optionally
// one greedy tail. No captures, assertions, alternatives or backtracking.
// Other patterns and all non-ASCII documents use regexp directly. The plan
// is derived from Go's parser after successful regexp compilation.
type asciiSet [2]uint64

func (s asciiSet) has(b byte) bool { return s[b>>6]&(1<<(b&63)) != 0 }

type asciiSearch struct {
	prefix string
	fixed  []asciiSet
	tail   asciiSet
	extra  int
}

func singleASCII(e *syntax.Regexp) (asciiSet, bool) {
	var set asciiSet
	switch e.Op {
	case syntax.OpLiteral:
		if len(e.Rune) != 1 || e.Rune[0] >= 128 || e.Flags&syntax.FoldCase != 0 {
			return set, false
		}
		c := e.Rune[0]
		set[c>>6] |= 1 << (c & 63)
	case syntax.OpCharClass:
		for i := 0; i < len(e.Rune); i += 2 {
			for c := e.Rune[i]; c <= e.Rune[i+1] && c < 128; c++ {
				set[c>>6] |= 1 << (c & 63)
			}
		}
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		set = asciiSet{^uint64(0), ^uint64(0)}
		if e.Op == syntax.OpAnyCharNotNL {
			set[0] &^= 1 << '\n'
		}
	default:
		return set, false
	}
	return set, true
}

func fixedSearchPlan(pattern string) (asciiSearch, bool) {
	var plan asciiSearch
	if len(pattern) > 512 {
		return plan, false
	}
	e, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return plan, false
	}
	nodes := []*syntax.Regexp{e}
	if e.Op == syntax.OpConcat {
		nodes = e.Sub
	}
	for i, n := range nodes {
		if i == 0 && n.Op == syntax.OpLiteral && n.Flags&syntax.FoldCase == 0 {
			plan.prefix = string(n.Rune)
			continue
		}
		lo, hi := 1, 1
		switch n.Op {
		case syntax.OpRepeat:
			lo, hi = n.Min, n.Max
		case syntax.OpPlus:
			hi = -1
		case syntax.OpStar:
			lo, hi = 0, -1
		case syntax.OpQuest:
			lo = 0
		}
		if lo != hi && (i != len(nodes)-1 || n.Flags&syntax.NonGreedy != 0) {
			return plan, false
		}
		if len(plan.fixed)+lo > 64 {
			return plan, false
		}
		if len(n.Sub) == 1 && (n.Op == syntax.OpRepeat || n.Op == syntax.OpPlus || n.Op == syntax.OpStar || n.Op == syntax.OpQuest) {
			n = n.Sub[0]
		}
		set, ok := singleASCII(n)
		if !ok {
			return plan, false
		}
		for range lo {
			plan.fixed = append(plan.fixed, set)
		}
		if lo != hi {
			plan.tail, plan.extra = set, hi-lo
		}
	}
	return plan, len(plan.prefix)+len(plan.fixed) > 0
}

func (f *codeFindIndex) scanASCII(plan asciiSearch, source string, first, last, estimate int) {
	// Apply the scope after scanning so a match crossing a boundary
	// has the same effect on subsequent matches as regexp.FindAll.
	width := len(plan.prefix) + len(plan.fixed)
	reserve := min(estimate, (last-first)/width, 1<<17)
	if cap(f.starts) == 0 {
		f.starts = make([]int, 0, reserve)
	}
	if cap(f.ends) == 0 {
		f.ends = make([]int, 0, reserve)
	}
	limit := len(source) - width
next:
	for at := 0; at <= limit && at < last; {
		if plan.prefix != "" {
			i := strings.Index(source[at:], plan.prefix)
			if i < 0 || at+i > limit {
				break
			}
			at += i
		}
		j := at + len(plan.prefix)
		for _, set := range plan.fixed {
			if !set.has(source[j]) {
				at++
				continue next
			}
			j++
		}
		end := len(source)
		if plan.extra >= 0 {
			end = min(end, j+plan.extra)
		}
		for j < end && plan.tail.has(source[j]) {
			j++
		}
		start := at
		at = j
		if start < first || at > last || f.key.word && !wordEdges(source, start, at) {
			continue
		}
		if start > 0 && source[start-1] == '\r' && source[start] == '\n' || at < len(source) && source[at-1] == '\r' && source[at] == '\n' {
			continue
		}
		f.starts = append(f.starts, start)
		f.ends = append(f.ends, at)
	}
}
