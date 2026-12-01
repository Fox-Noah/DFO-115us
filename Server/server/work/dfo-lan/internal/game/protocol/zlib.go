package protocol

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
)

// ZlibCompress 压缩协议载荷（本地 return_system.go 同款助手；
// CMD1499 公会排行等官方路径要求 zlib body + 帧头压缩标志）。
func ZlibCompress(p []byte) ([]byte, error) {
	if len(p) == 0 {
		return nil, errors.New("empty payload")
	}
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, e := w.Write(p); e != nil {
		return nil, e
	}
	if e := w.Close(); e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}

// ZlibDecompress 解压协议载荷（回归系统等 zlib 上报路径使用）。
func ZlibDecompress(p []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(p))
	if err != nil {
		return nil, fmt.Errorf("zlib reader: %w", err)
	}
	defer r.Close()
	body, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("zlib read: %w", err)
	}
	return body, nil
}
