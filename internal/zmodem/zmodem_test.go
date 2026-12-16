package zmodem

import (
	"bytes"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A file of every byte, through our sender and receiver: the escape, the
// CRCs, the file's name and its size.
func TestLoopback(t *testing.T) {
	payload := make([]byte, 300<<10)
	rand.Read(payload)
	copy(payload[100:], []byte{0x18, 0x0d, 0x11, 0x13, 0x10, 0x18, 0x18})
	src := filepath.Join(t.TempDir(), "payload.bin")
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()

	client, server := tcpPair(t)
	done := make(chan string, 1)
	errc := make(chan error, 1)
	go func() {
		c := newConn(client, nil)
		paths, err := (&Receiver{c: c, Dir: out}).Run()
		if err != nil {
			errc <- err
			return
		}
		if len(paths) != 1 {
			errc <- io.ErrUnexpectedEOF
			return
		}
		done <- paths[0]
	}()

	c := newConn(server, nil)
	if _, err := c.readHeader(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := (&Sender{c: c}).Run(src); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-errc:
		t.Fatal(err)
	case path := <-done:
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("received %d bytes of %d, first difference at %d", len(got), len(payload), firstDiff(got, payload))
		}
	case <-time.After(30 * time.Second):
		t.Fatal("timeout")
	}
}

// tcpPair gives two ends of a connection with room to buffer, as a real
// shell's has, which net.Pipe has not.
func tcpPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := ln.Accept()
		ch <- res{c, err}
	}()
	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	r := <-ch
	if r.err != nil {
		t.Fatal(r.err)
	}
	t.Cleanup(func() { client.Close(); r.c.Close() })
	return client, r.c
}

func firstDiff(a, b []byte) int {
	for i := range a {
		if i >= len(b) || a[i] != b[i] {
			return i
		}
	}
	return len(a)
}

// The terminal sees its shell's text before and after a transfer, and
// never the transfer, which the filter takes and writes into its folder.
func TestFilter(t *testing.T) {
	payload := []byte(strings.Repeat("zmodem \x18\x0d\x11 data\n", 4000))
	src := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	client, server := tcpPair(t)

	events := make(chan Event, 4)
	f := NewFilter(client, Options{Dir: out, OnEvent: func(e Event) { events <- e }})
	var term bytes.Buffer
	var wmu sync.Mutex
	read := make(chan error, 1)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				wmu.Lock()
				term.Write(buf[:n])
				wmu.Unlock()
			}
			if err != nil {
				read <- err
				return
			}
		}
	}()

	c := newConn(server, nil)
	if err := c.write([]byte("hello\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := c.writeHeader(header{typ: zrqinit}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.readHeader(10 * time.Second); err != nil { // the receiver's zrinit
		t.Fatal(err)
	}
	if err := (&Sender{c: c}).Run(src); err != nil {
		t.Fatal(err)
	}
	if err := c.write([]byte("bye\r\n")); err != nil {
		t.Fatal(err)
	}

	var ev Event
	select {
	case ev = <-events:
	case <-time.After(30 * time.Second):
		t.Fatal("no event")
	}
	if ev.Kind != EventReceived || len(ev.Paths) != 1 {
		t.Fatalf("event %+v", ev)
	}
	got, err := os.ReadFile(ev.Paths[0])
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("file %d bytes, %v", len(got), err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		wmu.Lock()
		text := term.String()
		wmu.Unlock()
		if strings.Contains(text, "hello") && strings.Contains(text, "bye") {
			if strings.Contains(text, "zmodem") {
				t.Fatalf("the transfer reached the terminal: %q", text)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("terminal text %q", text)
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.Close()
	select {
	case <-read:
	case <-time.After(5 * time.Second):
	}
}
