// Command speech-shadowing runs the Speech Shadowing web app (spec 06.04).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/duddo/speech-shadowing/internal/server"
)

// Build information, set by the release build with
// -ldflags "-X main.version=... -X main.commit=... -X main.date=...".
// When empty, it is read from the information Go stamps into the executable.
var (
	version string
	commit  string
	date    string
)

// Flag defaults (06.04, D88).
const (
	defaultAddr    = "127.0.0.1:8080"
	defaultDataDir = "./data"
)

var usage = fmt.Sprintf(`Usage:
  speech-shadowing [serve] [--addr ADDR] [--data-dir DIR]
  speech-shadowing admin-login [--data-dir DIR]
  speech-shadowing version
  speech-shadowing help

Commands:
  serve         Run the web server (default).
  admin-login   Print a single-use sign-in link for the admin. Run it as
                the server's user, with the server's data directory.
  version       Print the version, build date and commit.
  help          Print this help.

Flags:
  --addr ADDR      Address to listen on, for serve (default %s).
  --data-dir DIR   Data directory, created by serve if missing
                   (default %s).
`, defaultAddr, defaultDataDir)

// Exit codes (06.04).
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	if (cmd == "version" || cmd == "help") && len(args) > 0 {
		fmt.Fprintf(stderr, "%s takes no arguments\n\n%s", cmd, usage)
		return exitUsage
	}
	switch cmd {
	case "serve":
		return serve(args, stderr)
	case "admin-login":
		return adminLogin(args, stdout, stderr)
	case "version":
		fmt.Fprint(stdout, versionInfo())
		return exitOK
	case "help":
		fmt.Fprint(stdout, usage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return exitUsage
	}
}

func serve(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	cfg := server.Config{Version: versionString()}
	fs.StringVar(&cfg.Addr, "addr", defaultAddr, "")
	fs.StringVar(&cfg.DataDir, "data-dir", defaultDataDir, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", fs.Arg(0), usage)
		return exitUsage
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop() // a second signal kills the process at once
	}()

	if err := server.Run(ctx, cfg, logger); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return exitError
	}
	return exitOK
}

// adminLogin prints a single-use admin sign-in link (06.04, FR-ACC-20).
// The link goes only to the terminal, never to the logs.
func adminLogin(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("admin-login", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	dataDir := fs.String("data-dir", defaultDataDir, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", fs.Arg(0), usage)
		return exitUsage
	}
	link, validity, err := server.RecoveryLink(context.Background(), *dataDir, time.Now())
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return exitError
	}
	fmt.Fprintf(stdout, "Admin sign-in link, single use, valid for %d minutes:\n", int(validity/time.Minute))
	if strings.HasPrefix(link, "/") {
		fmt.Fprintln(stdout, "(the public URL isn't set: open this path on the app's address)")
	}
	fmt.Fprintln(stdout, link)
	return exitOK
}

// buildInfo returns the version, commit and build date, preferring the values
// set at link time.
func buildInfo() (v, c, d string) {
	v, c, d = version, commit, date
	if info, ok := debug.ReadBuildInfo(); ok {
		if v == "" && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
		for _, s := range info.Settings {
			switch {
			case s.Key == "vcs.revision" && c == "":
				c = s.Value
			case s.Key == "vcs.time" && d == "":
				d = s.Value
			}
		}
	}
	return or(v, "dev"), or(c, "unknown"), or(d, "unknown")
}

func versionString() string {
	v, _, _ := buildInfo()
	return v
}

func versionInfo() string {
	v, c, d := buildInfo()
	return fmt.Sprintf("speech-shadowing %s\ncommit: %s\nbuilt:  %s\n", v, c, d)
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
