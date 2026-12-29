// Package lsp connects a Go editor to a Language Server Protocol 3.17
// server. Use immutable text snapshots on workers. Only apply resulting
// edits, diagnostics and view changes on the UI goroutine.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
)

var (
	ErrClosed   = errors.New("lsp: client closed")
	ErrProtocol = errors.New("lsp: invalid protocol message")
	ErrStale    = errors.New("lsp: stale document version")
	ErrRange    = errors.New("lsp: invalid text range")
	ErrLimit    = errors.New("lsp: message or concurrency limit exceeded")
)

const maxMessage = 16 << 20

type ResponseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *ResponseError) Error() string { return fmt.Sprintf("lsp %d: %s", e.Code, e.Message) }

type packet struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *ResponseError  `json:"error,omitempty"`
}
type outgoing struct {
	data    []byte
	written chan struct{}
}

// Client owns the full duplex transport. Its methods are safe on workers.
// Calls are multiplexed. Cancellation sends $/cancelRequest to the server.
type Client struct {
	ctx         context.Context
	stop        context.CancelCauseFunc
	conn        io.ReadWriteCloser
	workers     sync.WaitGroup
	out         chan outgoing
	closed      chan struct{}
	mu          sync.Mutex
	pending     map[int64]chan packet
	next        int64
	documents   map[string]Document
	diagnostics map[string][]diagnostic
	updates     chan struct{}
	version     int
	syncKind    int
}

func readPacket(r *bufio.Reader) (packet, error) {
	length, total := -1, 0
	for {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return packet{}, err
		}
		total += len(line)
		if total > 8192 || len(line) < 2 || line[len(line)-2] != '\r' {
			return packet{}, ErrProtocol
		}
		if len(line) == 2 {
			break
		}
		key, value, ok := strings.Cut(string(line), "\x3a")
		if !ok {
			return packet{}, ErrProtocol
		}
		if strings.EqualFold(key, "Content-Length") {
			if length >= 0 {
				return packet{}, ErrProtocol
			}
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n <= 0 {
				return packet{}, ErrProtocol
			}
			if n > maxMessage {
				return packet{}, ErrLimit
			}
			length = n
		}
	}
	if length < 0 {
		return packet{}, ErrProtocol
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return packet{}, err
	}
	var p packet
	if json.Unmarshal(data, &p) != nil || p.JSONRPC != "2.0" {
		return packet{}, ErrProtocol
	}
	return p, nil
}

func encode(p packet) ([]byte, error) {
	p.JSONRPC = "2.0"
	body, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if len(body) > maxMessage {
		return nil, ErrLimit
	}
	return append(fmt.Appendf(nil, "Content-Length: %d\r\n\r\n", len(body)), body...), nil
}

func (c *Client) readLoop() {
	defer c.workers.Done()
	r := bufio.NewReaderSize(c.conn, 8192)
	for {
		p, err := readPacket(r)
		if err != nil {
			c.stop(err)
			return
		}
		switch {
		case p.Method != "" && p.ID != nil:
			// Do not grant server-initiated workspace edits, commands or file access.
			data, _ := encode(packet{ID: p.ID, Error: &ResponseError{Code: -32601, Message: "Unsupported request"}})
			select {
			case c.out <- outgoing{data: data}:
			default:
				c.stop(ErrLimit)
				return
			}
		case p.Method == "textDocument/publishDiagnostics":
			c.publish(p.Params)
		case p.Method != "": // unsolicited notification
		default:
			var id int64
			if json.Unmarshal(p.ID, &id) != nil || id <= 0 {
				c.stop(ErrProtocol)
				return
			}
			c.mu.Lock()
			reply := c.pending[id]
			delete(c.pending, id)
			c.mu.Unlock()
			if reply != nil {
				reply <- p
			}
		}
	}
}

func (c *Client) writeLoop() {
	defer c.workers.Done()
	for {
		select {
		case <-c.ctx.Done():
			return
		case msg := <-c.out:
			n, err := c.conn.Write(msg.data)
			if err == nil && n != len(msg.data) {
				err = io.ErrShortWrite
			}
			if err != nil {
				c.stop(err)
				return
			}
			if msg.written != nil {
				close(msg.written)
			}
		}
	}
}

func (c *Client) enqueue(ctx context.Context, msg outgoing) error {
	if err := context.Cause(c.ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.ctx.Done():
		return context.Cause(c.ctx)
	case c.out <- msg:
		return nil
	}
}

func (c *Client) notify(ctx context.Context, method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	data, err := encode(packet{Method: method, Params: raw})
	if err != nil {
		return err
	}
	return c.enqueue(ctx, outgoing{data: data})
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	c.mu.Lock()
	if len(c.pending) >= 128 {
		c.mu.Unlock()
		return ErrLimit
	}
	c.next++
	id := c.next
	reply := make(chan packet, 1)
	c.pending[id] = reply
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, id); c.mu.Unlock() }()
	data, err := encode(packet{ID: json.RawMessage(strconv.FormatInt(id, 10)), Method: method, Params: raw})
	if err != nil {
		return err
	}
	if err = c.enqueue(ctx, outgoing{data: data}); err != nil {
		return err
	}
	select {
	case <-c.ctx.Done():
		return context.Cause(c.ctx)
	case <-ctx.Done():
		cancel, _ := encode(packet{Method: "$/cancelRequest", Params: json.RawMessage(fmt.Sprintf(`{"id":%d}`, id))})
		select {
		case c.out <- outgoing{data: cancel}:
		default:
			c.stop(ErrLimit)
		}
		return ctx.Err()
	case result := <-reply:
		if result.Error != nil {
			return result.Error
		}
		if len(result.Result) == 0 {
			return ErrProtocol
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(result.Result, out)
	}
}

// Connect takes ownership of conn. Closing conn must interrupt any blocked
// Read and Write. ctx governs both initialization and the session lifetime.
func Connect(ctx context.Context, conn io.ReadWriteCloser, rootURI string) (*Client, error) {
	if conn == nil || ctx == nil {
		return nil, ErrProtocol
	}
	life, stop := context.WithCancelCause(ctx)
	c := &Client{ctx: life, stop: stop, conn: conn, pending: make(map[int64]chan packet), documents: make(map[string]Document), diagnostics: make(map[string][]diagnostic), updates: make(chan struct{}, 1), out: make(chan outgoing, 16), closed: make(chan struct{})}
	c.workers.Add(2)
	go c.readLoop()
	go c.writeLoop()
	go func() {
		<-life.Done()
		conn.Close()
		c.workers.Wait()
		close(c.closed)
	}()
	var root any
	if rootURI != "" {
		root = rootURI
	}
	params := map[string]any{
		"processId": os.Getpid(), "rootUri": root, "clientInfo": map[string]string{"name": "OmniGo"},
		"capabilities": map[string]any{
			"general":   map[string]any{"positionEncodings": []string{"utf-16"}},
			"workspace": map[string]any{"workspaceEdit": map[string]any{"documentChanges": true}},
			"textDocument": map[string]any{
				"completion": map[string]any{
					"completionItem": map[string]bool{"snippetSupport": false, "insertReplaceSupport": true},
					"completionList": map[string][]string{"itemDefaults": {"editRange", "insertTextFormat"}},
				},
				"publishDiagnostics": map[string]bool{"versionSupport": true},
			},
		},
	}
	var result struct {
		Capabilities struct {
			PositionEncoding string          `json:"positionEncoding"`
			Sync             json.RawMessage `json:"textDocumentSync"`
		} `json:"capabilities"`
	}
	if err := c.call(ctx, "initialize", params, &result); err != nil {
		c.Close()
		return nil, err
	}
	caps := result.Capabilities
	if caps.PositionEncoding != "" && caps.PositionEncoding != "utf-16" {
		c.Close()
		return nil, fmt.Errorf("%w: unsupported encoding %s", ErrProtocol, caps.PositionEncoding)
	}
	if len(caps.Sync) > 0 {
		if err := json.Unmarshal(caps.Sync, &c.syncKind); err != nil {
			var opt struct {
				Change int `json:"change"`
			}
			if json.Unmarshal(caps.Sync, &opt) != nil {
				c.Close()
				return nil, ErrProtocol
			}
			c.syncKind = opt.Change
		}
	}
	if err := c.notify(ctx, "initialized", struct{}{}); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) Done() <-chan struct{} { return c.closed }
func (c *Client) Err() error            { return context.Cause(c.ctx) }

// Close interrupts outstanding requests and waits for the transport and
// any child process to finish. Close is idempotent.
func (c *Client) Close() error {
	c.stop(ErrClosed)
	<-c.closed
	return nil
}

// Shutdown asks the server to shut down, then sends exit and closes. The
// provided deadline bounds the protocol exchange even for a stuck server.
func (c *Client) Shutdown(ctx context.Context) error {
	defer c.Close()
	if err := c.call(ctx, "shutdown", nil, nil); err != nil {
		return err
	}
	data, err := encode(packet{Method: "exit"})
	if err != nil {
		return err
	}
	done := make(chan struct{})
	if err := c.enqueue(ctx, outgoing{data, done}); err != nil {
		return err
	}
	select {
	case <-done:
		return nil
	case <-c.closed:
		select {
		case <-done:
			return nil
		default:
			return c.Err()
		}
	case <-ctx.Done():
		return ctx.Err()
	}
}
