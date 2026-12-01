package protocol

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"testing"
)

func TestLocalGuildRankingEmptyCompressedContract(t *testing.T) {
	compressed, err := ZlibCompress(GuildRankingList())
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	// Captured 1499 header: u8=1, u8=1, u16=1, u16 row count.
	if !bytes.Equal(body, []byte{1, 1, 1, 0, 0, 0}) {
		t.Fatalf("empty ranking list: %x", body)
	}
}

func TestLocalCharacView1759ChannelsContract(t *testing.T) {
	request := make([]byte, 16)
	binary.LittleEndian.PutUint32(request, 0xe80)
	binary.LittleEndian.PutUint32(request[4:], 0x15200)
	mark, err := DecodeCharacViewEntryMark(request)
	if err != nil {
		t.Fatal(err)
	}
	ack := CharacViewEntryAck(mark)
	if len(ack) != 32 || binary.LittleEndian.Uint32(ack) != 1 || binary.LittleEndian.Uint32(ack[4:]) != 0xe00 || binary.LittleEndian.Uint32(ack[8:]) != 0x15200 || !bytes.Equal(ack[12:], make([]byte, 20)) {
		t.Fatalf("CMD1759 mark acknowledgement: %x", ack)
	}
	// NOTI1759 feeds another reader: five selection pairs, pending flag,
	// then record count. The local account has no pending background page.
	background := SelectCharacViewBG()
	if len(background) != 48 || binary.LittleEndian.Uint16(background[7:]) != 256 || background[15] != 0 || background[16] != 0 {
		t.Fatalf("NOTI1759 background snapshot: %x", background)
	}
	if _, err := DecodeCharacViewEntryMark(request[:15]); err == nil {
		t.Fatal("truncated CMD1759 accepted")
	}
}
