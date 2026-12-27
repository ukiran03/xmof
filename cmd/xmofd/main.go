package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ukiran03/xmof/internal/config"
	"github.com/ukiran03/xmof/internal/protocol"
	"github.com/ukiran03/xmof/internal/sink"
	"github.com/ukiran03/xmof/internal/state"
)

func main() {
	cfgPath, err := config.ResolveConfigPath()
	if err != nil {
		log.Fatalf("resolve config path: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	sockPath := config.ResolveSocketPath()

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

	sinks, err := sink.NewManager(cfg.Pipes)
	if err != nil {
		log.Fatalf("init sinks: %v", err)
	}
	sinks.Start(ctx)

	store := state.New(64)
	go store.Run(ctx, cfg, sinks.Broadcast)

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
		go handleConn(ctx, conn, store.Cmds)
	}
}

func handleConn(
	ctx context.Context,
	conn net.Conn,
	cmds chan<- protocol.Command,
) {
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

	// Buffered size 1 so the owner goroutine never blocks if this client
	// vanishes.
	reply := make(chan protocol.Response, 1)
	cmd.Reply = reply

	// Enqueue command without hanging during daemon shutdown.
	select {
	case cmds <- cmd:
	case <-ctx.Done():
		return
	}

	select {
	case res := <-reply:
		_, _ = io.WriteString(conn, res.Format())
	case <-ctx.Done():
	}
}
