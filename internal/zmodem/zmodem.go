// Package zmodem speaks ZMODEM, the file transfer protocol of rz and sz,
// over a terminal's bytes: what a shell on the other end starts when the
// user types sz or rz.
package zmodem

import (
	"errors"
	"io"
	"sync"
	"time"
)

// The bytes and frame types of the protocol, as lrzsz has them.
const (
	zpad   = '*'
	zdle   = 0x18
	zbin   = 'A' // binary frame, 16 bit CRC
	zhex   = 'B' // hex header, 16 bit CRC
	zbin32 = 'C' // binary frame, 32 bit CRC

	// Subpacket ends, sent after the data as zdle and the byte.
	zcrce = 'h' // end of frame: a header follows
	zcrcg = 'i' // go on: no answer
	zcrcq = 'j' // ask for the position, as an ack
	zcrcw = 'k' // wait for the answer

	zrqinit   = 0
	zrinit    = 1
	zsinit    = 2
	zack      = 3
	zfile     = 4
	zskip     = 5
	znak      = 6
	zabort    = 7
	zfin      = 8
	zrpos     = 9
	zdata     = 10
	zeof      = 11
	zferr     = 12
	zcrc      = 13
	zcomplete = 15
	zcan      = 16
)

// Flags of a receiver's zrinit, in the last of its four header bytes.
const (
	canfdx  = 0x01
	canovio = 0x02
	canbrk  = 0x04
	canfc32 = 0x20 // 32 bit CRCs
)

var (
	errTimeout  = errors.New("zmodem: timeout")
	errBadCRC   = errors.New("zmodem: bad CRC")
	errCanceled = errors.New("zmodem: canceled")
	errProtocol = errors.New("zmodem: unexpected frame")
)

const (
	headerTimeout = 20 * time.Second
	dataTimeout   = 20 * time.Second
)

// header is a frame's four bytes: its type, then the three the protocol
// keeps, in the order they are sent.
type header struct {
	typ            byte
	h3, h2, h1, h0 byte
}

// pos is the header's position, as zrpos and zeof keep it: over its four
// bytes, least significant first.
func (h header) pos() int64 {
	return int64(h.h0)<<24 | int64(h.h1)<<16 | int64(h.h2)<<8 | int64(h.h3)
}

// at is a header of type typ, with pos as its position.
func at(typ byte, pos int64) header {
	return header{typ: typ, h3: byte(pos), h2: byte(pos >> 8), h1: byte(pos >> 16), h0: byte(pos >> 24)}
}

// conn is a terminal's bytes as the protocol reads them: buffered, so
// that what the shell sends after a transfer is still there for the
// terminal, and with timeouts.
type conn struct {
	rw io.ReadWriter

	wmu sync.Mutex

	fcs32 bool // the last header came in the 32-bit frame check form

	chunks chan []byte
	err    error
	cur    []byte
}

func newConn(rw io.ReadWriter, pending []byte) *conn {
	c := &conn{rw: rw, chunks: make(chan []byte, 32), cur: pending}
	go c.read()
	return c
}

// read fills chunks from rw until it fails, and stops.
func (c *conn) read() {
	buf := make([]byte, 32<<10)
	for {
		n, err := c.rw.Read(buf)
		if n > 0 {
			b := make([]byte, n)
			copy(b, buf[:n])
			c.chunks <- b
		}
		if err != nil {
			close(c.chunks)
			return
		}
	}
}

// byte reads one byte, waiting for it at most timeout.
func (c *conn) byte(timeout time.Duration) (byte, error) {
	deadline := time.Now().Add(timeout)
	for len(c.cur) == 0 {
		left := time.Until(deadline)
		if left <= 0 {
			return 0, errTimeout
		}
		select {
		case b, ok := <-c.chunks:
			if !ok {
				return 0, io.EOF
			}
			c.cur = b
		case <-time.After(left):
			return 0, errTimeout
		}
	}
	b := c.cur[0]
	c.cur = c.cur[1:]
	return b, nil
}

// unread puts bytes back for the next read, as the terminal's own.
func (c *conn) unread(b []byte) {
	if len(b) == 0 {
		return
	}
	c.cur = append(append([]byte(nil), b...), c.cur...)
}

// pending are the bytes read but not used yet, which the terminal reads
// after the transfer.
func (c *conn) pending() []byte { return c.cur }

// write sends bytes, one write at a time.
func (c *conn) write(p []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err := c.rw.Write(p)
	return err
}

// readHeader reads a header: the padding, the format, and the four bytes
// with their CRC. It skips what the other end sends between headers, as
// a shell's text before the first one.
func (c *conn) readHeader(timeout time.Duration) (header, error) {
	var zero header
	deadline := time.Now().Add(timeout)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return zero, errTimeout
		}
		b, err := c.byte(left)
		if err != nil {
			return zero, err
		}
		if b != zpad {
			continue
		}
		if b, err = c.byte(left); err != nil {
			return zero, err
		}
		if b != zpad {
			if b == zdle { // a frames' second padding may be missing
				return c.headerAfterDLE(left)
			}
			continue
		}
		if b, err = c.byte(left); err != nil {
			return zero, err
		}
		if b != zdle {
			continue
		}
		return c.headerAfterDLE(left)
	}
}

// headerAfterDLE reads what follows the padding and the escape: the
// format byte and the header it begins.
func (c *conn) headerAfterDLE(timeout time.Duration) (header, error) {
	var zero header
	format, err := c.byte(timeout)
	if err != nil {
		return zero, err
	}
	switch format {
	case zhex:
		var raw [5]byte
		for i := range raw {
			hi, err := hexNibble(c, timeout)
			if err != nil {
				return zero, err
			}
			lo, err := hexNibble(c, timeout)
			if err != nil {
				return zero, err
			}
			raw[i] = hi<<4 | lo
		}
		var crc [2]byte
		for i := range crc {
			hi, err := hexNibble(c, timeout)
			if err != nil {
				return zero, err
			}
			lo, err := hexNibble(c, timeout)
			if err != nil {
				return zero, err
			}
			crc[i] = hi<<4 | lo
		}
		// The line end and XON some senders add are not part of the CRC.
		for {
			b, err := c.byte(200 * time.Millisecond)
			if err != nil {
				break
			}
			if b != '\r' && b != '\n' && b != 0x11 {
				c.unread([]byte{b})
				break
			}
		}
		if crc16(raw[:]) != uint16(crc[0])<<8|uint16(crc[1]) {
			return zero, errBadCRC
		}
		c.fcs32 = false
		return header{typ: raw[0], h3: raw[1], h2: raw[2], h1: raw[3], h0: raw[4]}, nil
	case zbin:
		var raw [5]byte
		for i := range raw {
			if raw[i], err = c.byte(timeout); err != nil {
				return zero, err
			}
		}
		var crc [2]byte
		for i := range crc {
			if crc[i], err = c.byte(timeout); err != nil {
				return zero, err
			}
		}
		if crc16(raw[:]) != uint16(crc[0])<<8|uint16(crc[1]) {
			return zero, errBadCRC
		}
		c.fcs32 = false
		return header{typ: raw[0], h3: raw[1], h2: raw[2], h1: raw[3], h0: raw[4]}, nil
	case zbin32:
		var raw [5]byte
		for i := range raw {
			if raw[i], err = c.byte(timeout); err != nil {
				return zero, err
			}
		}
		var crc [4]byte
		for i := range crc {
			if crc[i], err = c.byte(timeout); err != nil {
				return zero, err
			}
		}
		want := uint32(crc[0]) | uint32(crc[1])<<8 | uint32(crc[2])<<16 | uint32(crc[3])<<24
		if crc32sum(raw[:]) != want {
			return zero, errBadCRC
		}
		c.fcs32 = true
		return header{typ: raw[0], h3: raw[1], h2: raw[2], h1: raw[3], h0: raw[4]}, nil
	}
	return zero, errProtocol
}

// hexNibble reads one hexadecimal digit.
func hexNibble(c *conn, timeout time.Duration) (byte, error) {
	b, err := c.byte(timeout)
	if err != nil {
		return 0, err
	}
	switch {
	case b >= '0' && b <= '9':
		return b - '0', nil
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, nil
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, nil
	}
	return 0, errProtocol
}

// writeHeader sends a header in the hexadecimal form, which survives
// any line, with its CR LF XON.
func (c *conn) writeHeader(h header) error {
	raw := [5]byte{h.typ, h.h3, h.h2, h.h1, h.h0}
	crc := crc16(raw[:])
	const hexDigits = "0123456789abcdef"
	out := make([]byte, 0, 20)
	out = append(out, zpad, zpad, zdle, zhex)
	for _, b := range raw {
		out = append(out, hexDigits[b>>4], hexDigits[b&0xf])
	}
	out = append(out, hexDigits[crc>>12], hexDigits[crc>>8&0xf], hexDigits[crc>>4&0xf], hexDigits[crc&0xf])
	out = append(out, '\r', '\n', 0x11)
	return c.write(out)
}

// writeSubpacket sends data as a subpacket of the given end, with the
// bytes the protocol escapes escaped, and its frame check. A subpacket
// carries no format of its own: the header before it chose that, and a
// hexadecimal header, which is what this writer sends, means the 16-bit
// check, sent after the end byte, most significant first.
func (c *conn) writeSubpacket(end byte, data []byte) error {
	out := make([]byte, 0, len(data)+10)
	for _, b := range data {
		out = appendEscaped(out, b)
	}
	out = append(out, zdle, end)
	crc := crc16(append(append([]byte(nil), data...), end))
	out = appendEscaped(out, byte(crc>>8))
	out = appendEscaped(out, byte(crc))
	return c.write(out)
}

// appendEscaped adds b, escaped as the protocol escapes the bytes a
// terminal would take as commands: those without a 0x60 bit, which are
// the control characters, and so the ones a line may swallow.
func appendEscaped(out []byte, b byte) []byte {
	if b&0x60 == 0 {
		return append(out, zdle, b^0x40)
	}
	return append(out, b)
}

// readSubpacket reads a data subpacket, unescaping it, and tells how it
// ended: zcrce, zcrcg, zcrcq or zcrcw.
func (c *conn) readSubpacket(timeout time.Duration) ([]byte, byte, error) {
	// A subpacket has no format of its own: the header before it chose
	// the frame check width. Some senders begin one with ZDLE ZBIN32
	// anyway, which is skipped.
	data := make([]byte, 0, 1024)
	started := false
	for {
		b, err := c.byte(timeout)
		if err != nil {
			return nil, 0, err
		}
		if b != zdle {
			data = append(data, b)
			started = true
			continue
		}
		next, err := c.byte(timeout)
		if err != nil {
			return nil, 0, err
		}
		if !started && (next == zbin || next == zbin32) {
			started = true
			continue
		}
		switch next {
		case zcrce, zcrcg, zcrcq, zcrcw:
			if err := c.checkSubpacket(data, next, timeout); err != nil {
				return nil, 0, err
			}
			return data, next, nil
		}
		data = append(data, next^0x40)
		started = true
	}
}

// checkSubpacket reads a subpacket's frame check, over its data and the
// byte that ended it, of the width the header chose.
func (c *conn) checkSubpacket(data []byte, end byte, timeout time.Duration) error {
	frame := append(append([]byte(nil), data...), end)
	if c.fcs32 {
		var crc [4]byte
		for i := range crc {
			b, err := c.escapedByte(timeout)
			if err != nil {
				return err
			}
			crc[i] = b
		}
		want := uint32(crc[0]) | uint32(crc[1])<<8 | uint32(crc[2])<<16 | uint32(crc[3])<<24
		if crc32sum(frame) != want {
			return errBadCRC
		}
		return nil
	}
	hi, err := c.escapedByte(timeout)
	if err != nil {
		return err
	}
	lo, err := c.escapedByte(timeout)
	if err != nil {
		return err
	}
	if crc16(frame) != uint16(hi)<<8|uint16(lo) {
		return errBadCRC
	}
	return nil
}

// escapedByte reads a byte the protocol may have escaped.
func (c *conn) escapedByte(timeout time.Duration) (byte, error) {
	b, err := c.byte(timeout)
	if err != nil {
		return 0, err
	}
	if b != zdle {
		return b, nil
	}
	next, err := c.byte(timeout)
	if err != nil {
		return 0, err
	}
	return next ^ 0x40, nil
}

// cancel tells the other end the transfer stopped, as the protocol does:
// eight CAN bytes, then a backspace and some.
func (c *conn) cancel() {
	out := make([]byte, 0, 20)
	for i := 0; i < 8; i++ {
		out = append(out, zdle)
	}
	out = append(out, 8, 8, 8, 8, 8, 8, 8, 8)
	c.write(out)
}

// crc16 is the CRC the headers carry, as XMODEM's.
func crc16(p []byte) uint16 {
	var crc uint16
	for _, b := range p {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

var crc32Table = func() [256]uint32 {
	var t [256]uint32
	for i := range t {
		crc := uint32(i)
		for j := 0; j < 8; j++ {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xedb88320
			} else {
				crc >>= 1
			}
		}
		t[i] = crc
	}
	return t
}()

// crc32sum is the CRC32 the data subpackets carry.
func crc32sum(p []byte) uint32 {
	crc := ^uint32(0)
	for _, b := range p {
		crc = crc32Table[byte(crc)^b] ^ crc>>8
	}
	return ^crc
}
