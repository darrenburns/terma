package terma

import (
	"slices"
	"testing"
)

type shortcutList []Keybind

func (s shortcutList) Build(BuildContext) Widget { return Text{} }
func (s shortcutList) Keybinds() []Keybind       { return s }

func TestActiveKeybindPrefixes(t *testing.T) {
	action := func() {}
	list := shortcutList{
		{Key: "g", Action: action},
		{Key: "g g", Action: action},
		{Key: "g\tg\u2003x", Action: action},
		{Key: "G", Action: action},
		{Key: "go", Action: action},
		{Key: " ", Action: action},
		{Key: "space f", Action: action},
		{Key: "ctrl+k", Name: "Window"},
		{Key: "ctrl+k  s", Action: action},
		{Key: "\t ", Action: action},
		{Key: "end", Action: action},
	}
	fm := NewFocusManager()
	fm.SetRootWidget(list)
	check := func(want []string) {
		t.Helper()
		var keys []string
		for _, kb := range fm.ActiveKeybinds() {
			keys = append(keys, kb.Key)
		}
		if !slices.Equal(keys, want) {
			t.Fatalf("active keys = %q, want %q", keys, want)
		}
	}
	check([]string{"g\tg\u2003x", "G", "go", " ", "space f", "ctrl+k", "ctrl+k  s", "end"})
	// A widget can change its bindings without changing its identity.
	list[2].Key = "x"
	check([]string{"g g", "x", "G", "go", " ", "space f", "ctrl+k", "ctrl+k  s", "end"})
}

func BenchmarkActiveShortcuts(b *testing.B) {
	var list shortcutList
	for _, key := range "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		list = append(list, Keybind{Key: string(key), Action: func() {}})
	}
	fm := NewFocusManager()
	fm.SetRootWidget(list)
	b.ReportAllocs()
	for b.Loop() {
		fm.ActiveKeybinds()
	}
}
