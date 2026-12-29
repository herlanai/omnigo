package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

type sample struct{ ns, bytes, allocations float64 }

func collect(raw []byte, results map[string][]sample) error {
	seen := map[string]bool{}
	for line := range bytes.Lines(raw) {
		if !bytes.HasPrefix(line, []byte("Benchmark")) {
			continue
		}
		fields := strings.Fields(string(line))
		name := strings.TrimPrefix(fields[0], "Benchmark")
		if seen[name] {
			return fmt.Errorf("duplicate measurement %q", name)
		}
		seen[name] = true
		s := sample{ns: -1, bytes: -1, allocations: -1}
		for i := 3; i < len(fields); i += 2 {
			value, err := strconv.ParseFloat(fields[i-1], 64)
			if err != nil || value < 0 || math.IsInf(value, 0) || math.IsNaN(value) {
				return fmt.Errorf("invalid measurement %q", line)
			}
			switch fields[i] {
			case "ns/op":
				s.ns = value
			case "B/op":
				s.bytes = value
			case "allocs/op":
				s.allocations = value
			}
		}
		if s.ns <= 0 || s.bytes < 0 || s.allocations < 0 {
			return fmt.Errorf("missing measurements in %q", line)
		}
		results[name] = append(results[name], s)
	}
	return nil
}

func median(samples []sample) sample {
	middle := func(field func(sample) float64) float64 {
		v := make([]float64, len(samples))
		for i, m := range samples {
			v[i] = field(m)
		}
		slices.Sort(v)
		return (v[(len(v)-1)/2] + v[len(v)/2]) / 2
	}
	return sample{middle(func(m sample) float64 { return m.ns }), middle(func(m sample) float64 { return m.bytes }), middle(func(m sample) float64 { return m.allocations })}
}

func report(dst io.Writer, targets []*target, rounds int) error {
	if len(targets) < 2 || len(targets[0].results) == 0 {
		return fmt.Errorf("no matched benchmarks")
	}
	var names []string
	for name := range targets[0].results {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, t := range targets {
		for name, cases := range t.results {
			if _, ok := targets[0].results[name]; !ok || len(cases) != rounds {
				return fmt.Errorf("unexpected or incomplete measurements for %s %s", t.name, name)
			}
		}
		for _, name := range names {
			if t.baseline && (strings.HasPrefix(name, "Find/") || name == "DiffDistributed") {
				continue
			}
			if len(t.results[name]) != rounds {
				return fmt.Errorf("missing measurements for %s %s", t.name, name)
			}
		}
	}
	fmt.Fprintf(dst, "每项取 %d 轮的中位数。耗时比为 MyGo 除以 OmniGo，大于 1 表示 OmniGo 用时更短。\n\n", rounds)
	fmt.Fprint(dst, "| 工作负载 | OmniGo ns/op | MyGo ns/op | 耗时比 | OmniGo B/op | MyGo B/op | OmniGo allocs/op | MyGo allocs/op |")
	if len(targets) > 2 {
		fmt.Fprint(dst, " 原版 OmniGo ns/op |")
	}
	fmt.Fprint(dst, "\n| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
	if len(targets) > 2 {
		fmt.Fprint(dst, " ---: |")
	}
	fmt.Fprintln(dst)
	decimal := func(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }
	for _, name := range names {
		this, other := median(targets[0].results[name]), median(targets[1].results[name])
		fmt.Fprintf(dst, "| %s | %.2f | %.2f | %.2f× | %s | %s | %s | %s |", name, this.ns, other.ns, other.ns/this.ns, decimal(this.bytes), decimal(other.bytes), decimal(this.allocations), decimal(other.allocations))
		if len(targets) > 2 {
			if old := targets[2].results[name]; len(old) > 0 {
				fmt.Fprintf(dst, " %.2f |", median(old).ns)
			} else {
				fmt.Fprint(dst, " — |")
			}
		}
		fmt.Fprintln(dst)
	}
	return nil
}

// Write per-round comparisons as well as the independent medians. This
// makes order-sensitive cases and occasional reversals easy to identify.
// Call after report has checked that every round has matching samples.
func ranges(dst io.Writer, targets []*target) error {
	w := csv.NewWriter(dst)
	if err := w.Write([]string{"workload", "rounds", "omni_min_ns", "omni_median_ns", "omni_max_ns", "mygo_min_ns", "mygo_median_ns", "mygo_max_ns", "omni_faster_rounds", "tied_rounds", "omni_slower_rounds"}); err != nil {
		return err
	}
	var names []string
	for name := range targets[0].results {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		a, b := targets[0].results[name], targets[1].results[name]
		row := []string{name, strconv.Itoa(len(a))}
		for _, set := range [][]sample{a, b} {
			lo, hi := set[0].ns, set[0].ns
			for _, x := range set[1:] {
				lo, hi = min(lo, x.ns), max(hi, x.ns)
			}
			for _, x := range []float64{lo, median(set).ns, hi} {
				row = append(row, strconv.FormatFloat(x, 'f', -1, 64))
			}
		}
		faster, tied := 0, 0
		for i, v := range a {
			if v.ns < b[i].ns {
				faster++
			} else if v.ns == b[i].ns {
				tied++
			}
		}
		row = append(row, strconv.Itoa(faster), strconv.Itoa(tied), strconv.Itoa(len(a)-faster-tied))
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
