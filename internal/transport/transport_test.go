package transport

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"

	"go.bug.st/serial"
)

// A Telnet session agrees the options a terminal needs, answers the
// terminal type, keeps the server told the window's size, and passes the
// data either way untouched: the commands' byte, doubled, is one byte.
func TestTelnet(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	type server struct {
		willTTYPE bool
		term      string
		size      []byte
		data      []byte
	}
	got := make(chan server, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(10 * time.Second))
		var s server
		// Ask for the terminal type, and for the window's size.
		c.Write([]byte{cmdIAC, cmdDO, optTTYPE, cmdIAC, cmdDO, optNAWS})
		r := &telnetReader{r: c}
		s.willTTYPE = r.until(t, func(frame []byte) bool {
			return len(frame) == 3 && frame[0] == cmdIAC && frame[1] == cmdWILL && frame[2] == optTTYPE
		})
		r.until(t, func(frame []byte) bool { // WILL NAWS
			return len(frame) == 3 && frame[0] == cmdIAC && frame[1] == cmdWILL && frame[2] == optNAWS
		})
		s.size = r.sub(t, optNAWS)
		// The terminal type is asked for inside its option.
		c.Write([]byte{cmdIAC, cmdSB, optTTYPE, 1, cmdIAC, cmdSE})
		s.term = string(bytes.TrimPrefix(r.sub(t, optTTYPE), []byte{0}))
		// Data, with the commands' byte doubled.
		c.Write([]byte{'h', 'i', cmdIAC, cmdIAC, '\n'})
		buf := make([]byte, 16)
		n, _ := c.Read(buf)
		s.data = append([]byte(nil), buf[:n]...)
		got <- s
	}()

	c, err := DialTelnet(context.Background(), ln.Addr().String(), "xterm-256color")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	read := make([]byte, 4)
	if _, err := io.ReadFull(c, read); err != nil {
		t.Fatal(err)
	}
	if string(read) != "hi\xff\n" {
		t.Errorf("read %q", read)
	}
	if _, err := c.Write([]byte{'a', cmdIAC, 'b'}); err != nil {
		t.Fatal(err)
	}
	s := <-got
	if !s.willTTYPE {
		t.Error("no WILL TTYPE")
	}
	if s.term != "xterm-256color" {
		t.Errorf("term %q", s.term)
	}
	if want := []byte{0, 120, 0, 40}; !bytes.Equal(s.size, want) {
		t.Errorf("size %v, want %v", s.size, want)
	}
	if want := []byte{'a', cmdIAC, cmdIAC, 'b'}; !bytes.Equal(s.data, want) {
		t.Errorf("wrote %v, want %v", s.data, want)
	}
}

// telnetReader reads the commands and data a client sends.
type telnetReader struct {
	r   io.Reader
	buf []byte
}

// until reads frames until want holds of one, and tells whether it did.
func (r *telnetReader) until(t *testing.T, want func(frame []byte) bool) bool {
	t.Helper()
	for {
		frame, err := r.frame()
		if err != nil {
			t.Errorf("read: %v", err)
			return false
		}
		if want(frame) {
			return true
		}
	}
}

// sub reads the subnegotiation of opt that follows: its payload.
func (r *telnetReader) sub(t *testing.T, opt byte) []byte {
	t.Helper()
	for {
		frame, err := r.frame()
		if err != nil {
			t.Errorf("read: %v", err)
			return nil
		}
		if len(frame) > 3 && frame[1] == cmdSB && frame[2] == opt {
			// IAC SB opt payload IAC SE: the payload, unescaped.
			body := frame[3 : len(frame)-2]
			return bytes.ReplaceAll(body, []byte{cmdIAC, cmdIAC}, []byte{cmdIAC})
		}
	}
}

// frame reads one command, subnegotiation or byte of data.
func (r *telnetReader) frame() ([]byte, error) {
	b, err := r.byte()
	if err != nil {
		return nil, err
	}
	if b != cmdIAC {
		return []byte{b}, nil
	}
	cmd, err := r.byte()
	if err != nil {
		return nil, err
	}
	switch cmd {
	case cmdIAC:
		return []byte{cmdIAC}, nil
	case cmdWILL, cmdWONT, cmdDO, cmdDONT:
		opt, err := r.byte()
		if err != nil {
			return nil, err
		}
		return []byte{cmdIAC, cmd, opt}, nil
	case cmdSB:
		out := []byte{cmdIAC, cmdSB}
		for {
			b, err := r.byte()
			if err != nil {
				return nil, err
			}
			out = append(out, b)
			if b != cmdIAC {
				continue
			}
			if b, err = r.byte(); err != nil {
				return nil, err
			}
			out = append(out, b)
			if b == cmdSE {
				return out, nil
			}
			if b != cmdIAC {
				return out, nil
			}
		}
	default:
		return []byte{cmdIAC, cmd}, nil
	}
}

func (r *telnetReader) byte() (byte, error) {
	var b [1]byte
	if _, err := io.ReadFull(r.r, b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}

// The line settings of a serial host are the ones the library takes.
func TestSerialSettings(t *testing.T) {
	for _, tc := range []struct {
		parity string
		want   serial.Parity
	}{
		{"", serial.NoParity},
		{"none", serial.NoParity},
		{"odd", serial.OddParity},
		{"Even", serial.EvenParity},
		{"mark", serial.MarkParity},
		{"space", serial.SpaceParity},
		{"nonsense", serial.NoParity},
	} {
		if got := parityOf(tc.parity); got != tc.want {
			t.Errorf("parityOf(%q) = %v, want %v", tc.parity, got, tc.want)
		}
	}
	if stopBitsOf(2) != serial.TwoStopBits || stopBitsOf(1) != serial.OneStopBit || stopBitsOf(0) != serial.OneStopBit {
		t.Error("stop bits")
	}
	if _, err := OpenSerial(SerialConfig{}); err == nil {
		t.Error("opened a port without a name")
	}
}
