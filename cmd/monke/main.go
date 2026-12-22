// Comando monke: el juego, tanto nativo como en el navegador (WebAssembly).
package main

import (
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"monke/internal/client"
	"monke/internal/netplay"
)

func main() {
	server, name, species, cleanup := config()
	defer cleanup()
	ebiten.SetWindowTitle("Monke")
	ebiten.SetWindowSize(960, 540)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetRunnableOnUnfocused(true) // con dos ventanas, la otra sigue viva
	if err := ebiten.RunGame(client.New(netplay.Dial(server, name, species))); err != nil {
		log.Print(err)
	}
}
