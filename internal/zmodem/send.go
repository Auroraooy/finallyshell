package zmodem

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Sender sends a file: what runs when the other end runs rz.
type Sender struct {
	c *conn

	// Progress is told how much of the file the other end has.
	Progress func(done, total int64)
}

// chunkSize is how much file data a subpacket carries, as lrzsz sends.
const chunkSize = 8 << 10

// Run sends the file at path over the transfer the other end began with
// a zrinit, which the filter has read already.
func (s *Sender) Run(path string) error {
	f, err := os.Open(path)
	if err != nil {
		s.c.cancel()
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		s.c.cancel()
		return err
	}
	size := st.Size()
	name := filepath.Base(path)
	info := make([]byte, 0, len(name)+48)
	info = append(info, name...)
	info = append(info, 0)
	info = append(info, fmt.Sprintf("%d %o %o 0", size, st.ModTime().Unix(), uint32(st.Mode().Perm()))...)
	info = append(info, 0)

	// The file's name and size, which the receiver takes or skips.
	sendFile := func() error {
		if err := s.c.writeHeader(header{typ: zfile, h0: 1}); err != nil { // zconv: binary
			return err
		}
		return s.c.writeSubpacket(zcrcw, info)
	}
	if err := sendFile(); err != nil {
		return err
	}

	var offset int64
	// The receiver's answer: where to start, or that it skips this file.
	for {
		h, err := s.c.readHeader(headerTimeout)
		if err != nil {
			s.c.cancel()
			return err
		}
		switch h.typ {
		case zrpos:
			offset = h.pos()
		case zskip:
			return nil
		case zrinit, zrqinit, znak:
			if err := sendFile(); err != nil {
				return err
			}
			continue
		case zcan, zabort:
			return errCanceled
		default:
			continue
		}
		break
	}

	buf := make([]byte, chunkSize)
	for {
		// The data from offset, in subpackets, the last of them ending the
		// frame so the zeof follows.
		if err := s.c.writeHeader(header{typ: zdata}); err != nil {
			return err
		}
		for offset < size {
			want := int64(len(buf))
			if left := size - offset; left < want {
				want = left
			}
			n, err := f.ReadAt(buf[:want], offset)
			if n > 0 {
				end := byte(zcrcg)
				if offset+int64(n) >= size {
					end = zcrce
				}
				if err := s.c.writeSubpacket(end, buf[:n]); err != nil {
					return err
				}
				offset += int64(n)
				if s.Progress != nil {
					s.Progress(offset, size)
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				s.c.cancel()
				return err
			}
		}
		if err := s.c.writeHeader(at(zeof, size)); err != nil {
			return err
		}
		// Over to the receiver: the next file, or the end.
		for {
			h, err := s.c.readHeader(headerTimeout)
			if err != nil {
				s.c.cancel()
				return err
			}
			switch h.typ {
			case zrinit:
				// All files are sent: zfin ends the session, and the
				// receiver answers with its own.
				if err := s.c.writeHeader(header{typ: zfin}); err != nil {
					return err
				}
				if h, err := s.c.readHeader(headerTimeout); err == nil && h.typ == zcan {
					return errCanceled
				}
				return nil
			case zfin:
				s.c.writeHeader(header{typ: zfin})
				return nil
			case zrpos:
				offset = h.pos() // send it again from there
			case znak:
				offset = 0
			case zcan, zabort:
				return errCanceled
			default:
				continue
			}
			break
		}
		if offset >= size {
			offset = 0
		}
	}
}
