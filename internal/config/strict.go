package config

import (
	"fmt"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// unknownKeys finds keys the config doesn't have, at any depth, with their
// line and the closest real key. The YAML decoder only checks the top level
// itself: below an ordered map (databases, tables, columns) it would let a
// typo such as "lable" pass silently.
func unknownKeys(text string) []error {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	var errs []error
	walkKeys(doc.Content[0], reflect.TypeOf(Config{}), "", &errs)
	return errs
}

func walkKeys(n *yaml.Node, t reflect.Type, path string, errs *[]error) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	switch {
	case t == reflect.TypeOf(Option{}):
		return
	case t.Kind() == reflect.Slice && n.Kind == yaml.SequenceNode:
		for _, item := range n.Content {
			walkKeys(item, t.Elem(), path, errs)
		}
	case t.Kind() == reflect.Struct && strings.HasPrefix(t.Name(), "Ordered[") && n.Kind == yaml.MappingNode:
		elem := t.Field(1).Type.Elem() // Values map[string]T
		for i := 0; i+1 < len(n.Content); i += 2 {
			walkKeys(n.Content[i+1], elem, join(path, n.Content[i].Value), errs)
		}
	case t.Kind() == reflect.Struct && n.Kind == yaml.MappingNode:
		fields := map[string]reflect.Type{}
		var names []string
		for i := 0; i < t.NumField(); i++ {
			key, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
			if key != "" && key != "-" {
				fields[key] = t.Field(i).Type
				names = append(names, key)
			}
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			ft, ok := fields[k.Value]
			if !ok {
				msg := fmt.Sprintf("line %d: %s isn't a setting", k.Line, join(path, k.Value))
				if near := closest(k.Value, names); near != "" {
					msg += fmt.Sprintf(" (did you mean %s?)", near)
				}
				*errs = append(*errs, fmt.Errorf("%s", msg))
				continue
			}
			walkKeys(n.Content[i+1], ft, join(path, k.Value), errs)
		}
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// closest is the name within two edits of s, if any.
func closest(s string, names []string) string {
	best, bestD := "", 3
	for _, n := range names {
		if d := distance(s, n); d < bestD {
			best, bestD = n, d
		}
	}
	return best
}

func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
