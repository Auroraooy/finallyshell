package transport

import (
	"fmt"
	"strings"
	"time"

	"go.bug.st/serial"
)

// SerialConfig is what a serial session is opened with: the port, COM3
// or /dev/ttyUSB0, and the line settings of the device on it.
type SerialConfig struct {
	Port     string
	Baud     int
	DataBits int    // 5, 6, 7 or 8
	Parity   string // "none", "odd", "even", "mark" or "space"
	StopBits int    // 1 or 2
}

// SerialConn is a serial port: the terminal reads and writes the device's
// bytes. A serial line has no window size, so Resize does nothing.
type SerialConn struct {
	port serial.Port
	name string
}

// OpenSerial opens cfg's port with cfg's line settings.
func OpenSerial(cfg SerialConfig) (*SerialConn, error) {
	port := strings.TrimSpace(cfg.Port)
	if port == "" {
		return nil, fmt.Errorf("no serial port")
	}
	mode := &serial.Mode{
		BaudRate: cfg.Baud,
		DataBits: cfg.DataBits,
		Parity:   parityOf(cfg.Parity),
		StopBits: stopBitsOf(cfg.StopBits),
	}
	if mode.BaudRate <= 0 {
		mode.BaudRate = 115200
	}
	if mode.DataBits == 0 {
		mode.DataBits = 8
	}
	p, err := serial.Open(port, mode)
	if err != nil {
		return nil, err
	}
	return &SerialConn{port: p, name: port}, nil
}

// Read reads what the device sent, waiting for it.
func (c *SerialConn) Read(p []byte) (int, error) { return c.port.Read(p) }

// Write sends data to the device.
func (c *SerialConn) Write(p []byte) (int, error) { return c.port.Write(p) }

// Resize does nothing: a serial line does not carry the window's size.
func (c *SerialConn) Resize(cols, rows int) error { return nil }

// SetDTR sets the DTR line, which some devices need to talk.
func (c *SerialConn) SetDTR(on bool) error { return c.port.SetDTR(on) }

// SetRTS sets the RTS line.
func (c *SerialConn) SetRTS(on bool) error { return c.port.SetRTS(on) }

// Break sends a break for d.
func (c *SerialConn) Break(d time.Duration) error { return c.port.Break(d) }

// Close closes the port.
func (c *SerialConn) Close() error { return c.port.Close() }

// SerialPorts lists the serial ports of this computer, as COM3 on
// Windows and /dev/ttyUSB0 on Linux, in the order the system gives them.
func SerialPorts() []string {
	ports, err := serial.GetPortsList()
	if err != nil {
		return nil
	}
	return ports
}

// parityOf reads a parity as a host keeps it.
func parityOf(s string) serial.Parity {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "odd", "o":
		return serial.OddParity
	case "even", "e":
		return serial.EvenParity
	case "mark", "m":
		return serial.MarkParity
	case "space", "s":
		return serial.SpaceParity
	}
	return serial.NoParity
}

// stopBitsOf reads a stop bits setting as a host keeps it.
func stopBitsOf(n int) serial.StopBits {
	switch n {
	case 2:
		return serial.TwoStopBits
	}
	return serial.OneStopBit
}
