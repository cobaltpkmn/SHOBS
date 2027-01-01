package main

import (
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

/* ---------- Données hors du dossier du programme ---------- */

// dataDir : %APPDATA%\SHOBS. Remplacer le dossier du programme n'efface donc plus rien.
// Les données d'une version précédente, rangées à côté du programme, sont copiées une fois.
func dataDir(exeDir string) string {
	old := filepath.Join(exeDir, "donnees")
	base, err := os.UserConfigDir()
	if err != nil {
		return old
	}
	dir := filepath.Join(base, "SHOBS")
	if os.MkdirAll(dir, 0o755) != nil {
		return old
	}
	if _, err := os.Stat(filepath.Join(dir, "shasses.json")); err == nil {
		return dir
	}
	if _, err := os.Stat(filepath.Join(old, "shasses.json")); err != nil {
		return dir
	}
	// shasses.json en dernier : une copie interrompue sera refaite au lancement suivant
	var last string
	err = filepath.WalkDir(old, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(old, p)
		to := filepath.Join(dir, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		if filepath.Ext(p) == ".cmd" || rel == "journal.txt" {
			return nil
		}
		if rel == "shasses.json" {
			last = p
			return nil
		}
		return copyFile(p, to)
	})
	if err == nil && last != "" {
		err = copyFile(last, filepath.Join(dir, "shasses.json"))
	}
	if err != nil {
		return old
	}
	return dir
}

func copyFile(a, b string) error {
	x, err := os.ReadFile(a)
	if err != nil {
		return err
	}
	return os.WriteFile(b, x, 0o644)
}

// backups garde une copie par jour des shasses, sur les 30 derniers jours d'utilisation.
func (a *App) backups() {
	dir := filepath.Join(a.dir, "sauvegardes")
	os.MkdirAll(dir, 0o755)
	for ; ; time.Sleep(10 * time.Minute) {
		a.mu.Lock()
		b, err := os.ReadFile(filepath.Join(a.dir, "shasses.json"))
		a.mu.Unlock()
		if err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, "shasses-"+time.Now().Format("2006-01-02")+".json"), b, 0o600); err != nil {
			log.Println("sauvegarde du jour :", err)
		}
		fs, _ := filepath.Glob(filepath.Join(dir, "shasses-*.json"))
		sort.Strings(fs)
		for len(fs) > 30 {
			os.Remove(fs[0])
			fs = fs[1:]
		}
	}
}

/* ---------- Groupes de shasses ---------- */

type Asset struct {
	ID    string         `json:"id"`
	Src   string         `json:"src"` // perso/<fichier>
	Name  string         `json:"name"`
	Kind  string         `json:"kind"`            // fond, cadre, logo, autre
	Place map[string]any `json:"place,omitempty"` // dernière position connue dans OBS
}

func (a *App) group(id string) *Group {
	for _, g := range a.s.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

func (a *App) assetPath(src string) string {
	return filepath.Join(a.dir, "perso", strings.TrimPrefix(src, "perso/"))
}

type sceneItem struct {
	ID        int            `json:"sceneItemId"`
	Name      string         `json:"sourceName"`
	Transform map[string]any `json:"sceneItemTransform"`
}

func sceneItems(scene string) []sceneItem {
	var r struct {
		Items []sceneItem `json:"sceneItems"`
	}
	obs.Call("GetSceneItemList", map[string]any{"sceneName": scene}, &r)
	return r.Items
}

func sceneNames() []string {
	var r struct {
		Scenes []struct {
			Name string `json:"sceneName"`
		} `json:"scenes"`
	}
	obs.Call("GetSceneList", nil, &r)
	out := []string{}
	for _, s := range r.Scenes {
		out = append(out, s.Name)
	}
	return out
}

var placeKeys = []string{"positionX", "positionY", "rotation", "scaleX", "scaleY", "alignment", "cropTop", "cropBottom", "cropLeft", "cropRight",
	"boundsType", "boundsAlignment", "boundsWidth", "boundsHeight"}

func keepPlace(t map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range placeKeys {
		if v, ok := t[k]; ok {
			out[k] = v
		}
	}
	if out["boundsType"] == "OBS_BOUNDS_NONE" { // OBS refuse des limites nulles
		delete(out, "boundsWidth")
		delete(out, "boundsHeight")
	}
	return out
}

/* ---------- Consoles : fenêtres de capture ---------- */

var consoleMu sync.Mutex

const titleMustMatch = 1 // OBS : « Le nom de fenêtre doit correspondre »

var serialRe = regexp.MustCompile(`\[[0-9A-Za-z]{4,}\]`)

type winItem struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type winSource struct {
	Name   string `json:"name"`
	Window string `json:"window"`
	Title  string `json:"title"`
	Locked bool   `json:"locked"`
	Open   bool   `json:"open"`   // la fenêtre choisie existe en ce moment
	Serial bool   `json:"serial"` // le titre contient un numéro de série
}

// winTitle décode le titre dans la valeur d'OBS « titre:classe:programme ».
func winTitle(v string) string {
	t, _, _ := strings.Cut(v, ":")
	return strings.NewReplacer("#3A", ":", "#22", "#").Replace(t)
}

func listConsoles() ([]winSource, []winItem, error) {
	var in struct {
		Inputs []struct {
			Name string `json:"inputName"`
			Kind string `json:"unversionedInputKind"`
		} `json:"inputs"`
	}
	if err := obs.Call("GetInputList", nil, &in); err != nil {
		return nil, nil, err
	}
	app.mu.Lock()
	hidden := slices.Clone(app.s.Hidden)
	app.mu.Unlock()
	srcs, wins, seen, lists := []winSource{}, []winItem{}, map[string]bool{}, map[string]bool{}
	open := map[string]bool{}
	for _, i := range in.Inputs {
		if i.Kind != consoleKind && i.Kind != "game_capture" {
			continue
		}
		var s struct {
			S struct {
				Window   string `json:"window"`
				Priority int    `json:"priority"`
				Mode     string `json:"capture_mode"`
			} `json:"inputSettings"`
		}
		if obs.Call("GetInputSettings", map[string]any{"inputName": i.Name}, &s) != nil || i.Kind == "game_capture" && s.S.Mode != "window" {
			continue
		}
		// la liste des fenêtres est la même pour toutes les sources d'un type : une seule lecture
		var l struct {
			Items []struct {
				Name    string `json:"itemName"`
				Value   any    `json:"itemValue"`
				Enabled bool   `json:"itemEnabled"`
			} `json:"propertyItems"`
		}
		if !lists[i.Kind] {
			lists[i.Kind] = true
			obs.Call("GetInputPropertiesListPropertyItems", map[string]any{"inputName": i.Name, "propertyName": "window"}, &l)
		}
		w := winSource{Name: i.Name, Window: s.S.Window, Title: winTitle(s.S.Window), Locked: s.S.Priority == titleMustMatch, Serial: serialRe.MatchString(winTitle(s.S.Window))}
		for _, it := range l.Items {
			v, _ := it.Value.(string)
			if v == "" || !it.Enabled { // OBS grise une fenêtre choisie mais fermée
				continue
			}
			open[v] = true
			if !seen[v] {
				seen[v] = true
				wins = append(wins, winItem{v, it.Name})
			}
		}
		if !slices.Contains(hidden, i.Name) {
			srcs = append(srcs, w)
		}
	}
	for i := range srcs {
		srcs[i].Open = open[srcs[i].Window]
	}
	slices.SortFunc(srcs, func(a, b winSource) int { return strings.Compare(a.Name, b.Name) })
	return srcs, wins, nil
}

func setConsole(source string, set map[string]any) error {
	return obs.Call("SetInputSettings", map[string]any{"inputName": source, "inputSettings": set, "overlay": true}, nil)
}

func dataRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/consoles", func(w http.ResponseWriter, r *http.Request) {
		s, l, err := listConsoles()
		app.mu.Lock()
		auto, hidden, used := !app.s.ManualConsoles, append([]string{}, app.s.Hidden...), map[string][]string{}
		for _, h := range app.s.Hunts {
			for _, c := range h.Consoles {
				used[c.Source] = append(used[c.Source], h.Name)
			}
		}
		app.mu.Unlock()
		reply(w, map[string]any{"hidden": hidden, "used": used, "sources": s, "windows": l, "auto": auto}, err)
	})
	post(m, "/api/console", func(b struct {
		Op, Source, Window, Name string
		Lock                     bool
	}) (any, error) {
		switch b.Op {
		case "window":
			if b.Window == "" || b.Source == "" {
				return nil, errors.New("Choisis une fenêtre.")
			}
			return map[string]bool{"ok": true}, chooseWindow(b.Source, b.Window)
		case "rename":
			consoleMu.Lock()
			defer consoleMu.Unlock()
			return map[string]bool{"ok": true}, renameConsole(b.Source, b.Name)
		case "add":
			consoleMu.Lock()
			defer consoleMu.Unlock()
			s, err := addConsole(b.Name)
			return map[string]string{"scene": s}, err
		case "hide", "unhide":
			hideConsole(b.Source, b.Op == "hide")
			return map[string]bool{"ok": true}, nil
		case "delete":
			consoleMu.Lock()
			defer consoleMu.Unlock()
			return map[string]bool{"ok": true}, deleteConsole(b.Source)
		case "auto":
			app.mu.Lock()
			app.s.ManualConsoles = !b.Lock
			app.save()
			app.mu.Unlock()
			return map[string]bool{"ok": true}, nil
		case "lock":
			p := 2 // réglage d'origine d'OBS : sinon, une fenêtre du même programme
			if b.Lock {
				p = titleMustMatch
			}
			return map[string]bool{"ok": true}, setConsole(b.Source, map[string]any{"priority": p})
		case "lockall":
			ss, _, err := listConsoles()
			n := 0
			for _, s := range ss {
				if s.Serial && !s.Locked && err == nil {
					err = setConsole(s.Name, map[string]any{"priority": titleMustMatch})
					n++
				}
			}
			return map[string]int{"n": n}, err
		}
		return nil, errors.New("action inconnue")
	})
	m.HandleFunc("GET /api/pipette", func(w http.ResponseWriter, r *http.Request) {
		c, _ := pipette.Load().(string)
		reply(w, map[string]string{"color": c}, nil)
	})
	post(m, "/api/pipette", func(struct{}) (any, error) {
		if !pipetteMu.TryLock() {
			return nil, errors.New("La pipette est déjà active.")
		}
		defer pipetteMu.Unlock()
		c, err := pickColor()
		return map[string]string{"color": c}, err
	})
	post(m, "/api/dossier", func(struct{}) (any, error) { return map[string]string{"path": app.dir}, openFolder(app.dir) })
}
