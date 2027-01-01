package main

import (
	"fmt"
	"testing"
)

// un groupe masqué partagé avec la scène principale, et un groupe où une console est visible.
func TestVedette(t *testing.T) {
	yes := true
	w := func(id int, n string, on bool) visItem {
		return visItem{ID: id, Name: n, Kind: "window_capture", On: on}
	}
	cs := []container{
		{"Solo", 0, true, []visItem{{ID: 1, Name: "Écrans", Group: &yes}, {ID: 2, Name: "Écrans 2", On: true, Group: &yes}, {ID: 3, Name: "webcam", Kind: "dshow_input", On: true}}},
		{"Écrans", 1, false, []visItem{w(1, "UP4", true), w(2, "UP3", true), w(3, "UP2", true), w(4, "UP1", true)}},
		{"Écrans 2", 2, true, []visItem{w(1, "UP4", true), w(2, "UP3", false), w(3, "UP2", false), w(4, "UP1", false)}},
	}
	got, err := planVedette(cs, "UP2", map[string]bool{"UP1": true, "UP2": true, "UP3": true, "UP4": true})
	if s := fmt.Sprint(got); err != nil || s != "[{Écrans 2 1 false} {Écrans 2 3 true}]" {
		t.Fatal(s, err)
	}
	if _, err := planVedette(cs, "UP9", nil); err == nil {
		t.Fatal("console absente acceptée")
	}
}
