// Command omni-inspect controls an application that explicitly enabled the
// local automation plugin. It does not enumerate system windows.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/automation"
)

const usage = `omni-inspect -socket PATH [-window NAME] [-timeout 5s] [-out new.png] COMMAND
  windows | snapshot | inspect ID | capture
  press ID | focus ID | increment ID | decrement ID | value ID TEXT
  text TEXT | key JSON | pointer JSON | wheel JSON
`

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("omni-inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("socket", "", "private Unix socket")
	window := flags.String("window", "", "registered window name")
	timeout := flags.Duration("timeout", 5*time.Second, "request deadline")
	out := flags.String("out", "", "new PNG file for capture")
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" || *timeout <= 0 || flags.NArg() == 0 {
		flags.Usage()
		return errors.New("a socket, positive timeout and command are required")
	}
	method := flags.Arg(0)
	if (method == "capture") != (*out != "") || (method == "windows" && *window != "") {
		return errors.New("capture requires -out, other commands reject -out, and windows takes no -window")
	}
	params, err := arguments(&method, flags.Args()[1:])
	if err != nil {
		flags.Usage()
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	raw, err := automation.Call(ctx, *path, *window, method, params)
	if err != nil {
		return err
	}
	if method == "capture" {
		return savePNG(*out, raw)
	}
	var buf bytes.Buffer
	if err = json.Indent(&buf, raw, "", "  "); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, buf.String())
	return err
}

func arguments(method *string, args []string) (any, error) {
	switch *method {
	case "windows", "snapshot", "capture":
		if len(args) == 0 {
			return nil, nil
		}
	case "inspect", "text":
		if len(args) == 1 {
			return args[0], nil
		}
	case "key", "pointer", "wheel":
		if len(args) == 1 {
			var obj map[string]json.RawMessage
			if json.Unmarshal([]byte(args[0]), &obj) == nil && len(obj) > 0 {
				return json.RawMessage(args[0]), nil
			}
		}
	case "value", "focus", "press", "increment", "decrement":
		want := 1
		if *method == "value" {
			want = 2
		}
		if len(args) == want {
			action := automation.Action{ID: args[0], Action: *method}
			if want == 2 {
				action.Value = args[1]
			}
			*method = "action"
			return action, nil
		}
	}
	return nil, fmt.Errorf("invalid command or arguments for %q", *method)
}

func savePNG(path string, raw json.RawMessage) error {
	var data []byte
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return errors.New("automation: invalid PNG")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
