package main

import (
	"bytes"
	"dfolan/internal/game/wire"
	"dfolan/internal/servermod"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// connectionOutput serializes every write for one connection. Callers retain
// control of grouped pre-encoding, streaming, packet order and diagnostics.
type connectionOutput struct {
	conn  net.Conn
	keys  []byte
	peer  string
	event func(map[string]any)
	mu    sync.Mutex
}

func newConnectionOutput(conn net.Conn, keys []byte, peer string, event func(map[string]any)) *connectionOutput {
	return &connectionOutput{conn: conn, keys: keys, peer: peer, event: event}
}

func (o *connectionOutput) send(kind byte, id uint16, payload []byte) error {
	// server 层 mod 的 protocol.response 观察点。它**只读**：拿到的是即将发给
	// 客户端的载荷副本，没有任何返回值能改写它——协议改写必须走服务端自身代码
	// 路径，不能从 mod 侧旁路（否则协议取证链就断了）。没有登记观察者时零开销。
	if servermod.HasObservers() {
		servermod.ObserveResponse(o.peer, id, payload)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	prepared, err := preparePackets(o.keys, []outboundPacket{{"response", kind, id, payload}})
	if err != nil {
		o.event(map[string]any{"kind": "response_encode_error", "peer": o.peer, "error": err.Error()})
		return err
	}
	if err = writePackets(o.conn, prepared, o.logQuestMapSyncWritten); err != nil {
		o.event(map[string]any{"kind": "response_write_error", "peer": o.peer, "error": err.Error()})
	}
	return err
}

// sendCompressed 发送一个已 zlib 的 body 并在帧头置压缩标志（字节15），
// 与官方服务器对 CMD1499 这类 zlib 应答的标记方式一致（wire.ServerFrameFlagged）。
// 本地移植：body 未压缩却置标志会让客户端按 zlib 解析原文而崩 reader。
func (o *connectionOutput) sendCompressed(kind byte, id uint16, compressedBody []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	encrypted, err := wire.EncryptPayload(o.keys, id, compressedBody)
	if err != nil {
		o.event(map[string]any{"kind": "response_encode_error", "peer": o.peer, "error": err.Error()})
		return err
	}
	raw, err := wire.ServerFrameFlagged(kind, id, encrypted, true)
	if err != nil {
		o.event(map[string]any{"kind": "response_encode_error", "peer": o.peer, "error": err.Error()})
		return err
	}
	if err := o.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return fmt.Errorf("compressed response deadline: %w", err)
	}
	if _, err := o.conn.Write(raw); err != nil {
		o.event(map[string]any{"kind": "response_write_error", "peer": o.peer, "error": err.Error()})
		return err
	}
	return nil
}

// writeRaw is used only when a caller must retain a prebuilt frame for
// diagnostics. It still shares the connection lock with send so timer replies
// cannot interleave with that frame.
func (o *connectionOutput) writeRaw(raw []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return fmt.Errorf("raw response deadline: %w", err)
	}
	if _, err := io.Copy(o.conn, bytes.NewReader(raw)); err != nil {
		return fmt.Errorf("raw response write: %w", err)
	}
	return nil
}

// writePrepared sends an already encoded batch without changing its order or
// callbacks. It shares the same lock as single replies and raw frames.
func (o *connectionOutput) writePrepared(packets []preparedPacket, sent func(preparedPacket)) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return writePackets(o.conn, packets, func(p preparedPacket) {
		o.logQuestMapSyncWritten(p)
		if sent != nil {
			sent(p)
		}
	})
}
