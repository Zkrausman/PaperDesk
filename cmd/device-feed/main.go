package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"paperdesk/internal/paperdesk"
	"syscall"
	"time"
)

type frames []string

func (f *frames) String() string { return fmt.Sprintf("%d frames", len(*f)) }
func (f *frames) Set(value string) error {
	if len(*f) >= 32 || value == "" {
		return errors.New("up to 32 nonempty frame paths")
	}
	*f = append(*f, value)
	return nil
}
func main() {
	if err := runFeed(os.Args[1:], os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// -check exercises exactly the same input preparation as startup without
// opening a socket, writing a file, or attempting device discovery.
func runFeed(args []string, output io.Writer) error {
	var paths frames
	flags := flag.NewFlagSet("device-feed", flag.ContinueOnError)
	// flag's default errors can echo arbitrary input, including a mistaken
	// pasted token. Print usage on help; otherwise return fixed diagnostics.
	flags.SetOutput(io.Discard)
	flags.Var(&paths, "frame", "validated local PDK1 path (repeat for a playlist)")
	addr := flags.String("addr", "127.0.0.1:8081", "explicit private IPv4 bind address:port")
	interval := flags.Int("interval", 30, "playlist interval in whole minutes (5–1440)")
	tokenFile := flags.String("token-file", "", "private file containing bearer token; required for LAN")
	check := flags.Bool("check", false, "validate configuration and frames offline, without listening")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(output)
			flags.PrintDefaults()
			return nil
		}
		return errors.New("invalid command options; run device-feed -help for supported flags")
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments; use -help and keep secrets in -token-file")
	}
	if len(paths) == 0 {
		paths = append(paths, ".paperdesk/device/current.pdk")
	}
	ip, err := paperdesk.ParseDeviceAddress(*addr)
	if err != nil {
		return err
	}
	if _, err = paperdesk.SelectFeedFrame(paths, *interval, 0); err != nil {
		return err
	}
	token := ""
	tokenFlag := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "token-file" {
			tokenFlag = true
		}
	})
	if tokenFlag {
		if *tokenFile == "" {
			return errors.New("-token-file requires a private token file path")
		}
		token, err = paperdesk.ReadDeviceTokenFile(*tokenFile)
		if err != nil {
			return err
		}
	}
	if !ip.IsLoopback() && token == "" {
		return errors.New("LAN feed requires -token-file; create a private token file and use the same token in the E1002 configuration")
	}
	for i, p := range paths {
		if _, err = paperdesk.LoadFrame(p); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("frame %d not found; use pack-frame -in with an exact PNG and -out for the selected PDK1 file", i+1)
			}
			return fmt.Errorf("frame %d invalid or unavailable: %w; check the selected local PDK1 or re-pack the PNG", i+1, err)
		}
	}
	if *check {
		fmt.Fprintf(output, "Offline input check passed (%d validated PDK1 frames). No device or listener was checked; no listener was started.\n", len(paths))
		if ip.IsLoopback() {
			fmt.Fprintln(output, "Address mode: loopback only. A physical E1002 needs an explicit private LAN IPv4 address and -token-file.")
		} else {
			fmt.Fprintln(output, "Address mode: private LAN; token file format accepted. Actual address ownership, port availability, Wi-Fi, matching device token and connectivity remain unverified.")
		}
		return nil
	}
	epoch := time.Now()
	handler, err := paperdesk.NewDeviceFeed(paths, *interval, token, func() time.Duration { return time.Since(epoch) })
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return errors.New("cannot start feed; confirm -addr belongs to this computer and the port is unused (check local permissions)")
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 4096}
	log.Printf("PaperDesk read-only frame feed listening on %s (%d validated frames; no device connection implied)", ln.Addr(), len(paths))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(c)
	}()
	if err = server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.New("device feed stopped unexpectedly; restart it after checking local networking")
	}
	return nil
}
