package wire

import (
	"bytes"
	"compress/zlib"
	"io"
	"testing"
)

func inflate(t *testing.T, body []byte) []byte {
	t.Helper()
	reader, err := zlib.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("zlib reader: %v", err)
	}
	defer reader.Close()
	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("zlib read: %v", err)
	}
	return out
}

func TestCompressPayloadLeavesThresholdSizedBodiesUntouched(t *testing.T) {
	body := bytes.Repeat([]byte{0xAB}, ServerCompressThreshold)
	out, compressed, err := CompressPayload(body)
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	if compressed {
		t.Fatalf("body at the threshold must not be compressed")
	}
	if !bytes.Equal(out, body) {
		t.Fatalf("uncompressed body must be returned unchanged")
	}
}

func TestCompressPayloadShrinksLargeBodies(t *testing.T) {
	// The three official bodies that arrive compressed: NOTI1800 (1200),
	// NOTI1802 (576) and the NOTI2168 login snapshot (2690).
	for _, size := range []int{576, 1200, 2690} {
		body := make([]byte, size)
		for i := range body {
			body[i] = byte(i % 7)
		}
		out, compressed, err := CompressPayload(body)
		if err != nil {
			t.Fatalf("compress %d: %v", size, err)
		}
		if !compressed {
			t.Fatalf("body of %d bytes must be compressed", size)
		}
		if len(out) >= size {
			t.Fatalf("compressed body of %d bytes did not shrink (%d)", size, len(out))
		}
		if out[0] != 0x78 {
			t.Fatalf("compressed body must carry the zlib CMF byte, got 0x%02x", out[0])
		}
		if got := inflate(t, out); !bytes.Equal(got, body) {
			t.Fatalf("compressed body of %d bytes did not round trip", size)
		}
	}
}

func TestServerFrameFlaggedDeclaresCompression(t *testing.T) {
	body := bytes.Repeat([]byte{0x5A}, 1200)
	plain := []byte{1, 2, 3}

	uncompressed, err := ServerFrameFlagged(0, 1759, plain, false)
	if err != nil {
		t.Fatalf("frame: %v", err)
	}
	baseline, err := ServerFrame(0, 1759, plain)
	if err != nil {
		t.Fatalf("baseline frame: %v", err)
	}
	if !bytes.Equal(uncompressed, baseline) {
		t.Fatalf("an uncompressed frame must be byte-identical to ServerFrame")
	}
	if ServerFrameCompression(uncompressed) {
		t.Fatalf("uncompressed frame must not set the compression flag")
	}

	compressedBody, compressed, err := CompressPayload(body)
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	if !compressed {
		t.Fatalf("1200-byte body must be compressed")
	}
	frame, err := ServerFrameFlagged(0, 1759, compressedBody, true)
	if err != nil {
		t.Fatalf("frame: %v", err)
	}
	if !ServerFrameCompression(frame) {
		t.Fatalf("compressed frame must set byte 15")
	}
	if got := ServerFrameBodyLength(frame); int(got) != len(frame) {
		t.Fatalf("declared length %d != frame length %d", got, len(frame))
	}
	if err := ValidateServer(frame); err != nil {
		t.Fatalf("compressed frame must remain a valid server frame: %v", err)
	}
	if got := inflate(t, frame[ServerHeaderSize:]); !bytes.Equal(got, body) {
		t.Fatalf("frame body did not inflate to the original payload")
	}
}

// TestServerFrameCompressionMatchesOfficialThreshold pins the boundary that
// the official capture establishes: every body above 514 bytes was compressed,
// and the largest body the official server sent uncompressed was 514 bytes.
func TestServerFrameCompressionMatchesOfficialThreshold(t *testing.T) {
	const largestOfficiallyUncompressed = 514
	if ServerCompressThreshold != largestOfficiallyUncompressed {
		t.Fatalf("threshold %d must equal the largest officially uncompressed body %d",
			ServerCompressThreshold, largestOfficiallyUncompressed)
	}
	for _, size := range []int{16, 24, 32, 48, 64, 220, 512, largestOfficiallyUncompressed} {
		_, compressed, err := CompressPayload(bytes.Repeat([]byte{1}, size))
		if err != nil {
			t.Fatalf("compress %d: %v", size, err)
		}
		if compressed {
			t.Fatalf("body of %d bytes is inside the officially uncompressed range", size)
		}
	}
	for _, size := range []int{576, 1200, 2690} {
		_, compressed, err := CompressPayload(bytes.Repeat([]byte{1}, size))
		if err != nil {
			t.Fatalf("compress %d: %v", size, err)
		}
		if !compressed {
			t.Fatalf("body of %d bytes is outside the officially uncompressed range", size)
		}
	}
}
