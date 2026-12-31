package merge

import "testing"

func TestRefine(t *testing.T) {
	rec := func(start, end, p, c, d string) Record {
		return Record{Start: a(start), End: a(end), Province: p, City: c, District: d, ISP: "电信"}
	}
	place := func(start, end, p, c, d string) Place {
		return Place{Start: a(start), End: a(end), Province: p, City: c, District: d}
	}
	recs := []Record{
		rec("10.0.0.0", "10.0.3.255", "广东省", "", ""),
		rec("10.1.0.0", "10.1.0.255", "广东省", "深圳市", ""),
		rec("10.2.0.0", "10.2.0.255", "广东省", "深圳市", "福田区"),
		rec("10.3.0.0", "10.3.0.255", "重庆市", "重庆市", ""),
		rec("10.4.0.0", "10.4.0.255", "广东省", "广州市", ""),
	}
	places := []Place{
		place("10.0.1.0", "10.0.1.255", "广东省", "深圳市", "南山区"),
		place("10.0.2.0", "10.0.2.255", "广东省", "珠海市", ""),
		place("10.1.0.0", "10.1.0.127", "广东省", "深圳市", "南山区"),
		place("10.2.0.0", "10.2.0.255", "广东省", "深圳市", "南山区"), // conflicting district: kept
		place("10.3.0.0", "10.3.0.255", "重庆市", "重庆城区", "渝中区"),
		place("10.4.0.0", "10.4.0.255", "福建省", "福州市", ""), // conflicting province: kept
	}
	got, st := Refine(recs, places, RefineOptions{})
	type w struct{ start, end, city, district string }
	ws := []w{
		{"10.0.0.0", "10.0.0.255", "", ""},
		{"10.0.1.0", "10.0.1.255", "深圳市", "南山区"},
		{"10.0.2.0", "10.0.2.255", "珠海市", ""},
		{"10.0.3.0", "10.0.3.255", "", ""},
		{"10.1.0.0", "10.1.0.127", "深圳市", "南山区"},
		{"10.1.0.128", "10.1.0.255", "深圳市", ""},
		{"10.2.0.0", "10.2.0.255", "深圳市", "福田区"},
		{"10.3.0.0", "10.3.0.255", "重庆城区", "渝中区"},
		{"10.4.0.0", "10.4.0.255", "广州市", ""},
	}
	if len(got) != len(ws) {
		t.Fatalf("got %d records: %+v", len(got), got)
	}
	for i, x := range ws {
		g := got[i]
		if g.Start != a(x.start) || g.End != a(x.end) || g.City != x.city || g.District != x.district || g.ISP != "电信" {
			t.Errorf("[%d] %s-%s %s/%s, want %+v", i, g.Start, g.End, g.City, g.District, x)
		}
	}
	if st.Pieces != 4 || st.ToDistrict.Int64() != 256+128+256 || st.ToCity.Int64() != 256 || st.Conflict.Int64() != 512 {
		t.Errorf("stats pieces=%d to_district=%s to_city=%s conflict=%s", st.Pieces, st.ToDistrict, st.ToCity, st.Conflict)
	}
}

func TestRefinePrefer(t *testing.T) {
	rec := func(start, end, p, c, d string) Record {
		return Record{Start: a(start), End: a(end), Province: p, City: c, District: d, ISP: "电信"}
	}
	place := func(start, end, p, c, d string) Place {
		return Place{Start: a(start), End: a(end), Province: p, City: c, District: d}
	}
	recs := []Record{
		rec("10.0.0.0", "10.0.0.255", "北京市", "北京市", ""),
		rec("10.1.0.0", "10.1.0.255", "广东省", "深圳市", "福田区"),
		rec("10.2.0.0", "10.2.0.255", "广东省", "广州市", "天河区"),
		rec("10.3.0.0", "10.3.0.255", "广东省", "深圳市", "福田区"),
		rec("10.4.0.0", "10.4.0.255", "河北省", "廊坊市", ""),
		rec("10.5.0.0", "10.5.0.255", "重庆市", "重庆城区", "渝中区"),
	}
	places := []Place{
		place("10.0.0.0", "10.0.0.255", "河北省", "廊坊市", ""),    // province conflict
		place("10.1.0.0", "10.1.0.255", "广东省", "深圳市", "南山区"), // district conflict
		place("10.2.0.0", "10.2.0.255", "广东省", "", ""),       // less specific: keep record
		place("10.3.0.0", "10.3.0.255", "广东省", "珠海市", ""),    // city conflict: district dropped
		place("10.4.0.0", "10.4.0.255", "北京市", "", ""),       // municipality gets its city filled
		place("10.5.0.0", "10.5.0.255", "重庆市", "重庆市", ""),    // generic municipality city: no conflict
	}
	got, st := Refine(recs, places, RefineOptions{Prefer: true, CityFromProvince: []string{"北京市"}})
	want := [][3]string{
		{"河北省", "廊坊市", ""},
		{"广东省", "深圳市", "南山区"},
		{"广东省", "广州市", "天河区"},
		{"广东省", "珠海市", ""},
		{"北京市", "北京市", ""},
		{"重庆市", "重庆城区", "渝中区"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if g := got[i]; [3]string{g.Province, g.City, g.District} != w || g.ISP != "电信" {
			t.Errorf("[%d] %s/%s/%s, want %v", i, g.Province, g.City, g.District, w)
		}
	}
	if st.Overridden.Int64() != 4*256 || st.Pieces != 4 {
		t.Errorf("overridden=%s pieces=%d", st.Overridden, st.Pieces)
	}
}
