package merge

import (
	"maps"
	"math/big"
	"slices"
)

// ASNProvinceOptions controls LearnASNProvinces.
type ASNProvinceOptions struct {
	// MinShare is the minimum share (0-1] of an ASN's located addresses that
	// its top province must hold, in every address family the ASN appears in.
	MinShare float64
	// MinRanges is the minimum number of located ranges seen for the ASN.
	MinRanges int
	// Only, when non-nil, restricts learning to these ASNs (e.g. ASNs
	// registered in China), so foreign carriers with a few mainland-labelled
	// ranges never qualify.
	Only map[uint32]string
}

// LearnASNProvinces maps ASNs whose located records (non-empty province)
// overwhelmingly sit in one province to that province. Shares are computed
// per set (address family) by address count, and the top province must agree
// across sets, so nationwide backbones such as AS4134 never qualify.
func LearnASNProvinces(sets [][]Record, opt ASNProvinceOptions) map[uint32]string {
	type tally struct {
		byProv map[string]float64
		total  float64
	}
	ranges := map[uint32]int{}
	perSet := make([]map[uint32]*tally, len(sets))
	for i, recs := range sets {
		perSet[i] = map[uint32]*tally{}
		for _, r := range recs {
			if !r.HasASN || r.Province == "" {
				continue
			}
			if _, ok := opt.Only[r.ASN]; opt.Only != nil && !ok {
				continue
			}
			t := perSet[i][r.ASN]
			if t == nil {
				t = &tally{byProv: map[string]float64{}}
				perSet[i][r.ASN] = t
			}
			n, _ := new(big.Float).SetInt(AddrCount(r.Start, r.End)).Float64()
			t.byProv[r.Province] += n
			t.total += n
			ranges[r.ASN]++
		}
	}
	out := map[uint32]string{}
	for num, nr := range ranges {
		if nr < opt.MinRanges {
			continue
		}
		prov, ok := "", true
		for _, set := range perSet {
			t := set[num]
			if t == nil {
				continue
			}
			top, topN := "", 0.0
			for _, p := range slices.Sorted(maps.Keys(t.byProv)) {
				if n := t.byProv[p]; n > topN {
					top, topN = p, n
				}
			}
			if topN/t.total < opt.MinShare || (prov != "" && prov != top) {
				ok = false
				break
			}
			prov = top
		}
		if ok && prov != "" {
			out[num] = prov
		}
	}
	return out
}

// FillProvince sets Province on records that have an ASN but no province,
// using byASN. City is set to the province for names in cityFromProvince
// (municipalities). It returns the number of records and addresses filled.
func FillProvince(recs []Record, byASN map[uint32]string, cityFromProvince []string) (int, *big.Int) {
	n, addrs := 0, new(big.Int)
	for i := range recs {
		r := &recs[i]
		if r.Province != "" || !r.HasASN {
			continue
		}
		p, ok := byASN[r.ASN]
		if !ok {
			continue
		}
		r.Province = p
		if r.City == "" && slices.Contains(cityFromProvince, p) {
			r.City = p
		}
		n++
		addrs.Add(addrs, AddrCount(r.Start, r.End))
	}
	return n, addrs
}
