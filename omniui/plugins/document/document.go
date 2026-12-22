// Package document manages a single file and immutable string revisions.
// File operations are synchronous and safe on workers. A UI can call Set
// during a save and use Snapshot to get a consistent revision and content.
// The application owns windows, prompts, polling and the autosave schedule.
package document

import (
	"errors"
	"io/fs"
	"os"
	"sync"
)

var (
	ErrClosed       = errors.New("document: closed")
	ErrDirty        = errors.New("document: unsaved changes")
	ErrConflict     = errors.New("document: file changed on disk")
	ErrPathRequired = errors.New("document: file path required")
	ErrNotRegular   = errors.New("document: expected regular file without a final symlink")
)

// State describes the current content and the latest observed disk version.
// Poll refreshes external changes. RecoveredFrom is a display hint only.
type State struct {
	Path                             string
	Revision, SavedRevision          uint64
	Dirty, Conflict, Deleted, Closed bool
	RecoveredFrom                    string
}

// Document serializes disk operations independently of content changes.
// The zero value is an empty untitled document. Do not copy after use.
type Document struct {
	disk           sync.Mutex
	mu             sync.RWMutex
	state          State
	content, saved string
	file           fs.FileInfo
	recovered      bool
}

// New creates an untitled document. Nonempty content needs saving.
func New(content string) *Document {
	d := &Document{}
	d.set(content)
	return d
}

// Open reads a regular file, keeping its absolute path and identity.
func Open(path string) (*Document, error) {
	path, err := absolute(path)
	if err != nil {
		return nil, err
	}
	text, info, err := readFile(path)
	if err != nil {
		return nil, err
	}
	return &Document{state: State{Path: path}, content: text, saved: text, file: info}, nil
}

func (d *Document) State() State {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.state
}

func (d *Document) Snapshot() (State, string) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.state, d.content
}

func (d *Document) Content() string {
	_, content := d.Snapshot()
	return content
}

// Set increments the revision only for different content. Undoing back to
// the saved bytes clears Dirty, even if several revisions have passed.
func (d *Document) Set(content string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state.Closed {
		return ErrClosed
	}
	d.set(content)
	return nil
}

func (d *Document) set(content string) {
	if d.content != content {
		d.content = content
		d.state.Revision++
	}
	d.state.Dirty = d.recovered || d.saved != content
	if !d.state.Dirty {
		d.state.SavedRevision = d.state.Revision
	}
}

// Save publishes a snapshot taken at the start of this operation. A newer
// edit made during disk I/O stays dirty. External edits block publication.
func (d *Document) Save() error {
	d.disk.Lock()
	defer d.disk.Unlock()
	return d.save("", false)
}

// SaveAs publishes to a new path, refusing to clobber an existing file.
// Saving to the current path has the same conflict checks as Save.
func (d *Document) SaveAs(path string) error {
	return d.saveAs(path, false)
}

// SaveAsReplacing is for callers that have confirmed replacement of the
// destination. Like SaveAnyway it bypasses the external-edit check.
func (d *Document) SaveAsReplacing(path string) error {
	return d.saveAs(path, true)
}

func (d *Document) saveAs(path string, replace bool) error {
	target, err := absolute(path)
	if err != nil {
		return err
	}
	d.disk.Lock()
	defer d.disk.Unlock()
	return d.save(target, replace)
}

// SaveAnyway explicitly replaces an externally modified file at the current
// path or restores a deleted file. A final symlink still fails.
func (d *Document) SaveAnyway() error {
	d.disk.Lock()
	defer d.disk.Unlock()
	return d.save("", true)
}

func (d *Document) save(target string, force bool) error {
	state, text := d.Snapshot()
	return d.saveRevision(state, text, target, force)
}

func (d *Document) saveRevision(state State, text, target string, force bool) error {
	if state.Closed {
		return ErrClosed
	}
	if target == "" {
		target = state.Path
	}
	if target == "" {
		return ErrPathRequired
	}
	// disk protects file and saved. Set never mutates either.
	check := func() (fs.FileInfo, error) {
		if !force && target != state.Path {
			return nil, nil
		}
		current, info, err := readFile(target)
		if force && errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if !force && (err != nil || !os.SameFile(d.file, info) || current != d.saved) {
			d.mu.Lock()
			d.state.Conflict = true
			d.state.Deleted = err != nil
			d.mu.Unlock()
			return nil, ErrConflict
		}
		return info, nil
	}
	info, err := publish(target, text, check, false)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.saved, d.file = text, info
	d.state.Path = target
	d.state.SavedRevision = state.Revision
	d.state.Deleted, d.state.Conflict, d.recovered = false, false, false
	d.state.RecoveredFrom = ""
	d.set(d.content)
	return nil
}

// Poll reads the backing file. Clean documents follow external changes.
// When dirty, it returns ErrConflict and preserves the in-memory content.
// Deletion is reported via State.Deleted and ErrConflict.
func (d *Document) Poll() error { return d.read(false) }

// Revert discards local edits and reloads. An edit made during the read is
// never discarded and returns ErrDirty.
func (d *Document) Revert() error { return d.read(true) }

func (d *Document) read(discard bool) error {
	d.disk.Lock()
	defer d.disk.Unlock()
	state := d.State()
	if state.Closed {
		return ErrClosed
	}
	if state.Path == "" {
		return ErrPathRequired
	}
	text, info, err := readFile(state.Path)
	d.mu.Lock()
	defer d.mu.Unlock()
	if errors.Is(err, os.ErrNotExist) {
		d.state.Conflict, d.state.Deleted = true, true
		return ErrConflict
	}
	if err != nil {
		return err
	}
	d.state.Deleted = false
	if discard && d.state.Revision != state.Revision {
		return ErrDirty
	}
	if !discard && d.state.Dirty && text != d.content {
		d.state.Conflict = !os.SameFile(d.file, info) || text != d.saved
		if d.state.Conflict {
			return ErrConflict
		}
		return nil
	}
	d.state.Conflict = false
	d.saved, d.file = text, info
	d.set(text)
	return nil
}

// ClosePolicy describes the action after an application has handled any
// prompts. CloseIfClean keeps a dirty or externally deleted document open.
type ClosePolicy uint8

const (
	CloseIfClean ClosePolicy = iota
	SaveAndClose
	DiscardAndClose
)

// Close is idempotent. On any error the document stays open and editable.
func (d *Document) Close(policy ClosePolicy) error {
	d.disk.Lock()
	defer d.disk.Unlock()
	state := d.State()
	if state.Closed {
		return nil
	}
	switch policy {
	case CloseIfClean, DiscardAndClose:
	case SaveAndClose:
		if state.Dirty || state.Deleted {
			if err := d.save("", false); err != nil {
				return err
			}
		}
	default:
		return errors.New("document: invalid close policy")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if policy != DiscardAndClose {
		if d.state.Deleted {
			return ErrConflict
		}
		if d.state.Dirty {
			return ErrDirty
		}
	}
	d.state.Closed = true
	return nil
}
