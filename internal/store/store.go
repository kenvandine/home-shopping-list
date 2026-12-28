// Package store keeps the shopping list in SQLite, with a memory of what has
// been bought before.
package store

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite" // database driver

	"github.com/kenvandine/home-shopping-list/internal/grocery"
)

const schema = `
CREATE TABLE IF NOT EXISTS item (
	id       TEXT PRIMARY KEY,
	key      TEXT NOT NULL UNIQUE, -- grocery.Key(name), so nothing is listed twice
	name     TEXT NOT NULL,
	quantity TEXT NOT NULL,
	section  TEXT NOT NULL,
	checked  INTEGER NOT NULL,
	created  INTEGER NOT NULL, -- milliseconds
	updated  INTEGER NOT NULL
);
-- What has been on the list, for suggestions and remembered sections.
CREATE TABLE IF NOT EXISTS history (
	key     TEXT PRIMARY KEY,
	name    TEXT NOT NULL,
	section TEXT NOT NULL DEFAULT '', -- only when someone chose it
	uses    INTEGER NOT NULL,
	last    INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS revision (n INTEGER NOT NULL);
INSERT INTO revision SELECT 0 WHERE NOT EXISTS (SELECT 1 FROM revision);
`

// Item is one line of the list.
type Item struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Quantity string    `json:"quantity"`
	Section  string    `json:"section"`
	Checked  bool      `json:"checked"`
	Created  time.Time `json:"created_at"`
	Updated  time.Time `json:"updated_at"`

	key string
}

// New is an item to add. Only Name is required.
type New struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Quantity *string `json:"quantity"`
	Section  string  `json:"section"`
	Checked  bool    `json:"checked"`
}

// Change holds the fields to change; nil leaves one alone.
type Change struct {
	Name     *string `json:"name"`
	Quantity *string `json:"quantity"`
	Section  *string `json:"section"`
	Checked  *bool   `json:"checked"`
}

// Result says what Add did.
type Result string

// What Add can do.
const (
	Added    Result = "added"
	Exists   Result = "exists"   // it was already on the list
	Restored Result = "restored" // it was checked off, and now is not
)

// ErrNotFound means there is no item with that id.
var ErrNotFound = errors.New("there is no such item on the list")

// Invalid is a request that makes no sense.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// Conflict is a change that would list something twice.
type Conflict struct{ Name string }

func (e Conflict) Error() string { return fmt.Sprintf("%s is already on the list", e.Name) }

// Store is safe for concurrent use.
type Store struct {
	db *sql.DB

	mu       sync.Mutex
	watchers map[chan int64]struct{}
}

// Open opens or creates the database at path.
func Open(path string) (*Store, error) {
	q := url.Values{"_pragma": {"journal_mode(WAL)", "synchronous(FULL)", "busy_timeout(10000)"}}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // a household does not need more, and this orders the writes
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	return &Store{db: db, watchers: map[chan int64]struct{}{}}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Watch returns a channel that gets the newest revision after changes. A slow
// reader misses intermediate ones. Call stop when done.
func (s *Store) Watch() (ch <-chan int64, stop func()) {
	c := make(chan int64, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchers[c] = struct{}{}
	return c, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, c)
	}
}

func (s *Store) announce(rev int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.watchers {
		select {
		case <-c: // replace one that has not been read
		default:
		}
		c <- rev
	}
}

// write runs f in a transaction. If f says that it changed something, the
// revision goes up and watchers hear of it.
func (s *Store) write(f func(tx *sql.Tx) (changed bool, err error)) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	changed, err := f(tx)
	if err != nil || !changed {
		return err
	}
	var rev int64
	if err := tx.QueryRow("UPDATE revision SET n = n + 1 RETURNING n").Scan(&rev); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.announce(rev)
	return nil
}

const columns = "SELECT id, key, name, quantity, section, checked, created, updated FROM item "

func scan(r interface{ Scan(...any) error }) (it Item, err error) {
	var created, updated int64
	err = r.Scan(&it.ID, &it.key, &it.Name, &it.Quantity, &it.Section, &it.Checked, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	it.Created, it.Updated = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	return it, err
}

// List returns every item in the order of the shop's sections, and the
// revision they belong to.
func (s *Store) List() (items []Item, rev int64, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	if err := tx.QueryRow("SELECT n FROM revision").Scan(&rev); err != nil {
		return nil, 0, err
	}
	r, err := tx.Query(columns + "ORDER BY created, id")
	if err != nil {
		return nil, 0, err
	}
	defer r.Close()
	items = []Item{}
	for r.Next() {
		it, err := scan(r)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	slices.SortStableFunc(items, func(a, b Item) int { return grocery.Rank(a.Section) - grocery.Rank(b.Section) })
	return items, rev, r.Err()
}

// Match picks the items that name refers to: those with the same name if there
// are any, otherwise those that contain all of its words.
func Match(items []Item, name string) []Item {
	q := grocery.Key(name)
	same, has := []Item{}, []Item{}
	for _, it := range items {
		if it.key == q {
			same = append(same, it)
		} else if grocery.Has(it.key, q) {
			has = append(has, it)
		}
	}
	if len(same) > 0 {
		return same
	}
	return has
}

// Get returns one item.
func (s *Store) Get(id string) (Item, error) { return scan(s.db.QueryRow(columns+"WHERE id=?", id)) }

func text(field, v string, limit int) (string, error) {
	v = strings.Join(strings.Fields(v), " ")
	if !utf8.ValidString(v) {
		return "", Invalid(field + " must be UTF-8 text")
	}
	if utf8.RuneCountInString(v) > limit {
		return "", Invalid(fmt.Sprintf("%s is longer than %d characters", field, limit))
	}
	return v, nil
}

func itemName(v string) (string, error) {
	v, err := text("name", v, 120)
	if err == nil && v == "" {
		err = Invalid("name is required")
	}
	return v, err
}

func section(v string) error {
	if grocery.Rank(v) < 0 {
		return Invalid(fmt.Sprintf("there is no section %q; GET /api/v1/sections lists them", v))
	}
	return nil
}

// Add puts something on the list. If it is there already, that item is
// returned, back on the list if it had been checked off.
func (s *Store) Add(n New) (it Item, res Result, err error) {
	if n.Name, err = itemName(n.Name); err != nil {
		return
	}
	if n.Quantity != nil {
		if *n.Quantity, err = text("quantity", *n.Quantity, 60); err != nil {
			return
		}
	}
	if n.Section != "" {
		if err = section(n.Section); err != nil {
			return
		}
	}
	if len(n.ID) > 64 {
		return it, "", Invalid("id is longer than 64 characters")
	}
	if n.ID == "" {
		n.ID = rand.Text()
	}
	key, now := grocery.Key(n.Name), time.Now()
	err = s.write(func(tx *sql.Tx) (bool, error) {
		// A repeated id is the same request sent again, even if the item has
		// been renamed since.
		it, err = scan(tx.QueryRow(columns+"WHERE key=? OR id=? ORDER BY key=? DESC LIMIT 1", key, n.ID, key))
		if err == nil {
			res = Exists
			old := it
			if n.Quantity != nil {
				it.Quantity = *n.Quantity
			}
			if n.Section != "" {
				it.Section = n.Section
			}
			if it.Checked && !n.Checked {
				it.Checked, res = false, Restored
				if err := remember(tx, it, now); err != nil {
					return false, err
				}
			}
			if it == old {
				return false, nil
			}
			return true, save(tx, &it, now)
		}
		if !errors.Is(err, ErrNotFound) {
			return false, err
		}
		res = Added
		it = Item{ID: n.ID, key: key, Name: n.Name, Section: n.Section, Checked: n.Checked}
		if n.Quantity != nil {
			it.Quantity = *n.Quantity
		}
		if it.Section == "" {
			err := tx.QueryRow("SELECT section FROM history WHERE key=?", key).Scan(&it.Section)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return false, err
			}
			if it.Section == "" {
				it.Section = grocery.Guess(it.Name)
			}
		}
		it.Created = now
		if err := remember(tx, it, now); err != nil {
			return false, err
		}
		if n.Section != "" {
			if err := choose(tx, it); err != nil {
				return false, err
			}
		}
		return true, save(tx, &it, now)
	})
	return it, res, err
}

func save(tx *sql.Tx, it *Item, now time.Time) error {
	it.Created = it.Created.UTC().Truncate(time.Millisecond)
	it.Updated = now.UTC().Truncate(time.Millisecond)
	_, err := tx.Exec(`INSERT INTO item (id, key, name, quantity, section, checked, created, updated) VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT (id) DO UPDATE SET key=excluded.key, name=excluded.name, quantity=excluded.quantity,
			section=excluded.section, checked=excluded.checked, updated=excluded.updated`,
		it.ID, it.key, it.Name, it.Quantity, it.Section, it.Checked, it.Created.UnixMilli(), it.Updated.UnixMilli())
	return err
}

func remember(tx *sql.Tx, it Item, now time.Time) error {
	_, err := tx.Exec(`INSERT INTO history (key, name, uses, last) VALUES (?,?,1,?)
		ON CONFLICT (key) DO UPDATE SET name=excluded.name, uses=uses+1, last=excluded.last`, it.key, it.Name, now.UnixMilli())
	return err
}

// choose remembers a section that a person picked.
func choose(tx *sql.Tx, it Item) error {
	_, err := tx.Exec("UPDATE history SET section=? WHERE key=?", it.Section, it.key)
	return err
}

// Update changes an item.
func (s *Store) Update(id string, c Change) (it Item, err error) {
	if c.Name != nil {
		if *c.Name, err = itemName(*c.Name); err != nil {
			return
		}
	}
	if c.Quantity != nil {
		if *c.Quantity, err = text("quantity", *c.Quantity, 60); err != nil {
			return
		}
	}
	if c.Section != nil {
		if err = section(*c.Section); err != nil {
			return
		}
	}
	now := time.Now()
	err = s.write(func(tx *sql.Tx) (bool, error) {
		if it, err = scan(tx.QueryRow(columns+"WHERE id=?", id)); err != nil {
			return false, err
		}
		old := it
		if c.Name != nil {
			it.Name, it.key = *c.Name, grocery.Key(*c.Name)
		}
		if c.Quantity != nil {
			it.Quantity = *c.Quantity
		}
		if c.Section != nil {
			it.Section = *c.Section
		}
		if c.Checked != nil {
			it.Checked = *c.Checked
		}
		if it == old {
			return false, nil
		}
		if it.key != old.key {
			other, err := scan(tx.QueryRow(columns+"WHERE key=?", it.key))
			if err == nil {
				return false, Conflict{other.Name}
			}
			if !errors.Is(err, ErrNotFound) {
				return false, err
			}
			// Most renames fix a typo, which should not be suggested again.
			if _, err := tx.Exec("DELETE FROM history WHERE key=? AND uses<=1", old.key); err != nil {
				return false, err
			}
			if err := remember(tx, it, now); err != nil {
				return false, err
			}
		} else if it.Name != old.Name {
			if _, err := tx.Exec("UPDATE history SET name=? WHERE key=?", it.Name, it.key); err != nil {
				return false, err
			}
		}
		if it.Section != old.Section {
			if err := choose(tx, it); err != nil {
				return false, err
			}
		}
		return true, save(tx, &it, now)
	})
	return it, err
}

// Remove takes an item off the list.
func (s *Store) Remove(id string) error {
	n, err := s.remove("id=?", id)
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// Clear removes the checked items, or everything.
func (s *Store) Clear(all bool) (int64, error) { return s.remove("checked OR ?", all) }

func (s *Store) remove(where string, arg any) (n int64, err error) {
	err = s.write(func(tx *sql.Tx) (bool, error) {
		r, err := tx.Exec("DELETE FROM item WHERE "+where, arg)
		if err != nil {
			return false, err
		}
		n, err = r.RowsAffected()
		return n > 0, err
	})
	return n, err
}

// Suggestion is something that has been on the list before.
type Suggestion struct {
	Name    string `json:"name"`
	Section string `json:"section"`
}

// Suggest lists past items that have a word starting with each word of q, most
// used first.
func (s *Store) Suggest(q string, limit int) ([]Suggestion, error) {
	r, err := s.db.Query("SELECT name, section FROM history ORDER BY uses DESC, last DESC")
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []Suggestion{}
	want := strings.Fields(strings.ToLower(q))
	for len(out) < limit && r.Next() {
		var g Suggestion
		if err := r.Scan(&g.Name, &g.Section); err != nil {
			return nil, err
		}
		words := strings.Fields(strings.ToLower(g.Name))
		if slices.ContainsFunc(want, func(w string) bool {
			return !slices.ContainsFunc(words, func(h string) bool { return strings.HasPrefix(h, w) })
		}) {
			continue
		}
		if g.Section == "" {
			g.Section = grocery.Guess(g.Name)
		}
		out = append(out, g)
	}
	return out, r.Err()
}
