package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ukiran03/xmof/internal/protocol"
)

func main() {
	sockPath, err := resolveSocketPath()
	if err != nil {
		log.Fatalf("resolve socket path: %v", err)
	}

	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		log.Fatalf("mkdir runtime dir: %v", err)
	}

	// Remove stale socket left behind by a previous crash
	if err := os.Remove(
		sockPath,
	); err != nil &&
		!errors.Is(err, os.ErrNotExist) {
		log.Fatalf("remove stable socket: %v", err)
	}

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		log.Fatalf("listen %s: %v", sockPath, err)
	}

	// Restrict socket access to the current user.
	if err := os.Chmod(sockPath, 0o600); err != nil {
		ln.Close()
		os.Remove(sockPath)
		log.Fatalf("chmod socket: %v", err)
	}

	// Clean up socket file on exit
	defer func() {
		ln.Close()
		if err := os.Remove(
			sockPath,
		); err != nil &&
			!errors.Is(err, os.ErrNotExist) {
			log.Printf("cleanup socket: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer stop()

	// Close the listener when a termination signal arrives so Accept()
	// unblocks.
	go func() {
		<-ctx.Done()
		log.Println("shutting down...")
		ln.Close()
	}()

	log.Printf("xmofd listening on %s", sockPath)

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return // Expected error from closing listening on shutdown
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("accept error: %v", err)
			continue
		}
		go handleConn(conn)
	}
}

func handleConn(conn net.Conn) {
	defer conn.Close()

	// Prevent a stalled client from holding a goroutine forever.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))

	reader := bufio.NewReaderSize(conn, protocol.MaxLineLen+1)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		resp := protocol.Response{
			ErrCode: protocol.ErrBadReq,
			Message: "read failed",
		}
		_, _ = io.WriteString(conn, resp.Format())
		return
	}

	// Handle EOF with no data (client connected and disconnected immediately)
	if line == "" && errors.Is(err, io.EOF) {
		return
	}

	cmd, resp := protocol.ParseCommand(line)
	if !resp.OK {
		_, _ = io.WriteString(conn, resp.Format())
		return
	}

	// Placeholder until Step 4 (singer-owner state goroutine) is wired in
	log.Printf(
		"recieved cmd: verb=%s key=%s val=%q",
		cmd.Verb,
		cmd.Key,
		cmd.Value,
	)

	_, _ = io.WriteString(conn, protocol.Response{OK: true}.Format())
}

func resolveSocketPath() (string, error) {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "xmofd", "control.sock"), nil
	}
	return filepath.Join(
		os.TempDir(),
		fmt.Sprintf("xmofd-%d", os.Getuid()),
		"control.sock",
	), nil
}
