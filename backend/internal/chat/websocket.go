package chat

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
)

const websocketGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

func streamWebSocket(w http.ResponseWriter, r *http.Request, sub *Subscription, closeAfter int) error {
	defer sub.Cancel()
	conn, rw, err := upgradeWebSocket(w, r)
	if err != nil {
		return err
	}
	defer conn.Close()

	sent := 0
	send := func(evt Event) error {
		payload, err := json.Marshal(evt)
		if err != nil {
			return err
		}
		if err := writeWebSocketFrame(rw, 0x1, payload); err != nil {
			return err
		}
		if err := rw.Flush(); err != nil {
			return err
		}
		sent++
		if closeAfter > 0 && sent >= closeAfter {
			_ = writeWebSocketFrame(rw, 0x8, []byte{0x03, 0xE8})
			_ = rw.Flush()
			return errIntentionalClose
		}
		return nil
	}

	for _, evt := range sub.Replay {
		if err := send(evt); err != nil {
			return err
		}
	}
	for {
		select {
		case <-r.Context().Done():
			_ = writeWebSocketFrame(rw, 0x8, []byte{0x03, 0xE8})
			_ = rw.Flush()
			return r.Context().Err()
		case evt, ok := <-sub.C:
			if !ok {
				_ = writeWebSocketFrame(rw, 0x8, []byte{0x03, 0xE8})
				_ = rw.Flush()
				return nil
			}
			if err := send(evt); err != nil {
				return err
			}
		}
	}
}

func upgradeWebSocket(w http.ResponseWriter, r *http.Request) (net.Conn, *bufio.ReadWriter, error) {
	if !headerContainsToken(r.Header, "Connection", "Upgrade") || !headerContainsToken(r.Header, "Upgrade", "websocket") {
		return nil, nil, fmt.Errorf("websocket upgrade headers missing")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, nil, fmt.Errorf("missing Sec-WebSocket-Key")
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("response writer does not support hijacking")
	}
	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return nil, nil, err
	}
	accept := websocketAccept(key)
	response := fmt.Sprintf("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
	if _, err := rw.WriteString(response); err != nil {
		conn.Close()
		return nil, nil, err
	}
	if err := rw.Flush(); err != nil {
		conn.Close()
		return nil, nil, err
	}
	return conn, rw, nil
}

func websocketAccept(key string) string {
	h := sha1.New()
	_, _ = h.Write([]byte(key + websocketGUID))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func headerContainsToken(header http.Header, name, token string) bool {
	values := header.Values(name)
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

func writeWebSocketFrame(w *bufio.ReadWriter, opcode byte, payload []byte) error {
	if err := w.WriteByte(byte(0x80) | opcode); err != nil {
		return err
	}
	length := len(payload)
	switch {
	case length <= 125:
		if err := w.WriteByte(byte(length)); err != nil {
			return err
		}
	case length <= 65535:
		if err := w.WriteByte(126); err != nil {
			return err
		}
		var buf [2]byte
		binary.BigEndian.PutUint16(buf[:], uint16(length))
		if _, err := w.Write(buf[:]); err != nil {
			return err
		}
	default:
		if err := w.WriteByte(127); err != nil {
			return err
		}
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(length))
		if _, err := w.Write(buf[:]); err != nil {
			return err
		}
	}
	if length > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}
