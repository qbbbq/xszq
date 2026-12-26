package main

import (
	"flag"
	"log"

	"football/internal/catalogio"
)

func main() {
	path := flag.String("db", "", "existing local SQLite file")
	confirm := flag.Bool("confirm-offline", false, "confirm exclusive offline conversion to item schema v2")
	flag.Parse()
	if !*confirm || *path == "" || flag.NArg() != 0 {
		log.Fatal("requires -db PATH -confirm-offline")
	}
	if err := catalogio.ConvertItems(*path); err != nil {
		log.Fatal(err)
	}
	log.Print("item schema v2 ready")
}
