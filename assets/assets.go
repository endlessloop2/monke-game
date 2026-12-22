// Package assets lleva la música. Autores y licencias, en CREDITS.md.
// La versión web no la incluye: la descarga del servidor mientras ya se juega.
package assets

import "embed"

//go:embed music/*.ogg
var FS embed.FS
