package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"paperdesk/internal/paperdesk"
)

//go:embed web/*
var webFiles embed.FS

// Keep first-run diagnostics actionable without echoing paths, raw JSON
// parser text, profile fields or credentials.
func openLocalSetup(workspacePath, dataPath string) (*paperdesk.WorkspaceStore, *paperdesk.LocalContent, error) {
	if workspacePath == "" {
		return nil, nil, errors.New("no user workspace directory available; specify -workspace with a private local JSON path")
	}
	if dataPath == "" {
		return nil, nil, errors.New("no user data directory available; specify -data with a private local directory")
	}
	store, err := paperdesk.OpenWorkspace(workspacePath)
	if err != nil {
		return nil, nil, errors.New("workspace is invalid or unreadable; check -workspace, local permissions and the saved JSON version; back it up before correction")
	}
	content := paperdesk.NewLocalContent(dataPath)
	if _, err := content.Office.Profile(); err != nil {
		return nil, nil, errors.New("private office profile is invalid or unreadable; check -data and back up office-location.json before correcting it")
	}
	return store, content, nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "local address to serve PaperDesk on")
	defaults, _ := paperdesk.DefaultHostPaths()
	workspacePath := flag.String("workspace", defaults.Workspace, "local workspace JSON file")
	dataPath := flag.String("data", defaults.Data, "private local imports and office profile directory")
	calendarFile := flag.String("calendar-ics", "", "explicit local .ics subscription file (Linux/Windows)")
	calendarZone := flag.String("calendar-zone", "", "explicit IANA timezone for local ICS subscription")
	calendarRefresh := flag.Duration("calendar-refresh", paperdesk.DefaultCalendarRefresh, "local ICS check interval (1m–1h)")
	flag.Parse()
	store, content, err := openLocalSetup(*workspacePath, *dataPath)
	if err != nil {
		log.Fatal(err)
	}
	refreshSpecified := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "calendar-refresh" {
			refreshSpecified = true
		}
	})
	if *calendarFile == "" && (*calendarZone != "" || refreshSpecified) {
		log.Fatal("calendar-zone and calendar-refresh require -calendar-ics")
	}
	ctx, cancelSubscription := context.WithCancel(context.Background())
	defer cancelSubscription()
	if *calendarFile != "" {
		if err := content.Calendar.ConfigureSubscription(*calendarFile, *calendarZone, *calendarRefresh, time.Now()); err != nil {
			log.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); content.Calendar.RunSubscription(ctx) }()
		defer func() { cancelSubscription(); <-done; _ = content.Calendar.CloseSubscription() }()
		// Never log local source paths, contents, or parser values.
		log.Printf("Local ICS subscription enabled; refresh interval %s", *calendarRefresh)
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen on %s: %v", *addr, err)
	}
	if tcp, ok := listener.Addr().(*net.TCPAddr); !ok || !tcp.IP.IsLoopback() {
		_ = listener.Close()
		log.Fatal("editor must listen on loopback; use the separate local device feed for LAN access")
	}
	officeCtx, cancelOffice := context.WithCancel(context.Background())
	officeDone := make(chan struct{})
	skyDone := make(chan struct{})
	go func() { defer close(skyDone); content.Sky.Run(officeCtx, content.Office) }()
	go func() { defer close(officeDone); content.Office.Run(officeCtx) }()
	defer func() { cancelOffice(); <-officeDone; <-skyDone }()
	server := &http.Server{
		Handler:           paperdesk.WithModernStudio(paperdesk.NewContentHandler(webFiles, store, content), modernAssetFS()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("PaperDesk is ready at http://%s", listener.Addr())

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("shutdown: %v", err)
		}
	}()
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}
