// Package data contiene los valores del juego que se cambian sin programar.
// Edita los .json, vuelve a compilar y listo.
package data

import _ "embed"

//go:embed blocks.json
var Blocks []byte

//go:embed monkey.json
var Monkey []byte

//go:embed species.json
var Species []byte

//go:embed weapons.json
var Weapons []byte

//go:embed enemies.json
var Enemies []byte

//go:embed skills.json
var Skills []byte

//go:embed fauna.json
var Fauna []byte

//go:embed traits.json
var Traits []byte

//go:embed difficulty.json
var Difficulty []byte
