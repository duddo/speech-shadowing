package scoring

import (
	"regexp"
	"strconv"
	"strings"
)

// Numbers written with digits are read as words, in each usual way (D35):
// "5" = "five", "1990" = "nineteen ninety" or "one thousand nine hundred
// (and) ninety". Speech-to-text writes most numbers with digits, authors
// may write words, and the other way round. Covered: whole numbers up to
// the billions, with or without thousands commas; years; decimals;
// ordinals ("21st"); plurals ("1990s"); percentages; amounts in dollars,
// pounds and euros; times ("7:30").

var (
	number = regexp.MustCompile(`^([$£€])?(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d+))?(%|st|nd|rd|th|s)?$`)
	clock  = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
)

// maxDigits: longer numbers are kept as they are, e.g. a code.
const maxDigits = 12

// numberReadings reads part as a number, if it is one.
func numberReadings(part string) ([][]string, bool) {
	if m := clock.FindStringSubmatch(part); m != nil {
		return clockReadings(atoi(m[1]), atoi(m[2])), true
	}
	m := number.FindStringSubmatch(part)
	if m == nil {
		return nil, false
	}
	currency, digits, decimals, suffix := m[1], m[2], m[3], m[4]
	plain := strings.ReplaceAll(digits, ",", "")
	if len(plain) > maxDigits {
		return [][]string{{part}}, true
	}
	n := int64(atoi(plain))
	readings := wholeReadings(n, plain == digits && len(plain) == 4)

	switch {
	case currency != "":
		readings = amountReadings(readings, n, decimals, currency)
	case decimals != "":
		readings = appendEach(readings, "point")
		for _, d := range decimals {
			readings = appendEach(readings, ones[d-'0'])
		}
	}
	switch suffix {
	case "%":
		readings = append(appendEach(clone(readings), "percent"), appendEach(readings, "per", "cent")...)
	case "st", "nd", "rd", "th":
		readings = lastWord(readings, ordinal)
	case "s":
		readings = lastWord(readings, plural)
	}
	return readings, true
}

// wholeReadings reads a whole number: as a cardinal, without and with
// "and" ("one hundred and five"), with "a" for a leading "one" ("a
// hundred"), and, for four digits written plainly, as a year or in hundreds
// ("nineteen ninety", "nineteen oh five", "fifteen hundred"). Years run
// from 1000 to 2099; 2000 to 2009 are read as cardinals ("two thousand and
// five").
func wholeReadings(n int64, fourDigits bool) [][]string {
	readings := [][]string{cardinal(n, false)}
	if with := cardinal(n, true); len(with) != len(readings[0]) {
		readings = append(readings, with)
	}
	for _, r := range readings {
		if len(r) > 1 && r[0] == "one" && scaleWord[r[1]] {
			readings = append(readings, append([]string{"a"}, r[1:]...))
		}
	}
	if n == 0 {
		readings = append(readings, []string{"oh"}, []string{"nought"})
	}
	if !fourDigits {
		return readings
	}
	hi, lo := n/100, n%100
	switch {
	case lo == 0:
		if n%1000 != 0 {
			readings = append(readings, append(cardinal(hi, false), "hundred"))
		}
	case n < 1000 || n > 2099 || (n >= 2000 && n <= 2009): // not read as years
	case lo < 10:
		readings = append(readings, append(cardinal(hi, false), "oh", ones[lo]))
	default:
		readings = append(readings, append(cardinal(hi, false), cardinal(lo, false)...))
	}
	return readings
}

// amountReadings reads an amount of money: "$5" = "five dollars", "£2.50"
// = "two pounds fifty", "two pounds and fifty pence" or "two fifty".
func amountReadings(whole [][]string, n int64, decimals, currency string) [][]string {
	unit, cents := currencies[currency].unit, currencies[currency].cents
	if n != 1 || decimals != "" {
		unit += "s"
	}
	if decimals == "" {
		return appendEach(whole, unit)
	}
	if len(decimals) != 2 {
		readings := appendEach(whole, "point")
		for _, d := range decimals {
			readings = appendEach(readings, ones[d-'0'])
		}
		return appendEach(readings, unit)
	}
	c := cardinal(int64(atoi(decimals)), false)
	var readings [][]string
	for _, w := range whole {
		readings = append(readings,
			concat(w, []string{unit}, c),
			concat(w, []string{unit, "and"}, c, []string{cents}),
			concat(w, c))
	}
	return readings
}

var currencies = map[string]struct{ unit, cents string }{
	"$": {"dollar", "cents"},
	"£": {"pound", "pence"},
	"€": {"euro", "cents"},
}

// clockReadings reads a time: "7:30" = "seven thirty", "7:05" = "seven oh
// five", "7:00" = "seven" or "seven o'clock".
func clockReadings(h, m int) [][]string {
	hour := cardinal(int64(h), false)
	switch {
	case m == 0:
		return [][]string{concat(hour, []string{"oclock"}), hour}
	case m < 10:
		return [][]string{concat(hour, []string{"oh", ones[m]})}
	}
	return [][]string{concat(hour, cardinal(int64(m), false))}
}

var (
	ones = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
		"eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
	tens   = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}
	scales = []struct {
		value int64
		word  string
	}{{1_000_000_000, "billion"}, {1_000_000, "million"}, {1_000, "thousand"}}
	scaleWord = map[string]bool{"hundred": true, "thousand": true, "million": true, "billion": true}
)

// cardinal returns n in words, e.g. 1205 → "one thousand two hundred
// five"; with and, the British way: "one thousand two hundred and five".
func cardinal(n int64, and bool) []string {
	if n == 0 {
		return []string{"zero"}
	}
	var w []string
	for _, s := range scales {
		if n >= s.value {
			w = append(append(w, belowThousand(n/s.value, and)...), s.word)
			n %= s.value
		}
	}
	if n > 0 {
		if and && len(w) > 0 && n < 100 {
			w = append(w, "and")
		}
		w = append(w, belowThousand(n, and)...)
	}
	return w
}

func belowThousand(n int64, and bool) []string {
	var w []string
	if n >= 100 {
		w = append(w, ones[n/100], "hundred")
		if n %= 100; n > 0 && and {
			w = append(w, "and")
		}
	}
	if n >= 20 {
		w = append(w, tens[n/10])
		n %= 10
	}
	if n > 0 {
		w = append(w, ones[n])
	}
	return w
}

// ordinal turns a number word into its ordinal: "one" → "first",
// "twenty" → "twentieth".
func ordinal(w string) string {
	if o, ok := map[string]string{"one": "first", "two": "second", "three": "third", "five": "fifth",
		"eight": "eighth", "nine": "ninth", "twelve": "twelfth"}[w]; ok {
		return o
	}
	if base, ok := strings.CutSuffix(w, "y"); ok {
		return base + "ieth"
	}
	return w + "th"
}

// plural turns a number word into its plural: "ninety" → "nineties".
func plural(w string) string {
	if base, ok := strings.CutSuffix(w, "y"); ok {
		return base + "ies"
	}
	if strings.HasSuffix(w, "x") {
		return w + "es"
	}
	return w + "s"
}

// lastWord changes the last word of each reading with f.
func lastWord(readings [][]string, f func(string) string) [][]string {
	for _, r := range readings {
		r[len(r)-1] = f(r[len(r)-1])
	}
	return readings
}

// appendEach adds words to the end of each reading.
func appendEach(readings [][]string, words ...string) [][]string {
	for i, r := range readings {
		readings[i] = concat(r, words)
	}
	return readings
}

func concat(lists ...[]string) []string {
	var c []string
	for _, l := range lists {
		c = append(c, l...)
	}
	return c
}

// atoi converts digits the regular expressions have checked.
func atoi(digits string) int {
	n, _ := strconv.Atoi(digits)
	return n
}
