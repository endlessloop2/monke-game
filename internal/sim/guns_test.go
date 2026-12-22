package sim

import (
	"testing"

	"monke/internal/world"
)

func TestCocoGunFiresInBursts(t *testing.T) {
	a, p := hero("gibon", 8)
	in := Input{Attack: true, Weapon: CocoGun, AimX: int(p.X) + 200, AimY: int(p.Y) - 100}
	fired := []int{}
	last := a.nextID
	for i := 0; i < 60; i++ {
		a.round(in, p)
		if a.nextID != last {
			fired, last = append(fired, i), a.nextID
		}
	}
	if len(fired) < 5 || fired[2]-fired[0] > 15 || fired[3]-fired[2] < 30 {
		t.Errorf("disparos en los ticks %v", fired)
	}
}

func TestPeanutShotgunPelletsAndRecoil(t *testing.T) {
	a, p := hero("gibon", 8)
	cx, cy := p.Center()
	a.round(Input{Attack: true, Weapon: PeanutGun, AimX: int(cx) + 90, AimY: int(cy) - 60}, p)
	if len(a.Shots) != Weapons[PeanutGun].Pellets {
		t.Errorf("%d perdigones", len(a.Shots))
	}
	p.Cooldown = 0
	a.round(Input{Attack: true, Weapon: PeanutGun, AimX: int(cx), AimY: int(cy) + 50}, p)
	if p.VY >= 0 {
		t.Errorf("disparar al suelo no impulsa: vy %v", p.VY)
	}
}

func TestPineappleNeedsAmmoAndDigs(t *testing.T) {
	a, p := hero("gorila", 8)
	in := Input{Attack: true, Weapon: PineGun, AimX: int(p.X) + 100, AimY: 20*world.Size + 30}
	a.round(in, p)
	if len(a.Shots) != 0 {
		t.Fatal("dispara sin munición")
	}
	p.Blocks[world.Coconut] = 1
	count := func() (n int) {
		for x := 0; x < a.World.W; x++ {
			for y := 20; y < a.World.H; y++ {
				if a.World.Solid(x, y) {
					n++
				}
			}
		}
		return n
	}
	before := count()
	for i := 0; i < 80; i++ {
		a.round(in, p)
	}
	if count() > before-10 || p.Blocks[world.Coconut] != 0 {
		t.Errorf("cráter de %d bloques", before-count())
	}
}

func TestOldSaveGetsWeaponsByLevel(t *testing.T) {
	w, _ := flat()
	p := NewPlayer(w, "gibon")
	p.Level = 5
	p.Normalize()
	for i, wp := range Weapons {
		if (p.Weapons[i] > 0) != (wp.Level <= 5) {
			t.Errorf("%s: rareza %d a nivel 5", wp.Name, p.Weapons[i])
		}
	}
}
