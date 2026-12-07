// Package config reads winkle's Config: which parts of the Update are on.
// The defaults are the parts that need no personal data, git and plain time. The Schedule is
// opt-in, because it describes the user's week.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// File is the Config's name in winkle's config dir.
const File = "config.yaml"

// Config says which parts of the Update are on.
type Config struct {
	// Git turns on the Git part.
	Git bool `yaml:"git"`
	// Time turns on the Time part: the date, time and zone on the first Look, and Gaps.
	Time bool `yaml:"time"`
	// Schedule reads schedule.yaml into the Time part: Periods, Day tags, Departures, the Blocks a
	// Gap spanned, Vacations, and the Schedule's timezone. It does nothing while Time is off.
	Schedule bool `yaml:"schedule"`
}

// Default is the Config without a file: git and plain time, no Schedule.
func Default() Config {
	return Config{Git: true, Time: true}
}

// Parse reads a Config from YAML over the defaults, so a key left out keeps its default.
// An unknown key is an error, so a typo never passes silently.
func Parse(data []byte) (Config, error) {
	cfg := Default()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Default(), fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

// Load reads dir/config.yaml. A missing file gives the defaults and no error. A broken file
// gives the defaults and the error, so a typo never turns a part on.
func Load(dir string) (Config, error) {
	path := filepath.Join(dir, File)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("read config: %w", err)
	}
	cfg, err := Parse(data)
	if err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// ErrUnknownKey means a key the Config does not have.
var ErrUnknownKey = errors.New("unknown key")

// Keys lists the Config's keys in field order, read from its yaml tags, so a field added to the
// struct is a key everywhere with no second list to keep in step.
func Keys() []string {
	t := reflect.TypeFor[Config]()
	keys := make([]string, 0, t.NumField())
	for field := range t.Fields() {
		keys = append(keys, field.Tag.Get("yaml"))
	}
	return keys
}

// Get returns one key's value.
func (c *Config) Get(key string) (bool, error) {
	f, err := c.field(key)
	if err != nil {
		return false, err
	}
	return f.Bool(), nil
}

// Set changes one key's value.
func (c *Config) Set(key string, value bool) error {
	f, err := c.field(key)
	if err != nil {
		return err
	}
	f.SetBool(value)
	return nil
}

func (c *Config) field(key string) (reflect.Value, error) {
	v := reflect.ValueOf(c).Elem()
	for i := range v.NumField() {
		if v.Type().Field(i).Tag.Get("yaml") == key {
			return v.Field(i), nil
		}
	}
	return reflect.Value{}, fmt.Errorf("%w %q (keys: %s)", ErrUnknownKey, key, strings.Join(Keys(), ", "))
}

// ParseBool reads a value for a key: true or false, the one spelling the CLI writes back.
func ParseBool(s string) (bool, error) {
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("value %q: want true or false", s)
}

// LoadWithSources reads dir/config.yaml like Load, and also returns the file's path and the keys
// the file states, so a reader can tell a value from the file from a default. Unlike Load, a
// broken file is an error with no fallback, because the caller is a person looking at the file.
func LoadWithSources(dir string) (Config, string, map[string]bool, error) {
	path := filepath.Join(dir, File)
	set := map[string]bool{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), path, set, nil
	}
	if err != nil {
		return Config{}, path, nil, fmt.Errorf("read config: %w", err)
	}
	cfg, err := Parse(data)
	if err != nil {
		return Config{}, path, nil, fmt.Errorf("%s: %w", path, err)
	}
	var stated map[string]any
	if err := yaml.Unmarshal(data, &stated); err != nil {
		return Config{}, path, nil, fmt.Errorf("%s: %w", path, err)
	}
	for k := range stated {
		set[k] = true
	}
	return cfg, path, set, nil
}

// SetValue writes one key's value into dir/config.yaml, creating the file and dir when missing.
// It edits the file's YAML node tree, so comments and the other keys survive; yaml.v3 may
// normalize the spacing of the lines it rewrites.
func SetValue(dir, key, value string) error {
	b, err := ParseBool(value)
	if err != nil {
		return err
	}
	cfg := Default()
	if err := cfg.Set(key, b); err != nil {
		return err
	}

	path := filepath.Join(dir, File)
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read config: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	// A missing, empty or comments-only file has no mapping, and yaml.v3 has no node to hang the
	// comments on, so the new line is appended to the text as it is.
	if len(doc.Content) == 0 {
		out := data
		if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		return writeAtomic(dir, path, append(out, key+": "+value+"\n"...))
	}
	mapping := doc.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: want a mapping of keys to values", path)
	}
	setScalar(mapping, key, value)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	// The edit must leave a file the hook can read, or the next prompt would fall back silently.
	if _, err := Parse(buf.Bytes()); err != nil {
		return fmt.Errorf("refusing to write a config that would not parse: %w", err)
	}
	return writeAtomic(dir, path, buf.Bytes())
}

// setScalar sets key to a bool value in a mapping node, in place when the key exists, so the
// value's own comments stay, and appended otherwise.
func setScalar(mapping *yaml.Node, key, value string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			v := mapping.Content[i+1]
			v.Kind, v.Tag, v.Value, v.Style, v.Content = yaml.ScalarNode, "!!bool", value, 0, nil
			return
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: value},
	)
}

func writeAtomic(dir, path string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, File+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write temp config: %w", errors.Join(werr, cerr))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}
