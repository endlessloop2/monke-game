//go:build !js

package main

import (
	"flag"
	"log"
	"math/rand"
	"net"
	"net/http"

	"monke/internal/server"
)

// config lee las opciones. Sin -servidor, monta una partida propia dentro del juego.
func config() (addr, name, species string, cleanup func()) {
	host := flag.String("servidor", "", "partida de un amigo, por ejemplo 192.168.1.20:8080")
	n := flag.String("nombre", "Mono", "tu nombre")
	sp := flag.String("especie", "gibon", "gibon o gorila")
	path := flag.String("partida", "solo.db", "archivo de la partida propia")
	seed := flag.Int64("seed", rand.Int63n(1_000_000), "semilla, si la partida es nueva")
	flag.Parse()
	if *host != "" {
		return "ws://" + *host, *n, *sp, func() {}
	}
	s, err := server.Start(*path, *seed)
	if err != nil {
		log.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	go http.Serve(l, s)
	return "ws://" + l.Addr().String(), *n, *sp, func() {
		if err := s.Close(); err != nil {
			log.Print("al guardar: ", err)
		}
	}
}
