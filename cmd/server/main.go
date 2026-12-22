// Comando server: sirve la versión web y aloja la partida.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"monke/assets"
	"monke/internal/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "dirección donde escuchar; con 0.0.0.0:8080 entra toda tu red")
	dir := flag.String("dir", "web", "carpeta con la versión web")
	path := flag.String("partida", "partida.db", "archivo donde se guarda")
	seed := flag.Int64("seed", rand.Int63n(1_000_000), "semilla, si la partida es nueva")
	flag.Parse()

	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	s, err := server.Start(*path, *seed)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/ws", s)
	mux.Handle("/music/", http.FileServerFS(assets.FS))
	mux.Handle("/sfx/", http.FileServerFS(assets.FS))
	mux.Handle("/", web(*dir))
	h := &http.Server{Handler: mux}

	for _, u := range urls(l.Addr().(*net.TCPAddr)) {
		log.Print("Abre ", u)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go console(s)
	go func() {
		<-ctx.Done()
		h.Close()
	}()
	if err := h.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		log.Print(err)
	}
	if err := s.Close(); err != nil {
		log.Fatal("al guardar: ", err)
	}
	log.Print("Partida guardada en ", *path)
}

// console atiende las órdenes que se escriben en esta terminal.
func console(s *server.Server) {
	log.Print("Escribe «ayuda» para ver las órdenes")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		if out := s.Command(in.Text()); out != "" {
			fmt.Println(out)
		}
	}
}

// web sirve los archivos; el juego va comprimido, que por wifi se nota.
func web(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache") // que recargar traiga siempre la última compilación
		if r.URL.Path == "/monke.wasm" && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Set("Content-Encoding", "gzip")
			http.ServeFile(w, r, filepath.Join(dir, "monke.wasm.gz"))
			return
		}
		files.ServeHTTP(w, r)
	})
}

// urls son las direcciones para entrar, incluidas las de la red local si procede.
func urls(a *net.TCPAddr) (out []string) {
	if !a.IP.IsUnspecified() {
		return []string{"http://" + a.String()}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, x := range addrs {
		if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil {
			out = append(out, "http://"+(&net.TCPAddr{IP: n.IP, Port: a.Port}).String())
		}
	}
	return out
}
