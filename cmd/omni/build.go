package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/herlanai/omnigo/internal/appbuild"
)

func buildApplication(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	config := flags.String("config", "omnigo.json", "trusted application build configuration")
	if err := parseFlags(flags, args, output); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: omni build [-config omnigo.json]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	target, err := appbuild.Build(ctx, *config, output, nil)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "Built %s (executable only; use application packaging for distribution)\n", target)
	return err
}

func packageApplication(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("package", flag.ContinueOnError)
	config := flags.String("config", "omnigo.json", "application build and bundle configuration")
	var opts appbuild.PackageOptions
	flags.StringVar(&opts.Sign, "sign", "", "macOS Developer ID Application identity (default ad-hoc)")
	flags.StringVar(&opts.NotaryProfile, "notary-profile", "", "upload signed app and DMG to Apple for notarization using a keychain profile")
	flags.StringVar(&opts.WindowsCert, "windows-cert", "", "Windows certificate thumbprint for SignTool")
	if err := parseFlags(flags, args, output); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: omni package [-config omnigo.json] [-sign identity [-notary-profile profile] | -windows-cert thumbprint]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	path, err := appbuild.Package(ctx, *config, opts, output)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "Packaged %s\n", path)
	return err
}

func devApplication(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("dev", flag.ContinueOnError)
	config := flags.String("config", "omnigo.json", "application configuration")
	if err := parseFlags(flags, args, output); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: omni dev [-config omnigo.json]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := appbuild.Dev(ctx, *config, output)
	if ctx.Err() != nil {
		return nil
	}
	return err
}
