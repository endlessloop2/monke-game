package sound

import (
	"math"
	"testing"
)

func TestSoundsAreAudibleAndDoNotClip(t *testing.T) {
	all := Effects()
	for name, s := range all {
		peak := 0.0
		for _, v := range s {
			if math.IsNaN(v) {
				t.Fatalf("%s: NaN", name)
			}
			peak = math.Max(peak, math.Abs(v))
		}
		if peak < 0.05 || peak > 1 {
			t.Errorf("%s: pico de %.2f", name, peak)
		}
	}
	if n := len(PCM(make([]float64, 100))); n != 800 {
		t.Errorf("PCM de %d bytes", n)
	}
}
