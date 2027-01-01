package main

import (
	"log"
	"slices"
	"strings"
	"time"
)

// Le logiciel de capture change le numéro affiché par une carte quand on le relance. SHOBS redonne donc une fenêtre
// à chaque source verrouillée : d'abord par un numéro déjà connu pour elle, sinon dans l'ordre d'ouverture.

// family : le titre sans son numéro. « DS Capture - Top » et « - Bottom » restent distincts.
func family(window string) string {
	t := winTitle(window)
	if !serialRe.MatchString(t) {
		return ""
	}
	return strings.Join(strings.Fields(serialRe.ReplaceAllString(t, "")), " ")
}
func serial(window string) string { return serialRe.FindString(winTitle(window)) }

// assign calcule les nouvelles fenêtres. srcs : sources verrouillées, wins : fenêtres ouvertes, de la plus ancienne à la plus récente.
func assign(srcs []winSource, wins []string, known map[string][]string) map[string]string {
	out, taken, missing := map[string]string{}, map[string]bool{}, []winSource{}
	for _, s := range srcs {
		if slices.Contains(wins, s.Window) && !taken[s.Window] {
			taken[s.Window] = true
		} else {
			missing = append(missing, s)
		}
	}
	slices.SortFunc(missing, func(a, b winSource) int { return strings.Compare(a.Name, b.Name) })
	give := func(ok func(winSource, string) bool) {
		missing = slices.DeleteFunc(missing, func(s winSource) bool {
			for _, w := range wins {
				if !taken[w] && family(w) != "" && family(w) == family(s.Window) && ok(s, w) {
					taken[w], out[s.Name] = true, w
					return true
				}
			}
			return false
		})
	}
	give(func(s winSource, w string) bool { return slices.Contains(known[s.Name], serial(w)) })
	// un numéro connu d'une autre source absente lui est réservé
	give(func(s winSource, w string) bool {
		for _, m := range missing {
			if m.Name != s.Name && slices.Contains(known[m.Name], serial(w)) {
				return false
			}
		}
		return true
	})
	return out
}

func (a *App) learnSerial(source, window string) { // mu tenu
	s := serial(window)
	if s == "" {
		return
	}
	if a.s.Serials == nil {
		a.s.Serials = map[string][]string{}
	}
	for n, l := range a.s.Serials { // un numéro ne désigne qu'une source
		if n != source {
			a.s.Serials[n] = slices.DeleteFunc(l, func(x string) bool { return x == s })
		}
	}
	l := slices.DeleteFunc(a.s.Serials[source], func(x string) bool { return x == s })
	a.s.Serials[source] = append(l, s)
	if n := len(a.s.Serials[source]); n > 8 {
		a.s.Serials[source] = a.s.Serials[source][n-8:]
	}
}

// openOrder classe les fenêtres de la plus ancienne à la plus récente ; une fenêtre vue apparaître passe après les autres.
var seenWins []string

func openOrder(wins []winItem) []string {
	cur := []string{}
	for _, w := range wins {
		if family(w.Value) != "" {
			cur = append(cur, w.Value)
		}
	}
	started := windowStarts()
	fresh := slices.DeleteFunc(slices.Clone(cur), func(v string) bool { return slices.Contains(seenWins, v) })
	slices.SortStableFunc(fresh, func(x, y string) int { return started[winTitle(x)].Compare(started[winTitle(y)]) })
	seenWins = append(slices.DeleteFunc(seenWins, func(v string) bool { return !slices.Contains(cur, v) }), fresh...)
	return slices.Clone(seenWins)
}

func (a *App) consoleWatch() {
	for range time.Tick(4 * time.Second) {
		a.mu.Lock()
		off := a.s.ManualConsoles
		a.mu.Unlock()
		if off || obs.Status() != "ok" {
			continue
		}
		consoleMu.Lock()
		checkConsoles()
		consoleMu.Unlock()
	}
}

func checkConsoles() {
	all, wins, err := listConsoles()
	if err != nil {
		return
	}
	order := openOrder(wins)
	locked := slices.DeleteFunc(slices.Clone(all), func(s winSource) bool { return !s.Locked || family(s.Window) == "" })
	if len(locked) == 0 {
		return
	}
	app.mu.Lock()
	dirty := false
	for _, s := range locked {
		if s.Open && !slices.Contains(app.s.Serials[s.Name], serial(s.Window)) {
			dup := 0
			for _, x := range locked {
				if x.Window == s.Window {
					dup++
				}
			}
			if dup == 1 {
				app.learnSerial(s.Name, s.Window)
				dirty = true
			}
		}
	}
	known := map[string][]string{}
	for k, v := range app.s.Serials {
		known[k] = slices.Clone(v)
	}
	app.mu.Unlock()
	for name, w := range assign(locked, order, known) {
		if err := setConsole(name, map[string]any{"window": w, "priority": titleMustMatch}); err != nil {
			log.Println("console", name, ":", err)
			continue
		}
		log.Println("console", name, "->", winTitle(w))
		app.mu.Lock()
		app.learnSerial(name, w)
		app.mu.Unlock()
		dirty = true
	}
	if dirty {
		app.mu.Lock()
		app.save()
		app.mu.Unlock()
	}
}

// chooseWindow donne une fenêtre à une source ; si une autre source l'avait, elles échangent.
func chooseWindow(source, window string) error {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	all, _, err := listConsoles()
	if err != nil {
		return err
	}
	old := ""
	for _, s := range all {
		if s.Name == source && s.Open {
			old = s.Window
		}
	}
	if err := setConsole(source, map[string]any{"window": window, "priority": titleMustMatch}); err != nil {
		return err
	}
	app.mu.Lock()
	app.learnSerial(source, window)
	app.mu.Unlock()
	for _, s := range all {
		if s.Name != source && s.Window == window && old != "" && old != window && family(window) != "" {
			if err := setConsole(s.Name, map[string]any{"window": old, "priority": titleMustMatch}); err != nil {
				return err
			}
			app.mu.Lock()
			app.learnSerial(s.Name, old)
			app.mu.Unlock()
			break
		}
	}
	app.mu.Lock()
	app.save()
	app.mu.Unlock()
	return nil
}
