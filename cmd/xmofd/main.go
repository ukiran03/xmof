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
	"time"

	"github.com/ukiran03/xmof/internal/config"
	"github.com/ukiran03/xmof/internal/monitor"
	"github.com/ukiran03/xmof/internal/protocol"
	"github.com/ukiran03/xmof/internal/sink"
	"github.com/ukiran03/xmof/internal/state"
	"github.com/ukiran03/xmof/internal/theme"
	"golang.org/x/sys/unix"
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

	thm, err := theme.Load(cfg.ThemeFile)
	if err != nil {
		log.Fatalf("load theme: %v", err)
	}
	log.Printf("loaded %d theme colors from %s", len(thm), cfg.ThemeFile)

	sockPath := cfg.SocketPath
	if sockPath == "" {
		sockPath = config.ResolveSocketPath()
	}

	// Validate and create FIFOs before binding the socket so a failure
	// doesn't leave a stale socket behind (since log.Fatalf skips defers).
	sinks, err := sink.NewManager(cfg.Pipes)
	if err != nil {
		log.Fatalf("init sinks: %v", err)
	}

	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		log.Fatalf("mkdir runtime dir: %v", err)
	}

	// Remove stale socket left behind by a previous crash.
	if err := os.Remove(
		sockPath,
	); err != nil &&
		!errors.Is(err, os.ErrNotExist) {
		log.Fatalf("remove stale socket: %v", err)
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

	// Clean up socket file on exit.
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
		unix.SIGINT,
		unix.SIGTERM,
	)
	defer stop()

	sinks.Start(ctx)

	store := state.New(64)

	monMgr := monitor.NewManager(store.Cmds)
	go monMgr.Run(ctx, cfg)

	onReload := func() (config.Config, theme.Theme, error) {
		newCfg, err := config.Load(cfgPath)
		if err != nil {
			log.Printf("reload failed: %v", err)
			return config.Config{}, nil, err
		}
		newThm, err := theme.Load(newCfg.ThemeFile)
		if err != nil {
			log.Printf("reload theme failed: %v", err)
			return config.Config{}, nil, err
		}

		monMgr.Reload(newCfg)
		log.Printf(
			"reloaded config, theme (%s), and monitors",
			newCfg.ThemeFile,
		)
		return newCfg, newThm, nil
	}

	go store.Run(ctx, cfg, thm, sinks.Broadcast, onReload)

	// Listen for SIGHUP and trigger the same RELOAD path through the actor
	// loop.
	hupCh := make(chan os.Signal, 1)
	signal.Notify(hupCh, unix.SIGHUP)
	defer signal.Stop(hupCh)

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-hupCh:
				select {
				case store.Cmds <- protocol.Command{Verb: protocol.VerbReload}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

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
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return // Expected error from closing listener on shutdown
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

	limited := io.LimitReader(conn, protocol.MaxLineLen+1)
	reader := bufio.NewReaderSize(limited, protocol.MaxLineLen+1)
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
