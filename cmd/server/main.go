package main

import (
	"log"
	"net/http"

	"train-station/internal/httpserver"
)

func main() {
	const addr = ":8080"

	log.Printf("server listening on %s", addr)
	if err := http.ListenAndServe(addr, httpserver.New()); err != nil {
		log.Fatal(err)
	}
}
