package testutil

import (
	"encoding/binary"
	"net/netip"
	"os"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// QQWryEntry is one range of a synthetic qqwry.dat.
type QQWryEntry struct {
	Start, End, Country, Area string
}

// WriteQQWry writes entries (sorted, IPv4) as a qqwry.dat with direct strings.
func WriteQQWry(t *testing.T, path string, entries []QQWryEntry) {
	t.Helper()
	gbk := func(s string) []byte {
		b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return append(b, 0)
	}
	ip := func(s string) uint32 { a := netip.MustParseAddr(s).As4(); return binary.BigEndian.Uint32(a[:]) }
	b := make([]byte, 8)
	var index []byte
	for _, e := range entries {
		off := len(b)
		index = binary.LittleEndian.AppendUint32(index, ip(e.Start))
		index = append(index, byte(off), byte(off>>8), byte(off>>16))
		b = binary.LittleEndian.AppendUint32(b, ip(e.End))
		b = append(append(b, gbk(e.Country)...), gbk(e.Area)...)
	}
	binary.LittleEndian.PutUint32(b, uint32(len(b)))
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)+len(index)-7))
	if err := os.WriteFile(path, append(b, index...), 0o644); err != nil {
		t.Fatal(err)
	}
}
