// Command omni-update supervises macOS bundle or regular executable updates. Install it
// outside the application being replaced. --wait-stdin waits for the old app's
// inherited pipe to close before touching any bundle files.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/updater"
)

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func readMetadata(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("omni-update: oversized metadata file")
	}
	return data, err
}

func run(args []string) error {
	flags := flag.NewFlagSet("omni-update", flag.ContinueOnError)
	target := flags.String("target", "", "installed .app or regular executable path")
	file := flags.Bool("file", false, "update a regular executable instead of an app bundle")
	archive := flags.String("archive", "", "downloaded full ZIP or regular executable path")
	delta := flags.String("delta", "", "downloaded patch matching the signed release manifest")
	base := flags.String("base", "", "exact old artifact for delta reconstruction (defaults to target with --file)")
	manifest := flags.String("manifest", "", "release JSON path")
	signature := flags.String("signature", "", "raw or Base64 Ed25519 signature path")
	public := flags.String("public-key", "", "trusted raw or omni keygen Base64 public key path")
	executable := flags.String("executable", "", "CFBundleExecutable filename")
	wait := flags.Bool("wait-stdin", false, "wait for inherited stdin pipe EOF after the old app exits")
	recover := flags.Bool("recover", false, "recover an abandoned transaction instead of installing")
	rollback := flags.Bool("rollback", false, "restore the previous version without launching (requires --recover)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *target == "" || *public == "" || (!*file && !*rollback && *executable == "") {
		return errors.New("omni-update: target and public-key are required, plus executable for bundle startup")
	}
	if (*file && *executable != "") || (*base != "" && *delta == "") || (*delta != "" && (*recover || *archive != "")) {
		return errors.New("omni-update: incompatible file, bundle, delta or recovery options")
	}
	if *rollback && !*recover {
		return errors.New("omni-update: rollback requires recover")
	}
	key, err := readMetadata(*public, 4096)
	if err != nil {
		return err
	}
	key, err = updater.ParsePublicKey(key)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *wait {
		done := make(chan error, 1)
		go func() { _, e := io.Copy(io.Discard, os.Stdin); done <- e }()
		select {
		case err = <-done:
			if err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var m, s []byte
	if !*recover {
		if (*archive == "" && *delta == "") || *manifest == "" || *signature == "" {
			return errors.New("omni-update: archive or delta, manifest and signature are required")
		}
		m, err = readMetadata(*manifest, 1<<20)
		if err != nil {
			return err
		}
		s, err = readMetadata(*signature, 4096)
		if err != nil {
			return err
		}
		s, err = updater.ParseSignature(s)
		if err != nil {
			return err
		}
		if *delta != "" {
			if *base == "" && *file {
				*base = *target
			}
			if *base == "" {
				return errors.New("omni-update: bundle delta requires --base with the previous ZIP")
			}
			*archive, err = updater.ApplyDeltaVerified(ctx, *base, *delta, "", m, s, key)
			if err != nil {
				return err
			}
			defer os.Remove(*archive)
		}
	}
	if *file {
		var tx *updater.Installation
		if *recover {
			tx, err = updater.RecoverInstallation(ctx, *target, key)
		} else {
			tx, err = updater.InstallVerified(ctx, *target, *archive, m, s, key)
		}
		if err != nil {
			return err
		}
		defer tx.Close()
		if *rollback {
			return tx.Rollback()
		}
		_, err = tx.RestartAndConfirm(ctx, flags.Args()...)
		return err
	}
	var tx *updater.BundleInstallation
	if *recover {
		tx, err = updater.RecoverBundleInstallation(ctx, *target, key)
	} else {
		tx, err = updater.InstallBundleVerified(ctx, *target, *archive, m, s, key)
	}
	if err != nil {
		return err
	}
	defer tx.Close()
	if *rollback {
		return tx.Rollback()
	}
	_, err = tx.RestartAndConfirm(ctx, *executable, flags.Args()...)
	return err
}
