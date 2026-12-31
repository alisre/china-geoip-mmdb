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

const resolveCSV = "id,pid,deep,name,ext_path,geo,polygon\n" +
	`44,0,0,"广东省","广东省","113.2 23.1","112 22,114 22,114 24,112 24"` + "\n" +
	`4403,44,1,"深圳市","广东省 深圳市","114.0 22.5","113.9 22.5,114 22.5,114 22.6"` + "\n" +
	`440305,4403,2,"南山区","广东省 深圳市 南山区","113.9 22.5","EMPTY"` + "\n" +
	`22,0,0,"吉林省","吉林省","125.3 43.8","EMPTY"` + "\n" +
	`2202,22,1,"吉林市","吉林省 吉林市","126.5 43.8","EMPTY"` + "\n" +
	`2201,22,1,"长春市","吉林省 长春市","125.3 43.8","EMPTY"` + "\n" +
	`50,0,0,"重庆市","重庆市","106.5 29.5","EMPTY"` + "\n" +
	`5001,50,1,"重庆城区","重庆市 重庆城区","106.5 29.5","EMPTY"` + "\n" +
	`5002,50,1,"重庆郊县","重庆市 重庆郊县","108.1 30.2","EMPTY"` + "\n" +
	`500103,5001,2,"渝中区","重庆市 重庆城区 渝中区","106.5 29.5","EMPTY"` + "\n" +
	`45,0,0,"广西壮族自治区","广西壮族自治区","108.3 22.8","EMPTY"` + "\n"

func TestResolveAbbreviatedNames(t *testing.T) {
	g, err := Parse(strings.NewReader(resolveCSV))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		in      []string
		p, c, d string
	}{
		{[]string{"广东", "深圳", "南山区"}, "广东省", "深圳市", "南山区"},
		{[]string{"广东", "深圳"}, "广东省", "深圳市", ""},
		{[]string{"广东", "深圳", "未知区"}, "广东省", "深圳市", ""},
		{[]string{"吉林", "吉林市"}, "吉林省", "吉林市", ""}, // exact beats prefix
		{[]string{"广西"}, "广西壮族自治区", "", ""},
		{[]string{"重庆", "重庆", "渝中区"}, "重庆市", "重庆城区", "渝中区"},
		{[]string{"重庆", "重庆"}, "重庆市", "重庆市", ""},
		{[]string{"火星", "深圳"}, "", "", ""},
	}
	for _, tt := range tests {
		p, c, d := g.Resolve(tt.in...)
		if p != tt.p || c != tt.c || d != tt.d {
			t.Errorf("Resolve(%q) = %q/%q/%q, want %q/%q/%q", tt.in, p, c, d, tt.p, tt.c, tt.d)
		}
	}

	checks := []struct {
		p, c string
		want Consistency
	}{
		{"广东省", "深圳市", Consistent},
		{"广东省", "", Consistent},
		{"广西壮族自治区", "长春市", CityInOtherProvince},
		{"广东省", "纽约", UnknownCity},
		{"昆士兰", "", UnknownProvince},
	}
	for _, tt := range checks {
		if got := g.Check(tt.p, tt.c); got != tt.want {
			t.Errorf("Check(%q,%q) = %v, want %v", tt.p, tt.c, got, tt.want)
		}
	}

	narrow, _ := g.Locate("广东省", "深圳市", "", false)
	wide, _ := g.Locate("广东省", "深圳市", "", true)
	prov, _ := g.Lookup("广东省", "", "")
	if wide.Adcode != narrow.Adcode || wide.Level != City || wide.RadiusKm != prov.RadiusKm || narrow.RadiusKm >= prov.RadiusKm {
		t.Errorf("Locate wide=%+v narrow=%+v province=%+v", wide, narrow, prov)
	}
	if sd, ok := SubdivisionOf(narrow.Adcode); !ok || sd.ISOCode != "GD" || sd.NameEn != "Guangdong" {
		t.Errorf("SubdivisionOf(%d) = %+v, %v", narrow.Adcode, sd, ok)
	}
}
