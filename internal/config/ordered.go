package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Ordered is a YAML map that keeps the order keys were written in, so the
// sidebar and `init` output follow the file rather than Go's random map order.
type Ordered[T any] struct {
	Keys   []string
	Values map[string]T
}

func (o *Ordered[T]) Get(key string) (T, bool) {
	v, ok := o.Values[key]
	return v, ok
}

func (o *Ordered[T]) Set(key string, v T) {
	if o.Values == nil {
		o.Values = map[string]T{}
	}
	if _, exists := o.Values[key]; !exists {
		o.Keys = append(o.Keys, key)
	}
	o.Values[key] = v
}

func (o *Ordered[T]) Len() int { return len(o.Keys) }

func (o *Ordered[T]) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: expected a map of names", n.Line)
	}
	o.Keys = nil
	o.Values = map[string]T{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		var v T
		if err := n.Content[i+1].Decode(&v); err != nil {
			return err
		}
		if _, dup := o.Values[k.Value]; dup {
			return fmt.Errorf("line %d: %q is listed twice", k.Line, k.Value)
		}
		o.Keys = append(o.Keys, k.Value)
		o.Values[k.Value] = v
	}
	return nil
}

func (o Ordered[T]) MarshalYAML() (any, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range o.Keys {
		var v yaml.Node
		if err := v.Encode(o.Values[k]); err != nil {
			return nil, err
		}
		n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, &v)
	}
	return n, nil
}

func (o Ordered[T]) IsZero() bool { return len(o.Keys) == 0 }
