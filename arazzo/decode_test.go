package main

import (
	"testing"

	"github.com/pb33f/go-yaml"
)

func TestDecodeValueRecurses(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("id: 42\n"), &node); err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeValue(map[string]any{"wrapper": []any{&node}})
	if err != nil {
		t.Fatal(err)
	}
	wrapper := decoded.(map[string]any)["wrapper"].([]any)[0].(map[string]any)
	if wrapper["id"] != 42 {
		t.Fatalf("decoded = %#v", decoded)
	}
}

func TestPointer(t *testing.T) {
	value := map[string]any{"a/b": []any{"x", map[string]any{"~c": 7}}}
	if got, ok := pointer(value, "/a~1b/1/~0c"); !ok || got != 7 {
		t.Fatalf("pointer = %v, %t", got, ok)
	}
	if _, ok := pointer(value, "/a~1b/9"); ok {
		t.Fatal("pointer found a missing index")
	}
}
