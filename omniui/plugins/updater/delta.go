package updater

import (
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const deltaFormat = "subtract-gzip-v1"

// DeltaRelease extends the ordinary signed manifest. The outer Release always
// describes the full artifact, so full downloads and recovery remain compatible.
type DeltaRelease struct {
	Release
	Delta DeltaInfo `json:"delta"`
}

type DeltaInfo struct {
	Format     string `json:"format"`
	BaseSHA256 string `json:"baseSHA256"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
}

func deltaInput(path string) (*os.File, int64, error) {
	stat, err := os.Lstat(path)
	if err != nil {
		return nil, 0, err
	}
	if !stat.Mode().IsRegular() || stat.Size() <= 0 || stat.Size() > 4<<30 {
		return nil, 0, errors.New("updater: delta inputs must be nonempty regular files up to 4 GiB")
	}
	f, err := os.Open(path)
	return f, stat.Size(), err
}

// Transform exactly size bytes. Treat an exhausted base as zero. An aligned
// edit usually leaves long zero runs, which compress without indexing either
// artifact in memory. Hash the entire base, including any discarded suffix.
func transformDelta(ctx context.Context, base io.Reader, input io.Reader, output io.Writer, size int64, apply bool) (string, error) {
	hash := sha256.New()
	old := io.TeeReader(base, hash)
	var buf, prior [64 << 10]byte
	for size > 0 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := int(min(size, int64(len(buf))))
		if _, err := io.ReadFull(input, buf[:n]); err != nil {
			return "", err
		}
		count, err := io.ReadFull(old, prior[:n])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return "", err
		}
		if apply {
			for i := range count {
				buf[i] += prior[i]
			}
		} else {
			for i := range count {
				buf[i] -= prior[i]
			}
		}
		if _, err := output.Write(buf[:n]); err != nil {
			return "", err
		}
		size -= int64(n)
	}
	if n, err := io.CopyN(io.Discard, input, 1); n != 0 || err != io.EOF {
		return "", errors.New("updater: wrong delta length or checksum")
	}
	if _, err := io.Copy(io.Discard, &cancelReader{ctx: ctx, reader: old}); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), ctx.Err()
}

// CreateDelta writes a new patch and returns the fields to sign. Set Version
// and URL on the result before signing the exact serialized manifest bytes.
func CreateDelta(ctx context.Context, base, next, patch string) (result DeltaRelease, err error) {
	if ctx == nil {
		return result, errors.New("updater: nil context")
	}
	old, n, err := deltaInput(base)
	if err != nil {
		return result, err
	}
	defer old.Close()
	input, size, err := deltaInput(next)
	if err != nil {
		return result, err
	}
	defer input.Close()
	out, err := os.OpenFile(patch, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, err
	}
	defer func() {
		err = errors.Join(err, out.Close())
		if err != nil {
			err = errors.Join(err, os.Remove(patch))
		}
	}()
	full, delta := sha256.New(), sha256.New()
	gz := gzip.NewWriter(io.MultiWriter(out, delta))
	digest, err := transformDelta(ctx, io.LimitReader(old, n), io.TeeReader(input, full), gz, size, false)
	if err != nil {
		return result, err
	}
	if err = gz.Close(); err != nil {
		return result, err
	}
	info, err := out.Stat()
	if err != nil {
		return result, err
	}
	if info.Size() > 4<<30 {
		return result, errors.New("updater: delta exceeds 4 GiB")
	}
	result.Size = size
	result.SHA256 = hex.EncodeToString(full.Sum(nil))
	result.Delta = DeltaInfo{Format: deltaFormat, BaseSHA256: digest, SHA256: hex.EncodeToString(delta.Sum(nil)), Size: info.Size()}
	return result, ctx.Err()
}

// ApplyDeltaVerified reconstructs a private temporary artifact. It verifies
// the publisher signature, patch, base and full result. The caller removes the
// result after passing it to InstallVerified or InstallBundleVerified.
func ApplyDeltaVerified(ctx context.Context, base, patch, directory string, manifest, signature []byte, key ed25519.PublicKey) (path string, err error) {
	if ctx == nil {
		return "", errors.New("updater: nil context")
	}
	release, err := Verify(manifest, signature, key)
	if err != nil {
		return "", err
	}
	var metadata DeltaRelease
	if err = json.Unmarshal(manifest, &metadata); err != nil {
		return "", err
	}
	d := metadata.Delta
	if d.Format != deltaFormat {
		return "", errors.New("updater: absent or unsupported delta format")
	}
	old, n, err := deltaInput(base)
	if err != nil {
		return "", err
	}
	defer old.Close()
	in, size, err := deltaInput(patch)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if size != d.Size {
		return "", errors.New("updater: wrong delta size")
	}
	sum := sha256.New()
	if _, err = io.CopyN(sum, &cancelReader{ctx: ctx, reader: in}, size); err != nil {
		return "", err
	}
	if !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), d.SHA256) {
		return "", errors.New("updater: delta digest mismatch")
	}
	if _, err = in.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	gz, err := gzip.NewReader(&cancelReader{ctx: ctx, reader: io.LimitReader(in, size)})
	if err != nil {
		return "", err
	}
	defer gz.Close()
	out, err := os.CreateTemp(directory, ".omnigo-delta-*")
	if err != nil {
		return "", err
	}
	defer func() {
		err = errors.Join(err, out.Close())
		if err != nil {
			err = errors.Join(err, os.Remove(out.Name()))
			path = ""
		}
	}()
	full := sha256.New()
	digest, err := transformDelta(ctx, io.LimitReader(old, n), gz, io.MultiWriter(out, full), release.Size, true)
	if err != nil {
		return "", fmt.Errorf("updater: reconstruct delta: %w", err)
	}
	if !strings.EqualFold(digest, d.BaseSHA256) {
		return "", errors.New("updater: delta base mismatch")
	}
	if !strings.EqualFold(hex.EncodeToString(full.Sum(nil)), release.SHA256) {
		return "", errors.New("updater: reconstructed artifact digest mismatch")
	}
	return out.Name(), ctx.Err()
}
