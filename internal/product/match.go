package product

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The lowest similarity, in percent, that the import suggests as a merge.
// Below it, two wines with the same vintage and volume are different wines.
const suggestScore = 80

// The words that a producer name has or has not, depending on the supplier.
// "Domaine Leflaive", "Dom. Leflaive" and "Leflaive" are the same producer.
var fillerWords = map[string]bool{
	"domaine": true, "dom": true, "chateau": true, "ch": true, "maison": true,
	"weingut": true, "bodega": true, "bodegas": true, "tenuta": true, "cantina": true,
	"the": true, "de": true, "du": true, "des": true, "la": true, "le": true, "les": true,
	"et": true, "and": true,
}

// The classification words that one supplier prints and another leaves out.
// "Puligny-Montrachet 1er Cru Les Pucelles" and "Puligny-Montrachet Pucelles" are the same wine.
// They only count for the similarity, never for the name key, so such a pair is a suggestion.
var classWords = map[string]bool{
	"1er": true, "premier": true, "grand": true, "cru": true, "gc": true, "pc": true,
	"aoc": true, "aop": true, "ac": true, "doc": true, "docg": true, "dop": true, "igp": true,
}

// Returns the keys that identify the wine of the row for sure, the strongest first.
//
//   - LWIN is the wine trade identifier of a wine. Its first 7 digits name the wine, without the vintage.
//   - GTIN is the barcode of a bottle. Producers often keep the barcode for every vintage.
//   - The SKU is only the same wine for the same supplier.
//   - The name key is the producer and the name, normalized, with the vintage and the volume.
//
// The words of the name key are sorted, so "Grand Cru Corton" and "Corton Grand Cru" are the same wine.
func Keys(supplierID string, row Row) []string {
	suffix := "|" + strconv.Itoa(row.Vintage) + "|" + strconv.Itoa(row.VolumeMl)

	var keys []string

	if lwin := onlyDigits(row.Lwin); len(lwin) >= 7 {
		keys = append(keys, "lwin:" + lwin[:7] + suffix)
	}

	if gtin := strings.TrimLeft(onlyDigits(row.Gtin), "0"); len(gtin) >= 8 {
		keys = append(keys, "gtin:" + gtin + "|" + strconv.Itoa(row.Vintage))
	}

	if supplierID != "" && strings.TrimSpace(row.Sku) != "" {
		keys = append(keys, "sku:" + supplierID + "|" + strings.ToLower(strings.TrimSpace(row.Sku)))
	}

	words := strings.Fields(normalize(row.Producer + " " + row.Name))
	if len(words) > 0 {
		slices.Sort(words)
		keys = append(keys, "name:" + strings.Join(words, " ") + suffix)
	}

	return keys
}

// Returns how similar two wines are, in percent.
// Only the producer and the name are compared. The caller compares the vintage and the volume.
// The score is the lower score of the producer and the name.
func Similarity(a, b Wine) int {
	return min(
		producerSimilarity(words(a.Producer), words(b.Producer)),
		nameSimilarity(words(a.Name), words(b.Name)),
		)
}

// Returns the row of a price list that is most probably the wine, and the similarity in percent.
// Only a row of the same vintage and volume can match. It returns nil when no row reaches suggestScore.
// A visit uses it for a tasted wine that is on a price list that is not imported yet.
func MatchRows(wine Wine, rows []Row) (*Row, int) {
	var best *Row
	bestScore := 0

	for i, row := range rows {
		if int64(row.Vintage) != wine.Vintage || int64(row.VolumeMl) != wine.VolumeMl {
			continue
		}

		candidate := Wine{Producer: row.Producer, Name: row.Name}
		if score := Similarity(wine, candidate); score >= suggestScore && score > bestScore {
			best, bestScore = &rows[i], score
		}
	}

	return best, bestScore
}

// A producer with more words is the same producer: "Jean-Marc Roulot" and "Roulot".
// An empty producer is unknown, so it does not lower the score.
// Else the score is the Dice coefficient, so "Roulot" and "Roullot" are similar.
func producerSimilarity(x, y []string) int {
	if isSubset(x, y) || isSubset(y, x) {
		return 100
	}

	return dice(x, y)
}

// The words that only one name has decide, without the classification words.
// A word of one name must be a spelling difference of a word of the other name:
// "Tessons" and "Tesson" are the same wine. A word that only one name has is another wine:
// "Meursault" and "Meursault Tessons" are the village wine and a vineyard of the same producer.
func nameSimilarity(x, y []string) int {
	onlyX := slices.DeleteFunc(slices.Clone(x), func(word string) bool { return classWords[word] || slices.Contains(y, word) })
	onlyY := slices.DeleteFunc(slices.Clone(y), func(word string) bool { return classWords[word] || slices.Contains(x, word) })

	switch {
	case len(onlyX) == 0 && len(onlyY) == 0:
		return 100
	case len(onlyX) == 0 || len(onlyY) == 0:
		return 0
	}

	return dice(onlyX, onlyY)
}

func isSubset(x, y []string) bool {
	for _, word := range x {
		if !slices.Contains(y, word) {
			return false
		}
	}

	return true
}

func words(s string) []string {
	return strings.Fields(normalize(s))
}

// The Dice coefficient of the letter pairs of two word lists, in percent.
func dice(x, y []string) int {
	a, b := pairs(x), pairs(y)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	counts := map[string]int{}
	for _, pair := range a {
		counts[pair]++
	}

	shared := 0
	for _, pair := range b {
		if counts[pair] > 0 {
			counts[pair]--
			shared++
		}
	}

	return 200 * shared / (len(a) + len(b))
}

// Lowercase, without accents, without punctuation and without filler words.
// "Château Lafite-Rothschild" becomes "lafite rothschild".
func normalize(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// The accent of a letter. NFD splits "é" in "e" and the accent.
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}

	var words []string
	for _, word := range strings.Fields(b.String()) {
		if !fillerWords[word] {
			words = append(words, word)
		}
	}

	return strings.Join(words, " ")
}

// The letter pairs of each word, for example "cru" gives "cr" and "ru".
func pairs(words []string) []string {
	var out []string
	for _, word := range words {
		runes := []rune(word)
		for i := 0; i < len(runes) - 1; i++ {
			out = append(out, string(runes[i:i + 2]))
		}
	}

	return out
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}
