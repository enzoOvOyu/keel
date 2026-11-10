// Package ingestion 负责扫描、确定性解析和证据定位，不写正式工程事实。
package ingestion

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

var ErrInfected = errors.New("FILE_QUARANTINED")

type FileScanner interface {
	Scan(context.Context, io.Reader) error
}
type ClamAV struct{ Address string }

// INSTREAM 使用长度前缀，不发送文件路径；只有明确 OK 才能进入解析。
func (c ClamAV) Scan(ctx context.Context, r io.Reader) error {
	conn, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", c.Address)
	if e != nil {
		return errors.New("SCANNER_UNAVAILABLE")
	}
	defer conn.Close()
	deadline := time.Now().Add(90 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if _, e = io.WriteString(conn, "zINSTREAM\x00"); e != nil {
		return e
	}
	buf := make([]byte, 32768)
	var size [4]byte
	for {
		n, err := r.Read(buf)
		if n > 0 {
			binary.BigEndian.PutUint32(size[:], uint32(n))
			if _, e = conn.Write(size[:]); e != nil {
				return e
			}
			if _, e = conn.Write(buf[:n]); e != nil {
				return e
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if _, e = conn.Write([]byte{0, 0, 0, 0}); e != nil {
		return e
	}
	result, e := bufio.NewReader(io.LimitReader(conn, 4096)).ReadString(0)
	if e != nil {
		return e
	}
	if strings.Contains(result, " FOUND") {
		return ErrInfected
	}
	if strings.TrimRight(result, "\x00\r\n") != "stream: OK" {
		return errors.New("SCAN_FAILED")
	}
	return nil
}
