package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Keep the two executables and the scene order balanced. Each process warms
// its own caches and draws the same number of updates before measurement.
func animations(targets []target, scenes []string, rounds, warm, frames int) error {
	if len(targets) != 2 || warm < 1 || warm > 10000 || frames < 2 || frames > 20000 {
		return fmt.Errorf("invalid animation parameters")
	}
	seen := map[string]bool{}
	for _, scene := range scenes {
		switch scene {
		case "List", "ListJump", "Grid", "GridSingle", "Wrap":
		default:
			return fmt.Errorf("unknown scene %q", scene)
		}
		if seen[scene] {
			return fmt.Errorf("duplicate scene %q", scene)
		}
		seen[scene] = true
	}
	fmt.Println("round,scene,app,warmup,updates,elapsed_ns,updates_per_second,median_gap_ns,p99_gap_ns,max_gap_ns,cpu_per_update_ns,peak_sampled_phys_bytes,last_phys_bytes,last_rss_bytes,samples")
	for n := range rounds {
		for j := range scenes {
			k := (n + j) % len(scenes)
			for i := range targets {
				t := targets[(n+k+i)%len(targets)]
				fmt.Fprintf(os.Stderr, "round %d/%d %s %s\n", n+1, rounds, scenes[k], t.name)
				if err := animate(t, n+1, scenes[k], warm, frames); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Keep measuring in the parent. A marker on either side of the run separates
// the animation from startup, the warmup, and the application's shutdown.
func animate(t target, round int, scene string, warm, frames int) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second+time.Duration(warm+frames)*250*time.Millisecond)
	defer cancel()
	cmd := childCommand(ctx, t, "-scene", scene, "-warmup", strconv.Itoa(warm), "-frames", strconv.Itoa(frames))
	var logs bytes.Buffer
	cmd.Stderr = &logs
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() {
		input.Close()
		if cmd.ProcessState == nil {
			cancel()
			cmd.Wait()
		}
		if err != nil {
			err = fmt.Errorf("%s %s: %w\n%s", t.name, scene, err, logs.String())
		}
	}()

	events := make(chan string, 2)
	go func() {
		defer close(events)
		scan := bufio.NewScanner(stdout)
		for scan.Scan() {
			line := strings.TrimSpace(scan.Text())
			if line == "start" || strings.HasPrefix(line, "end ") {
				select {
				case events <- line:
				case <-ctx.Done():
					return
				}
				if strings.HasPrefix(line, "end ") {
					_, _ = io.Copy(io.Discard, stdout)
					return
				}
			}
		}
	}()
	if line := <-events; line != "start" {
		return fmt.Errorf("missing start marker: %q", line)
	}
	pid := cmd.Process.Pid
	var peak uint64
	var samples int
	var first, last usage
	sample := func(v *usage) error {
		if processUsage(int32(pid), 2, v) != 0 || v.Footprint == 0 || v.Resident == 0 {
			return fmt.Errorf("invalid process sample for %d", pid)
		}
		peak = max(peak, v.Footprint)
		samples++
		return nil
	}
	if err = sample(&first); err != nil {
		return err
	}
	if !visible(pid) {
		return fmt.Errorf("warmup did not produce a visible window")
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	var result string
	for result == "" {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case line, ok := <-events:
			if !ok {
				return fmt.Errorf("missing end marker")
			}
			result = line
		case <-ticker.C:
		}
		if err = sample(&last); err != nil {
			return err
		}
	}
	ticker.Stop()
	if !visible(pid) {
		return fmt.Errorf("window disappeared during the run")
	}
	if err = input.Close(); err != nil {
		return err
	}
	<-events
	if err = cmd.Wait(); err != nil {
		return err
	}
	var count int
	var duration, median, p99, maximum int64
	if _, err = fmt.Sscanf(result, "end %d %d %d %d %d", &count, &duration, &median, &p99, &maximum); err != nil {
		return err
	}
	if count != frames || median <= 0 || p99 < median || maximum < p99 || duration < maximum {
		return fmt.Errorf("invalid frame statistics: %q", result)
	}
	total := cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	if cpu(last) > total+2*time.Millisecond || cpu(first) >= cpu(last) {
		return fmt.Errorf("invalid process time: %v to %v, total %v", cpu(first), cpu(last), total)
	}
	fmt.Printf("%d,%s,%s,%d,%d,%d,%.3f,%d,%d,%d,%.2f,%d,%d,%d,%d\n",
		round, scene, t.name, warm, count, duration, float64(count)*1e9/float64(duration), median, p99, maximum,
		float64(cpu(last)-cpu(first))/float64(count), peak, last.Footprint, last.Resident, samples)
	return nil
}
