package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Zone de rencontres : les Pokémon d'un lieu et leurs pourcentages.
type Slot struct {
	ID  string  `json:"id"`
	Pct float64 `json:"pct"`
}
type Zone struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Slots []Slot `json:"slots"`
	Repel int    `json:"repel,omitempty"` // niveau du Repousse, 0 : inactif
}

// Found : ancienne liste des shinies trouvés. Plus affichée, gardée pour ne pas perdre les données.
type Found struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Src     string  `json:"src"`
	Pokemon string  `json:"pokemon"`
	Source  string  `json:"source,omitempty"` // console
	Count   int     `json:"count"`
	Elapsed float64 `json:"elapsed"`
	Odds    int     `json:"odds"`
	Date    string  `json:"date"`
	Method  string  `json:"method,omitempty"`
	Game    string  `json:"game,omitempty"`
	Dex     bool    `json:"dex"` // déclaré sur ShinyDex
}

const commonID = "commun" // éléments affichés quelle que soit la shasse (date et heure)

var slotIDRe = regexp.MustCompile(`^[0-9]{1,5}(-[a-z0-9-]{1,60})?$`)

// every : toutes les shasses, plus les éléments communs (mu tenu).
func (a *App) every() []*Hunt {
	if a.s.Common == nil {
		return a.s.Hunts
	}
	return append(slices.Clone(a.s.Hunts), a.s.Common)
}

func (a *App) common() *Hunt {
	if a.s.Common == nil {
		a.s.Common = &Hunt{ID: commonID, Name: "Commun", Keep: true, Step: 1, Consoles: []Console{}}
	}
	return a.s.Common
}

func (a *App) zone(id string) *Zone {
	for _, z := range a.s.Zones {
		if z.ID == id {
			return z
		}
	}
	return nil
}

// bump ajoute des rencontres ; celles faites shasse lancée servent aux rencontres/heure (mu tenu).
func (a *App) bump(h *Hunt, n int) {
	h.Count = max(0, h.Count+n)
	if a.active[h.ID] != nil {
		h.Timed = max(0, h.Timed+n)
	}
}

// clock mesure la durée des shasses lancées. Un trou (PC en veille) n'est pas compté.
func (a *App) clock() {
	last, saved := time.Now(), time.Now()
	for range time.Tick(500 * time.Millisecond) {
		now := time.Now()
		dt := now.Sub(last).Seconds()
		last = now
		a.mu.Lock()
		if dt < 5 {
			for _, h := range a.s.Hunts {
				if a.active[h.ID] != nil {
					h.Elapsed += dt
				}
			}
		}
		if len(a.active) > 0 && now.Sub(saved) > time.Minute {
			a.save()
			saved = now
		}
		a.mu.Unlock()
	}
}

// huntView : les informations que les textes et la zone affichent (mu tenu).
func (a *App) huntView(h *Hunt) map[string]any {
	total := 0
	if h.Group != "" {
		for _, x := range a.s.Hunts {
			if x.Group == h.Group {
				total += x.Count
			}
		}
	} else {
		total = h.Count
	}
	v := map[string]any{"hunt": h.ID, "name": h.Name, "count": h.Count, "pokemon": firstPoke(h), "odds": h.Odds,
		"elapsed": int(h.Elapsed), "timed": h.Timed, "total": total, "lang": a.s.Lang, "ui": a.s.UI}
	if z := a.zone(h.Zone); z != nil {
		v["zone"] = *z
	}
	return v
}

// toggleClock affiche ou masque l'encart date et heure, et crée sa source si besoin.
func toggleClock() (map[string]any, error) {
	app.refreshCanvas()
	have := ourSources()
	app.mu.Lock()
	c := app.common()
	i := slices.IndexFunc(c.Elements, func(e Element) bool { return e.Preset == "horloge" })
	if i < 0 {
		k := float64(canvas[1]) / 1080
		c.Elements = append(c.Elements, Element{ID: newID(), Slot: newID(), Type: "texte", Preset: "horloge", Text: tr("{jour} {mois} {annee}\n{heures}:{minutes}:{secondes}", "{month} {day}, {year}\n{hours}:{minutes}:{seconds}"), DateEn: app.s.UI == "en", X: float64(canvas[0]) / 2, Y: 260 * k,
			Scale: 1, Opacity: 1, Font: "Arial", Bold: true, Size: float64(int(96 * k)), First: 42, Color: "#ffffff", Align: "center",
			Bg: "#10131a", BgOp: .5, Pad: float64(int(22 * k))})
		i = len(c.Elements) - 1
	} else {
		e := &c.Elements[i]
		e.Hidden = !e.Hidden && len(have[e.Slot]) > 0
	}
	e := c.Elements[i]
	app.save()
	app.mu.Unlock()
	msg := "Encart masqué."
	if !e.Hidden {
		m, err := addToOBS(commonID, e.Slot)
		if err != nil {
			return nil, err
		}
		msg = m
	}
	return map[string]any{"shown": !e.Hidden, "message": msg}, nil
}

func (a *App) clockShown() bool { // mu tenu
	if a.s.Common != nil {
		for _, e := range a.s.Common.Elements {
			if e.Preset == "horloge" {
				return !e.Hidden && len(a.srcs[e.Slot]) > 0
			}
		}
	}
	return false
}

func extraRoutes(m *http.ServeMux) {
	for p, f := range map[string][2]string{"/slots.js": {"slots.js", "text/javascript; charset=utf-8"}, "/parametres": {"parametres.html", "text/html; charset=utf-8"}, "/credits": {"credits.html", "text/html; charset=utf-8"}, "/consoles": {"consoles.html", "text/html; charset=utf-8"}, "/rencontres.json": {"rencontres.json", "application/json"}} {
		m.HandleFunc("GET "+p, func(w http.ResponseWriter, r *http.Request) {
			b, _ := files.ReadFile("ui/" + f[0])
			w.Header().Set("Content-Type", f[1])
			w.Write(b)
		})
	}
	m.HandleFunc("GET /i18n.js", func(w http.ResponseWriter, r *http.Request) {
		b, _ := files.ReadFile("ui/en.js")
		app.mu.Lock()
		ui := app.s.UI
		app.mu.Unlock()
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write([]byte("const UI=\"" + ui + "\";\n"))
		w.Write(b)
	})
	m.HandleFunc("GET /api/zones", func(w http.ResponseWriter, r *http.Request) {
		type hz struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Zone   string `json:"zone"`
			Active bool   `json:"active"`
			Shown  bool   `json:"shown"`
			Game   string `json:"game"`
		}
		app.mu.Lock()
		hs := []hz{}
		for _, h := range app.s.Hunts {
			x := hz{h.ID, h.Name, h.Zone, app.active[h.ID] != nil, false, ""}
			if g := app.group(h.Group); g != nil {
				x.Game = g.Game
			}
			for _, e := range h.Elements {
				x.Shown = x.Shown || e.Type == "zone"
			}
			hs = append(hs, x)
		}
		b, _ := json.Marshal(map[string]any{"zones": append([]*Zone{}, app.s.Zones...), "hunts": hs, "lang": app.s.Lang})
		app.mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(b)
	})
	post(m, "/api/zone", func(b struct {
		Op, Hunt string
		Zone     Zone
	}) (any, error) {
		z := b.Zone
		app.mu.Lock()
		defer app.mu.Unlock()
		h := app.find(b.Hunt)
		switch b.Op {
		case "save":
			z.Name = strings.TrimSpace(z.Name)
			if z.Name == "" || len([]rune(z.Name)) > 80 {
				return nil, errors.New("Donne un nom au lieu (80 caractères maximum).")
			}
			if len(z.Slots) > 40 {
				return nil, errors.New("40 Pokémon maximum par lieu.")
			}
			for i := range z.Slots {
				if !slotIDRe.MatchString(z.Slots[i].ID) {
					return nil, errors.New("Pokémon inconnu.")
				}
				clean(&z.Slots[i].Pct, 0, 100)
			}
			if z.Slots == nil {
				z.Slots = []Slot{}
			}
			z.Repel = min(100, max(0, z.Repel))
			if old := app.zone(z.ID); old != nil {
				*old = z
			} else {
				z.ID = newID()
				app.s.Zones = append(app.s.Zones, &z)
				if h != nil {
					h.Zone = z.ID
				}
			}
		case "choose":
			if h == nil {
				return nil, errors.New("Cette shasse n'existe plus.")
			}
			h.Zone = z.ID
			if app.zone(z.ID) == nil {
				h.Zone = ""
			}
		case "delete":
			app.s.Zones = slices.DeleteFunc(app.s.Zones, func(x *Zone) bool { return x.ID == z.ID })
			for _, x := range app.s.Hunts {
				if x.Zone == z.ID {
					x.Zone = ""
				}
			}
		default:
			return nil, errors.New("action inconnue")
		}
		app.save()
		return map[string]string{"id": z.ID}, nil
	})
	post(m, "/api/horloge", func(struct{}) (any, error) { return toggleClock() })

}
