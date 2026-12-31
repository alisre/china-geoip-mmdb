package merge

import (
	"math/big"
	"net/netip"
)

// Place is a located range from a secondary source (e.g. QQWry), with names
// already normalized to the primary source's naming.
type Place struct {
	Start, End               netip.Addr
	Province, City, District string
}

// RefineStats counts addresses by how a secondary source relates to the
// records it overlaps.
type RefineStats struct {
	// Pieces is the number of record pieces that were upgraded.
	Pieces int
	// ToCity / ToDistrict are addresses upgraded to city / district level.
	ToCity, ToDistrict *big.Int
	// Agree: same province and no conflicting city/district.
	// Conflict: different province, or both have a different city/district.
	// Unknown: the secondary source has no province for the range.
	Agree, Conflict, Unknown *big.Int
}

// Refine splits records at place boundaries and fills a missing city and/or
// district from the covering place when it does not contradict the record:
// the province must match and, if the record has a city, so must the city.
// A municipality city filled from the province (City == Province, see
// filter.city_from_province) may be replaced by the place's real
// intermediate level (重庆市 → 重庆城区) when the place has a district.
// Existing values are never changed otherwise. Both inputs must be sorted and
// non-overlapping.
func Refine(recs []Record, places []Place) ([]Record, RefineStats) {
	st := RefineStats{ToCity: new(big.Int), ToDistrict: new(big.Int), Agree: new(big.Int), Conflict: new(big.Int), Unknown: new(big.Int)}
	out := make([]Record, 0, len(recs))
	emit := func(r Record) {
		if k := len(out); k > 0 && out[k-1].End.Next() == r.Start && out[k-1].sameData(r) {
			out[k-1].End = r.End
			return
		}
		out = append(out, r)
	}
	refine := func(r Record, p *Place) Record {
		n := AddrCount(r.Start, r.End)
		switch {
		case p.Province == "" || r.Province == "":
			st.Unknown.Add(st.Unknown, n)
			return r
		case p.Province != r.Province:
			st.Conflict.Add(st.Conflict, n)
			return r
		}
		filledMunicipality := r.City == r.Province && r.District == "" && p.District != ""
		switch {
		case r.City == "" || filledMunicipality:
			if p.City == "" {
				st.Agree.Add(st.Agree, n)
				return r
			}
			r.City, r.District = p.City, p.District
		case r.City != p.City:
			if p.City == "" {
				st.Agree.Add(st.Agree, n)
			} else {
				st.Conflict.Add(st.Conflict, n)
			}
			return r
		case r.District == "" && p.District != "":
			r.District = p.District
		default:
			if r.District != "" && p.District != "" && r.District != p.District {
				st.Conflict.Add(st.Conflict, n)
			} else {
				st.Agree.Add(st.Agree, n)
			}
			return r
		}
		st.Agree.Add(st.Agree, n)
		st.Pieces++
		if r.District != "" {
			st.ToDistrict.Add(st.ToDistrict, n)
		} else {
			st.ToCity.Add(st.ToCity, n)
		}
		return r
	}

	j := 0
	for _, r := range recs {
		for j < len(places) && places[j].End.Less(r.Start) {
			j++
		}
		cur, done := r.Start, false
		for k := j; k < len(places) && places[k].Start.Compare(r.End) <= 0; k++ {
			p := &places[k]
			if p.Start.Compare(cur) > 0 {
				q := r
				q.Start, q.End = cur, p.Start.Prev()
				st.Unknown.Add(st.Unknown, AddrCount(q.Start, q.End))
				emit(q)
				cur = p.Start
			}
			q := r
			q.Start, q.End = cur, minAddr(p.End, r.End)
			emit(refine(q, p))
			if q.End == r.End {
				done = true
				break
			}
			cur = q.End.Next()
		}
		if !done {
			q := r
			q.Start = cur
			st.Unknown.Add(st.Unknown, AddrCount(q.Start, q.End))
			emit(q)
		}
	}
	return out, st
}
