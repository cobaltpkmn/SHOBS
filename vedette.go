package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Console en vedette : au shiny, OBS passe sur la scène choisie, où seule la bonne console est visible.

type vedette struct {
	Hunt   string `json:"hunt"`
	Source string `json:"source"`
	Scene  string `json:"scene"`
	From   string `json:"from"` // scène à retrouver ensuite
	undo   []visChange
}

type visChange struct {
	owner string // scène ou groupe
	id    int
	on    bool // état d'origine
}

type visItem struct {
	ID    int    `json:"sceneItemId"`
	Name  string `json:"sourceName"`
	Kind  string `json:"inputKind"`
	On    bool   `json:"sceneItemEnabled"`
	Group *bool  `json:"isGroup"`
}

type container struct {
	name  string
	item  int // élément du groupe dans la scène, 0 pour la scène elle-même
	on    bool
	items []visItem
}

var vedMu sync.Mutex

// planVedette calcule ce qu'il faut afficher et masquer. consoles : sources connues comme consoles.
func planVedette(cs []container, source string, consoles map[string]bool) ([]visChange, error) {
	best := -1
	for i, c := range cs {
		if slices.ContainsFunc(c.items, func(x visItem) bool { return x.Name == source }) && (best < 0 || c.on && !cs[best].on) {
			best = i
		}
	}
	if best < 0 {
		return nil, errors.New("absente")
	}
	var out []visChange // « on » contient ici l'état voulu
	want := func(owner string, x visItem, on bool) {
		if x.On != on {
			out = append(out, visChange{owner, x.ID, on})
		}
	}
	for i, c := range cs {
		if !c.on && i != best { // groupe masqué : on n'y touche pas
			continue
		}
		shown := false
		for _, x := range c.items {
			capture := x.Kind == "window_capture" || x.Kind == "game_capture"
			switch {
			case x.Name == source && i == best && !shown:
				shown = true
				want(c.name, x, true)
			case x.Name == source || consoles[x.Name] || i == best && capture:
				want(c.name, x, false)
			}
		}
	}
	if b := cs[best]; !b.on {
		out = append(out, visChange{cs[0].name, b.item, true})
	}
	return out, nil
}

func sceneContainers(scene string) ([]container, error) {
	var r struct {
		Items []visItem `json:"sceneItems"`
	}
	if err := obs.Call("GetSceneItemList", map[string]any{"sceneName": scene}, &r); err != nil {
		return nil, err
	}
	cs := []container{{name: scene, on: true, items: r.Items}}
	for _, i := range r.Items {
		if i.Group != nil && *i.Group {
			var g struct {
				Items []visItem `json:"sceneItems"`
			}
			obs.Call("GetGroupSceneItemList", map[string]any{"sceneName": i.Name}, &g)
			cs = append(cs, container{i.Name, i.ID, i.On, g.Items})
		}
	}
	return cs, nil
}

func (a *App) shinyScene(h *Hunt) string { // mu tenu
	if g := a.group(h.Group); g != nil && g.Scene != "" {
		return g.Scene
	}
	return a.s.ShinyScene
}

func setVisible(c visChange) error {
	return obs.Call("SetSceneItemEnabled", map[string]any{"sceneName": c.owner, "sceneItemId": c.id, "sceneItemEnabled": c.on}, nil)
}

func showVedette(hunt, source string) error {
	vedMu.Lock()
	defer vedMu.Unlock()
	app.mu.Lock()
	h := app.find(hunt)
	if h == nil || hunt == commonID {
		app.mu.Unlock()
		return errors.New("Cette shasse n'existe plus.")
	}
	if source == "" && len(h.Consoles) == 1 {
		source = h.Consoles[0].Source
	}
	scene, old := app.shinyScene(h), app.ved
	if !slices.ContainsFunc(h.Consoles, func(c Console) bool { return c.Source == source }) {
		app.mu.Unlock()
		return errors.New("Choisis la console qui a le shiny.")
	}
	consoles := map[string]bool{}
	for _, x := range app.s.Hunts {
		for _, c := range x.Consoles {
			consoles[c.Source] = true
		}
	}
	app.mu.Unlock()
	if scene == "" {
		return errors.New("Choisis d'abord la scène à afficher.")
	}
	from, err := currentProgram()
	if err != nil {
		return err
	}
	cs, err := sceneContainers(scene)
	if err != nil {
		return fmt.Errorf("la scène « %s » est introuvable", scene)
	}
	plan, err := planVedette(cs, source, consoles)
	if err != nil {
		return fmt.Errorf("« %s » n'est pas dans la scène « %s ». Ajoute-la dans OBS, à côté des autres consoles.", source, scene)
	}
	v := &vedette{Hunt: hunt, Source: source, Scene: scene, From: from}
	if old != nil && old.Scene == scene { // changement de console : garder le point de retour
		v.undo = old.undo
		if from == scene {
			v.From = old.From
		}
	}
	if v.From == scene {
		v.From = ""
	}
	// tout est prêt avant la bascule : rien ne clignote à l'écran
	for _, c := range plan {
		if err := setVisible(c); err != nil {
			return err
		}
		if !slices.ContainsFunc(v.undo, func(x visChange) bool { return x.owner == c.owner && x.id == c.id }) {
			v.undo = append(v.undo, visChange{c.owner, c.id, !c.on})
		}
	}
	app.mu.Lock()
	app.ved = v
	app.stop(hunt) // le shiny est là : on arrête de compter, la shasse reste dans la liste
	app.mu.Unlock()
	app.kickNames()
	log.Printf("vedette : %s dans « %s »", source, scene)
	if from != scene {
		return obs.Call("SetCurrentProgramScene", map[string]any{"sceneName": scene}, nil)
	}
	return nil
}

// endVedette revient à la scène d'avant. Un groupe utilisé aussi ailleurs retrouve ses consoles.
func endVedette() error {
	vedMu.Lock()
	defer vedMu.Unlock()
	app.mu.Lock()
	v := app.ved
	app.ved = nil
	app.mu.Unlock()
	if v == nil {
		return nil
	}
	defer app.kickNames()
	if cur, err := currentProgram(); err == nil && cur == v.Scene && v.From != "" {
		if err := obs.Call("SetCurrentProgramScene", map[string]any{"sceneName": v.From}, nil); err != nil {
			return err
		}
	}
	shared := map[string]bool{}
	for _, s := range sceneNames() {
		if s != v.Scene {
			for _, i := range sceneItems(s) {
				shared[i.Name] = true
			}
		}
	}
	for _, c := range v.undo {
		if shared[c.owner] {
			setVisible(c)
		}
	}
	return nil
}

// vedetteKey : raccourci « console n » de la dernière shasse lancée.
func vedetteKey(n int) error {
	app.mu.Lock()
	id, src := "", ""
	for i := len(app.order) - 1; i >= 0 && id == ""; i-- {
		if h := app.find(app.order[i]); h != nil && app.active[h.ID] != nil {
			id = h.ID
			if n >= 1 && n <= len(h.Consoles) {
				src = h.Consoles[n-1].Source
			}
		}
	}
	if id == "" && app.ved != nil { // déjà arrêtée : on corrige la console
		if h := app.find(app.ved.Hunt); h != nil && n >= 1 && n <= len(h.Consoles) {
			id, src = h.ID, h.Consoles[n-1].Source
		}
	}
	app.mu.Unlock()
	if src == "" {
		return errors.New("aucune console à ce numéro dans la shasse lancée")
	}
	return showVedette(id, src)
}

func vedetteRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/scenes", func(w http.ResponseWriter, r *http.Request) { reply(w, sceneNames(), nil) })
	post(m, "/api/vedette", func(b struct{ Op, Hunt, Source, Scene string }) (any, error) {
		ok := map[string]bool{"ok": true}
		switch b.Op {
		case "show":
			return ok, showVedette(b.Hunt, b.Source)
		case "end":
			return ok, endVedette()
		case "scene": // réglage gardé pour le Shiny Quest de la shasse, et par défaut pour les autres
			app.mu.Lock()
			defer app.mu.Unlock()
			h := app.find(b.Hunt)
			if h == nil || strings.TrimSpace(b.Scene) == "" {
				return nil, errors.New("Choisis une scène.")
			}
			if g := app.group(h.Group); g != nil {
				g.Scene = b.Scene
			}
			if h.Group == "" || app.s.ShinyScene == "" {
				app.s.ShinyScene = b.Scene
			}
			app.save()
			return ok, nil
		}
		return nil, errors.New("action inconnue")
	})
}

// awake donne au script d'OBS la liste des consoles à garder actives, à chaque changement.
func (a *App) awake() {
	last, gen := "-", false
	for range time.Tick(500 * time.Millisecond) {
		on := obs.Status() == "ok"
		if !on {
			gen = false
			continue
		}
		a.mu.Lock()
		names := []string{}
		for _, h := range a.s.Hunts {
			if a.active[h.ID] != nil || a.ved != nil && a.ved.Hunt == h.ID {
				for _, c := range h.Consoles {
					if !slices.Contains(names, c.Source) {
						names = append(names, c.Source)
					}
				}
			}
		}
		a.mu.Unlock()
		slices.Sort(names)
		t := strings.Join(names, "\n")
		if t == last && gen {
			continue
		}
		if os.WriteFile(filepath.Join(a.dir, "veille.txt"), []byte(t), 0o644) != nil {
			continue
		}
		if obs.Call("TriggerHotkeyByName", map[string]any{"hotkeyName": "shasse_veille"}, nil) == nil {
			last, gen = t, true
		}
	}
}

func currentProgram() (string, error) {
	var s struct {
		A string `json:"currentProgramSceneName"`
	}
	err := obs.Call("GetCurrentProgramScene", nil, &s)
	return s.A, err
}
