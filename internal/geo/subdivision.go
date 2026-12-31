package geo

// Subdivision is a province-level division's ISO 3166-2:CN code (without the
// "CN-" prefix, as GeoIP2 writes subdivisions[].iso_code) and English name.
type Subdivision struct {
	ISOCode string
	NameEn  string
}

// subdivisions is keyed by the first two digits of the adcode.
var subdivisions = map[uint32]Subdivision{
	11: {"BJ", "Beijing"},
	12: {"TJ", "Tianjin"},
	13: {"HE", "Hebei"},
	14: {"SX", "Shanxi"},
	15: {"NM", "Inner Mongolia"},
	21: {"LN", "Liaoning"},
	22: {"JL", "Jilin"},
	23: {"HL", "Heilongjiang"},
	31: {"SH", "Shanghai"},
	32: {"JS", "Jiangsu"},
	33: {"ZJ", "Zhejiang"},
	34: {"AH", "Anhui"},
	35: {"FJ", "Fujian"},
	36: {"JX", "Jiangxi"},
	37: {"SD", "Shandong"},
	41: {"HA", "Henan"},
	42: {"HB", "Hubei"},
	43: {"HN", "Hunan"},
	44: {"GD", "Guangdong"},
	45: {"GX", "Guangxi"},
	46: {"HI", "Hainan"},
	50: {"CQ", "Chongqing"},
	51: {"SC", "Sichuan"},
	52: {"GZ", "Guizhou"},
	53: {"YN", "Yunnan"},
	54: {"XZ", "Tibet"},
	61: {"SN", "Shaanxi"},
	62: {"GS", "Gansu"},
	63: {"QH", "Qinghai"},
	64: {"NX", "Ningxia"},
	65: {"XJ", "Xinjiang"},
	71: {"TW", "Taiwan"},
	81: {"HK", "Hong Kong"},
	82: {"MO", "Macao"},
}

// SubdivisionOf returns the province-level subdivision of a 6-digit adcode.
func SubdivisionOf(adcode uint32) (Subdivision, bool) {
	s, ok := subdivisions[adcode/10000]
	return s, ok
}
