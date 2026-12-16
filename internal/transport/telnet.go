// Package transport reaches what is not an SSH server: a Telnet server,
// or a serial port. A connection is what a terminal of MyGo's terminal
// plugin reads and writes, as an SSH shell is: its bytes, and the size of
// the window where the other end takes one.
package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Telnet commands, RFC 854.
const (
	cmdSE   = 240
	cmdSB   = 250
	cmdWILL = 251
	cmdWONT = 252
	cmdDO   = 253
	cmdDONT = 254
	cmdIAC  = 255
)

// Telnet options: the ones a terminal agrees to, RFC 857, 858, 1073,
// 1079, 1091.
const (
	optBinary   = 0
	optEcho     = 1
	optSGA      = 3
	optTTYPE    = 24
	optNAWS     = 31
	optLinemode = 34
)

// TelnetConn is a Telnet session, its options agreed as a terminal's:
// binary transmission, the server's echo, suppress go ahead, the terminal
// type it gives, and the window size it keeps the server told.
type TelnetConn struct {
	conn net.Conn
	term string

	wmu sync.Mutex // one write of commands or data at a time

	mu     sync.Mutex
	size   [2]int // cols, rows
	naws   bool   // the server took the window size
	binary bool   // binary transmission agreed
	closed bool

	pr *io.PipeReader
	pw *io.PipeWriter
}

// DialTelnet connects to a Telnet server: addr with a port, 23 when it
// names none. term is the terminal type the server is given.
func DialTelnet(ctx context.Context, addr, term string) (*TelnetConn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = strings.TrimSuffix(strings.TrimPrefix(addr, "["), "]"), "23"
	}
	if host == "" {
		return nil, errors.New("no host")
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		port = "23"
	}
	d := net.Dialer{Timeout: 15 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	if term == "" {
		term = "xterm-256color"
	}
	t := &TelnetConn{conn: conn, term: term, size: [2]int{80, 24}}
	t.pr, t.pw = io.Pipe()
	go t.readLoop()
	return t, nil
}

// RemoteAddr is the address of the server.
func (t *TelnetConn) RemoteAddr() net.Addr { return t.conn.RemoteAddr() }

// Read reads what the server sent that is not a Telnet command.
func (t *TelnetConn) Read(p []byte) (int, error) { return t.pr.Read(p) }

// Write sends data to the server, escaping the commands' byte.
func (t *TelnetConn) Write(p []byte) (int, error) {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	if t.isClosed() {
		return 0, net.ErrClosed
	}
	out := make([]byte, 0, len(p)+8)
	for _, b := range p {
		out = append(out, b)
		if b == cmdIAC {
			out = append(out, cmdIAC)
		}
	}
	if _, err := t.conn.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Resize tells the server the size of the window, when it asked for it.
func (t *TelnetConn) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	t.mu.Lock()
	t.size = [2]int{cols, rows}
	send := t.naws && !t.closed
	t.mu.Unlock()
	if !send {
		return nil
	}
	cols16, rows16 := uint16(min(cols, 0xffff)), uint16(min(rows, 0xffff))
	return t.sub(optNAWS, []byte{byte(cols16 >> 8), byte(cols16), byte(rows16 >> 8), byte(rows16)})
}

// Close ends the session, and what reads it.
func (t *TelnetConn) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	t.mu.Unlock()
	t.pw.CloseWithError(net.ErrClosed)
	return t.conn.Close()
}

func (t *TelnetConn) isClosed() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.closed
}

// readLoop reads the server's bytes, tells its commands from its data,
// and answers its options, until it closes.
func (t *TelnetConn) readLoop() {
	const (
		stData = iota
		stIAC
		stOpt
		stSB
		stSBIAC
	)
	var (
		state     = stData
		pending   byte
		sub       []byte
		buf       = make([]byte, 32<<10)
		data      = make([]byte, 0, 32<<10)
		dirty     bool
		flushData = func() bool {
			if !dirty {
				return true
			}
			dirty = false
			_, err := t.pw.Write(data)
			data = data[:0]
			return err == nil
		}
	)
	for {
		n, err := t.conn.Read(buf)
		for _, b := range buf[:n] {
			switch state {
			case stData:
				if b == cmdIAC {
					state = stIAC
					continue
				}
				data = append(data, b)
				dirty = true
			case stIAC:
				switch b {
				case cmdIAC:
					data = append(data, cmdIAC)
					dirty = true
					state = stData
				case cmdWILL, cmdWONT, cmdDO, cmdDONT:
					pending, state = b, stOpt
				case cmdSB:
					sub, state = sub[:0], stSB
				default:
					state = stData
				}
			case stOpt:
				t.option(pending, b)
				state = stData
			case stSB:
				if b == cmdIAC {
					state = stSBIAC
					continue
				}
				sub = append(sub, b)
			case stSBIAC:
				switch b {
				case cmdSE:
					t.subnegotiation(sub)
					state = stData
				case cmdIAC:
					sub = append(sub, cmdIAC)
					state = stSB
				default:
					state = stData
				}
			}
		}
		if !flushData() {
			return
		}
		if err != nil {
			t.Close()
			return
		}
	}
}

// option answers what the server asks of a terminal, and asks of it what
// a terminal wants.
func (t *TelnetConn) option(cmd, opt byte) {
	switch cmd {
	case cmdDO:
		switch opt {
		case optBinary:
			t.setBinary(true)
			t.cmd(cmdWILL, opt)
		case optSGA:
			t.cmd(cmdWILL, opt)
		case optTTYPE:
			t.cmd(cmdWILL, opt)
		case optNAWS:
			t.mu.Lock()
			t.naws = true
			size := t.size
			t.mu.Unlock()
			t.cmd(cmdWILL, opt)
			t.sendSize(size)
		default:
			t.cmd(cmdWONT, opt)
		}
	case cmdDONT:
		t.cmd(cmdWONT, opt)
	case cmdWILL:
		switch opt {
		case optBinary:
			t.setBinary(true)
			t.cmd(cmdDO, opt)
		case optEcho, optSGA:
			t.cmd(cmdDO, opt)
		default:
			// The rest, as linemode or the window size of the other end,
			// a terminal does without.
			t.cmd(cmdDONT, opt)
		}
	case cmdWONT:
		t.cmd(cmdDONT, opt)
	}
}

// subnegotiation answers what the server asks inside an option: the
// terminal type, which a terminal gives and does not take.
func (t *TelnetConn) subnegotiation(sub []byte) {
	if len(sub) >= 2 && sub[0] == optTTYPE && sub[1] == 1 { // SEND
		t.sub(optTTYPE, append([]byte{0}, t.term...)) // IS
	}
}

func (t *TelnetConn) setBinary(on bool) {
	t.mu.Lock()
	t.binary = on
	t.mu.Unlock()
}

// cmd writes a three byte command.
func (t *TelnetConn) cmd(cmd, opt byte) {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	if t.isClosed() {
		return
	}
	t.conn.Write([]byte{cmdIAC, cmd, opt})
}

// sub writes a subnegotiation of an option, escaping the commands' byte.
func (t *TelnetConn) sub(opt byte, payload []byte) error {
	out := make([]byte, 0, len(payload)+6)
	out = append(out, cmdIAC, cmdSB, opt)
	for _, b := range payload {
		out = append(out, b)
		if b == cmdIAC {
			out = append(out, cmdIAC)
		}
	}
	out = append(out, cmdIAC, cmdSE)
	t.wmu.Lock()
	defer t.wmu.Unlock()
	if t.isClosed() {
		return net.ErrClosed
	}
	_, err := t.conn.Write(out)
	return err
}

func (t *TelnetConn) sendSize(size [2]int) {
	cols, rows := uint16(min(size[0], 0xffff)), uint16(min(size[1], 0xffff))
	t.sub(optNAWS, []byte{byte(cols >> 8), byte(cols), byte(rows >> 8), byte(rows)})
}
