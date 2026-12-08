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
	"path/filepath"
	"syscall"
	"time"

	"paperdesk/internal/paperdesk"
)

//go:embed web/*
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "local address to serve PaperDesk on")
	workspacePath := flag.String("workspace", ".paperdesk/workspace.json", "local workspace JSON file")
	defaultData := ""
	if dir, err := os.UserConfigDir(); err == nil {
		defaultData = filepath.Join(dir, "PaperDesk", "imports")
	}
	dataPath := flag.String("data", defaultData, "private local photo and calendar import directory")
	flag.Parse()
	if *dataPath == "" {
		log.Fatal("no user data directory available; specify -data")
	}
	store, err := paperdesk.OpenWorkspace(*workspacePath)
	if err != nil {
		log.Fatal(err)
	}

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen on %s: %v", *addr, err)
	}
	server := &http.Server{
		Handler:           paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(*dataPath)),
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
