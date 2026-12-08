package paperdesk

import (
	"math"
	"testing"
	"time"
)

func TestSkyCatalogReferenceLocations(t *testing.T) {
	c, e := catalog()
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Stars) != 288 || len(c.Names) != 88 || len(c.Edges) < 200 {
		t.Fatal(len(c.Stars), len(c.Names), len(c.Edges))
	}
	star := func(name string) SkyStar {
		for _, s := range c.Stars {
			if s.Name == name {
				return s
			}
		}
		t.Fatalf("missing %s", name)
		return SkyStar{}
	}
	// Independent USNO Celestial Navigation Data service references
	// (calculated Hc and Zn, airless). Public representative sites, not owner.
	greenwich := time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)
	sydney := time.Date(2026, 6, 21, 11, 0, 0, 0, time.UTC)
	for _, r := range []struct {
		name              string
		at                time.Time
		lat, lon, alt, az float64
	}{
		{"Alpheratz", greenwich, 51.48, 0, 58.425421, 236.907565},
		{"Schedar", greenwich, 51.48, 0, 76.097897, 300.633707},
		{"Hamal", greenwich, 51.48, 0, 62.11034, 180.882665},
		{"Aldebaran", greenwich, 51.48, 0, 44.538442, 126.439633},
		{"Canopus", sydney, -33.87, 151.21, 6.993448, 207.991511},
		{"Acrux", sydney, -33.87, 151.21, 52.065543, 207.336938},
		{"Gacrux", sydney, -33.87, 151.21, 55.488029, 215.712535},
		{"Arcturus", sydney, -33.87, 151.21, 35.932729, 346.368143},
	} {
		got := starHorizontal(star(r.name), r.at, r.lat, r.lon)
		difference := math.Abs(math.Mod(got.Az-r.az+540, 360) - 180)
		if math.Abs(got.Alt-r.alt) > .15 || difference > .25 {
			t.Errorf("%s: got %+v want alt %.5f az %.5f", r.name, got, r.alt, r.az)
		}
	}
	for _, r := range []struct{ name, region string }{{"Sirius", "CMa"}, {"Polaris", "UMi"}, {"Alpheratz", "And"}, {"Betelgeuse", "Ori"}, {"Acrux", "Cru"}, {"Rigil Kentaurus", "Cen"}} {
		s := star(r.name)
		if got := c.constellationICRF(s.RA, s.Dec); got != r.region {
			t.Errorf("%s region %s want %s", r.name, got, r.region)
		}
	}
	if c.constellationB1875(0, 90) != "UMi" || c.constellationB1875(359.999, -90) != "Oct" {
		t.Fatal("polar region")
	}
}
func TestSkyProjectionOrientationAndHorizon(t *testing.T) {
	for _, r := range []struct{ az, alt, x, y float64 }{{0, 0, 100, 0}, {90, 0, 0, 100}, {180, 0, 100, 200}, {270, 0, 200, 100}, {45, 90, 100, 100}, {90, 45, 50, 100}} {
		x, y, ok := projectSky(Horizontal{r.az, r.alt}, 100, 100, 100)
		if !ok || math.Abs(x-r.x) > .0001 || math.Abs(y-r.y) > .0001 {
			t.Fatal(r, x, y)
		}
	}
	if _, _, ok := projectSky(Horizontal{1, -.1}, 100, 100, 100); ok {
		t.Fatal("below horizon plotted")
	}
}
