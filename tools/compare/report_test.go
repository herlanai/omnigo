package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMeasurements(t *testing.T) {
	table := map[string][]sample{}
	row := "BenchmarkOpen/ASCII 123 98 ns/op 11.0 MB/s 40 B/op 2 allocs/op\n"
	if err := collect([]byte("goarch: arm64\n"+row), table); err != nil {
		t.Fatal(err)
	}
	if got := table["Open/ASCII"][0]; got != (sample{98, 40, 2}) {
		t.Fatal(got)
	}
	for _, bad := range []string{row + row, strings.Replace(row, "98", "NaN", 1), "BenchmarkBad 10 48 ns/op\n"} {
		if err := collect([]byte(bad), map[string][]sample{}); err == nil {
			t.Fatal(bad)
		}
	}
	table["Open/ASCII"] = append(table["Open/ASCII"], sample{100, 30, 4})
	if m := median(table["Open/ASCII"]); m != (sample{99, 35, 3}) {
		t.Fatal(m)
	}
	var dst bytes.Buffer
	targets := []*target{{name: "one", results: table}, {name: "two"}}
	if report(&dst, targets, 2) == nil {
		t.Fatal("missing second target")
	}
	targets[1].results = table
	if err := report(&dst, targets, 2); err != nil || !strings.Contains(dst.String(), "1.00×") {
		t.Fatal(err, dst.String())
	}
	if report(&dst, targets, 3) == nil {
		t.Fatal("missing round")
	}
}

func TestRoundRangesPreservePairing(t *testing.T) {
	targets := []*target{
		{results: map[string][]sample{"Frame/Grid": {{ns: 55}, {ns: 30}, {ns: 10}}}},
		{results: map[string][]sample{"Frame/Grid": {{ns: 40}, {ns: 30}, {ns: 60}}}},
	}
	var out bytes.Buffer
	if err := ranges(&out, targets); err != nil || !strings.Contains(out.String(), "Frame/Grid,3,10,30,55,30,40,60,1,1,1\n") {
		t.Fatal(err, out.String())
	}
}
