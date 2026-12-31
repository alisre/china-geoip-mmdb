package qqwry

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// build assembles a QQWry image from entries, exercising direct strings,
// 0x01 (full) and 0x02 (country-only) redirects.
func build(t *testing.T) []byte {
	t.Helper()
	gbk := func(s string) []byte {
		b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return append(b, 0)
	}
	u32 := func(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }
	u24 := func(b []byte, v int) []byte { return append(b, byte(v), byte(v>>8), byte(v>>16)) }
	ip := func(s string) uint32 { a := netip.MustParseAddr(s).As4(); return binary.BigEndian.Uint32(a[:]) }

	b := make([]byte, 8)
	var index []byte
	add := func(start, end string, body func(recOff int) []byte) {
		off := len(b)
		index = u24(u32(index, ip(start)), off)
		b = append(u32(b, ip(end)), body(off+4)...)
	}
	// 1: direct country + area.
	var first int
	add("1.0.1.0", "1.0.3.255", func(o int) []byte {
		first = o
		return append(gbk("中国–福建–福州–鼓楼区"), gbk("电信")...)
	})
	// 2: 0x01 to record 1's country+area.
	add("1.0.4.0", "1.0.4.255", func(int) []byte { return u24([]byte{redirectFull}, first) })
	// 3: 0x02 to record 1's country, own area redirected (0x02) to "电信".
	add("1.0.5.0", "1.0.5.0", func(int) []byte {
		areaOff := first + len(gbk("中国–福建–福州–鼓楼区"))
		return append(u24([]byte{redirectString}, first), u24([]byte{redirectString}, areaOff)...)
	})
	// 4: foreign, area redirect to offset 0 = empty.
	add("8.8.8.0", "8.8.8.255", func(int) []byte { return append(gbk("美国"), redirectString, 0, 0, 0) })

	binary.LittleEndian.PutUint32(b, uint32(len(b)))
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)+len(index)-indexLen))
	return append(b, index...)
}

func TestParse(t *testing.T) {
	es, err := Parse(build(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{netip.MustParseAddr("1.0.1.0"), netip.MustParseAddr("1.0.3.255"), "中国–福建–福州–鼓楼区", "电信"},
		{netip.MustParseAddr("1.0.4.0"), netip.MustParseAddr("1.0.4.255"), "中国–福建–福州–鼓楼区", "电信"},
		{netip.MustParseAddr("1.0.5.0"), netip.MustParseAddr("1.0.5.0"), "中国–福建–福州–鼓楼区", "电信"},
		{netip.MustParseAddr("8.8.8.0"), netip.MustParseAddr("8.8.8.255"), "美国", ""},
	}
	if !slices.Equal(es, want) {
		t.Fatalf("got %+v\nwant %+v", es, want)
	}
	if n, ok := es[0].Names("中国"); !ok || !slices.Equal(n, []string{"福建", "福州", "鼓楼区"}) {
		t.Errorf("Names = %q, %v", n, ok)
	}
	if _, ok := es[3].Names("中国"); ok {
		t.Error("foreign entry reported as 中国")
	}
}

func TestParseRejectsBadIndex(t *testing.T) {
	b := build(t)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)))
	if _, err := Parse(b); err == nil {
		t.Fatal("expected index bounds error")
	}
}
