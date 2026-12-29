package rope

import "io"

// WriteTo writes the snapshot's UTF-8 bytes, preserving line endings. It does
// not flatten an edited tree. Buffer unbuffered file writers for repeated
// small edits. A short write stops traversal and returns io.ErrShortWrite.
func (t Text) WriteTo(w io.Writer) (n int64, err error) {
	if t.root == nil {
		return 0, nil
	}
	if out, ok := w.(io.StringWriter); ok {
		write := func(s string) bool {
			var written int
			written, err = out.WriteString(s)
			n += int64(written)
			if err == nil && written != len(s) {
				err = io.ErrShortWrite
			}
			return err == nil
		}
		t.walk(0, t.Len(), true, write)
		return n, err
	}
	// Byte-only writers cannot borrow immutable storage. Use a bounded
	// scratch buffer, avoiding both document-sized and per-leaf copies.
	buf := make([]byte, min(t.Len(), 32<<10))
	used := 0
	flush := func() bool {
		var written int
		written, err = w.Write(buf[:used])
		n += int64(written)
		if err == nil && written != used {
			err = io.ErrShortWrite
		}
		used = 0
		return err == nil
	}
	t.walk(0, t.Len(), true, func(s string) bool {
		for len(s) != 0 {
			k := copy(buf[used:], s)
			used += k
			s = s[k:]
			if used == len(buf) && !flush() {
				return false
			}
		}
		return true
	})
	if err == nil && used != 0 {
		flush()
	}
	return n, err
}
