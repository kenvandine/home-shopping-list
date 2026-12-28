package server

import (
	"bufio"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/kenvandine/home-shopping-list/internal/store"
)

type item = map[string]any

func start(t *testing.T) (call func(method, path, body string) (int, item), url string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "list.db"))
	if err != nil {
		t.Fatal(err)
	}
	closing := make(chan struct{})
	ts := httptest.NewServer((&Server{Name: "Test", Store: st, Closing: closing, Log: slog.New(slog.DiscardHandler),
		Web: fstest.MapFS{"index.html": {Data: []byte("hi")}}}).Handler())
	t.Cleanup(func() { close(closing); ts.Close(); st.Close() })
	return func(method, path, body string) (int, item) {
		t.Helper()
		req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return 0, nil
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		var v item
		if len(b) > 0 {
			if err := json.Unmarshal(b, &v); err != nil {
				t.Errorf("%s %s: %q is not JSON", method, path, b)
			}
		}
		return r.StatusCode, v
	}, ts.URL
}

func names(v item) string {
	var out []string
	for _, i := range v["items"].([]any) {
		out = append(out, i.(item)["name"].(string))
	}
	return strings.Join(out, ",")
}

func TestShoppingTrip(t *testing.T) {
	call, _ := start(t)
	add := func(body string, status int, result string) item {
		t.Helper()
		code, v := call("POST", "/api/v1/items", body)
		if code != status || v["result"] != result {
			t.Fatalf("adding %s: %d %v", body, code, v)
		}
		return v["item"].(item)
	}
	milk := add(`{"name":" Milk ","quantity":"2"}`, 201, "added")
	if milk["name"] != "Milk" || milk["section"] != "dairy" || milk["quantity"] != "2" {
		t.Fatalf("milk is %v", milk)
	}
	add(`{"name":"Oat milk"}`, 201, "added")
	add(`{"name":"Apples"}`, 201, "added")
	if again := add(`{"name":"milk"}`, 200, "exists"); again["id"] != milk["id"] || again["quantity"] != "2" {
		t.Fatalf("milk again is %v", again)
	}
	if _, v := call("GET", "/api/v1/items", ""); names(v) != "Apples,Milk,Oat milk" {
		t.Fatalf("list is %s", names(v))
	}
	for q, want := range map[string]string{"milks": "Milk", "oat": "Oat milk", "apple": "Apples", "beer": ""} {
		if _, v := call("GET", "/api/v1/items?name="+q, ""); names(v) != want {
			t.Errorf("%s matches %s", q, names(v))
		}
	}
	path := "/api/v1/items/" + milk["id"].(string)
	if code, v := call("PATCH", path, `{"checked":true}`); code != 200 || v["item"].(item)["checked"] != true {
		t.Fatalf("checking: %d %v", code, v)
	}
	if _, v := call("GET", "/api/v1/items?checked=false", ""); names(v) != "Apples,Oat milk" {
		t.Fatalf("to buy: %s", names(v))
	}
	add(`{"name":"milk","quantity":"3"}`, 200, "restored")
	if code, _ := call("PATCH", path, `{"name":"apple"}`); code != 409 {
		t.Errorf("renaming onto another item gave %d", code)
	}
	call("PATCH", path, `{"checked":true}`)
	if _, v := call("DELETE", "/api/v1/items?checked=true", ""); v["removed"] != 1.0 {
		t.Errorf("clearing gave %v", v)
	}
	if code, _ := call("DELETE", path, ""); code != 404 {
		t.Errorf("removing twice gave %d", code)
	}
	if _, v := call("DELETE", "/api/v1/items?all=true", ""); v["removed"] != 2.0 {
		t.Errorf("emptying gave %v", v)
	}
	if _, v := call("GET", "/api/v1/suggestions?q=mi", ""); len(v["suggestions"].([]any)) != 2 {
		t.Errorf("suggestions are %v", v)
	}
}

func TestRetriesAndMemory(t *testing.T) {
	call, _ := start(t)
	call("POST", "/api/v1/items", `{"id":"abc","name":"Mlk"}`)
	call("PATCH", "/api/v1/items/abc", `{"name":"Milk","section":"drinks"}`)
	if code, v := call("POST", "/api/v1/items", `{"id":"abc","name":"Mlk"}`); code != 200 || v["item"].(item)["name"] != "Milk" {
		t.Errorf("a repeated add gave %d %v", code, v)
	}
	if _, v := call("GET", "/api/v1/suggestions", ""); len(v["suggestions"].([]any)) != 1 {
		t.Errorf("the typo is still suggested: %v", v)
	}
	if code, _ := call("DELETE", "/api/v1/items/abc", ""); code != 204 {
		t.Errorf("removing gave %d", code)
	}
	if _, v := call("POST", "/api/v1/items", `{"name":"milk"}`); v["item"].(item)["section"] != "drinks" {
		t.Errorf("the chosen section was forgotten: %v", v)
	}
}

func TestBadRequests(t *testing.T) {
	call, url := start(t)
	call("POST", "/api/v1/items", `{"id":"abc","name":"Milk"}`)
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/v1/items", `{"name":"  "}`, 400},
		{"POST", "/api/v1/items", `{"nme":"x"}`, 400},
		{"POST", "/api/v1/items", `{"name":"x"} {}`, 400},
		{"POST", "/api/v1/items", `{"name":"x","section":"moon"}`, 400},
		{"POST", "/api/v1/items", `{"name":"` + strings.Repeat("x", 121) + `"}`, 400},
		{"POST", "/api/v1/items", `{"name":"` + strings.Repeat("x", 20000) + `"}`, 413},
		{"PATCH", "/api/v1/items/abc", `{"name":""}`, 400},
		{"PATCH", "/api/v1/items/nope", `{"checked":true}`, 404},
		{"GET", "/api/v1/items/nope", "", 404},
		{"GET", "/api/v1/items?checked=yes", "", 400},
		{"DELETE", "/api/v1/items", "", 400},
		{"DELETE", "/api/v1/items?checked=false", "", 400},
		{"PUT", "/api/v1/items", `{}`, 404},
	} {
		code, v := call(c.method, c.path, c.body)
		if code != c.want || v["error"] == nil {
			t.Errorf("%s %s %.40s: got %d %v, want %d", c.method, c.path, c.body, code, v, c.want)
		}
	}
	send := func(kind, origin string) int {
		req, _ := http.NewRequest("POST", url+"/api/v1/items", strings.NewReader(`{"name":"x"}`))
		req.Header.Set("Content-Type", kind)
		req.Header.Set("Origin", origin)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := send("application/json", "https://evil.example"); c != 403 {
		t.Errorf("another website got %d", c)
	}
	if c := send("text/plain", url); c != 400 {
		t.Errorf("text/plain got %d", c)
	}
	if c := send("application/json", url); c != 201 {
		t.Errorf("our own page got %d", c)
	}
}

func TestEvents(t *testing.T) {
	call, url := start(t)
	r, err := http.Get(url + "/api/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	lines := bufio.NewScanner(r.Body)
	next := func() string {
		for lines.Scan() {
			if d, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				return d
			}
		}
		return ""
	}
	if got := next(); got != `{"revision":0}` {
		t.Fatalf("first event is %s", got)
	}
	call("POST", "/api/v1/items", `{"name":"Milk"}`)
	if got := next(); got != `{"revision":1}` {
		t.Fatalf("second event is %s", got)
	}
}

func TestManyAtOnce(t *testing.T) {
	call, _ := start(t)
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if code, _ := call("POST", "/api/v1/items", `{"name":"eggs"}`); code != 200 && code != 201 {
				t.Errorf("got %d", code)
			}
		})
	}
	wg.Wait()
	if _, v := call("GET", "/api/v1/items", ""); names(v) != "eggs" {
		t.Errorf("list is %s", names(v))
	}
}
