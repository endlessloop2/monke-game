//go:build !js

package client

import "monke/assets"

func readTrack(name string) ([]byte, error)  { return assets.FS.ReadFile("music/" + name + ".ogg") }
func readEffect(name string) ([]byte, error) { return assets.FS.ReadFile("sfx/" + name + ".ogg") }

// En la versión nativa el silencio no se recuerda entre partidas.
func loadMute(string) bool  { return false }
func saveMute(string, bool) {}
