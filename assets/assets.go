// Package assets lleva la música y los efectos de sonido. Autores y licencias, en CREDITS.md.
// La versión web no los incluye: los descarga del servidor mientras ya se juega.
package assets

import "embed"

//go:embed music/*.ogg sfx/*.ogg
var FS embed.FS
