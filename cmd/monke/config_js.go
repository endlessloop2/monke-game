//go:build js

package main

import (
	"strings"
	"syscall/js"
)

// config: la partida está en el mismo sitio que la página, y el nombre y la especie los pide index.html.
func config() (addr, name, species string, cleanup func()) {
	origin := js.Global().Get("location").Get("origin").String()
	return strings.Replace(origin, "http", "ws", 1), js.Global().Get("monkeName").String(), js.Global().Get("monkeSpecies").String(), func() {}
}
