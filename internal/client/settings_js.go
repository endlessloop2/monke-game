//go:build js

package client

import (
	"fmt"
	"io"
	"net/http"
	"syscall/js"
)

// readTrack descarga una pista del servidor.
func readTrack(name string) ([]byte, error) {
	r, err := http.Get(js.Global().Get("location").Get("origin").String() + "/music/" + name + ".ogg")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", name, r.Status)
	}
	return io.ReadAll(r.Body)
}

// Los botones de silencio se recuerdan en el navegador (salvo en modo privado).
func loadMute(what string) (off bool) {
	defer func() { recover() }()
	return js.Global().Get("localStorage").Call("getItem", "mute-"+what).String() == "1"
}

func saveMute(what string, off bool) {
	defer func() { recover() }()
	v := "0"
	if off {
		v = "1"
	}
	js.Global().Get("localStorage").Call("setItem", "mute-"+what, v)
}
