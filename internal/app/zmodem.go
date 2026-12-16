package app

import (
	"io"
	"path/filepath"

	"finallyshell/internal/zmodem"
	"finallyshell/locales"
)

// zmodemConn puts the transfers a shell begins with rz and sz between its
// connection and its terminal: the bytes of the transfer go to the
// protocol, and never to the screen, and the files it carries to the
// download folder, or from a file the user picks to send.
func (a *App) zmodemConn(s *Session, conn io.ReadWriteCloser, dir string) io.ReadWriteCloser {
	return zmodem.NewFilter(conn, zmodem.Options{
		Dir: dir,
		Pick: func() (string, error) {
			return a.plat.OpenFile(a.here(), locales.ChooseUploadFile(), dir)
		},
		OnEvent: func(e zmodem.Event) {
			a.post(func() { a.inWindowOf(s, func() { a.zmodemDone(e) }) })
		},
	})
}

// zmodemDone tells the user how a transfer ended.
func (a *App) zmodemDone(e zmodem.Event) {
	switch e.Kind {
	case zmodem.EventReceived:
		dir := ""
		if len(e.Paths) > 0 {
			dir = filepath.Dir(e.Paths[0])
		}
		a.notify(locales.ZmodemReceived(len(e.Paths), dir))
	case zmodem.EventSent:
		name := ""
		if len(e.Paths) > 0 {
			name = filepath.Base(e.Paths[0])
		}
		a.notify(locales.ZmodemSent(name))
	case zmodem.EventFailed:
		msg := ""
		if e.Err != nil {
			msg = e.Err.Error()
		}
		a.notify(locales.ZmodemFailed(msg))
	case zmodem.EventCanceled:
		a.notify(locales.ZmodemCanceled())
	}
}
