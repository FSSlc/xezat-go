package xezat

import (
	"github.com/fd00/xezat-go/internal/fsutil"

	"gopkg.in/yaml.v3"
)

// Config is the xezat configuration (~/.xezat/config.yml) merged over the defaults.
type Config map[string]any

// LoadConfig returns the default configuration, shallow-merged with the YAML
// file at path when path is not empty (Hash#merge! semantics).
func LoadConfig(path string) (Config, error) {
	conf := Config{
		"cygwin": map[string]any{"cygclassdir": "/usr/share/cygport/cygclass"},
		"xezat":  map[string]any{},
	}
	if path == "" {
		return conf, nil
	}
	data, err := fsutil.ReadFile(path)
	if err != nil {
		return nil, err
	}
	loaded := map[string]any{}
	if err := yaml.Unmarshal(data, &loaded); err != nil {
		return nil, err
	}
	for k, v := range loaded {
		conf[k] = v
	}
	return conf, nil
}

// Get returns conf[section][key] as a string.
func (c Config) Get(section, key string) (string, bool) {
	sec, ok := c[section].(map[string]any)
	if !ok {
		return "", false
	}
	v, ok := sec[key]
	if !ok || v == nil {
		return "", false
	}
	return toString(v), true
}
