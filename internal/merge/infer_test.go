package merge

import "testing"

func TestLearnAndFillProvince(t *testing.T) {
	rec := func(start, end, prov string, n uint32) Record {
		return Record{Start: a(start), End: a(end), Province: prov, HasASN: n != 0, ASN: n}
	}
	v4 := []Record{
		rec("10.0.0.0", "10.0.255.255", "江苏省", 4134), // backbone spread over provinces
		rec("10.1.0.0", "10.1.255.255", "广东省", 4134),
		rec("10.2.0.0", "10.2.0.255", "上海市", 4812),
		rec("10.2.1.0", "10.2.1.255", "上海市", 4812),
		rec("10.3.0.0", "10.3.0.255", "浙江省", 56041),
		rec("10.4.0.0", "10.4.0.255", "北京市", 7), // only one range: too little evidence
	}
	v6 := []Record{
		rec("2001::", "2001::ffff", "上海市", 4812),
		rec("2002::", "2002::ffff", "浙江省", 56041),
		rec("2002:1::", "2002:1::ffff", "江西省", 56041), // 50/50 in IPv6: rejected
		rec("2003::", "2003::ffff", "", 4812),
		rec("2004::", "2004::ffff", "", 4134),
		rec("2005::", "2005::ffff", "", 56041),
		rec("2006::", "2006::ffff", "", 0),
	}
	m := LearnASNProvinces([][]Record{v4, v6}, ASNProvinceOptions{MinShare: 0.9, MinRanges: 2})
	if len(m) != 1 || m[4812] != "上海市" {
		t.Fatalf("learned %v, want only 4812=上海市", m)
	}
	if m := LearnASNProvinces([][]Record{v4, v6}, ASNProvinceOptions{MinShare: 0.9, MinRanges: 2, Only: map[uint32]string{4134: ""}}); len(m) != 0 {
		t.Errorf("learned %v outside Only", m)
	}
	n, addrs := FillProvince(v6, m, []string{"上海市"})
	if n != 1 || addrs.Int64() != 65536 {
		t.Fatalf("filled %d records / %s addrs, want 1 / 65536", n, addrs)
	}
	if r := v6[3]; r.Province != "上海市" || r.City != "上海市" {
		t.Errorf("filled record %+v", r)
	}
	for _, i := range []int{4, 5, 6} {
		if v6[i].Province != "" {
			t.Errorf("record %d unexpectedly filled: %+v", i, v6[i])
		}
	}
}

func TestMarkWide(t *testing.T) {
	recs := []Record{
		{Start: a("10.0.0.0"), End: a("10.0.255.255")},                       // exactly /16
		{Start: a("10.1.0.0"), End: a("10.2.0.0")},                           // /16 + 1
		{Start: a("2001::"), End: a("2001:0:ffff:ffff:ffff:ffff:ffff:ffff")}, // /32
		{Start: a("2002::"), End: a("2002:1::")},
	}
	if n := MarkWide(recs[:2], 16); n != 1 || recs[0].Wide || !recs[1].Wide {
		t.Errorf("ipv4: n=%d %v %v", n, recs[0].Wide, recs[1].Wide)
	}
	if n := MarkWide(recs[2:], 32); n != 1 || recs[2].Wide || !recs[3].Wide {
		t.Errorf("ipv6: n=%d %v %v", n, recs[2].Wide, recs[3].Wide)
	}
	if n := MarkWide(recs, 0); n != 0 {
		t.Errorf("disabled: n=%d", n)
	}
}
