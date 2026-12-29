// Command native measures real macOS windows in isolated child processes.
// It reads window metadata for the child PID only and never captures the screen.
package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"structs"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type target struct {
	name, binary string
	size         int64
}

// sys/resource.h, rusage_info_v2. Query the child only, excluding WindowServer.
type usage struct {
	_                                                                                   structs.HostLayout
	UUID                                                                                [16]byte
	User, System, PackageWakeups, InterruptWakeups, Pageins, Wired, Resident, Footprint uint64
	Other                                                                               [10]uint64
}

type timebase struct {
	_            structs.HostLayout
	Numer, Denom uint32
}

var (
	windowInfo         func(uint32, uint32) objc.ID
	processUsage       func(int32, int32, *usage) int32
	ticks              timebase
	ownerKey, layerKey objc.ID
)

func load() {
	open := func(path string) uintptr {
		h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			log.Fatal(err)
		}
		return h
	}
	open("/System/Library/Frameworks/Foundation.framework/Foundation")
	graph := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
	system := open("/usr/lib/libSystem.B.dylib")
	purego.RegisterLibFunc(&windowInfo, graph, "CGWindowListCopyWindowInfo")
	purego.RegisterLibFunc(&processUsage, system, "proc_pid_rusage")
	var tb func(*timebase) int32
	purego.RegisterLibFunc(&tb, system, "mach_timebase_info")
	if tb(&ticks) != 0 || ticks.Denom == 0 {
		log.Fatal("mach_timebase_info failed")
	}
}

var sel = objc.RegisterName

func visible(pid int) bool {
	// On-screen windows, excluding desktop elements. This is an upper bound on
	// the time to a visible window, not a measurement of first presented pixels.
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	list := windowInfo(1|16, 0)
	if list == 0 {
		return false
	}
	defer list.Send(sel("release"))
	for i := range int(list.Send(sel("count"))) {
		window := list.Send(sel("objectAtIndex:"), uintptr(i))
		if int(window.Send(sel("objectForKey:"), ownerKey).Send(sel("intValue"))) == pid &&
			window.Send(sel("objectForKey:"), layerKey).Send(sel("intValue")) == 0 {
			return true
		}
	}
	return false
}

func childCommand(ctx context.Context, t target, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, t.binary, args...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "_NS_4445425547=") && !strings.HasPrefix(v, "OMNIGO_GENERATE=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	return cmd
}

func cpu(v usage) time.Duration {
	return time.Duration((v.User + v.System) * uint64(ticks.Numer) / uint64(ticks.Denom))
}

func measure(t target, round int, idle time.Duration) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), idle+15*time.Second)
	defer cancel()
	cmd := childCommand(ctx, t)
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
	start := time.Now()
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
			err = fmt.Errorf("%s: %w\n%s", t.name, err, logs.String())
		}
	}()
	buf := bufio.NewReader(stdout)
	for {
		line, err := buf.ReadString('\n')
		if err != nil {
			return fmt.Errorf("waiting for ready: %w", err)
		}
		if strings.TrimSpace(line) == "ready" {
			break
		}
	}
	ready := time.Since(start)
	// Continue draining child output so an unexpected log cannot fill a pipe.
	drained := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, buf); close(drained) }()
	pid := cmd.Process.Pid
	for !visible(pid) {
		select {
		case <-ctx.Done():
			return fmt.Errorf("no visible layer-zero window for %d", pid)
		case <-drained:
			return fmt.Errorf("exited before window became visible")
		case <-time.After(time.Millisecond):
		}
	}
	shown := time.Since(start)
	var first, last usage
	warm := min(idle/2, time.Second)
	sample := func(after time.Duration, v *usage) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-drained:
			return fmt.Errorf("exited during idle interval")
		case <-time.After(after):
		}
		if processUsage(int32(pid), 2, v) != 0 {
			return fmt.Errorf("proc_pid_rusage failed")
		}
		return nil
	}
	if err = sample(warm, &first); err != nil {
		return err
	}
	from := time.Now()
	if err = sample(idle-warm, &last); err != nil {
		return err
	}
	elapsed := time.Since(from)
	if err = input.Close(); err != nil {
		return err
	}
	<-drained
	if err = cmd.Wait(); err != nil {
		return err
	}
	total := cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	if cpu(last) > total+2*time.Millisecond || cpu(first) > cpu(last) || last.Resident == 0 || last.Footprint == 0 {
		return fmt.Errorf("invalid process sample: cpu=%s/%s, process total=%s, RSS=%d, footprint=%d", cpu(first), cpu(last), total, last.Resident, last.Footprint)
	}
	if round > 0 {
		fmt.Printf("%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", round, t.name, t.size, ready.Microseconds(), shown.Microseconds(), last.Resident, last.Footprint, elapsed.Microseconds(), (cpu(last) - cpu(first)).Microseconds(), cpu(last).Microseconds(), total.Microseconds())
	}
	return nil
}

func main() {
	runtime.LockOSThread()
	log.SetFlags(0)
	defaultPath := flag.String("omni", "", "OmniGo counter or animation executable")
	compact := flag.String("compact", "", "OmniGo counter with omnigo_goonly")
	mygo := flag.String("mygo", "", "MyGo counter or animation executable")
	rounds := flag.Int("rounds", 6, "recorded rounds, after one warm-up per app")
	idle := flag.Duration("idle", 5*time.Second, "idle time after both readiness and window visibility")
	scenes := flag.String("scenes", "", "run animated windows instead of counters, e.g. List,Grid,Wrap")
	warm := flag.Int("warmup", 120, "updates before sampling each animated window")
	frames := flag.Int("frames", 322, "updates to sample per animated window")
	flag.Parse()
	if *rounds < 1 || *idle <= 0 || *mygo == "" || *defaultPath == "" || (*scenes == "" && *compact == "") {
		flag.Usage()
		os.Exit(2)
	}
	targets := []target{{"OmniGo", *defaultPath, 0}, {"GoOnly", *compact, 0}, {"MyGo", *mygo, 0}}
	if *scenes != "" {
		targets = []target{targets[0], targets[2]}
	}
	for i, t := range targets {
		path, err := filepath.Abs(t.binary)
		if err != nil {
			log.Fatal(err)
		}
		stat, err := os.Stat(path)
		if err != nil {
			log.Fatal(err)
		}
		targets[i].binary, targets[i].size = path, stat.Size()
	}
	load()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	str := objc.ID(objc.GetClass("NSString"))
	ownerKey = str.Send(sel("stringWithUTF8String:"), "kCGWindowOwnerPID")
	layerKey = str.Send(sel("stringWithUTF8String:"), "kCGWindowLayer")
	if *scenes != "" {
		if err := animations(targets, strings.Split(*scenes, ","), *rounds, *warm, *frames); err != nil {
			log.Fatal(err)
		}
		return
	}
	fmt.Println("round,app,executable_bytes,ready_us,ready_and_visible_us,rss_bytes,phys_footprint_bytes,idle_sample_us,idle_cpu_us,cpu_to_sample_us,total_cpu_us")
	for n := 0; n <= *rounds; n++ {
		for i := range targets {
			t := targets[(i+n)%len(targets)]
			fmt.Fprintf(os.Stderr, "round %d/%d %s\n", n, *rounds, t.name)
			duration := *idle
			if n == 0 {
				duration = min(duration, 500*time.Millisecond)
			}
			if err := measure(t, n, duration); err != nil {
				log.Fatal(err)
			}
		}
	}
}
