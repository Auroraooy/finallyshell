package zmodem

import (
	"io"
)

// EventKind is what a transfer did.
type EventKind int

const (
	// EventReceived: files arrived from the other end's sz.
	EventReceived EventKind = iota
	// EventSent: a file went to the other end's rz.
	EventSent
	// EventFailed: a transfer stopped with an error.
	EventFailed
	// EventCanceled: the user gave up an upload, or the other end stopped.
	EventCanceled
)

// Event is a transfer's end, as the app says it.
type Event struct {
	Kind  EventKind
	Paths []string // received files, or the one sent
	Err   error
}

// Options are how a filter takes transfers: where received files go, and
// which file an rz receives.
type Options struct {
	Dir     string                 // received files go here
	Pick    func() (string, error) // the file to send for an rz; "" cancels
	OnEvent func(Event)            // a transfer ended
}

// Filter sits between a terminal and its connection: the bytes of a
// shell pass both ways as they are, unless the other end starts a ZMODEM
// transfer, which the filter takes over until it ends, and so the
// terminal never sees.
type Filter struct {
	rwc  io.ReadWriteCloser
	opts Options

	c    *conn
	out  []byte // bytes for the terminal
	head []byte // the last bytes, which may begin a transfer
}

// NewFilter wraps rwc, which a terminal then reads and writes.
func NewFilter(rwc io.ReadWriteCloser, opts Options) *Filter {
	return &Filter{rwc: rwc, opts: opts}
}

// Read reads what the shell sent, and what a shell's transfer leaves out
// of the terminal.
func (f *Filter) Read(p []byte) (int, error) {
	if f.c == nil {
		f.c = newConn(f.rwc, nil)
	}
	for {
		if len(f.out) > 0 {
			n := copy(p, f.out)
			f.out = f.out[n:]
			return n, nil
		}
		chunk, err := f.c.next()
		if err != nil {
			return 0, err
		}
		f.scan(chunk)
	}
}

// Write sends what is typed to the shell.
func (f *Filter) Write(p []byte) (int, error) { return f.rwc.Write(p) }

// Close closes the connection.
func (f *Filter) Close() error { return f.rwc.Close() }

// Resize passes the window's size to the connection, which tells its
// other end where it takes one.
func (f *Filter) Resize(cols, rows int) error {
	if r, ok := f.rwc.(interface{ Resize(int, int) error }); ok {
		return r.Resize(cols, rows)
	}
	return nil
}

// scan passes bytes to the terminal, holding back the ones that may begin
// a transfer: zpad zpad zdle and a format, after which a header tells
// whether one does.
func (f *Filter) scan(chunk []byte) {
	for i := 0; i < len(chunk); i++ {
		f.head = append(f.head, chunk[i])
		if len(f.head) < 4 {
			if markerPrefix(f.head) {
				continue
			}
			f.out = append(f.out, f.head[0])
			f.head = f.head[1:]
			continue
		}
		if markerStart(f.head) {
			// The header's start, and what follows it, are the protocol's:
			// they go back, not on to the terminal.
			rest := append(append([]byte(nil), f.head...), chunk[i+1:]...)
			f.c.unread(rest)
			f.head = f.head[:0]
			f.transfer()
			return
		}
		f.out = append(f.out, f.head[0])
		f.head = f.head[1:]
	}
}

// markerPrefix tells whether b may grow into a header's start.
func markerPrefix(b []byte) bool {
	base := []byte{zpad, zpad, zdle}
	for i := range b {
		if b[i] != base[i] {
			return false
		}
	}
	return true
}

// markerStart tells whether b begins a header.
func markerStart(b []byte) bool {
	return len(b) == 4 && b[0] == zpad && b[1] == zpad && b[2] == zdle &&
		(b[3] == zhex || b[3] == zbin || b[3] == zbin32)
}

// transfer takes the transfer the other end began with, and runs it: a
// receive when a sender called, a send when a receiver did.
func (f *Filter) transfer() {
	h, err := f.c.readHeader(headerTimeout)
	if err != nil {
		f.event(Event{Kind: EventFailed, Err: err})
		return
	}
	switch h.typ {
	case zrqinit:
		r := &Receiver{c: f.c, Dir: f.opts.Dir}
		paths, err := r.Run()
		switch {
		case err != nil:
			f.event(Event{Kind: EventFailed, Err: err, Paths: paths})
		case len(paths) == 0:
			f.event(Event{Kind: EventCanceled})
		default:
			f.event(Event{Kind: EventReceived, Paths: paths})
		}
	case zrinit:
		if f.opts.Pick == nil {
			f.c.cancel()
			f.event(Event{Kind: EventCanceled})
			return
		}
		path, err := f.opts.Pick()
		if err != nil || path == "" {
			f.c.cancel()
			f.event(Event{Kind: EventCanceled})
			return
		}
		s := &Sender{c: f.c}
		if err := s.Run(path); err != nil {
			f.event(Event{Kind: EventFailed, Err: err, Paths: []string{path}})
			return
		}
		f.event(Event{Kind: EventSent, Paths: []string{path}})
	default:
		// Not a transfer's start: its bytes are dropped, as a header
		// of the protocol is never part of a shell's text.
		return
	}
	f.stripOverAndOut()
}

// event reports a transfer's end, when someone listens.
func (f *Filter) event(e Event) {
	if f.opts.OnEvent != nil {
		f.opts.OnEvent(e)
	}
}

// stripOverAndOut drops the "OO" with which a transfer ends from what the
// terminal would show.
func (f *Filter) stripOverAndOut() {
	p := f.c.pending()
	for len(p) >= 2 && p[0] == 'O' && p[1] == 'O' {
		p = p[2:]
		for len(p) > 0 && (p[0] == '\r' || p[0] == '\n') {
			p = p[1:]
		}
	}
	f.c.cur = p
}

// next waits for the next bytes of the connection.
func (c *conn) next() ([]byte, error) {
	if len(c.cur) > 0 {
		b := c.cur
		c.cur = nil
		return b, nil
	}
	b, ok := <-c.chunks
	if !ok {
		return nil, io.EOF
	}
	return b, nil
}
