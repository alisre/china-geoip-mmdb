// Package geo maps province/city/district names to an administrative division
// code (adcode), WGS-84 centre coordinates and an accuracy radius, using the
// AreaCity ok_geo.csv dataset
// (https://github.com/xiangyuecn/AreaCity-JsSpider-StatsGov, MIT).
package geo

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/bodgit/sevenzip"
)

// Level is the administrative level an Area was matched at.
type Level int

const (
	None Level = iota
	Province
	City
	District
)

// Levels lists every Level from least to most specific.
var Levels = [...]Level{None, Province, City, District}

func (l Level) String() string {
	return [...]string{"none", "province", "city", "district"}[l]
}

// Area is one administrative division.
type Area struct {
	Adcode uint32
	Level  Level
	// Lat/Lon is the division's centre in WGS-84.
	Lat, Lon float64
	// RadiusKm is the radius of a circle with the division's area (0 when the
	// boundary is unknown).
	RadiusKm uint16
}

// Gazetteer indexes areas by their space-joined name path
// ("广东省 深圳市 南山区").
type Gazetteer struct {
	byPath map[string]Area
	// cityProvinces maps a city-level name to the provinces that have it.
	cityProvinces map[string][]string
	// children maps a path ("" for the root) to its direct children's names.
	children map[string][]string
}

// Len returns the number of indexed areas.
func (g *Gazetteer) Len() int { return len(g.byPath) }

// Lookup returns the most specific area matching the names: district, then
// city, then province. A district is only tried together with its city.
func (g *Gazetteer) Lookup(province, city, district string) (Area, bool) {
	if province == "" {
		return Area{}, false
	}
	if city != "" {
		if district != "" {
			if a, ok := g.byPath[province+" "+city+" "+district]; ok {
				return a, true
			}
		}
		if a, ok := g.byPath[province+" "+city]; ok {
			return a, true
		}
	}
	a, ok := g.byPath[province]
	return a, ok
}

// Locate is Lookup, except that for a wide range (one an ISP is unlikely to
// use in a single place) a city/district radius is widened to the province's.
func (g *Gazetteer) Locate(province, city, district string, wide bool) (Area, bool) {
	a, ok := g.Lookup(province, city, district)
	if ok && wide && a.Level > Province {
		if p, ok := g.byPath[province]; ok && p.RadiusKm > a.RadiusKm {
			a.RadiusKm = p.RadiusKm
		}
	}
	return a, ok
}

// Resolve maps possibly abbreviated names, most general first, as used by
// QQWry ("广东", "深圳", "南山区"; municipalities repeat the province:
// "重庆", "重庆", "渝中区") to full gazetteer names. It stops at the first
// name that does not resolve unambiguously and returns what it resolved.
// Municipality districts get the province as city and the real
// intermediate level as needed ("重庆市", "重庆城区", "渝中区"), which is
// the naming the upstream source uses.
func (g *Gazetteer) Resolve(names ...string) (province, city, district string) {
	if len(names) == 0 {
		return
	}
	if province = g.child("", names[0]); province == "" {
		return
	}
	if len(names) == 1 {
		return
	}
	municipality := names[1] == names[0] || g.child("", names[1]) == province
	if municipality {
		city = province
	} else if city = g.child(province, names[1]); city == "" {
		return
	}
	if len(names) == 2 {
		return
	}
	if !municipality {
		district = g.child(province+" "+city, names[2])
		return
	}
	// A municipality's districts sit under one of its city-level children.
	var found []string
	for _, c := range g.children[province] {
		if d := g.child(province+" "+c, names[2]); d != "" {
			found = append(found, c, d)
		}
	}
	if len(found) == 2 {
		city, district = found[0], found[1]
	}
	return
}

// child returns the child of parent named name, or the only child whose name
// is name plus an administrative suffix (广东 → 广东省, 内蒙古 → 内蒙古自治区).
func (g *Gazetteer) child(parent, name string) string {
	if name == "" {
		return ""
	}
	match := ""
	for _, c := range g.children[parent] {
		if c == name {
			return c
		}
		if strings.HasPrefix(c, name) {
			if match != "" {
				return ""
			}
			match = c
		}
	}
	return match
}

// Consistency classifies a province/city name pair against the gazetteer.
type Consistency int

const (
	Consistent Consistency = iota
	// UnknownProvince: the province name is not a known province.
	UnknownProvince
	// CityInOtherProvince: the city exists, but only under other provinces
	// (e.g. 广西壮族自治区|长春市).
	CityInOtherProvince
	// UnknownCity: the city name is not a known city-level division anywhere.
	UnknownCity
)

func (c Consistency) String() string {
	return [...]string{"consistent", "unknown_province", "city_in_other_province", "unknown_city"}[c]
}

// Check reports whether province and city form a known path. An empty
// province or city, and city == province (filter.city_from_province), are
// consistent.
func (g *Gazetteer) Check(province, city string) Consistency {
	if province == "" {
		return Consistent
	}
	if _, ok := g.byPath[province]; !ok {
		return UnknownProvince
	}
	if city == "" || city == province {
		return Consistent
	}
	if _, ok := g.byPath[province+" "+city]; ok {
		return Consistent
	}
	ps := g.cityProvinces[city]
	switch {
	case len(ps) == 0:
		return UnknownCity
	case slices.Contains(ps, province):
		return Consistent
	default:
		return CityInOtherProvince
	}
}

// Load reads ok_geo.csv, or the ok_geo.csv inside a .7z archive.
func Load(p string) (*Gazetteer, error) {
	if strings.EqualFold(path.Ext(p), ".7z") {
		return load7z(p)
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	g, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return g, nil
}

func load7z(p string) (*Gazetteer, error) {
	z, err := sevenzip.OpenReader(p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	defer z.Close()
	i := slices.IndexFunc(z.File, func(f *sevenzip.File) bool {
		return path.Base(strings.ReplaceAll(f.Name, `\`, "/")) == "ok_geo.csv"
	})
	if i < 0 {
		return nil, fmt.Errorf("%s: ok_geo.csv not found in archive", p)
	}
	rc, err := z.File[i].Open()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	defer rc.Close()
	g, err := Parse(rc)
	if err != nil {
		return nil, fmt.Errorf("%s/%s: %w", p, z.File[i].Name, err)
	}
	return g, nil
}

var header = []string{"id", "pid", "deep", "name", "ext_path", "geo", "polygon"}

// Parse reads ok_geo.csv: id,pid,deep,name,ext_path,geo,polygon where geo is
// "lng lat" and polygon is "lng lat,lng lat;..." (both GCJ-02, or "EMPTY").
func Parse(r io.Reader) (*Gazetteer, error) {
	cr := csv.NewReader(bufio.NewReaderSize(r, 1<<20))
	cr.ReuseRecord = true
	hdr, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	hdr[0] = strings.TrimPrefix(hdr[0], "\ufeff")
	if !slices.Equal(hdr, header) {
		return nil, fmt.Errorf("unexpected header %q, want %q", hdr, header)
	}
	g := &Gazetteer{byPath: map[string]Area{}, cityProvinces: map[string][]string{}, children: map[string][]string{}}
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		a, ok, err := parseArea(rec)
		if err != nil {
			line, _ := cr.FieldPos(0)
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if ok {
			p := strings.Clone(rec[4])
			g.byPath[p] = a
			if prov, city, ok := strings.Cut(p, " "); ok && a.Level == City && !slices.Contains(g.cityProvinces[city], prov) {
				g.cityProvinces[city] = append(g.cityProvinces[city], prov)
			}
			parent, name := "", p
			if i := strings.LastIndexByte(p, ' '); i >= 0 {
				parent, name = p[:i], p[i+1:]
			}
			g.children[parent] = append(g.children[parent], name)
		}
	}
	if len(g.byPath) == 0 {
		return nil, errors.New("no areas with coordinates")
	}
	return g, nil
}

// parseArea returns ok=false for rows without a centre coordinate and for
// levels below district.
func parseArea(rec []string) (Area, bool, error) {
	id, err := strconv.ParseUint(rec[0], 10, 32)
	if err != nil {
		return Area{}, false, fmt.Errorf("invalid id %q", rec[0])
	}
	deep, err := strconv.Atoi(rec[2])
	if err != nil {
		return Area{}, false, fmt.Errorf("invalid deep %q", rec[2])
	}
	if deep < 0 || deep > 2 || rec[5] == "EMPTY" || rec[5] == "" {
		return Area{}, false, nil
	}
	lon, lat, err := parsePoint(rec[5])
	if err != nil {
		return Area{}, false, fmt.Errorf("invalid geo %q: %w", rec[5], err)
	}
	radius, err := equalAreaRadiusKm(rec[6])
	if err != nil {
		return Area{}, false, fmt.Errorf("invalid polygon for %s: %w", rec[4], err)
	}
	lat, lon = gcjToWGS(lat, lon)
	return Area{
		Adcode:   adcode(uint32(id)),
		Level:    Level(deep + 1),
		Lat:      round4(lat),
		Lon:      round4(lon),
		RadiusKm: radius,
	}, true, nil
}

// adcode pads AreaCity ids (11, 4403, 440305) to the 6-digit form.
func adcode(id uint32) uint32 {
	for id > 0 && id < 100000 {
		id *= 100
	}
	return id
}

func parsePoint(s string) (lon, lat float64, err error) {
	x, y, ok := strings.Cut(strings.TrimSpace(s), " ")
	if !ok {
		return 0, 0, errors.New(`expected "lng lat"`)
	}
	if lon, err = strconv.ParseFloat(x, 64); err != nil {
		return 0, 0, err
	}
	if lat, err = strconv.ParseFloat(y, 64); err != nil {
		return 0, 0, err
	}
	return lon, lat, nil
}

const earthRadiusKm = 6371.0088

// equalAreaRadiusKm returns sqrt(area/π) for a "lng lat,...;lng lat,..."
// multipolygon, rounded up to whole kilometres. Each ring is projected
// equirectangularly around its own mean latitude, which is accurate enough for
// a radius.
func equalAreaRadiusKm(poly string) (uint16, error) {
	if poly == "" || poly == "EMPTY" {
		return 0, nil
	}
	const deg = math.Pi / 180 * earthRadiusKm
	var area float64
	var xs, ys []float64
	for ring := range strings.SplitSeq(poly, ";") {
		xs, ys = xs[:0], ys[:0]
		var latSum float64
		for p := range strings.SplitSeq(ring, ",") {
			lon, lat, err := parsePoint(p)
			if err != nil {
				return 0, err
			}
			xs, ys = append(xs, lon), append(ys, lat)
			latSum += lat
		}
		if len(xs) < 3 {
			continue
		}
		var s float64
		for i := range xs {
			j := (i + 1) % len(xs)
			s += xs[i]*ys[j] - xs[j]*ys[i]
		}
		k := math.Cos(latSum / float64(len(xs)) * math.Pi / 180)
		area += math.Abs(s) / 2 * deg * deg * k
	}
	r := math.Ceil(math.Sqrt(area / math.Pi))
	return uint16(min(max(r, 1), math.MaxUint16)), nil
}

func round4(f float64) float64 { return math.Round(f*1e4) / 1e4 }

// GCJ-02 is WGS-84 with a deliberate, smooth offset of a few hundred metres
// inside China. wgsToGCJ is the published forward transform; gcjToWGS inverts
// it iteratively.
const (
	krasovskyA  = 6378245.0
	krasovskyEE = 0.00669342162296594323
)

func outOfChina(lat, lon float64) bool {
	return lon < 72.004 || lon > 137.8347 || lat < 0.8293 || lat > 55.8271
}

func wgsToGCJ(lat, lon float64) (float64, float64) {
	if outOfChina(lat, lon) {
		return lat, lon
	}
	x, y := lon-105, lat-35
	dLat := -100 + 2*x + 3*y + 0.2*y*y + 0.1*x*y + 0.2*math.Sqrt(math.Abs(x)) +
		(20*math.Sin(6*x*math.Pi)+20*math.Sin(2*x*math.Pi))*2/3 +
		(20*math.Sin(y*math.Pi)+40*math.Sin(y/3*math.Pi))*2/3 +
		(160*math.Sin(y/12*math.Pi)+320*math.Sin(y*math.Pi/30))*2/3
	dLon := 300 + x + 2*y + 0.1*x*x + 0.1*x*y + 0.1*math.Sqrt(math.Abs(x)) +
		(20*math.Sin(6*x*math.Pi)+20*math.Sin(2*x*math.Pi))*2/3 +
		(20*math.Sin(x*math.Pi)+40*math.Sin(x/3*math.Pi))*2/3 +
		(150*math.Sin(x/12*math.Pi)+300*math.Sin(x/30*math.Pi))*2/3
	rad := lat / 180 * math.Pi
	magic := 1 - krasovskyEE*math.Sin(rad)*math.Sin(rad)
	sq := math.Sqrt(magic)
	dLat = dLat * 180 / ((krasovskyA * (1 - krasovskyEE)) / (magic * sq) * math.Pi)
	dLon = dLon * 180 / (krasovskyA / sq * math.Cos(rad) * math.Pi)
	return lat + dLat, lon + dLon
}

func gcjToWGS(lat, lon float64) (float64, float64) {
	wLat, wLon := lat, lon
	for range 10 {
		gLat, gLon := wgsToGCJ(wLat, wLon)
		dLat, dLon := gLat-lat, gLon-lon
		wLat, wLon = wLat-dLat, wLon-dLon
		if math.Abs(dLat) < 1e-9 && math.Abs(dLon) < 1e-9 {
			break
		}
	}
	return wLat, wLon
}
