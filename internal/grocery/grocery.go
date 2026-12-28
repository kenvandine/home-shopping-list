// Package grocery knows about shopping: when two names mean the same thing,
// and which part of the shop an item is in.
package grocery

import (
	"slices"
	"strings"
	"unicode"
)

// Section is a part of the shop.
type Section struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Other is the section for anything not recognized.
const Other = "other"

// Sections lists the parts of a shop in the order most are walked.
var Sections = []Section{
	{"produce", "Fruit and vegetables"},
	{"bakery", "Bakery"},
	{"meat", "Meat and fish"},
	{"dairy", "Dairy and eggs"},
	{"pantry", "Pantry"},
	{"snacks", "Snacks and sweets"},
	{"drinks", "Drinks"},
	{"frozen", "Frozen"},
	{"household", "Household"},
	{"personal", "Health and beauty"},
	{"pets", "Pets"},
	{Other, "Other"},
}

// Rank is the position of a section, or -1 if there is no such section.
func Rank(id string) int {
	return slices.IndexFunc(Sections, func(s Section) bool { return s.ID == id })
}

// Key reduces a name to a form that is equal for names that mean the same
// item: "Eggs", "egg" and "some eggs" share a key.
func Key(name string) string {
	s := strings.ReplaceAll(strings.ToLower(name), "&", " and ")
	s = strings.NewReplacer("'", "", "’", "").Replace(s)
	words := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	if len(words) == 0 {
		return strings.TrimSpace(s)
	}
	if len(words) > 1 && slices.Contains([]string{"a", "an", "the", "some"}, words[0]) {
		words = words[1:]
	}
	for i, w := range words {
		words[i] = singular(w)
	}
	return strings.Join(words, " ")
}

var irregular = map[string]string{"loaves": "loaf", "leaves": "leaf", "halves": "half", "knives": "knife"}

func singular(w string) string {
	if s, ok := irregular[w]; ok {
		return s
	}
	if len(w) < 4 {
		return w
	}
	cut := func(suffix, with string) (string, bool) {
		b, ok := strings.CutSuffix(w, suffix)
		return b + with, ok
	}
	for _, r := range [][2]string{
		{"ies", "y"}, {"ie", "y"}, // cookies and cookie meet at "cooky"
		{"oes", "o"}, {"ches", "ch"}, {"shes", "sh"}, {"xes", "x"}, {"sses", "ss"},
		{"ss", "ss"}, {"us", "us"}, {"is", "is"}, {"s", ""},
	} {
		if s, ok := cut(r[0], r[1]); ok {
			return s
		}
	}
	return w
}

// Has reports whether every word of query is in key. Both come from Key.
func Has(key, query string) bool {
	words := strings.Fields(key)
	for _, w := range strings.Fields(query) {
		if !slices.Contains(words, w) {
			return false
		}
	}
	return query != ""
}

// Guess picks the section for a name.
func Guess(name string) string {
	words := strings.Fields(Key(name))
	// These settle it whatever else the name says: "frozen peas", "dog food".
	// Longer phrases go first so that "hot dog" is not for the dog.
	for n := min(3, len(words)); n > 1; n-- {
		for i := len(words) - n; i >= 0; i-- {
			if s, ok := known[strings.Join(words[i:i+n], " ")]; ok {
				return s
			}
		}
	}
	for _, w := range words {
		if s, ok := decisive[w]; ok {
			return s
		}
	}
	// The last word is usually the thing itself: "orange juice" is a juice.
	for _, w := range slices.Backward(words) {
		if s, ok := known[w]; ok {
			return s
		}
	}
	return Other
}
