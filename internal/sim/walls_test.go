package sim

import (
	"testing"

	"monke/internal/world"
)

// Nada de lo que hace un mono debe herir a un enemigo al otro lado de una pared.
func TestNothingHurtsThroughWalls(t *testing.T) {
	try := func(species string, in Input, wall world.Tile) (hurt bool) {
		a, p := hero(species, 13)
		p.Blocks[world.Coconut] = 9
		for i := range p.Weapons {
			p.Weapons[i] = 1
		}
		if wall != world.Air {
			for y := 0; y < 20; y++ {
				a.World.Set(22, y, wall)
			}
		}
		e := a.Spawn(Boar, 23*world.Size+1, 20*world.Size-14)
		e.Stun = 99 // quieto
		ex, ey := e.center()
		in.AimX, in.AimY = int(ex), int(ey)
		for i := 0; i < 50; i++ {
			a.round(in, p)
		}
		return e.HP < e.MaxHP
	}
	cases := map[string]struct {
		species string
		in      Input
	}{
		"lanzamiento": {"gibon", Input{Skill: 1}},
		"dardos":      {"gibon", Input{Skill: 2}},
		"pisotón":     {"gorila", Input{Skill: 1}},
	}
	for i, wp := range Weapons {
		cases[wp.Name] = struct {
			species string
			in      Input
		}{"gibon", Input{Attack: true, Weapon: i, Right: i == Stick}}
	}
	for name, c := range cases {
		if !try(c.species, c.in, world.Air) {
			t.Errorf("%s: no acierta ni sin pared", name)
		}
		if try(c.species, c.in, world.Bedrock) {
			t.Errorf("%s: atraviesa la pared", name)
		}
	}
}
