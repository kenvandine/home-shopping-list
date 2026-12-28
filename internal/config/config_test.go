package config

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadAndEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	c := Default()
	for k, v := range map[string]string{"port": "8200", "list-name": " Groceries ", "listen": ""} {
		if err := c.Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HSL_PORT", "8300")
	got, err := Load(path)
	if err != nil || got.Port != 8300 || got.ListName != "Groceries" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestBadSettings(t *testing.T) {
	for k, v := range map[string]string{"port": "99999", "listen": "nowhere", "colour": "red"} {
		c := Default()
		if c.Set(k, v) == nil && c.Validate() == nil {
			t.Errorf("%s=%s was accepted", k, v)
		}
	}
	c := Default()
	if c.Set("port", "http") == nil {
		t.Error("port=http was accepted")
	}
}
