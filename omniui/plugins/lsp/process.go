package lsp

import (
	"context"
	"io"
	"os/exec"
	"time"
)

type process struct {
	io.Reader
	io.Writer
	cancel context.CancelFunc
	input  io.Closer
	output io.Closer
	done   <-chan struct{}
}

func (p *process) Close() error {
	p.cancel()
	p.input.Close()
	p.output.Close()
	<-p.done
	return nil
}

// Start runs a caller-chosen language server directly over stdio, without a
// shell. Use a trusted executable and workspace. ctx must stay live for the
// whole session. The package never installs or discovers servers implicitly.
func Start(ctx context.Context, rootURI, command string, args ...string) (*Client, error) {
	if ctx == nil || command == "" {
		return nil, ErrProtocol
	}
	life, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(life, command, args...)
	cmd.WaitDelay = 2 * time.Second
	input, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	read, write := io.Pipe()
	cmd.Stdout = write
	if err = cmd.Start(); err != nil {
		cancel()
		input.Close()
		read.Close()
		write.Close()
		return nil, err
	}
	done := make(chan struct{})
	go func() { err := cmd.Wait(); write.CloseWithError(err); close(done) }()
	return Connect(ctx, &process{read, input, cancel, input, read, done}, rootURI)
}
