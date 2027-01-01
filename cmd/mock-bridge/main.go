// Command mock-bridge serves a fake WhatsApp bridge with demo chats, so WaTUI
// can be tried and developed without a WhatsApp account.
//
//	go run ./cmd/mock-bridge                 # http://127.0.0.1:8080
//	go run ./cmd/watui                       # in another terminal
//go:build ignore
// +build ignore

package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sanjeevik89/watui/internal/mockbridge"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	chatter := flag.Duration("chatter", 20*time.Second, "interval between random incoming messages (0 disables)")
	autoReply := flag.Bool("auto-reply", true, "answer messages you send in direct chats")
	empty := flag.Bool("empty", false, "start with no chats")
	flag.Parse()

	srv := mockbridge.New(mockbridge.Options{AutoReply: *autoReply, Empty: *empty})

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("mock-bridge: %v", err)
	}
	url := "http://" + ln.Addr().String()
	fmt.Printf("WaTUI mock bridge on %s\n", url)
	fmt.Printf("  media downloads: %s\n", srv.MediaDir())
	if url != "http://127.0.0.1:8080" {
		fmt.Printf("  run WaTUI with:  WATUI_BRIDGE_URL=%s watui\n", url)
	} else {
		fmt.Println("  run WaTUI in another terminal: go run ./cmd/watui")
	}

	stop := make(chan struct{})
	if *chatter > 0 {
		go srv.Chatter(*chatter, stop)
	}

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		close(stop)
		_ = ln.Close()
	}()

	err = http.Serve(ln, srv.Handler())
	_ = os.RemoveAll(srv.MediaDir()) // a temp dir holding only files the mock wrote
	if err != nil && !errors.Is(err, net.ErrClosed) {
		log.Fatalf("mock-bridge: %v", err)
	}
}
