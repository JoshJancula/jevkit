// Package yamlutil decodes owned YAML configuration with unknown-field checks.
package yamlutil

import (
	"bytes"

	"gopkg.in/yaml.v3"
)

func Decode(raw []byte, dst any) error {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	return dec.Decode(dst)
}
