package mcp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
)

const maxStdioFrameBytes = 64 * 1024 * 1024 // 64 MiB

type lineMsg struct {
	data []byte
	err  error
}

// ServeStdio serves MCP JSON-RPC 2.0 line-delimited messages over stdin/stdout.
// Only JSON-RPC protocol frames are written to stdout; all logging goes to the server logger.
func (s *Server) ServeStdio(ctx context.Context, stdin io.Reader, stdout io.Writer) error {
	if stdin == nil || stdout == nil {
		return errors.New("stdin and stdout must not be nil")
	}

	var writeMu sync.Mutex
	writeFrame := func(frame []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if _, err := stdout.Write(frame); err != nil {
			return err
		}
		_, err := stdout.Write([]byte("\n"))
		return err
	}

	lines := make(chan lineMsg, 4)
	go func() {
		defer close(lines)
		reader := bufio.NewReaderSize(stdin, 64*1024)
		for {
			line, err := readLineLimited(reader, maxStdioFrameBytes)
			if len(line) > 0 {
				lines <- lineMsg{data: line}
			}
			if err != nil {
				if err != io.EOF {
					lines <- lineMsg{err: err}
				}
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-lines:
			if !ok {
				return nil
			}
			if msg.err != nil {
				return msg.err
			}
			trimmed := bytes.TrimSpace(msg.data)
			if len(trimmed) == 0 {
				continue
			}
			resp, isNotif := s.HandleMessage(ctx, trimmed)
			if isNotif || len(resp) == 0 {
				continue
			}
			if err := writeFrame(resp); err != nil {
				return fmt.Errorf("write stdio response: %w", err)
			}
		}
	}
}

func readLineLimited(r *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	for {
		frag, isPrefix, err := r.ReadLine()
		if len(frag) > 0 {
			if len(buf)+len(frag) > limit {
				return nil, fmt.Errorf("mcp frame exceeds limit of %d bytes", limit)
			}
			buf = append(buf, frag...)
		}
		if err != nil {
			return buf, err
		}
		if !isPrefix {
			return buf, nil
		}
	}
}
