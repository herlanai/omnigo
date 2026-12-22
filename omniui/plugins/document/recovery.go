package document

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io/fs"
	"os"
	"strings"
)

var ErrRecovery = errors.New("document: invalid recovery snapshot")

const recoveryMagic = "OmniGo document\x00\x01"

// WriteRecovery saves a private snapshot without clearing dirty state. Use
// one application-owned recovery path per document. An unrelated file at
// that path, including the document itself, is never silently replaced.
func (d *Document) WriteRecovery(path string) error {
	d.disk.Lock()
	defer d.disk.Unlock()
	state, text := d.Snapshot()
	if state.Closed {
		return ErrClosed
	}
	path, err := absolute(path)
	if err != nil {
		return err
	}
	origin := state.Path
	if origin == "" {
		origin = state.RecoveredFrom
	}
	if path == origin {
		return ErrConflict
	}
	data := []byte(recoveryMagic)
	data = binary.LittleEndian.AppendUint64(data, state.Revision)
	data = binary.LittleEndian.AppendUint64(data, uint64(len(origin)))
	data = append(data, origin...)
	data = append(data, text...)
	data = binary.LittleEndian.AppendUint32(data, crc32.ChecksumIEEE(data))
	_, err = publish(path, string(data), func() (fs.FileInfo, error) {
		existing, info, err := readFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if d.file != nil && os.SameFile(info, d.file) {
			return nil, ErrConflict
		}
		previous, err := decodeRecovery(existing)
		if err != nil || previous.state.RecoveredFrom != origin {
			return nil, ErrConflict
		}
		return info, nil
	}, true)
	return err
}

// Recover opens a snapshot as a detached, dirty document. The source path
// is a hint for the user and never authorizes writes to that location.
func Recover(path string) (*Document, error) {
	path, err := absolute(path)
	if err != nil {
		return nil, err
	}
	data, _, err := readFile(path)
	if err != nil {
		return nil, err
	}
	return decodeRecovery(data)
}

func decodeRecovery(data string) (*Document, error) {
	if !strings.HasPrefix(data, recoveryMagic) || len(data) < len(recoveryMagic)+20 {
		return nil, ErrRecovery
	}
	end := len(data) - 4
	if crc32.ChecksumIEEE([]byte(data[:end])) != binary.LittleEndian.Uint32([]byte(data[end:])) {
		return nil, ErrRecovery
	}
	body := data[len(recoveryMagic):end]
	rev := binary.LittleEndian.Uint64([]byte(body[:8]))
	n := binary.LittleEndian.Uint64([]byte(body[8:16]))
	if n > uint64(len(body)-16) || rev == ^uint64(0) {
		return nil, ErrRecovery
	}
	return &Document{
		state:     State{RecoveredFrom: strings.Clone(body[16 : 16+n]), Revision: rev, Dirty: true},
		content:   body[16+n:],
		recovered: true,
	}, nil
}
