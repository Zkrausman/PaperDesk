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
	"strings"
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
	var paths frames
	flag.Var(&paths, "frame", "validated PDK1 path (repeat for a playlist)")
	addr := flag.String("addr", "127.0.0.1:8081", "explicit private IPv4 bind address:port")
	interval := flag.Int("interval", 30, "playlist interval in whole minutes (5–1440)")
	tokenFile := flag.String("token-file", "", "private file containing bearer token; required for LAN")
	flag.Parse()
	if len(paths) == 0 {
		paths = append(paths, ".paperdesk/device/current.pdk")
	}
	ip, e := paperdesk.ParseDeviceAddress(*addr)
	if e != nil {
		log.Fatal(e)
	}
	token := ""
	if *tokenFile != "" {
		f, e := os.Open(*tokenFile)
		if e != nil {
			log.Fatal("cannot open token file")
		}
		raw, e := io.ReadAll(io.LimitReader(f, 131))
		_ = f.Close()
		if e != nil || len(raw) > 130 {
			log.Fatal("cannot read bounded token")
		}
		token = strings.TrimSpace(string(raw))
		if e = paperdesk.ValidateDeviceToken(token); e != nil {
			log.Fatal(e)
		}
	}
	if !ip.IsLoopback() && token == "" {
		log.Fatal("LAN feed requires a bearer token file")
	}
	for _, p := range paths {
		if _, e = paperdesk.LoadFrame(p); e != nil {
			log.Fatal("one or more frames are invalid or unavailable")
		}
	}
	epoch := time.Now()
	handler, e := paperdesk.NewDeviceFeed(paths, *interval, token, func() time.Duration { return time.Since(epoch) })
	if e != nil {
		log.Fatal(e)
	}
	ln, e := net.Listen("tcp", *addr)
	if e != nil {
		log.Fatal(e)
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 4096}
	log.Printf("PaperDesk read-only frame feed available on %s (%d frames)", ln.Addr(), len(paths))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(c)
	}()
	if e = server.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
}
