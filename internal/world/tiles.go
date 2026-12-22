// Package world guarda el mapa de bloques y sabe generarlo.
package world

import (
	"encoding/json"
	"fmt"

	"monke/data"
)

// Tile es el tipo de bloque de una casilla. Air es la casilla vacía.
type Tile uint8

const (
	Air Tile = iota
	Grass
	Dirt
	Stone
	Trunk
	Leaves
	Vine
	Bedrock
	BananaRed
	BananaBlue
	BananaGold
	Peel
	BananaGreen
	Coconut
	NumTiles // los nuevos van justo antes, para no estropear partidas guardadas
)

// Size es el lado de un bloque en píxeles.
const Size = 16

// Info son las propiedades de un bloque, leídas de data/blocks.json.
type Info struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Color     string  `json:"color"`
	Hardness  float64 `json:"hardness"` // segundos para romperlo; negativo = irrompible
	Solid     bool    `json:"solid"`
	Climbable bool    `json:"climbable"`
	Item      bool    `json:"item"` // se recoge o se pisa, no se coloca
	Drops     string  `json:"drops"`
}

var ids = map[string]Tile{
	"grass": Grass, "dirt": Dirt, "stone": Stone, "trunk": Trunk,
	"leaves": Leaves, "vine": Vine, "bedrock": Bedrock,
	"banana_red": BananaRed, "banana_blue": BananaBlue, "banana_gold": BananaGold, "peel": Peel,
	"banana_green": BananaGreen, "coconut": Coconut,
}

var infos = mustLoad(data.Blocks)

func mustLoad(raw []byte) [NumTiles]Info {
	out, err := load(raw)
	if err != nil {
		panic("data/blocks.json: " + err.Error())
	}
	return out
}

func load(raw []byte) (out [NumTiles]Info, err error) {
	var list []Info
	if err = json.Unmarshal(raw, &list); err != nil {
		return out, err
	}
	for _, in := range list {
		t, ok := ids[in.ID]
		if !ok {
			return out, fmt.Errorf("bloque desconocido %q", in.ID)
		}
		if _, ok := ids[in.Drops]; in.Drops != "" && !ok {
			return out, fmt.Errorf("%q suelta un bloque desconocido %q", in.ID, in.Drops)
		}
		out[t] = in
	}
	for id, t := range ids {
		if out[t].ID == "" {
			return out, fmt.Errorf("falta el bloque %q", id)
		}
	}
	return out, nil
}

// Info devuelve las propiedades del bloque.
func (t Tile) Info() Info { return infos[t] }

// Bananas son todas las que se comen.
var Bananas = []Tile{BananaRed, BananaBlue, BananaGreen, BananaGold}

// Banana indica si el bloque es una banana.
func (t Tile) Banana() bool { return t >= BananaRed && t <= BananaGold || t == BananaGreen }

// Fruit indica si se recoge al tocarlo.
func (t Tile) Fruit() bool { return t.Banana() || t == Coconut }

// Drop es el bloque que recibes al romper este (Air si no suelta nada).
func (t Tile) Drop() Tile { return ids[infos[t].Drops] }
