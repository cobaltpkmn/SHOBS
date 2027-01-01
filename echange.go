package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Exporter et importer ses shasses : un fichier .shobs (un zip) avec les shasses, les groupes, les lieux et leurs images.
// Le mot de passe d'OBS, les numéros des consoles et les chemins de fichiers de l'ordinateur n'y sont jamais mis.

type exportData struct {
	Format string   `json:"format"` // "shobs"
	Made   string   `json:"made"`   // version de SHOBS
	Groups []*Group `json:"groups"`
	Zones  []*Zone  `json:"zones"`
	Hunts  []*Hunt  `json:"hunts"`
	Common *Hunt    `json:"common,omitempty"`
	Scene  string   `json:"shinyScene,omitempty"`
}

var gameRe = regexp.MustCompile(`^[\p{L}\p{N} .,’':-]{0,40}$`)

func exportBytes() ([]byte, error) {
	app.mu.Lock()
	j, err := json.Marshal(exportData{"shobs", version, app.s.Groups, app.s.Zones, app.s.Hunts, app.s.Common, app.s.ShinyScene})
	app.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var d exportData // copie indépendante
	if err := json.Unmarshal(j, &d); err != nil {
		return nil, err
	}
	want := map[string]string{}
	all := slices.Clone(d.Hunts)
	if d.Common != nil {
		all = append(all, d.Common)
	}
	for _, h := range all {
		h.File = ""
		for _, c := range h.Consoles {
			if imgRe.MatchString(c.Img) {
				want["images/"+c.Img] = filepath.Join(app.dir, "images", c.Img)
			}
		}
		for _, e := range h.Elements {
			if strings.HasPrefix(e.Src, "perso/") && fileRe.MatchString(e.Src[6:]) {
				want[e.Src] = app.assetPath(e.Src)
			}
		}
	}
	for _, g := range d.Groups {
		g.Assets = nil
	}
	if j, err = json.MarshalIndent(d, "", " "); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("shobs.json")
	w.Write(j)
	for n, p := range want {
		if b, err := os.ReadFile(p); err == nil {
			w, _ := z.Create(n)
			w.Write(b)
		}
	}
	err = z.Close() // écrit la table du zip : à faire avant de lire le résultat
	return buf.Bytes(), err
}

// exportFile écrit l'export dans Téléchargements (ou à côté des données) et ouvre le dossier.
func exportFile() (string, error) {
	b, err := exportBytes()
	if err != nil {
		return "", err
	}
	dir := ""
	if home, err := os.UserHomeDir(); err == nil {
		if i, err := os.Stat(filepath.Join(home, "Downloads")); err == nil && i.IsDir() {
			dir = filepath.Join(home, "Downloads")
		}
	}
	if dir == "" {
		dir = filepath.Join(app.dir, "exports")
		os.MkdirAll(dir, 0o755)
	}
	name := "SHOBS-" + time.Now().Format("2006-01-02")
	for i := 1; ; i++ {
		n := name + ".shobs"
		if i > 1 {
			n = fmt.Sprintf("%s-%d.shobs", name, i)
		}
		f, err := os.OpenFile(filepath.Join(dir, n), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if os.IsExist(err) && i < 1000 {
			continue
		}
		if err != nil {
			return "", errors.New("Impossible d'écrire le fichier dans « " + dir + " ».")
		}
		_, err = f.Write(b)
		if e := f.Close(); err == nil {
			err = e
		}
		openFolder(dir)
		return n, err
	}
}

var errImport = errors.New("Ce fichier n'est pas un export SHOBS, ou il est abîmé. Rien n'a été importé.")

// readExport lit et contrôle un fichier reçu : il peut venir de n'importe qui.
func readExport(b []byte) (*exportData, map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) > 5000 {
		return nil, nil, errImport
	}
	var d exportData
	imgs, total := map[string][]byte{}, 0
	for _, f := range z.File {
		p, n, _ := strings.Cut(f.Name, "/")
		if f.Name != "shobs.json" && !(p == "images" && imgRe.MatchString(n)) && !(p == "perso" && fileRe.MatchString(n)) {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, nil, errImport
		}
		c, err := io.ReadAll(io.LimitReader(r, 25<<20+1))
		r.Close()
		if total += len(c); err != nil || len(c) > 25<<20 || total > 500<<20 {
			return nil, nil, errImport
		}
		if f.Name == "shobs.json" {
			if json.Unmarshal(c, &d) != nil || d.Format != "shobs" {
				return nil, nil, errImport
			}
		} else if strings.HasPrefix(http.DetectContentType(c), "image/") {
			imgs[f.Name] = c
		}
	}
	if d.Format == "" {
		return nil, nil, errImport
	}
	return &d, imgs, nil
}

func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

func cleanHunt(h *Hunt) {
	if h.Name = cut(h.Name, 60); h.Name == "" {
		h.Name = "Shiny"
	}
	if !colRe.MatchString(h.Color) {
		h.Color = "#4fd98a"
	}
	h.File, h.Method, h.Text = "", cut(h.Method, 40), cut(h.Text, 200)
	h.Count, h.Step, h.Odds = min(99999999, max(0, h.Count)), min(1000, max(1, h.Step)), min(10000000, max(0, h.Odds))
	h.Timed = min(99999999, max(0, h.Timed))
	clean(&h.Pause, 0, 600)
	clean(&h.Elapsed, 0, 1e9)
	h.Consoles = slices.DeleteFunc(h.Consoles, func(c Console) bool {
		return c.Source == "" || !imgRe.MatchString(c.Img) || !(c.X >= 0 && c.Y >= 0 && c.W > 0 && c.H > 0 && c.X+c.W <= 1.01 && c.Y+c.H <= 1.01)
	})
	if h.Consoles == nil {
		h.Consoles = []Console{}
	}
	for i := range h.Consoles {
		h.Consoles[i].Source = cut(h.Consoles[i].Source, 200)
		h.Consoles[i].Threshold = min(99, max(50, h.Consoles[i].Threshold))
	}
}

func cleanZone(z *Zone) bool {
	z.Name = cut(z.Name, 80)
	z.Slots = slices.DeleteFunc(z.Slots, func(s Slot) bool { return !slotIDRe.MatchString(s.ID) })
	if z.Slots == nil {
		z.Slots = []Slot{}
	}
	for i := range z.Slots {
		clean(&z.Slots[i].Pct, 0, 100)
	}
	z.Repel = min(100, max(0, z.Repel))
	return z.Name != "" && len(z.Slots) <= 40
}

// importBytes ajoute les données reçues, ou remplace celles d'ici (après une copie de sécurité).
func importBytes(b []byte, replace bool) (string, error) {
	d, imgs, err := readExport(b)
	if err != nil {
		return "", err
	}
	if slices.Contains(d.Hunts, nil) || slices.Contains(d.Groups, nil) || slices.Contains(d.Zones, nil) || len(d.Hunts) > 2000 {
		return "", errImport
	}
	// images : une image du même nom mais différente garde la sienne ici, l'autre prend un nouveau nom
	moved := map[string]string{}
	for n, c := range imgs {
		p := filepath.Join(app.dir, filepath.FromSlash(n))
		to := n
		for i := 2; ; i++ {
			old, err := os.ReadFile(p)
			if err != nil || bytes.Equal(old, c) {
				break
			}
			if strings.HasPrefix(n, "images/") {
				to = "images/" + newID() + ".png"
			} else {
				x := filepath.Ext(n)
				to = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(n, x), i, x)
			}
			p = filepath.Join(app.dir, filepath.FromSlash(to))
		}
		if err := os.WriteFile(p, c, 0o644); err != nil {
			return "", errors.New("Impossible d'enregistrer les images importées.")
		}
		moved[n] = to
	}
	app.mu.Lock()
	defer app.mu.Unlock()
	if replace {
		app.save()
		if c, err := os.ReadFile(filepath.Join(app.dir, "shasses.json")); err == nil {
			os.MkdirAll(filepath.Join(app.dir, "sauvegardes"), 0o755)
			if os.WriteFile(filepath.Join(app.dir, "sauvegardes", "avant-import-"+time.Now().Format("2006-01-02-150405")+".json"), c, 0o600) != nil {
				return "", errors.New("La copie de sécurité a échoué : rien n'a été remplacé.")
			}
		}
		app.active, app.ved = map[string][]*live{}, nil
		app.s.Hunts, app.s.Groups, app.s.Zones, app.s.Last, app.order = []*Hunt{}, nil, nil, nil, nil
		app.s.Common, app.s.ShinyScene = nil, cut(d.Scene, 200)
	}
	groups, zones := map[string]string{}, map[string]string{}
	for _, g := range d.Groups {
		old := g.ID
		if !slotRe.MatchString(g.ID) {
			g.ID = newID()
		}
		groups[old] = g.ID
		if app.group(g.ID) != nil {
			continue
		}
		if g.Name = cut(g.Name, 60); g.Name == "" {
			g.Name = "Shiny Quest"
		}
		if !gameRe.MatchString(g.Game) {
			g.Game = ""
		}
		g.Assets, g.Scene = nil, cut(g.Scene, 200)
		app.s.Groups = append(app.s.Groups, g)
	}
	for _, z := range d.Zones {
		if !cleanZone(z) {
			continue
		}
		old := z.ID
		if i := slices.IndexFunc(app.s.Zones, func(x *Zone) bool {
			return x.Name == z.Name && x.Repel == z.Repel && slices.Equal(x.Slots, z.Slots)
		}); i >= 0 {
			zones[old] = app.s.Zones[i].ID
			continue
		}
		if !slotRe.MatchString(z.ID) || app.zone(z.ID) != nil {
			z.ID = newID()
		}
		zones[old] = z.ID
		app.s.Zones = append(app.s.Zones, z)
	}
	elements := func(h *Hunt) {
		out := []Element{}
		for _, e := range h.Elements {
			if to := moved[e.Src]; to != "" {
				e.Src = to
			}
			if one := []Element{e}; checkElements(one) == nil && len(out) < 60 {
				out = append(out, one[0])
			}
		}
		h.Elements = out
	}
	for _, h := range d.Hunts {
		cleanHunt(h)
		elements(h)
		for i := range h.Consoles {
			if to := moved["images/"+h.Consoles[i].Img]; to != "" {
				h.Consoles[i].Img = strings.TrimPrefix(to, "images/")
			}
		}
		h.Group, h.Zone = groups[h.Group], zones[h.Zone]
		if !replace {
			h.Text = "" // ne pas écrire dans un texte OBS du même nom
		}
		if !slotRe.MatchString(h.ID) || app.find(h.ID) != nil {
			if slotRe.MatchString(h.ID) {
				h.Name = cut(h.Name, 52) + tr(" (copie)", " (copy)")
			}
			h.ID = newID()
		}
		app.s.Hunts = append(app.s.Hunts, h)
	}
	if d.Common != nil && app.s.Common == nil {
		c := app.common()
		c.Elements = d.Common.Elements
		elements(c)
	}
	app.changed()
	app.kickNames()
	log.Println("import :", len(d.Hunts), "shasses, remplacer :", replace)
	return fmt.Sprintf("Import terminé : %d shasse(s).", len(d.Hunts)), nil
}

func exchangeRoutes(m *http.ServeMux) {
	post(m, "/api/export", func(struct{}) (any, error) {
		n, err := exportFile()
		return map[string]string{"file": n}, err
	})
	m.HandleFunc("POST /api/import", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 300<<20))
		if err != nil {
			reply(w, nil, errors.New("Fichier trop lourd (300 Mo maximum)."))
			return
		}
		t, err := importBytes(b, r.URL.Query().Get("mode") == "remplacer")
		reply(w, map[string]string{"message": t}, err)
	})
	m.HandleFunc("GET /objet/{n}", func(w http.ResponseWriter, r *http.Request) { // icônes de Repousse, gardées comme les sprites
		n := r.PathValue("n")
		if !slices.Contains([]string{"repel", "super-repel", "max-repel"}, n) {
			http.NotFound(w, r)
			return
		}
		local := filepath.Join(app.dir, "sprites", "objets", n+".png")
		if _, err := os.Stat(local); err != nil {
			if err := fetchSprite("https://raw.githubusercontent.com/PokeAPI/sprites/master/sprites/items/"+n+".png", local); err != nil {
				http.Error(w, "Sprite indisponible : vérifie ta connexion Internet.", 502)
				return
			}
		}
		w.Header().Set("Cache-Control", "max-age=604800")
		http.ServeFile(w, r, local)
	})
}
