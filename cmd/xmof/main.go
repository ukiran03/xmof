package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/ukiran03/xmof/internal/config"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	line, isMultiLine, err := buildRequest(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		usage()
		os.Exit(2)
	}

	sockPath := config.ResolveSocketPath()
	conn, err := net.DialTimeout("unix", sockPath, 2*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xmof: connect %s: %v\n", sockPath, err)
		os.Exit(1)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	if _, err := fmt.Fprint(conn, line); err != nil {
		fmt.Fprintf(os.Stderr, "xmof: write: %v\n", err)
		os.Exit(1)
	}

	reader := bufio.NewReader(conn)
	first, err := reader.ReadString('\n')
	if err != nil {
		fmt.Fprintf(os.Stderr, "xmof: read: %v\n", err)
		os.Exit(1)
	}

	firstTrimmed := strings.TrimRight(first, "\r\n")
	if strings.HasPrefix(firstTrimmed, "ERR ") {
		fmt.Fprintln(os.Stderr, firstTrimmed)
		os.Exit(1)
	}

	fmt.Print(first)

	// GETALL streams "<key> <value>\n" lines terminated by "END\n".
	if isMultiLine && firstTrimmed == "OK" {
		for {
			l, err := reader.ReadString('\n')
			if err != nil {
				fmt.Fprintf(os.Stderr, "xmof: read stream: %v\n", err)
				os.Exit(1)
			}
			fmt.Print(l)
			if strings.TrimRight(l, "\r\n") == "END" {
				break
			}
		}
	}
}

func buildRequest(args []string) (line string, multiLine bool, err error) {
	sub := strings.ToLower(args[0])
	switch sub {
	case "set":
		if len(args) < 3 {
			return "", false, fmt.Errorf("xmof: set requires <key> <value>")
		}
		// Join remaining args so `xmof set vol VOL 65%` works without quoting.
		val := strings.Join(args[2:], " ")
		return fmt.Sprintf("SET %s %s\n", args[1], val), false, nil

	case "unset":
		if len(args) != 2 {
			return "", false, fmt.Errorf("xmof: unset requires <key>")
		}
		return fmt.Sprintf("UNSET %s\n", args[1]), false, nil

	case "get":
		if len(args) == 1 {
			return "GETALL\n", true, nil
		}
		if len(args) != 2 {
			return "", false, fmt.Errorf("xmof: get accepts at most one <key>")
		}
		return fmt.Sprintf("GET %s\n", args[1]), false, nil

	case "getall":
		if len(args) != 1 {
			return "", false, fmt.Errorf("xmof: getall takes no arguments")
		}
		return "GETALL\n", true, nil

	case "ping":
		return "PING\n", false, nil

	case "reload":
		return "RELOAD\n", false, nil

	default:
		return "", false, fmt.Errorf("xmof: unknown subcommand %q", sub)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage:")
	fmt.Fprintln(os.Stderr, "  xmof set <key> <value...>")
	fmt.Fprintln(os.Stderr, "  xmof unset <key>")
	fmt.Fprintln(os.Stderr, "  xmof get [key]")
	fmt.Fprintln(os.Stderr, "  xmof ping")
	fmt.Fprintln(os.Stderr, "  xmof reload")
}
