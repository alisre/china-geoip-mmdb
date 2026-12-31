// Package qqwry reads the 纯真 (cz88) QQWry IPv4 database, as republished by
// https://github.com/metowolf/qqwry.dat. Format: an 8-byte header with the
// absolute offsets of the first and last 7-byte index entries (4-byte start
// IP + 3-byte record offset); each record is a 4-byte end IP followed by
// GBK, NUL-terminated country and area strings, either of which may be
// redirected (0x01: country+area live elsewhere, 0x02: only this string does).
// All integers are little-endian.
package qqwry

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Entry is one raw QQWry range.
type Entry struct {
	Start, End netip.Addr
	// Country is the location field, e.g. "中国–广东–深圳–南山区" or "美国".
	Country string
	// Area is the ISP / organisation field, e.g. "电信" or "清华大学".
	Area string
}

const (
	indexLen       = 7
	redirectFull   = 0x01
	redirectString = 0x02
	maxRedirects   = 8
)

// ReadFile parses the whole database.
func ReadFile(path string) ([]Entry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	es, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return es, nil
}

// Parse decodes every index entry of a QQWry image, in index (start IP) order.
func Parse(b []byte) ([]Entry, error) {
	if len(b) < 8 {
		return nil, errors.New("file too short")
	}
	first, last := int(binary.LittleEndian.Uint32(b)), int(binary.LittleEndian.Uint32(b[4:]))
	if first < 8 || last < first || last+indexLen > len(b) || (last-first)%indexLen != 0 {
		return nil, fmt.Errorf("invalid index bounds %d..%d (size %d)", first, last, len(b))
	}
	p := &parser{b: b, strs: map[int]string{}}
	out := make([]Entry, 0, (last-first)/indexLen+1)
	for off := first; off <= last; off += indexLen {
		start := binary.LittleEndian.Uint32(b[off:])
		rec := u24(b[off+4:])
		if rec+4 > len(b) {
			return nil, fmt.Errorf("index %d: record offset %d out of range", (off-first)/indexLen, rec)
		}
		end := binary.LittleEndian.Uint32(b[rec:])
		if end < start {
			return nil, fmt.Errorf("index %d: end %s before start %s", (off-first)/indexLen, ip4(end), ip4(start))
		}
		country, area, err := p.record(rec + 4)
		if err != nil {
			return nil, fmt.Errorf("record at %d: %w", rec, err)
		}
		out = append(out, Entry{Start: ip4(start), End: ip4(end), Country: country, Area: area})
	}
	return out, nil
}

type parser struct {
	b []byte
	// strs caches decoded strings by offset; the string pool is heavily shared.
	strs map[int]string
}

// record reads country and area starting at off (just after the end IP).
func (p *parser) record(off int) (country, area string, err error) {
	for range maxRedirects {
		if off >= len(p.b) {
			return "", "", fmt.Errorf("offset %d out of range", off)
		}
		if p.b[off] != redirectFull {
			break
		}
		if off+4 > len(p.b) {
			return "", "", fmt.Errorf("truncated redirect at %d", off)
		}
		off = u24(p.b[off+1:])
	}
	if off >= len(p.b) {
		return "", "", fmt.Errorf("offset %d out of range", off)
	}
	var next int
	if p.b[off] == redirectString {
		if off+4 > len(p.b) {
			return "", "", fmt.Errorf("truncated redirect at %d", off)
		}
		if country, _, err = p.str(u24(p.b[off+1:])); err != nil {
			return "", "", err
		}
		next = off + 4
	} else if country, next, err = p.str(off); err != nil {
		return "", "", err
	}
	area, err = p.area(next)
	return country, area, err
}

// area reads the area string at off; either redirect byte points to a string.
// A redirect to offset 0 (seen in some builds) means no area.
func (p *parser) area(off int) (string, error) {
	for range maxRedirects {
		if off >= len(p.b) {
			return "", fmt.Errorf("area offset %d out of range", off)
		}
		if c := p.b[off]; c != redirectFull && c != redirectString {
			s, _, err := p.str(off)
			return s, err
		}
		if off+4 > len(p.b) {
			return "", fmt.Errorf("truncated area redirect at %d", off)
		}
		if off = u24(p.b[off+1:]); off == 0 {
			return "", nil
		}
	}
	return "", errors.New("too many area redirects")
}

// str decodes the NUL-terminated GBK string at off and returns the offset
// after the terminator.
func (p *parser) str(off int) (string, int, error) {
	n := 0
	for off+n < len(p.b) && p.b[off+n] != 0 {
		n++
	}
	if off+n >= len(p.b) {
		return "", 0, fmt.Errorf("unterminated string at %d", off)
	}
	if s, ok := p.strs[off]; ok {
		return s, off + n + 1, nil
	}
	u, err := simplifiedchinese.GBK.NewDecoder().Bytes(p.b[off : off+n])
	if err != nil {
		return "", 0, fmt.Errorf("decode string at %d: %w", off, err)
	}
	s := string(u)
	p.strs[off] = s
	return s, off + n + 1, nil
}

func u24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

func ip4(v uint32) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// Separator joins the levels of Country ("中国–广东–深圳–南山区"; U+2013).
const Separator = "–"

// Names splits Country into its levels after the country itself, e.g.
// ["广东", "深圳", "南山区"], and reports whether the country is country.
func (e Entry) Names(country string) ([]string, bool) {
	parts := strings.Split(e.Country, Separator)
	if parts[0] != country {
		return nil, false
	}
	return parts[1:], true
}
