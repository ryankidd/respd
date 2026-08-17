package main

import (
	"flag"
	"log"

	"github.com/ryankidd/respd/server"
)

func main() {
	addr := flag.String("addr", ":6380", "address to listen on")
	flag.Parse()

	logger := log.New(log.Writer(), "respd ", log.LstdFlags)

	srv, err := server.New(*addr, logger)
	if err != nil {
		logger.Fatalf("listen: %v", err)
	}

	logger.Printf("listening on %s", srv.Addr())
	if err := srv.Serve(); err != nil {
		logger.Fatalf("serve: %v", err)
	}
}
