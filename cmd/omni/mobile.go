package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"

	"github.com/herlanai/omnigo/internal/appbuild"
	"github.com/herlanai/omnigo/internal/mobilebuild"
)

func mobileCommand(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: omni mobile devices [--json] or omni mobile build|dev|doctor --target ios-simulator|ios|android")
	}
	if args[0] == "-h" || args[0] == "--help" {
		_, err := fmt.Fprintln(out, "Usage: omni mobile devices [--json]\n       omni mobile build|dev|doctor [--device ID for dev] [-config omnigo.json] [-target ios-simulator|ios|android] [-arch arm64|amd64]\nMobile native linking uses cgo; desktop builds remain CGO_ENABLED=0. Device iOS output is unsigned; Android APK is for development.\ndev rebuilds, reinstalls and relaunches on a booted iOS Simulator or a running Android emulator or device whenever sources change; it is a full rebuild loop, not a hot code swap, and does not support the unsigned iOS device target.")
		return err
	}
	action := args[0]
	if action == "devices" {
		f := flag.NewFlagSet("mobile devices", flag.ContinueOnError)
		asJSON := f.Bool("json", false, "emit an array of devices")
		if err := parseFlags(f, args[1:], out); err != nil {
			return err
		}
		if f.NArg() != 0 {
			return errors.New("mobile devices takes no positional arguments")
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		devices, err := mobilebuild.Devices(ctx)
		if err != nil {
			return err
		}
		if *asJSON {
			return json.NewEncoder(out).Encode(devices)
		}
		for _, d := range devices {
			if _, err := fmt.Fprintf(out, "%s\t%s\t%s\t%q\n", d.Target, d.ID, d.State, d.Name); err != nil {
				return err
			}
		}
		return nil
	}
	if action != "build" && action != "dev" && action != "doctor" {
		return fmt.Errorf("unknown mobile command %q", action)
	}
	f := flag.NewFlagSet("mobile "+action, flag.ContinueOnError)
	var device string
	if action == "dev" {
		f.StringVar(&device, "device", "", "exact iOS Simulator UDID or Android device serial")
	}
	config := f.String("config", "omnigo.json", "application configuration")
	target := f.String("target", "ios-simulator", "ios-simulator, ios or android")
	arch := f.String("arch", "arm64", "arm64 or amd64")
	if err := parseFlags(f, args[1:], out); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("mobile command takes no positional arguments")
	}
	t := mobilebuild.Target{Name: *target, Arch: *arch}
	if err := t.Validate(); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if action == "doctor" {
		if _, err := exec.LookPath("go"); err != nil {
			return err
		}
		if t.Name == "android" {
			if _, err := exec.LookPath("gomobile"); err != nil {
				return fmt.Errorf("install golang.org/x/mobile/cmd/gomobile@%s, run gomobile init, and configure Android SDK/NDK", mobilebuild.ToolVersion)
			}
			if os.Getenv("ANDROID_NDK_HOME") == "" && os.Getenv("ANDROID_HOME") == "" {
				return errors.New("set ANDROID_HOME (SDK with NDK); ANDROID_NDK_HOME can override the NDK location")
			}
			if err := mobilebuild.CheckAndroidTools(); err != nil {
				return err
			}
		} else {
			if runtime.GOOS != "darwin" {
				return errors.New("iOS requires macOS and Xcode")
			}
			sdk := "iphoneos"
			if t.Name == "ios-simulator" {
				sdk = "iphonesimulator"
			}
			c := exec.CommandContext(ctx, "xcrun", "--sdk", sdk, "--show-sdk-path")
			c.Stdout = out
			c.Stderr = out
			if err := c.Run(); err != nil {
				return err
			}
		}
		_, err := fmt.Fprintln(out, "Mobile tool locations found; compile, signing and native execution were not tested. See docs/mobile.md.")
		return err
	}
	path, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	d := json.NewDecoder(io.LimitReader(file, 1<<20))
	d.DisallowUnknownFields()
	var c appbuild.Config
	if err = d.Decode(&c); err != nil {
		return err
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return errors.New("expected one configuration object")
	}
	if c.Mobile == nil {
		return errors.New("mobile configuration missing; create with omni init --template mobile")
	}
	if action == "dev" {
		return mobilebuild.Dev(ctx, mobilebuild.DevOptions{Dir: filepath.Dir(path), Config: *c.Mobile, Target: t, Device: device, Out: out})
	}
	result, err := mobilebuild.Build(ctx, filepath.Dir(path), *c.Mobile, t, out)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Built", result, "(experimental; iOS device signing and store release are application-owned)")
	return err
}
