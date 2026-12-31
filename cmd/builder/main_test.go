package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschwald/maxminddb-golang/v2"

	"china-geoip-mmdb/internal/testutil"
	"china-geoip-mmdb/internal/validate"

	"net/netip"
)

const v4Src = `1.0.0.0|1.0.0.255|亚洲|澳大利亚|昆士兰|布里斯班||Cloudflare|AS13335
1.0.1.0|1.0.1.255|亚洲|中国|福建省|福州市|鼓楼区|中国电信|宽带
1.0.8.0|1.0.15.255|亚洲|中国|广东省|广州市||中国电信|
1.0.16.0|1.0.16.255|亚洲|中国香港|香港|||PCCW|AS4760
36.0.0.0|36.0.0.255|亚洲|中国|北京市|北京市|海淀区|中国联通|
`

const v6Src = `240e::|240e:ff:ffff:ffff:ffff:ffff:ffff:ffff|亚洲|中国|广东省|深圳市|南山区|中国电信|
2001:db8::|2001:db8::ffff|亚洲|美国|||||
`

func setup(t *testing.T, extraValidate string) (dir, cfgPath string) {
	t.Helper()
	dir = t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "data"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "data/ipv4_source.txt"), []byte(v4Src), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "data/ipv6_source.txt"), []byte(v6Src), 0o644))
	testutil.WriteASNDB(t, filepath.Join(dir, "data/GeoLite2-ASN.mmdb"), []testutil.ASNNet{
		testutil.Net("1.0.1.0/25", 4134, "CHINANET-BACKBONE"),
		testutil.Net("1.0.8.0/22", 4809, "CHINATELECOM CN2"),
		testutil.Net("240e::/25", 4134, "CHINANET-BACKBONE"),
		testutil.Net("8.8.8.0/24", 15169, "GOOGLE"),
	})
	cfg := `source:
  ipv4: ./data/ipv4_source.txt
  ipv6: ./data/ipv6_source.txt
  asn: ./data/GeoLite2-ASN.mmdb
output:
  file: ./output/China-City-ASN.mmdb
validate:
  sample_size: 100
  checks:
    - {ip: 1.0.1.1, province: 福建省, city: 福州市, district: 鼓楼区, isp: 中国电信, asn: 4134, asn_org: CHINANET-BACKBONE}
    - {ip: 8.8.8.8, absent: true}
    - {ip: 1.0.16.1, absent: true}
` + extraValidate
	cfgPath = filepath.Join(dir, "config.yaml")
	must(t, os.WriteFile(cfgPath, []byte(cfg), 0o644))
	return dir, cfgPath
}

func TestEndToEnd(t *testing.T) {
	dir, cfgPath := setup(t, "")
	if err := run(cfgPath); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "output/China-City-ASN.mmdb")
	db, err := maxminddb.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tests := []struct {
		ip       string
		found    bool
		province string
		city     string
		asn      uint32
	}{
		{"1.0.1.1", true, "福建省", "福州市", 4134},
		{"1.0.1.200", true, "福建省", "福州市", 0}, // city kept without ASN
		{"1.0.9.1", true, "广东省", "广州市", 4809},
		{"1.0.12.1", true, "广东省", "广州市", 0},
		{"36.0.0.1", true, "北京市", "北京市", 0},
		{"::ffff:1.0.1.1", true, "福建省", "福州市", 4134}, // IPv4-mapped alias
		{"240e::1", true, "广东省", "深圳市", 4134},
		{"240e:80::1", true, "广东省", "深圳市", 0},
		{"1.0.0.1", false, "", "", 0},     // Australia
		{"1.0.16.1", false, "", "", 0},    // Hong Kong
		{"8.8.8.8", false, "", "", 0},     // not in source
		{"2001:db8::1", false, "", "", 0}, // US
	}
	for _, tt := range tests {
		rec, found, err := validate.Lookup(db, netip.MustParseAddr(tt.ip))
		if err != nil {
			t.Fatal(err)
		}
		if found != tt.found {
			t.Errorf("%s: found=%v want %v", tt.ip, found, tt.found)
			continue
		}
		if !found {
			continue
		}
		if rec.Country.ISOCode != "CN" || rec.Country.Names["zh-CN"] != "中国" {
			t.Errorf("%s: country %+v", tt.ip, rec.Country)
		}
		if rec.Province() != tt.province || rec.CityName() != tt.city || rec.ASN != tt.asn {
			t.Errorf("%s: got %s/%s/%d want %s/%s/%d", tt.ip, rec.Province(), rec.CityName(), rec.ASN, tt.province, tt.city, tt.asn)
		}
	}
	if db.Metadata.DatabaseType != "China-City-ASN" || db.Metadata.IPVersion != 6 {
		t.Errorf("metadata %+v", db.Metadata)
	}
}

func TestFailedValidationKeepsPreviousOutput(t *testing.T) {
	dir, cfgPath := setup(t, "    - {ip: 1.0.1.1, city: 深圳市}\n")
	out := filepath.Join(dir, "output/China-City-ASN.mmdb")
	must(t, os.MkdirAll(filepath.Dir(out), 0o755))
	must(t, os.WriteFile(out, []byte("previous"), 0o644))

	err := run(cfgPath)
	if err == nil || !strings.Contains(err.Error(), "validation failed") {
		t.Fatalf("expected validation failure, got %v", err)
	}
	data, _ := os.ReadFile(out)
	if string(data) != "previous" {
		t.Error("previous output was overwritten")
	}
	entries, _ := os.ReadDir(filepath.Dir(out))
	if len(entries) != 1 {
		t.Errorf("temp file left behind: %v", entries)
	}
}

func TestEmptyInputFails(t *testing.T) {
	dir, cfgPath := setup(t, "")
	must(t, os.WriteFile(filepath.Join(dir, "data/ipv6_source.txt"), nil, 0o644))
	if err := run(cfgPath); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("expected empty input error, got %v", err)
	}
}

func TestASNFixLayers(t *testing.T) {
	dir, cfgPath := setup(t, "    - {ip: 1.0.8.1, asn: 55990, asn_org: Huawei Cloud Service data center}\n")
	testutil.WriteASNDB(t, filepath.Join(dir, "data/fallback.mmdb"), []testutil.ASNNet{
		testutil.Net("36.0.0.0/24", 4808, "China Unicom Beijing Province Network"),
		testutil.Net("1.0.1.0/24", 9999, "must not replace GeoLite2"),
	})
	must(t, os.WriteFile(filepath.Join(dir, "data/huawei.txt"), []byte("1.0.8.0/24\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "data/names.list"), []byte("IP-ASN,55990 // Huawei Cloud Service data center\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "data/overrides.txt"), []byte("1.0.1.128/25 4538 CERNET\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "data/delegated"), []byte("2|apnic|20261117|1|19830613|20261116|+1000\n"+
		"apnic|CN|ipv4|1.0.8.0|1024|20110412|allocated\napnic|HK|ipv4|1.0.12.0|1024|20110412|allocated\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "data/ip2asn.tsv"), []byte("1.0.9.0\t1.0.9.255\t4812\tCN\tCHINANET-SH-AP - China Telecom (Group)\n"+
		"1.0.10.0\t1.0.10.255\t0\tNone\tNot routed\n1.0.12.0\t1.0.12.255\t4837\tCN\tCHINA169 - China Unicom\n"), 0o644))
	cfg, err := os.ReadFile(cfgPath)
	must(t, err)
	cfg = append(cfg, `asn_fix:
  china_ip: [./data/delegated]
  bgp: [./data/ip2asn.tsv]
  fallback_mmdb: ./data/fallback.mmdb
  asn_names: ./data/names.list
  providers:
    - {name: huawei, files: [./data/huawei.txt], asns: [55990, 136907]}
  overrides: ./data/overrides.txt
cloud:
  - {name: 华为云, files: [./data/huawei.txt]}
  - {name: IDC, files: [./data/huawei.txt, ./data/idc.txt]}
`...)
	must(t, os.WriteFile(filepath.Join(dir, "data/idc.txt"), []byte("1.0.9.0/24\n"), 0o644))
	must(t, os.WriteFile(cfgPath, cfg, 0o644))
	if err := run(cfgPath); err != nil {
		t.Fatal(err)
	}
	db, err := maxminddb.Open(filepath.Join(dir, "output/China-City-ASN.mmdb"))
	must(t, err)
	defer db.Close()

	tests := []struct {
		ip  string
		asn uint32
		org string
	}{
		{"1.0.1.1", 4134, "CHINANET-BACKBONE"},                      // GeoLite2 kept, fallback ignored
		{"1.0.1.200", 4538, "CERNET"},                               // manual override
		{"1.0.8.1", 55990, "Huawei Cloud Service data center"},      // provider replaces 4809
		{"1.0.9.1", 4812, "China Telecom (Group)"},                  // BGP origin replaces GeoLite2
		{"1.0.10.1", 4809, "CHINATELECOM CN2"},                      // unrouted: GeoLite2 kept
		{"1.0.12.1", 0, ""},                                         // BGP entry outside China set ignored
		{"36.0.0.1", 4808, "China Unicom Beijing Province Network"}, // fallback fills gap
	}
	for _, tt := range tests {
		rec, found, err := validate.Lookup(db, netip.MustParseAddr(tt.ip))
		must(t, err)
		if !found || rec.ASN != tt.asn || rec.ASNOrg != tt.org {
			t.Errorf("%s: found=%v asn=%d org=%q, want %d %q", tt.ip, found, rec.ASN, rec.ASNOrg, tt.asn, tt.org)
		}
	}
	for ip, want := range map[string]string{"1.0.8.1": "华为云", "1.0.9.1": "IDC", "1.0.10.1": ""} {
		rec, _, err := validate.Lookup(db, netip.MustParseAddr(ip))
		must(t, err)
		if rec.Cloud != want {
			t.Errorf("%s: cloud=%q, want %q", ip, rec.Cloud, want)
		}
	}
}

func TestGeoLocation(t *testing.T) {
	dir, cfgPath := setup(t, "    - {ip: 1.0.1.1, adcode: 350102}\n")
	must(t, os.WriteFile(filepath.Join(dir, "data/ok_geo.csv"), []byte("id,pid,deep,name,ext_path,geo,polygon\n"+
		`35,0,0,"福建省","福建省","119.296494 26.074508","118 25,120 25,120 27"`+"\n"+
		`3501,35,1,"福州市","福建省 福州市","119.296494 26.074508","119 26,119.5 26,119.5 26.5"`+"\n"+
		`350102,3501,2,"鼓楼区","福建省 福州市 鼓楼区","119.29929 26.082284","119.2 26,119.3 26,119.3 26.1"`+"\n"+
		`44,0,0,"广东省","广东省","113.266887 23.133306","EMPTY"`+"\n"), 0o644))
	cfg, err := os.ReadFile(cfgPath)
	must(t, err)
	must(t, os.WriteFile(cfgPath, append(cfg, "geo:\n  areas: ./data/ok_geo.csv\n"...), 0o644))
	if err := run(cfgPath); err != nil {
		t.Fatal(err)
	}
	db, err := maxminddb.Open(filepath.Join(dir, "output/China-City-ASN.mmdb"))
	must(t, err)
	defer db.Close()

	tests := []struct {
		ip     string
		adcode uint32
		radius uint16
	}{
		{"1.0.1.1", 350102, 5}, // district
		{"1.0.9.1", 440000, 0}, // 广州市 unknown -> province, no boundary
		{"36.0.0.1", 0, 0},     // 北京市 not in gazetteer
		{"240e::1", 440000, 0}, // IPv6 gets the same fields
	}
	for _, tt := range tests {
		rec, _, err := validate.Lookup(db, netip.MustParseAddr(tt.ip))
		must(t, err)
		if rec.Adcode != tt.adcode || (tt.adcode == 0) != (rec.Location == nil) {
			t.Errorf("%s: adcode=%d location=%+v, want adcode %d", tt.ip, rec.Adcode, rec.Location, tt.adcode)
			continue
		}
		if rec.Location != nil && rec.Location.AccuracyRadius != tt.radius {
			t.Errorf("%s: accuracy_radius=%d, want %d", tt.ip, rec.Location.AccuracyRadius, tt.radius)
		}
	}
	rec, _, err := validate.Lookup(db, netip.MustParseAddr("1.0.1.1"))
	must(t, err)
	// GCJ-02 input is shifted to WGS-84 by a few hundred metres.
	l := rec.Location
	dLat, dLon := math.Abs(l.Latitude-26.082284), math.Abs(l.Longitude-119.29929)
	if dLat+dLon < 0.001 || dLat > 0.01 || dLon > 0.01 {
		t.Errorf("location %+v is not the WGS-84 equivalent of GCJ-02 26.082284,119.29929", l)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestQQWryRefineAndPrecision(t *testing.T) {
	dir, cfgPath := setup(t, "    - {ip: 1.0.9.1, district: 天河区, adcode: 440106, precision: district, subdivision_iso_code: GD}\n")
	must(t, os.WriteFile(filepath.Join(dir, "data/ok_geo.csv"), []byte("id,pid,deep,name,ext_path,geo,polygon\n"+
		`44,0,0,"广东省","广东省","113.266887 23.133306","112 22,114 22,114 24,112 24"`+"\n"+
		`4401,44,1,"广州市","广东省 广州市","113.264385 23.129112","113 23,113.5 23,113.5 23.5"`+"\n"+
		`440106,4401,2,"天河区","广东省 广州市 天河区","113.361200 23.124680","113.3 23.1,113.4 23.1,113.4 23.2"`+"\n"+
		`35,0,0,"福建省","福建省","119.296494 26.074508","EMPTY"`+"\n"+
		`3501,35,1,"福州市","福建省 福州市","119.296494 26.074508","EMPTY"`+"\n"), 0o644))
	testutil.WriteQQWry(t, filepath.Join(dir, "data/qqwry.dat"), []testutil.QQWryEntry{
		{Start: "1.0.9.0", End: "1.0.9.255", Country: "中国–广东–广州–天河区", Area: "电信"},
		{Start: "1.0.10.0", End: "1.0.10.255", Country: "中国–福建–福州", Area: "电信"}, // disagrees with 广东省: ignored
		{Start: "8.8.8.0", End: "8.8.8.255", Country: "美国", Area: "Google"},
	})
	cfg, err := os.ReadFile(cfgPath)
	must(t, err)
	cfg = append(cfg, "geo:\n  areas: ./data/ok_geo.csv\n  qqwry: ./data/qqwry.dat\n  wide_prefix_ipv4: 25\nfilter:\n  country_name_en: China\n"...)
	must(t, os.WriteFile(cfgPath, cfg, 0o644))
	if err := run(cfgPath); err != nil {
		t.Fatal(err)
	}
	db, err := maxminddb.Open(filepath.Join(dir, "output/China-City-ASN.mmdb"))
	must(t, err)
	defer db.Close()

	prov, _, err := validate.Lookup(db, netip.MustParseAddr("1.0.12.1"))
	must(t, err)
	tests := []struct {
		ip, district, precision string
		adcode                  uint32
	}{
		{"1.0.9.1", "天河区", "district", 440106},
		{"1.0.10.1", "", "city", 440100},
		{"1.0.12.1", "", "city", 440100},
	}
	for _, tt := range tests {
		rec, found, err := validate.Lookup(db, netip.MustParseAddr(tt.ip))
		must(t, err)
		if !found || rec.CityName() != "广州市" || rec.District != tt.district || rec.Precision != tt.precision || rec.Adcode != tt.adcode {
			t.Errorf("%s: %s/%s precision=%q adcode=%d, want 广州市/%s %s %d", tt.ip, rec.CityName(), rec.District, rec.Precision, rec.Adcode, tt.district, tt.precision, tt.adcode)
		}
		if rec.SubdivisionISOCode() != "GD" || rec.Subdivisions[0].Names["en"] != "Guangdong" || rec.Country.Names["en"] != "China" {
			t.Errorf("%s: subdivision %+v country %+v", tt.ip, rec.Subdivisions, rec.Country)
		}
	}
	// 1.0.12.0-1.0.15.255 is wider than /25: city radius widened to the province's.
	if prov.Location == nil || prov.Location.AccuracyRadius < 100 {
		t.Errorf("wide range location %+v, want province-sized radius", prov.Location)
	}
}
