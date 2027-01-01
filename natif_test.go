package main

import (
	"image"
	"image/color"
	"reflect"
	"testing"
)

func TestContourEtPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	f := effect{scale: 3, opacity: 1, line: 3, col: color.NRGBA{255, 255, 255, 255}}
	o := f.apply(src)
	p := 5
	if o.Rect.Dx() != 6+2*p || o.NRGBAAt(p, p) != (color.NRGBA{255, 0, 0, 255}) || o.NRGBAAt(p+2, p+2).R != 255 || o.NRGBAAt(p-3, p).G != 255 || o.NRGBAAt(p-4, p).A != 0 || o.NRGBAAt(p+5, p+5).A == 0 {
		t.Fatal(o.Rect, o.NRGBAAt(p, p), o.NRGBAAt(p-3, p))
	}
}

func win(id string) string { return "DS Capture - Top  #3A#3A  [" + id + "]:c:3ds_capture.exe" }

func TestAssign(t *testing.T) {
	up := func(n, id string) winSource { return winSource{Name: n, Window: win(id), Locked: true} }
	all := []winSource{up("UP1", "aaaa"), up("UP2", "bbbb"), up("UP3", "868006C9"), up("UP4", "dddd")}
	known := map[string][]string{"UP1": {"[aaaa]"}, "UP2": {"[bbbb]"}, "UP3": {"[868006C9]"}, "UP4": {"[dddd]"}}
	check := func(wins []string, want map[string]string) {
		t.Helper()
		if got := assign(all, wins, known); !reflect.DeepEqual(got, want) {
			t.Fatal(got, want)
		}
	}
	check([]string{win("aaaa"), win("bbbb"), win("868006C9"), win("dddd")}, map[string]string{}) // rien à faire
	check([]string{win("1111")}, map[string]string{"UP1": win("1111")})                          // première relancée
	// toutes relancées, UP3 a gardé son numéro
	check([]string{win("1111"), win("868006C9"), win("2222"), win("4444")}, map[string]string{"UP1": win("1111"), "UP2": win("2222"), "UP4": win("4444")})
	// l'écran du bas n'est jamais donné à une source du haut
	check([]string{"DS Capture - Bottom  #3A#3A  [1111]:c:3ds_capture.exe"}, map[string]string{})
	// les quatre sources sur la même fenêtre : les trois autres sont réparties
	same := []winSource{up("UP1", "aaaa"), up("UP2", "aaaa"), up("UP3", "aaaa")}
	if got := assign(same, []string{win("aaaa"), win("2222"), win("3333")}, nil); !reflect.DeepEqual(got, map[string]string{"UP2": win("2222"), "UP3": win("3333")}) {
		t.Fatal(got)
	}
}

func TestWindowStarts(t *testing.T) { windowStarts(); windowStarts() } // ne doit pas planter sous Windows
