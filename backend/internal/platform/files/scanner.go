package files

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

var ErrInfected = errors.New("file is infected")

// Scanner must return nil only after a completed, clean scan.
type Scanner interface {
	Scan(context.Context, io.Reader) error
}

// ClamAV implements clamd's NUL-terminated INSTREAM protocol, without shelling out.
type ClamAV struct {
	Address string
	Timeout time.Duration
}

func (c ClamAV) connect(ctx context.Context) (net.Conn, func(), error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", c.Address)
	if err != nil {
		return nil, nil, errors.New("scanner unavailable")
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, nil, errors.New("scanner unavailable")
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	return conn, func() { stop(); _ = conn.Close() }, nil
}

func scannerResponse(conn net.Conn) (string, error) {
	response, err := bufio.NewReader(io.LimitReader(conn, 4096)).ReadString(0)
	if err != nil {
		return "", errors.New("scanner response incomplete")
	}
	return strings.TrimSuffix(response, "\x00"), nil
}

func (c ClamAV) Ping(ctx context.Context) error {
	conn, closeConn, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeConn()
	if _, err = io.WriteString(conn, "zPING\x00"); err != nil {
		return errors.New("scanner unavailable")
	}
	response, err := scannerResponse(conn)
	if err != nil || response != "PONG" {
		return errors.New("scanner unavailable")
	}
	return nil
}

func (c ClamAV) Scan(ctx context.Context, r io.Reader) error {
	conn, closeConn, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer closeConn()
	if _, err = io.WriteString(conn, "zINSTREAM\x00"); err != nil {
		return errors.New("scanner unavailable")
	}
	buffer := make([]byte, 32*1024)
	for {
		n, readErr := r.Read(buffer)
		if n > 0 {
			var header [4]byte
			binary.BigEndian.PutUint32(header[:], uint32(n))
			if _, err = conn.Write(header[:]); err != nil {
				return errors.New("scanner stream failed")
			}
			if _, err = conn.Write(buffer[:n]); err != nil {
				return errors.New("scanner stream failed")
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return errors.New("file read failed")
		}
	}
	if _, err = conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return errors.New("scanner stream failed")
	}
	response, err := scannerResponse(conn)
	if err != nil {
		return err
	}
	if response == "stream: OK" {
		return nil
	}
	if strings.HasPrefix(response, "stream: ") && strings.HasSuffix(response, " FOUND") {
		return ErrInfected
	}
	return errors.New("scanner did not report a clean file")
}
