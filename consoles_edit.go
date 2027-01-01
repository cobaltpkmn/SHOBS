package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Ajouter, renommer et supprimer les consoles (les sources de capture) depuis le panneau.

var (
	consoleKind = "window_capture"
	inputMu     sync.Mutex
	inputNames  = map[string]string{} // identifiant OBS -> nom
)

func cleanName(n string) (string, error) {
	n = strings.TrimSpace(n)
	if n == "" || len([]rune(n)) > 60 {
		return "", errors.New("Donne un nom à la console (60 caractères maximum).")
	}
	return n, nil
}

// renamed met le nouveau nom partout où SHOBS utilise la console (mu tenu).
func (a *App) renamed(old, name string) {
	hit := false
	for _, h := range a.s.Hunts {
		for i := range h.Consoles {
			if h.Consoles[i].Source == old {
				h.Consoles[i].Source, hit = name, true
			}
		}
	}
	if l, ok := a.s.Serials[old]; ok {
		delete(a.s.Serials, old)
		a.s.Serials[name], hit = l, true
	}
	if i := slices.Index(a.s.Hidden, old); i >= 0 {
		a.s.Hidden[i], hit = name, true
	}
	if a.ved != nil && a.ved.Source == old {
		v := *a.ved
		v.Source = name
		a.ved = &v
	}
	if hit {
		a.save()
		log.Printf("console renommée : %s -> %s", old, name)
	}
}

func renameConsole(old, name string) error {
	name, err := cleanName(name)
	if err != nil || name == old {
		return err
	}
	used, err := usedNames()
	if err != nil {
		return err
	}
	if used[name] {
		return errors.New("« " + name + " » existe déjà dans OBS.")
	}
	inputMu.Lock()
	defer inputMu.Unlock()
	if err := obs.Call("SetInputName", map[string]any{"inputName": old, "newInputName": name}, nil); err != nil {
		return err
	}
	for u, n := range inputNames {
		if n == old {
			inputNames[u] = name
		}
	}
	app.mu.Lock()
	app.renamed(old, name)
	app.mu.Unlock()
	return nil
}

// addConsole crée une source réglée comme les consoles déjà là, dans la scène affichée.
func addConsole(name string) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", err
	}
	used, err := usedNames()
	if err != nil {
		return "", err
	}
	if used[name] {
		return "", errors.New("« " + name + " » existe déjà dans OBS.")
	}
	scene, err := currentScene()
	if err != nil {
		return "", err
	}
	set := map[string]any{"cursor": false}
	if l, _, err := listConsoles(); err == nil {
		for _, s := range l {
			var r struct {
				Kind string         `json:"inputKind"`
				S    map[string]any `json:"inputSettings"`
			}
			if obs.Call("GetInputSettings", map[string]any{"inputName": s.Name}, &r) == nil && r.Kind == consoleKind {
				set = r.S
				delete(set, "window")
				break
			}
		}
	}
	return scene, obs.Call("CreateInput", map[string]any{"sceneName": scene, "inputName": name, "inputKind": consoleKind, "inputSettings": set, "sceneItemEnabled": true}, nil)
}

// hideConsole retire une console de la liste (ou l'y remet) ; sa source reste dans OBS.
func hideConsole(name string, hide bool) {
	app.mu.Lock()
	defer app.mu.Unlock()
	app.s.Hidden = slices.DeleteFunc(app.s.Hidden, func(x string) bool { return x == name })
	if hide {
		app.s.Hidden = append(app.s.Hidden, name)
	}
	app.save()
}

// deleteConsole supprime la source d'OBS et la retire des shasses.
func deleteConsole(name string) error {
	app.mu.Lock()
	for _, h := range app.s.Hunts {
		if app.active[h.ID] != nil && slices.ContainsFunc(h.Consoles, func(c Console) bool { return c.Source == name }) {
			app.mu.Unlock()
			return errors.New("« " + h.Name + " » utilise cette console : arrête d'abord la shasse.")
		}
	}
	app.mu.Unlock()
	// le script retire d'abord la source des groupes ; sans lui, OBS ne le ferait qu'à l'affichage de chaque scène
	if os.WriteFile(filepath.Join(app.dir, "retirer.txt"), []byte(name), 0o644) == nil &&
		obs.Call("TriggerHotkeyByName", map[string]any{"hotkeyName": "shasse_retirer"}, nil) == nil {
		for i := 0; i < 10; i++ {
			time.Sleep(150 * time.Millisecond)
			if u, err := usedNames(); err == nil && !u[name] {
				break
			}
		}
	}
	if err := dropInput(name); err != nil {
		return err
	}
	os.Remove(filepath.Join(app.dir, "retirer.txt"))
	app.mu.Lock()
	defer app.mu.Unlock()
	for _, h := range app.s.Hunts {
		h.Consoles = slices.DeleteFunc(h.Consoles, func(c Console) bool { return c.Source == name })
	}
	delete(app.s.Serials, name)
	app.s.Hidden = slices.DeleteFunc(app.s.Hidden, func(x string) bool { return x == name })
	app.save()
	log.Println("console supprimée :", name)
	return nil
}

// watchNames suit les sources renommées directement dans OBS : les shasses gardent leur console.
func (a *App) watchNames() {
	for range time.Tick(3 * time.Second) {
		if obs.Status() != "ok" {
			continue
		}
		checkNames()
	}
}

func checkNames() {
	inputMu.Lock()
	defer inputMu.Unlock()
	var in struct {
		Inputs []struct {
			Name string `json:"inputName"`
			UUID string `json:"inputUuid"`
		} `json:"inputs"`
	}
	if obs.Call("GetInputList", nil, &in) != nil {
		return
	}
	now := map[string]string{}
	app.mu.Lock()
	for _, i := range in.Inputs {
		if i.UUID == "" {
			continue
		}
		if old := inputNames[i.UUID]; old != "" && old != i.Name {
			app.renamed(old, i.Name)
		}
		now[i.UUID] = i.Name
	}
	app.mu.Unlock()
	inputNames = now
}
