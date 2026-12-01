package pvf

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// outerArchiveReader presents the native inner byte stream over the current
// protected client file. Only protected segment prefixes are retained; the
// complete archive is never materialized or written to a second file.
type outerArchiveReader struct {
	source   io.ReaderAt
	size     int64
	keys     [][]byte
	prefixes sync.Map // segment index -> immutable decrypted 10 KiB prefix
}

func runtimeArchiveReader(f *os.File, size int64, options Options) (io.ReaderAt, bool, error) {
	header := make([]byte, headerSize)
	if _, err := f.ReadAt(header, 0); err != nil {
		return nil, false, err
	}
	if nativeHeader(header) {
		return f, false, nil
	}
	clientDir := strings.TrimSpace(options.ClientDir)
	if clientDir == "" {
		clientDir = strings.TrimSpace(os.Getenv("DFO_CLIENT_DIR"))
	}
	if clientDir == "" {
		clientDir = filepath.Dir(options.Path)
	}
	keys, err := wrapperKeys(clientDir)
	if err != nil {
		return nil, false, fmt.Errorf("open protected client PVF: %w", err)
	}
	r := &outerArchiveReader{source: f, size: size, keys: keys}
	if _, err := r.ReadAt(header, 0); err != nil {
		return nil, false, err
	}
	plain := append([]byte(nil), header...)
	decryptProtected("iNfO", plain)
	if readInt32(plain[:4]) != magicSignature {
		return nil, false, fmt.Errorf("%w: protected client PVF has no nkpi header", ErrInvalidArchive)
	}
	return r, true, nil
}

func nativeHeader(header []byte) bool {
	plain := append([]byte(nil), header...)
	decryptProtected("iNfO", plain)
	if readInt32(plain[:4]) == magicSignature {
		return true
	}
	copy(plain, header)
	decryptGuard(plain)
	decrypt("HeaD", plain)
	if readInt32(plain[:4]) == magicSignature {
		return true
	}
	copy(plain, header)
	decryptProtected("hEAd", plain)
	return readInt32(plain[:4]) == magicSignature
}

func (r *outerArchiveReader) prefix(index int64) ([]byte, error) {
	if cached, ok := r.prefixes.Load(index); ok {
		return cached.([]byte), nil
	}
	start := index * outerBlockSize
	if r.size-start < outerPrefixSize {
		return nil, fmt.Errorf("client Script.pvf segment %d has a truncated protected prefix", index+1)
	}
	prefix := make([]byte, outerPrefixSize)
	if _, err := r.source.ReadAt(prefix, start); err != nil {
		return nil, err
	}
	if _, err := aesCBCZeroIVDecrypt(r.keys[index], prefix); err != nil {
		return nil, err
	}
	actual, _ := r.prefixes.LoadOrStore(index, prefix)
	return actual.([]byte), nil
}

func (r *outerArchiveReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("negative PVF read offset")
	}
	if len(p) == 0 {
		return 0, nil
	}
	n, readErr := r.source.ReadAt(p, off)
	end := off + int64(n)
	for index := off / outerBlockSize; index*outerBlockSize < end && index < int64(len(r.keys)); index++ {
		start := index * outerBlockSize
		left, right := max(off, start), min(end, start+outerPrefixSize)
		if left >= right {
			continue
		}
		prefix, err := r.prefix(index)
		if err != nil {
			return int(left - off), err
		}
		copy(p[left-off:right-off], prefix[left-start:right-start])
	}
	return n, readErr
}
