package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"os/signal"

	"github.com/herlanai/omnigo/omniui/plugins/updater"
)

func deltaCommand(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("delta", flag.ContinueOnError)
	base := flags.String("base", "", "old executable or original bundle ZIP")
	next := flags.String("next", "", "new executable or replacement bundle ZIP")
	patch := flags.String("out", "", "new output patch path")
	version := flags.String("version", "", "release version")
	address := flags.String("url", "", "HTTPS URL of the complete replacement artifact")
	if err := parseFlags(flags, args, output); err != nil {
		return err
	}
	if flags.NArg() != 0 || *base == "" || *next == "" || *patch == "" || *version == "" || *address == "" {
		return errors.New("omni delta requires --base, --next, --out, --version and --url")
	}
	u, err := url.Parse(*address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("omni delta requires an HTTPS artifact URL without credentials or fragments")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	release, err := updater.CreateDelta(ctx, *base, *next, *patch)
	if err != nil {
		return err
	}
	release.Version = *version
	release.URL = *address
	return json.NewEncoder(output).Encode(release)
}
