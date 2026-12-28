// Package config loads settings from a JSON file, with environment overrides.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"strconv"
	"strings"
)

// Config is everything the service can be told.
type Config struct {
	Listen string `json:"listen"`
	Port   int    `json:"port"`
	// ListName is the title of the page and the name of the installed app.
	ListName string `json:"list-name"`
}

// Default returns the settings used when nothing is configured.
func Default() Config { return Config{Port: 8100, ListName: "Shopping list"} }

// Keys lists the setting names, which are also the snap option names.
var Keys = []string{"listen", "port", "list-name"}

// Set assigns a setting from text. Empty text leaves the default alone.
func (c *Config) Set(key, val string) error {
	val = strings.TrimSpace(val)
	if val == "" {
		return nil
	}
	switch key {
	case "listen":
		c.Listen = val
	case "port":
		n, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("port must be a whole number, not %q", val)
		}
		c.Port = n
	case "list-name":
		c.ListName = val
	default:
		return fmt.Errorf("unknown setting %q", key)
	}
	return nil
}

// Validate explains the first problem found.
func (c Config) Validate() error {
	if c.Listen != "" && net.ParseIP(c.Listen) == nil {
		return fmt.Errorf("listen must be an IP address, not %q", c.Listen)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535, not %d", c.Port)
	}
	return nil
}

// Load reads path if it exists, then applies HSL_* environment variables, such
// as HSL_PORT or HSL_LIST_NAME.
func Load(path string) (Config, error) {
	c := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return c, err
		default:
			if err := json.Unmarshal(b, &c); err != nil {
				return c, fmt.Errorf("%s: %w", path, err)
			}
		}
	}
	for _, k := range Keys {
		if err := c.Set(k, os.Getenv("HSL_"+strings.ToUpper(strings.ReplaceAll(k, "-", "_")))); err != nil {
			return c, err
		}
	}
	return c, c.Validate()
}

// Save writes c for Load to read.
func (c Config) Save(path string) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
