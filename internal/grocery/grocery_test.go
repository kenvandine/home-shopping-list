package grocery

import "testing"

func TestKeyMatchesTheSameThing(t *testing.T) {
	for _, group := range [][]string{
		{"Eggs", "egg", " some  EGGS "},
		{"Cookies", "cookie"}, {"cherries", "Cherry"}, {"Tomatoes", "tomato"}, {"loaves", "loaf"},
		{"boxes", "box"}, {"peaches", "peach"}, {"radishes", "radish"}, {"olives", "olive"}, {"cheeses", "cheese"},
		{"Half & Half", "half-and-half"}, {"Ben & Jerry's", "ben and jerrys"}, {"asparagus", "Asparagus"},
	} {
		for _, n := range group {
			if Key(n) != Key(group[0]) {
				t.Errorf("Key(%q) = %q, but Key(%q) = %q", n, Key(n), group[0], Key(group[0]))
			}
		}
	}
	for _, p := range [][2]string{{"milk", "oat milk"}, {"pea", "pear"}, {"a", "b"}, {"!", "?"}} {
		if Key(p[0]) == Key(p[1]) {
			t.Errorf("%q and %q should differ", p[0], p[1])
		}
	}
}

func TestHas(t *testing.T) {
	if !Has(Key("Oat milk"), Key("milk")) || Has(Key("Milk"), Key("oat milk")) || Has(Key("buttermilk"), Key("milk")) || Has("x", "") {
		t.Error("Has should match whole words")
	}
}

func TestGuess(t *testing.T) {
	for name, want := range map[string]string{
		"Milk": "dairy", "2% milk": "dairy", "orange juice": "drinks", "Oranges": "produce", "frozen peas": "frozen",
		"hot dogs": "meat", "hot dog buns": "bakery", "dog food": "pets", "chicken stock": "pantry", "Chicken thighs": "meat",
		"peanut butter": "pantry", "ice cream": "frozen", "toilet paper": "household", "black beans": "pantry",
		"cherry tomatoes": "produce", "tomato sauce": "pantry", "dark chocolate": "snacks", "Eggs": "dairy",
		"toothpaste": "personal", "eggplant": "produce", "potato chips": "snacks", "canned corn": "pantry",
		"birthday card": Other, "": Other,
	} {
		if got := Guess(name); got != want {
			t.Errorf("Guess(%q) = %q, want %q", name, got, want)
		}
	}
	for s := range vocabulary {
		if Rank(s) < 0 {
			t.Errorf("no section %q", s)
		}
	}
}
