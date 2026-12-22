package assets

import (
	"bytes"
	"io"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
)

func TestAudioAssetsDecode(t *testing.T) {
	const rate = 44100
	tracks := []string{"selva1", "selva2", "cueva", "combate"}
	for _, name := range tracks {
		raw, err := FS.ReadFile("music/" + name + ".ogg")
		if err != nil {
			t.Fatalf("music/%s.ogg: %v", name, err)
		}
		s, err := vorbis.DecodeWithSampleRate(rate, bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode music/%s.ogg: %v", name, err)
		}
		if s.Length() <= 0 {
			t.Errorf("music/%s.ogg: empty stream", name)
		}
	}

	effects := []string{
		"jump", "break", "dig", "place", "pick", "eat", "slip", "swing",
		"blowgun", "hit", "crit", "kill", "ouch", "boom", "dash", "stomp",
		"roar", "coco", "peanut", "pine", "level", "down", "revive",
		"shout1", "shout2", "shout3", "shout4",
		"shout5", "shout6", "shout7", "shout8",
	}
	for _, name := range effects {
		raw, err := FS.ReadFile("sfx/" + name + ".ogg")
		if err != nil {
			t.Fatalf("sfx/%s.ogg: %v", name, err)
		}
		s, err := vorbis.DecodeWithSampleRate(rate, bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode sfx/%s.ogg: %v", name, err)
		}
		pcm, err := io.ReadAll(s)
		if err != nil {
			t.Fatalf("read sfx/%s.ogg: %v", name, err)
		}
		if len(pcm) == 0 {
			t.Errorf("sfx/%s.ogg: empty PCM", name)
		}
	}
}
