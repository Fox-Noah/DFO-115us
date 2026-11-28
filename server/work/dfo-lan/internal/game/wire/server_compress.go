package wire

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
)

// Outbound body compression.
//
// Recovered from the 2026-09-21 official long-flow capture
// (session gf115-20260921-longflow, sha256
// 1414e4af0ae25582bd2dd9f4b238ec234ff93284161d6b849cd877552290a5aa):
//
//   - The 16-byte server frame header carries a compression flag in byte 15.
//     Across 7,756 server-to-client frames the correlation is exact: flag 1 on
//     every one of the 1,872 frames whose body is zlib, flag 0 on every frame
//     whose body is already plaintext. The single exception (message 1, 514
//     bytes, "already-decompressed:channelinfo") is the channel-info special
//     transform packet and not a business notification.
//   - The transform order is plaintext -> zlib -> encrypt -> frame. Compressing
//     after encryption would not shrink the captured bodies to the observed
//     wire sizes.
//   - Every official body larger than 514 bytes was compressed; the largest
//     body the official server ever sent uncompressed was 514 bytes.
//
// So bodies above ServerCompressThreshold are compressed, which reproduces the
// official transport judgement exactly: NOTI1800 (1200), NOTI1802 (576) and the
// NOTI2168 login snapshot (2690) are compressed, and every body at or below the
// largest officially uncompressed body (514 bytes) is left byte-for-byte alone.
// The exact zlib byte stream is not reproduced (the official compressor is
// zlib-ng, not Go's); only the format is, which is what the client inflates.
//
// The target client was confirmed to consume this flag: DFO.exe reads
// raw[15] & 1 at 0x146d769e6 and inflates through its embedded zlib-ng
// (0x148097a90) when the bit is set.
const ServerCompressThreshold = 514

// ServerFrameCompressionFlag is the header byte the client reads to decide
// whether the body must be inflated before being decoded.
const ServerFrameCompressionFlag = 1

// CompressPayload applies the outbound body transform. It reports whether the
// caller must set the frame's compression flag.
func CompressPayload(plaintext []byte) ([]byte, bool, error) {
	if len(plaintext) <= ServerCompressThreshold {
		return plaintext, false, nil
	}
	var buffer bytes.Buffer
	writer, err := zlib.NewWriterLevel(&buffer, zlib.DefaultCompression)
	if err != nil {
		return nil, false, fmt.Errorf("zlib writer: %w", err)
	}
	if _, err := writer.Write(plaintext); err != nil {
		return nil, false, fmt.Errorf("zlib write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, false, fmt.Errorf("zlib close: %w", err)
	}
	return buffer.Bytes(), true, nil
}

// ServerFrameFlagged builds a server frame whose header declares whether the
// body was compressed. A false flag produces exactly the bytes ServerFrame
// produced before the flag byte was recovered.
func ServerFrameFlagged(kind byte, id uint16, ciphertext []byte, compressed bool) ([]byte, error) {
	raw, err := ServerFrame(kind, id, ciphertext)
	if err != nil {
		return nil, err
	}
	if compressed {
		raw[15] = ServerFrameCompressionFlag
	}
	return raw, nil
}

// ServerFrameCompression reports the flag byte of a server frame, for tests
// and for evidence tooling that has to read back what was sent.
func ServerFrameCompression(raw []byte) bool {
	return len(raw) >= ServerHeaderSize && raw[15] == ServerFrameCompressionFlag
}

// ServerFrameBodyLength is the declared total frame length, used by tests to
// assert that compression did not desynchronise the length field.
func ServerFrameBodyLength(raw []byte) uint32 {
	if len(raw) < ServerHeaderSize {
		return 0
	}
	return binary.LittleEndian.Uint32(raw[3:7])
}
