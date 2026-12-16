package app

import (
	"context"
	"io"

	"finallyshell/internal/config"
	"finallyshell/internal/transport"

	"github.com/egoist/mygo/plugins/terminal"
)

// A Telnet session and a serial session are sessions to something that is
// no SSH server: a Telnet server, or a port of this computer. They have a
// terminal and a command bar as a session has, and a host's row in the
// manager, which reconnects them; what reads a server (the monitor, the
// Files, Tunnels, Processes and Network pages, the shell's follower, the
// server's history) is not there, as with a local terminal (local.go).
//
// They differ from a local terminal in having a host: their connection is
// dialed again on Reconnect, and Splitting opens another connection of
// the same host, as a server's session opens another shell.

// hasServer tells whether s reads an SSH server: a Telnet host and a
// serial port have none.
func (s *Session) hasServer() bool {
	return s != nil && s.Host != nil && s.Host.IsSSH()
}

// isPlain tells whether s reads nothing that is a server: a local
// terminal, a Telnet host, or a serial port.
func (s *Session) isPlain() bool {
	return s != nil && (s.local || (s.Host != nil && !s.Host.IsSSH()))
}

// isNetworked tells whether s is a Telnet host or a serial port, which
// have a host but no server.
func (s *Session) isNetworked() bool {
	return s != nil && !s.local && s.Host != nil && !s.Host.IsSSH()
}

// dialPlain opens a connection to h, a Telnet or serial host.
func dialPlain(ctx context.Context, h *config.Host) (io.ReadWriteCloser, error) {
	if h.IsSerial() {
		c := h.SerialOrDefault()
		conn, err := transport.OpenSerial(transport.SerialConfig{
			Port:     h.Addr,
			Baud:     c.Baud,
			DataBits: c.DataBits,
			Parity:   c.Parity,
			StopBits: c.StopBits,
		})
		if err != nil {
			return nil, &plainError{h, err}
		}
		return conn, nil
	}
	conn, err := transport.DialTelnet(ctx, h.DialAddr(), h.TermTypeOrDefault())
	if err != nil {
		return nil, &plainError{h, err}
	}
	return conn, nil
}

// plainError is a Telnet or serial connection that did not open.
type plainError struct {
	host *config.Host
	err  error
}

func (e *plainError) Error() string { return e.err.Error() }

func (e *plainError) Unwrap() error { return e.err }

// connectPlain starts connecting s, a Telnet or serial session, on a
// goroutine: one connection in each of its panes, as connect does.
func (a *App) connectPlain(s *Session) {
	if s.cancel != nil {
		s.cancel()
	}
	s.status, s.err = statusConnecting, nil
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.ctx = cancel, ctx
	h := *s.Host
	topts := a.terminalOptions(&h) // here, on the UI thread, which owns the settings
	dlDir := a.downloadDir()
	if s.panes.root == nil {
		s.panes.reset(newPane())
	}
	panes := s.panes.panes()
	previous := make([]*terminal.Terminal, len(panes))
	for i, p := range panes {
		previous[i] = p.term
	}
	fail := func(err error) {
		a.post(func() {
			if ctx.Err() != nil {
				return // closed, or another attempt took over
			}
			s.status, s.err = statusFailed, err
			a.inWindowOf(s, func() { a.notify(describeError(err)) })
		})
	}
	go func() {
		terms := make([]*terminal.Terminal, len(panes))
		conns := make([]*paneConn, len(panes))
		for i, p := range panes {
			conn, err := dialPlain(ctx, &h)
			if err != nil {
				if i == 0 {
					fail(err)
					return
				}
				continue
			}
			pc := newPaneConn(a.zmodemConn(s, conn, dlDir))
			opts := topts
			opts.Conn = pc
			opts.OnExit = func(int) { a.post(func() { a.paneExited(s, p) }) }
			term, err := terminal.New(opts)
			if err != nil {
				conn.Close()
				if i == 0 {
					fail(&stepError{"terminal", err})
					return
				}
				continue
			}
			if err := restorePaneHistory(ctx, term, previous[i]); err != nil {
				term.Close()
				if i == 0 {
					fail(err)
					return
				}
				continue
			}
			terms[i], conns[i] = term, pc
		}
		stopDisposal := disposeCanceledTerminals(ctx, terms)
		a.post(func() {
			if !stopDisposal() || ctx.Err() != nil {
				for _, term := range terms {
					if term != nil {
						term.Close()
					}
				}
				return
			}
			for i, p := range panes {
				switch {
				case terms[i] == nil:
					p.end()
					s.panes.remove(p)
					continue
				case !s.panes.has(p): // closed while connecting
					terms[i].Close()
					continue
				}
				p.end()
				p.term, p.conn = terms[i], conns[i]
				s.panes.opened(p)
			}
			s.panes.refocus = true
			s.ip = h.Addr
			s.status, s.err = statusConnected, nil
			for _, p := range s.panes.order {
				p.conn.start()
			}
			a.noteConnected(s.Host)
		})
	}()
}

// splitPlain opens another connection of s's host in a new pane, as
// splitPane does with another shell of a server.
func (a *App) splitPlain(s *Session, at, p *pane, dir splitDir) {
	h := *s.Host
	topts := a.terminalOptions(&h)
	dlDir := a.downloadDir()
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		conn, err := dialPlain(ctx, &h)
		if err != nil {
			a.post(func() { a.inWindowOf(s, func() { a.notify(describeError(err)) }) })
			return
		}
		pc := newPaneConn(a.zmodemConn(s, conn, dlDir))
		opts := topts
		opts.Conn = pc
		opts.OnExit = func(int) { a.post(func() { a.paneExited(s, p) }) }
		term, err := terminal.New(opts)
		var stopDisposal func() bool
		if err == nil {
			stopDisposal = disposeCanceledTerminals(ctx, []*terminal.Terminal{term})
		}
		a.post(func() {
			if err != nil {
				a.inWindowOf(s, func() { a.notify(describeError(&stepError{"terminal", err})) })
				return
			}
			if !stopDisposal() || ctx.Err() != nil {
				term.Close()
				return
			}
			if !a.isOpen(s) || s.status != statusConnected || s.pane() == nil {
				term.Close()
				return
			}
			if !s.panes.has(at) {
				at = s.pane()
			}
			s.panes.insert(at, p, dir, false)
			p.term, p.conn = term, pc
			s.panes.focus, s.panes.zoomed, s.panes.refocus = p, false, true
			s.panes.opened(p)
			pc.start()
		})
	}()
}
