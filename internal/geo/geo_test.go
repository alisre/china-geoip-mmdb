package geo

import (
	"math"
	"strings"
	"testing"
)

// The 2°×1° rectangle near 23°N is ≈ 2*111.2*cos(23°) × 111.2 km ≈ 22766 km²,
// i.e. an equal-area radius of ≈ 85.1 km.
const testCSV = "\ufeffid,pid,deep,name,ext_path,geo,polygon\n" +
	`44,0,0,"广东省","广东省","113.266887 23.133306","112 22,114 22,114 23,112 23"` + "\n" +
	`4403,44,1,"深圳市","广东省 深圳市","114.057939 22.543527","113.9 22.5,114 22.5,114 22.6;114.1 22.5,114.2 22.5,114.2 22.6"` + "\n" +
	`440305,4403,2,"南山区","广东省 深圳市 南山区","113.930478 22.533191","EMPTY"` + "\n" +
	`71,0,0,"台湾省","台湾省","EMPTY","EMPTY"` + "\n"

func TestLookupFallsBackToCoarserLevel(t *testing.T) {
	g, err := Parse(strings.NewReader(testCSV))
	if err != nil {
		t.Fatal(err)
	}
	if g.Len() != 3 {
		t.Fatalf("Len=%d, want 3 (EMPTY geo skipped)", g.Len())
	}
	tests := []struct {
		p, c, d string
		adcode  uint32
		level   Level
		ok      bool
	}{
		{"广东省", "深圳市", "南山区", 440305, District, true},
		{"广东省", "深圳市", "未知区", 440300, City, true},
		{"广东省", "深圳市", "", 440300, City, true},
		{"广东省", "未知市", "南山区", 440000, Province, true},
		{"广东省", "", "南山区", 440000, Province, true},
		{"台湾省", "", "", 0, None, false},
		{"", "深圳市", "", 0, None, false},
	}
	for _, tt := range tests {
		a, ok := g.Lookup(tt.p, tt.c, tt.d)
		if ok != tt.ok || a.Adcode != tt.adcode || a.Level != tt.level {
			t.Errorf("Lookup(%q,%q,%q) = %+v,%v; want adcode %d level %v ok %v", tt.p, tt.c, tt.d, a, ok, tt.adcode, tt.level, tt.ok)
		}
	}

	prov, _ := g.Lookup("广东省", "", "")
	if prov.RadiusKm != 86 {
		t.Errorf("province radius=%d, want 86 (ceil of ≈85.1)", prov.RadiusKm)
	}
	// Two 0.1°×0.1° right triangles near 22.5°N: 2 × ≈57.1 km² → r ≈ 6.03 km.
	city, _ := g.Lookup("广东省", "深圳市", "")
	if city.RadiusKm != 7 {
		t.Errorf("city radius=%d, want 7 (both rings summed)", city.RadiusKm)
	}
	if d, _ := g.Lookup("广东省", "深圳市", "南山区"); d.RadiusKm != 0 {
		t.Errorf("EMPTY polygon radius=%d, want 0", d.RadiusKm)
	}
}

func TestParseRejectsUnexpectedHeader(t *testing.T) {
	if _, err := Parse(strings.NewReader("id,name\n1,x\n")); err == nil {
		t.Fatal("expected header error")
	}
}

func TestGCJToWGS(t *testing.T) {
	// Tiananmen: GCJ-02 116.397428,39.90923 is WGS-84 ≈ 116.391185,39.907832.
	lat, lon := gcjToWGS(39.90923, 116.397428)
	if math.Abs(lat-39.907832) > 1e-4 || math.Abs(lon-116.391185) > 1e-4 {
		t.Errorf("gcjToWGS = %.6f,%.6f", lat, lon)
	}
	gLat, gLon := wgsToGCJ(lat, lon)
	if math.Abs(gLat-39.90923) > 1e-8 || math.Abs(gLon-116.397428) > 1e-8 {
		t.Errorf("round trip = %.9f,%.9f", gLat, gLon)
	}
	if lat, lon := gcjToWGS(51.5, -0.12); lat != 51.5 || lon != -0.12 {
		t.Errorf("outside China must be unchanged, got %v,%v", lat, lon)
	}
}
