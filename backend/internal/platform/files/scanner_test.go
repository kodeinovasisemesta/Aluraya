package files

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClamAVINSTREAM(t *testing.T) {
	for _, tc := range []struct {
		name, response      string
		infected, wantError bool
	}{
		{"clean", "stream: OK\x00", false, false},
		{"infected", "stream: Eicar-Test-Signature FOUND\x00", true, true},
		{"incomplete", "stream: OK", false, true},
		{"unknown", "stream: engine error\x00", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			received := make(chan []byte, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					received <- nil
					return
				}
				defer conn.Close()
				reader := bufio.NewReader(conn)
				command, _ := reader.ReadString(0)
				if command != "zINSTREAM\x00" {
					received <- nil
					return
				}
				var contents bytes.Buffer
				for {
					var length uint32
					if binary.Read(reader, binary.BigEndian, &length) != nil {
						received <- nil
						return
					}
					if length == 0 {
						break
					}
					if length > 32*1024 {
						received <- nil
						return
					}
					if _, err := io.CopyN(&contents, reader, int64(length)); err != nil {
						received <- nil
						return
					}
				}
				received <- contents.Bytes()
				_, _ = io.WriteString(conn, tc.response)
			}()
			payload := strings.Repeat("synthetic-data-", 5000)
			err = (ClamAV{Address: listener.Addr().String(), Timeout: time.Second}).Scan(context.Background(), strings.NewReader(payload))
			if (err != nil) != tc.wantError || errors.Is(err, ErrInfected) != tc.infected {
				t.Fatalf("unexpected scanner result: %v", err)
			}
			if got := <-received; string(got) != payload {
				t.Fatal("INSTREAM payload/framing mismatch")
			}
		})
	}
}

func TestClamAVUnavailableFailsClosed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (ClamAV{Address: "127.0.0.1:1", Timeout: time.Second}).Scan(ctx, strings.NewReader("data")); err == nil {
		t.Fatal("unavailable scanner accepted a file")
	}
}

func TestRealClamAV(t *testing.T) {
	addr := os.Getenv("TEST_CLAMAV_ADDR")
	if addr == "" {
		t.Skip("TEST_CLAMAV_ADDR not configured")
	}
	c := ClamAV{Address: addr, Timeout: 20 * time.Second}
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.Scan(context.Background(), strings.NewReader("Aluraya synthetic clean file.")); err != nil {
		t.Fatal(err)
	}
	eicar := "X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*"
	if err := c.Scan(context.Background(), strings.NewReader(eicar)); !errors.Is(err, ErrInfected) {
		t.Fatalf("EICAR must be detected, got %v", err)
	}
}
