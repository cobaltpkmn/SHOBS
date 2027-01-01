package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExchange(t *testing.T) {
	var err error
	if app, err = newApp(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	loadCatalog()
	png := "\x89PNG\r\n\x1a\n0000"
	os.WriteFile(filepath.Join(app.dir, "images", "00000000000000aa.png"), []byte(png+"A"), 0o644)
	os.WriteFile(filepath.Join(app.dir, "perso", "logo.png"), []byte(png+"B"), 0o644)
	app.s.Password, app.s.Serials = "secret", map[string][]string{"UP1": {"868006C9"}}
	app.s.Groups = []*Group{{ID: "00000000000000a1", Name: "Quête", Game: "Noir"}}
	app.s.Zones = []*Zone{{ID: "00000000000000a2", Name: "Île", Repel: 30, Slots: []Slot{{"25", 62.5}}}}
	app.s.Hunts = []*Hunt{{ID: "00000000000000a3", Name: "Venipatte", Color: "#112233", Count: 980, Step: 1, Group: "00000000000000a1", Zone: "00000000000000a2", File: `C:\moi\c.txt`, Text: "Compteur",
		Consoles: []Console{{Source: "UP1", Img: "00000000000000aa.png", W: .5, H: .5, Threshold: 88}},
		Elements: []Element{{ID: "e", Slot: "00000000000000b1", Type: "image", Src: "perso/logo.png", Scale: 1, Opacity: 1}}}}
	b, err := exportBytes()
	if err != nil || bytes.Contains(b, []byte("secret")) {
		t.Fatal(err)
	}
	d, _, err := readExport(b)
	j, _ := json.Marshal(d)
	if err != nil || strings.Contains(string(j), "868006C9") || strings.Contains(string(j), "c.txt") {
		t.Fatal("donnée privée exportée", string(j))
	}
	// ajout sur la même installation : une copie, sans doubler le groupe ni le lieu
	if _, err := importBytes(b, false); err != nil || len(app.s.Hunts) != 2 || len(app.s.Groups) != 1 || len(app.s.Zones) != 1 || app.s.Hunts[1].ID == app.s.Hunts[0].ID || app.s.Hunts[1].Text != "" || app.s.Hunts[1].Zone != "00000000000000a2" {
		t.Fatal(err, app.s.Hunts)
	}
	// autre ordinateur, avec une autre image du même nom
	if app, err = newApp(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(app.dir, "perso", "logo.png"), []byte(png+"AUTRE"), 0o644)
	app.s.Hunts = []*Hunt{{ID: "00000000000000c1", Name: "À remplacer"}}
	if _, err := importBytes(b, true); err != nil || len(app.s.Hunts) != 1 {
		t.Fatal(err)
	}
	h := app.s.Hunts[0]
	got, _ := os.ReadFile(app.assetPath(h.Elements[0].Src))
	if h.ID != "00000000000000a3" || h.Count != 980 || h.Elements[0].Slot != "00000000000000b1" || string(got) != png+"B" || h.Elements[0].Src == "perso/logo.png" || app.s.Zones[0].Repel != 30 {
		t.Fatal(h, string(got))
	}
	if fs, _ := filepath.Glob(filepath.Join(app.dir, "sauvegardes", "avant-import-*.json")); len(fs) != 1 {
		t.Fatal("pas de copie de sécurité")
	}
	// fichier piégé : chemins hors du dossier, valeurs invalides
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for n, c := range map[string]string{"../evil.png": png, "perso/../../evil.png": png, "perso/x.exe": "MZ", "images/a.png": png,
		"shobs.json": `{"format":"shobs","hunts":[{"id":"x","name":"","color":"red;}","step":-5,"count":-1,"file":"C:\\Windows\\x.txt","consoles":[{"source":"UP1","img":"../../a.png","w":1,"h":1}],"elements":[{"type":"image","src":"../../secret"},{"type":"texte","text":"ok"}]}],"zones":[{"name":"z","slots":[{"id":"<b>","pct":5}]}]}`} {
		w, _ := z.Create(n)
		w.Write([]byte(c))
	}
	z.Close()
	n := len(app.s.Hunts)
	if _, err := importBytes(buf.Bytes(), false); err != nil {
		t.Fatal(err)
	}
	h = app.s.Hunts[n]
	if h.File != "" || h.Color != "#4fd98a" || h.Step != 1 || h.Count != 0 || len(h.Consoles) != 0 || len(h.Elements) != 1 || !slotRe.MatchString(h.ID) {
		t.Fatal(h)
	}
	if fs, _ := filepath.Glob(filepath.Join(app.dir, "..", "evil*")); len(fs) != 0 {
		t.Fatal("écriture hors du dossier")
	}
	for _, x := range []string{"", "pas un zip", `{"format":"shobs"}`} {
		if _, err := importBytes([]byte(x), true); err == nil || len(app.s.Hunts) != n+1 {
			t.Fatal("fichier invalide accepté", x)
		}
	}
}
