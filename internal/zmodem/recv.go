package zmodem

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Receiver takes the files a sender sends: what runs when the other end
// runs sz.
type Receiver struct {
	c   *conn
	Dir string

	// Progress is told the name of the file and how much of it arrived.
	Progress func(name string, done, total int64)
}

// Run receives the files of the transfer that began with the sender's
// zrqinit, which the filter has read: it answers zrinit, and takes each
// zfile's file until zfin, or an error.
func (r *Receiver) Run() ([]string, error) {
	if err := r.c.writeHeader(header{typ: zrinit, h0: canfc32 | canovio}); err != nil {
		return nil, err
	}
	var paths []string
	for {
		h, err := r.c.readHeader(headerTimeout)
		if err != nil {
			r.c.cancel()
			return paths, err
		}
		switch h.typ {
		case zrqinit, zrinit:
			// The sender repeats its request: answer again.
			if err := r.c.writeHeader(header{typ: zrinit, h0: canfc32 | canovio}); err != nil {
				return paths, err
			}
		case zfile:
			path, err := r.file()
			if err != nil {
				r.c.cancel()
				return paths, err
			}
			if path != "" {
				paths = append(paths, path)
			}
		case zfin:
			r.c.writeHeader(header{typ: zfin})
			return paths, nil
		case zcan, zabort:
			return paths, errCanceled
		}
	}
}

// file takes the file of a zfile, whose header has been read.
func (r *Receiver) file() (string, error) {
	info, _, err := r.c.readSubpacket(dataTimeout)
	if err != nil {
		return "", err
	}
	name, size := parseFileInfo(info)
	path, f, err := r.create(name)
	if err != nil {
		r.c.writeHeader(at(zskip, 0))
		return "", nil
	}
	defer f.Close()
	if err := r.c.writeHeader(at(zrpos, 0)); err != nil {
		return "", err
	}
	ok, err := r.data(f, size, name)
	if err != nil || !ok {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// data takes the data of a file until its zeof, checking the size and
// asking for what is missing.
func (r *Receiver) data(f *os.File, size int64, name string) (bool, error) {
	var pos int64
	for {
		h, err := r.c.readHeader(headerTimeout)
		if err != nil {
			return false, err
		}
		switch h.typ {
		case zdata:
			for {
				body, end, err := r.c.readSubpacket(dataTimeout)
				if err != nil {
					return false, err
				}
				if _, err := f.Write(body); err != nil {
					return false, err
				}
				pos += int64(len(body))
				if r.Progress != nil {
					r.Progress(name, pos, size)
				}
				if end == zcrce {
					break // a header follows
				}
				if end == zcrcw {
					if err := r.c.writeHeader(at(zack, pos)); err != nil {
						return false, err
					}
				}
			}
		case zeof:
			if size < 0 || pos == size || h.pos() == size {
				// Ready for the next file, as the protocol has it.
				if err := r.c.writeHeader(header{typ: zrinit, h0: canfc32 | canovio}); err != nil {
					return false, err
				}
				return true, nil
			}
			// Something is missing: ask for it from where we are.
			if err := r.c.writeHeader(at(zrpos, pos)); err != nil {
				return false, err
			}
		case znak, zrpos:
			if err := r.c.writeHeader(at(zrpos, pos)); err != nil {
				return false, err
			}
		case zfin:
			r.c.writeHeader(header{typ: zfin})
			return size < 0 || pos == size, nil
		case zcan, zabort:
			return false, errCanceled
		}
	}
}

// create makes the file of a received name in the receiver's folder,
// under a free name, and gives it with the path used.
func (r *Receiver) create(name string) (string, *os.File, error) {
	dir := r.Dir
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}
	name = safeName(name)
	stem, ext := name, ""
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		stem, ext = name[:i], name[i:]
	}
	for i := 0; ; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		path := filepath.Join(dir, candidate)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		return path, f, nil
	}
}

// safeName is the name of a received file, without the path its sender
// gave it, nor anything that would leave the folder.
func safeName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = path.Base(name)
	name = strings.TrimSpace(strings.Trim(name, "/"))
	switch name {
	case "", ".", "..":
		return "file"
	}
	return name
}

// parseFileInfo reads what a zfile sends before the file: its name, and
// the size, time and mode that follow it between nuls.
func parseFileInfo(info []byte) (string, int64) {
	s := string(info)
	i := strings.IndexByte(s, 0)
	if i < 0 {
		return safeName(s), -1
	}
	name := safeName(s[:i])
	size := int64(-1)
	fields := strings.Fields(strings.Trim(s[i+1:], "\x00"))
	if len(fields) > 0 {
		if n, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
			size = n
		}
	}
	return name, size
}
