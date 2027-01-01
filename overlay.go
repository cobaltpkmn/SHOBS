package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed ui
var files embed.FS

const (
	overlayURL = "http://" + addr + "/overlay"
	elementURL = "http://" + addr + "/element?s="
)

// Element d'overlay. X, Y : milieu du bas de l'élément, en pixels du canevas OBS.
// Changer de sprite garde ainsi les pieds du Pokémon au même endroit.
type Element struct {
	ID      string  `json:"id"`
	Slot    string  `json:"slot"` // source OBS qui l'affiche ; partagé entre shasses de même mise en page
	Type    string  `json:"type"` // sprite, image, texte
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Scale   float64 `json:"scale"`
	Rot     float64 `json:"rot"`
	Opacity float64 `json:"opacity"`
	Flip    bool    `json:"flip"`
	Hidden  bool    `json:"hidden"`
	Src     string  `json:"src"` // sprite/<jeu>/<n|s|f|sf>/<numéro>, decor/<nom>.png, perso/<fichier>
	Smooth  bool    `json:"smooth"`
	Text    string  `json:"text"`
	Font    string  `json:"font"`
	Bold    bool    `json:"bold"`
	Size    float64 `json:"size"`
	Color   string  `json:"color"`
	Color2  string  `json:"color2"`
	Align   string  `json:"align"`
	Line    float64 `json:"line"` // épaisseur du contour
	LineCol string  `json:"lineCol"`
	Shadow  bool    `json:"shadow"`
	Anim    string  `json:"anim"`
	Preset  string  `json:"preset,omitempty"` // horloge, stats
	First   float64 `json:"first,omitempty"`  // taille de la 1re ligne, en % (0 = 100)
	Bg      string  `json:"bg,omitempty"`     // fond de l'encart
	BgOp    float64 `json:"bgOp,omitempty"`
	Pad     float64 `json:"pad,omitempty"`
	DateFmt string  `json:"dateFmt,omitempty"`
	TimeFmt string  `json:"timeFmt,omitempty"`
	DateEn  bool    `json:"dateEn,omitempty"`
	Upper   bool    `json:"upper,omitempty"` // tout en majuscules
	Cols    float64 `json:"cols,omitempty"`  // zone : colonnes
	Pack    string  `json:"pack,omitempty"`  // zone : style des images
	NoTitle bool    `json:"noTitle,omitempty"`
	NoRepel bool    `json:"noRepel,omitempty"`   // zone : sans la ligne du Repousse
	RepelUp bool    `json:"repelUp,omitempty"`   // ligne au-dessus des Pokémon
	RepelIc string  `json:"repelIcon,omitempty"` // repel, super-repel, max-repel, sans
}

var (
	colRe       = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	slotRe      = regexp.MustCompile(`^[0-9a-f]{16}$`)
	fileRe      = regexp.MustCompile(`^[\p{L}\p{N} ._-]{1,90}\.(png|gif|webp|jpg)$`)
	pokeNames   map[string]string
	pokeNamesEn map[string]string
	catalog     = map[string]pack{}
	spriteMu    sync.Mutex
	canvas      = [2]int{1920, 1080}
)

type kind struct {
	Ext string `json:"e"`
	IDs string `json:"ids"`
	set map[string]bool
}
type pack struct {
	ID    string           `json:"id"`
	Path  string           `json:"path"`
	Kinds map[string]*kind `json:"kinds"`
}

func loadCatalog() {
	b, _ := files.ReadFile("ui/catalogue.json")
	var c struct {
		Names map[string]string
		En    map[string]string
		Packs []pack
	}
	if err := json.Unmarshal(b, &c); err != nil {
		log.Println("catalogue :", err)
	}
	pokeNames, pokeNamesEn = c.Names, c.En
	for _, p := range c.Packs {
		for _, k := range p.Kinds {
			k.set = map[string]bool{}
			for _, id := range strings.Split(k.IDs, ",") {
				k.set[id] = true
			}
		}
		catalog[p.ID] = p
	}
}

func findSprite(src string) (url, local string, ok bool) {
	s := strings.Split(src, "/")
	if len(s) != 4 || s[0] != "sprite" {
		return
	}
	p, found := catalog[s[1]]
	if !found || p.Kinds[s[2]] == nil || !p.Kinds[s[2]].set[s[3]] {
		return
	}
	sub := map[string]string{"n": "", "s": "/shiny", "f": "/female", "sf": "/shiny/female"}[s[2]]
	e := p.Kinds[s[2]].Ext
	return "https://raw.githubusercontent.com/PokeAPI/sprites/master/sprites/pokemon/" + p.Path + sub + "/" + s[3] + "." + e,
		filepath.Join(app.dir, "sprites", s[1], s[2]+"-"+s[3]+"."+e), true
}

// anciens décors dessinés -> socles d'origine
var oldDecor = map[string]string{"herbe": "herbe-jour", "hautes-herbes": "herbe-jour", "sable": "sable-jour", "terre": "chemin-jour",
	"roche": "rocaille-jour", "eau": "eau-jour", "neige": "neige-jour", "nuit": "herbe-nuit"}

// un socle ne s'anime pas
func noDecorAnim(e *Element) {
	if strings.HasPrefix(e.Src, "decor/") {
		e.Anim = ""
	}
}

// anciens textes : {proba} devient {taux}, et les formats de date et d'heure deviennent des balises
func migrateText(e *Element) {
	e.Text = strings.ReplaceAll(e.Text, "{proba}", "{taux}")
	if e.TimeFmt != "" {
		e.Text = strings.ReplaceAll(e.Text, "{heure}", strings.NewReplacer("HH", "{heures}", "H", "{heures}", "mm", "{minutes}", "ss", "{secondes}").Replace(e.TimeFmt))
		e.TimeFmt = ""
	}
	if e.DateFmt != "" {
		e.Text = strings.ReplaceAll(e.Text, "{date}", strings.NewReplacer("JJJJ", "{nomjour}", "JJ", "{jour}", "J", "{jour}", "MMMM", "{mois}", "MMM", "{mois}", "MM", "{nummois}", "M", "{nummois}",
			"AAAA", "{annee}", "AA", "{annee}", "HH", "{heures}", "mm", "{minutes}", "ss", "{secondes}").Replace(e.DateFmt))
		e.DateFmt = ""
	}
}

func migrate(e *Element) {
	migrateText(e)
	if e.Slot == "" {
		e.Slot = newID()
	}
	noDecorAnim(e)
	if n, ok := strings.CutPrefix(e.Src, "decor/"); ok {
		if v := oldDecor[strings.TrimSuffix(n, ".png")]; v != "" {
			e.Src = "decor/" + v + ".png"
			e.Scale = math.Max(1, math.Round(e.Scale))
			e.Smooth = false
		}
	}
}

func validSrc(src string) bool {
	if _, _, ok := findSprite(src); ok {
		return true
	}
	if n, ok := strings.CutPrefix(src, "perso/"); ok {
		return fileRe.MatchString(n)
	}
	if n, ok := strings.CutPrefix(src, "decor/"); ok {
		_, err := files.Open("ui/decor/" + n)
		return err == nil && fileRe.MatchString(n)
	}
	return false
}

func clean(v *float64, lo, hi float64) {
	if math.IsNaN(*v) || math.IsInf(*v, 0) {
		*v = lo
	}
	*v = math.Min(hi, math.Max(lo, *v))
}

func checkElements(es []Element) error {
	if len(es) > 60 {
		return errors.New("60 éléments maximum")
	}
	seen := map[string]bool{}
	for i := range es {
		e := &es[i]
		if e.ID == "" || len(e.ID) > 40 || seen[e.ID] {
			e.ID = newID()
		}
		seen[e.ID] = true
		if !slotRe.MatchString(e.Slot) {
			e.Slot = newID()
		}
		switch e.Type {
		case "sprite", "image":
			if !validSrc(e.Src) {
				return fmt.Errorf("image inconnue : %s", e.Src)
			}
		case "texte", "zone":
			if len([]rune(e.Text)) > 300 || len(e.Font) > 100 || len(e.DateFmt) > 60 || len(e.TimeFmt) > 60 || len(e.Preset) > 20 || len(e.Pack) > 60 || len(e.RepelIc) > 20 {
				return errors.New("texte trop long")
			}
		default:
			return errors.New("type d'élément inconnu")
		}
		noDecorAnim(e)
		clean(&e.X, -5000, 12000)
		clean(&e.Y, -5000, 12000)
		clean(&e.Scale, .05, 40)
		clean(&e.Rot, -360, 360)
		clean(&e.Opacity, 0, 1)
		clean(&e.Size, 6, 800)
		clean(&e.Line, 0, 60)
		clean(&e.First, 0, 400)
		clean(&e.BgOp, 0, 1)
		clean(&e.Pad, 0, 300)
		clean(&e.Cols, 0, 10)
		for _, c := range []*string{&e.Color, &e.Color2, &e.LineCol, &e.Bg} {
			if *c != "" && !colRe.MatchString(*c) {
				return errors.New("couleur invalide")
			}
		}
	}
	return nil
}

func defaultElements(src string, scale float64, smooth bool) []Element {
	w, h := float64(canvas[0]), float64(canvas[1])
	px := 3.0 // même taille de pixel que le sprite
	if !smooth && scale > 0 {
		px = scale
	}
	es := []Element{
		{ID: newID(), Type: "image", Src: "decor/herbe-jour.png", X: w / 2, Y: h*.62 + 13*px, Scale: px, Opacity: 1, Line: px, LineCol: "#ffffff"},
		{ID: newID(), Type: "texte", Text: tr("{compteur}", "{count}"), X: w / 2, Y: h * .78, Scale: 1, Opacity: 1, Font: "Arial", Bold: true, Size: 96, Color: "#ffffff", Line: 8, LineCol: "#1d1f26", Align: "center", Anim: "rebond"},
	}
	defer func() {
		for i := range es {
			es[i].Slot = newID()
		}
	}()
	if src != "" {
		es = slices.Insert(es, 1, Element{ID: newID(), Type: "sprite", Src: src, X: w / 2, Y: h * .62, Scale: scale, Smooth: smooth, Opacity: 1})
	}
	return es
}

type spritePick struct {
	Src    string
	Scale  float64 // 0 : garder l'échelle actuelle
	Smooth bool
	Like   string // shasse dont on reprend la mise en page
}

// applySprite place le sprite choisi dans le panneau (mu tenu).
func (a *App) applySprite(h *Hunt, p *spritePick) {
	if p == nil || (p.Src != "" && !validSrc(p.Src)) {
		return
	}
	scale := p.Scale
	if scale <= 0 {
		scale = 3
	}
	if len(h.Elements) == 0 {
		if l := a.find(p.Like); l != nil && len(l.Elements) > 0 {
			first := true
			for _, e := range l.Elements {
				if e.Type == "sprite" {
					if !first || p.Src == "" {
						continue
					}
					first = false
					e.Src = p.Src
					if e.Smooth != p.Smooth {
						e.Scale, e.Smooth = scale, p.Smooth
					}
				}
				e.ID = newID()
				h.Elements = append(h.Elements, e)
			}
			if !first || p.Src == "" {
				return
			}
		} else {
			h.Elements = defaultElements(p.Src, scale, p.Smooth)
			return
		}
	}
	if p.Src == "" {
		return
	}
	for i := range h.Elements {
		if e := &h.Elements[i]; e.Type == "sprite" {
			e.Src = p.Src
			if e.Smooth != p.Smooth {
				e.Scale, e.Smooth = scale, p.Smooth
			}
			return
		}
	}
	h.Elements = append(h.Elements, Element{ID: newID(), Slot: newID(), Type: "sprite", Src: p.Src, X: float64(canvas[0]) / 2, Y: float64(canvas[1]) * .62, Scale: scale, Smooth: p.Smooth, Opacity: 1})
}

func (a *App) refreshCanvas() bool {
	var v struct{ BaseWidth, BaseHeight int }
	if obs.Call("GetVideoSettings", nil, &v) == nil && v.BaseWidth > 0 {
		a.mu.Lock()
		canvas = [2]int{v.BaseWidth, v.BaseHeight}
		a.mu.Unlock()
		return true
	}
	return false
}

// ourSources relit dans OBS les sources créées par l'outil (emplacement -> sources ; "" pour l'ancien overlay plein écran).
func ourSources() map[string][]srcInfo {
	out := map[string][]srcInfo{}
	for _, kind := range []string{"browser_source", "image_source"} {
		var in struct {
			Inputs []struct {
				Name string `json:"inputName"`
			} `json:"inputs"`
		}
		if obs.Call("GetInputList", map[string]any{"inputKind": kind}, &in) != nil {
			return out
		}
		for _, i := range in.Inputs {
			var s struct {
				S struct {
					URL  string `json:"url"`
					Slot string `json:"shasse_slot"`
					Kind string `json:"shasse_type"`
				} `json:"inputSettings"`
			}
			if obs.Call("GetInputSettings", map[string]any{"inputName": i.Name}, &s) != nil {
				continue
			}
			if kind == "image_source" {
				if s.S.Slot != "" {
					out[s.S.Slot] = append(out[s.S.Slot], srcInfo{i.Name, true})
				}
			} else if slot, ok := strings.CutPrefix(s.S.URL, elementURL); ok {
				out[slot] = append(out[slot], srcInfo{i.Name, false})
				if s.S.Kind == "" { // source créée par une version précédente
					if k := app.slotKind(slot); k != "" {
						obs.Call("SetInputSettings", map[string]any{"inputName": i.Name, "inputSettings": map[string]string{"shasse_type": k}, "overlay": true}, nil)
					}
				}
			} else if strings.HasPrefix(s.S.URL, overlayURL) {
				out[""] = append(out[""], srcInfo{i.Name, false})
			}
		}
	}
	app.mu.Lock()
	app.srcs = out
	app.srcGen++
	app.mu.Unlock()
	return out
}

// slotKind : « pixel » pour les Pokémon et les décors, dont la source OBS est mise à l'échelle en mode Point.
func (a *App) slotKind(slot string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, h := range a.every() {
		for _, e := range h.Elements {
			if e.Slot == slot {
				return pixelKind(e)
			}
		}
	}
	return ""
}

func pixelKind(e Element) string {
	if e.Type == "sprite" || strings.HasPrefix(e.Src, "decor/") {
		return "pixel"
	}
	return "autre"
}

// applyPoint demande au script OBS de passer les nouvelles sources en « Point » (obs-websocket ne sait pas le faire).
func applyPoint() {
	if err := obs.Call("TriggerHotkeyByName", map[string]any{"hotkeyName": "shasse_point"}, nil); err != nil {
		log.Println("mise à l'échelle Point :", err)
	}
}

// onOBS : OBS peut charger les sources avant que l'outil soit prêt ; on recharge alors les pages.
func (a *App) onOBS() {
	for i := 0; i < 40 && !a.refreshCanvas(); i++ { // OBS accepte la connexion avant d'avoir fini de charger
		if obs.Status() != "ok" {
			return
		}
		time.Sleep(time.Second)
	}
	for _, ns := range ourSources() {
		for _, n := range ns {
			if n.Native {
				continue
			}
			obs.Call("PressInputPropertiesButton", map[string]any{"inputName": n.Name, "propertyName": "refreshnocache"}, nil)
		}
	}
	applyPoint()
	a.kickNames()
}

func currentScene() (string, error) {
	var s struct {
		A string `json:"currentProgramSceneName"`
	}
	var st struct {
		On bool `json:"studioModeEnabled"`
	}
	if obs.Call("GetStudioModeEnabled", nil, &st) == nil && st.On { // en mode studio, on prépare dans l'aperçu
		var p struct {
			A string `json:"currentPreviewSceneName"`
		}
		if obs.Call("GetCurrentPreviewScene", nil, &p) == nil && p.A != "" {
			return p.A, nil
		}
	}
	err := obs.Call("GetCurrentProgramScene", nil, &s)
	return s.A, err
}

// pokeName : nom du Pokémon d'un sprite, dans la langue choisie (mu tenu).
func pokeName(src string) string {
	n, form, _ := strings.Cut(src[strings.LastIndex(src, "/")+1:], "-")
	names := pokeNames
	if app.s.Lang == "en" {
		names = pokeNamesEn
	}
	name := names[n]
	if name == "" {
		name = "N° " + n
	}
	if form != "" {
		name += " " + form
	}
	return name
}

// firstPoke alimente {pokemon} dans les textes (mu tenu).
func firstPoke(h *Hunt) string {
	for _, e := range h.Elements {
		if e.Type == "sprite" {
			return pokeName(e.Src)
		}
	}
	return ""
}

// sourceName : nom de la source OBS d'un élément.
func sourceName(e Element, hunt string) string {
	switch {
	case e.Type == "sprite":
		return "Sprite - " + pokeName(e.Src) + " (SHOBS)"
	case e.Preset == "horloge":
		return tr("Date et heure", "Date and time") + " (SHOBS)"
	case e.Preset == "stats":
		return "Stats - " + hunt + " (SHOBS)"
	case e.Type == "zone":
		return "Encounter Slots - " + hunt + " (SHOBS)"
	case e.Type == "texte" && (strings.Contains(e.Text, "{compteur}") || strings.Contains(e.Text, "{count}")):
		return "Counter - " + hunt + " (SHOBS)"
	}
	return "Overlay - " + hunt + " (SHOBS)"
}

var autoName = regexp.MustCompile(`\(SHOBS\)( \d+)?( ~( \d+)?)?$|^Shasse - `)

func freeName(base string, used map[string]bool) string {
	n := base
	for k := 2; used[n]; k++ {
		n = fmt.Sprintf("%s %d", base, k)
	}
	used[n] = true
	return n
}

// usedNames : dans OBS, sources et scènes partagent les mêmes noms.
func usedNames() (map[string]bool, error) {
	var in struct {
		Inputs []struct {
			Name string `json:"inputName"`
		} `json:"inputs"`
	}
	var sc struct {
		Scenes []struct {
			Name string `json:"sceneName"`
		} `json:"scenes"`
	}
	if err := obs.Call("GetInputList", nil, &in); err != nil {
		return nil, err
	}
	obs.Call("GetSceneList", nil, &sc)
	used := map[string]bool{}
	for _, i := range in.Inputs {
		used[i.Name] = true
	}
	for _, i := range sc.Scenes {
		used[i.Name] = true
	}
	return used, nil
}

// syncNames : le nom des sources suit le Pokémon et la shasse affichés. Un nom choisi par l'utilisateur est respecté.
func syncNames() {
	createMu.Lock()
	defer createMu.Unlock()
	have := ourSources()
	var used map[string]bool
	changed := false
	for slot, names := range have {
		app.mu.Lock()
		h, e := app.forSlot(slot)
		want := ""
		if e != nil {
			want = sourceName(*e, h.Name)
		}
		app.mu.Unlock()
		if want == "" {
			continue
		}
		for _, src := range names {
			cur := src.Name
			rest, same := strings.CutPrefix(cur, want)
			if !autoName.MatchString(cur) || same && (rest == "" || numRe.MatchString(rest)) {
				continue
			}
			if used == nil {
				var err error
				if used, err = usedNames(); err != nil {
					return
				}
			}
			n := freeName(want, used)
			if err := obs.Call("SetInputName", map[string]any{"inputName": cur, "newInputName": n}, nil); err != nil {
				log.Println("nom de source :", err)
			} else {
				delete(used, cur)
				changed = true
			}
		}
	}
	if changed {
		ourSources() // les noms ont changé : relire la liste
	}
}

var numRe = regexp.MustCompile(`^ \d+$`)

func (a *App) namer() {
	for range a.rename {
		time.Sleep(700 * time.Millisecond) // regroupe les modifications rapprochées
		select {
		case <-a.rename:
		default:
		}
		syncNames()
	}
}

func (a *App) kickNames() {
	select {
	case a.rename <- struct{}{}:
	default:
	}
}

var createMu sync.Mutex

// addToOBS crée une source OBS par élément. Celles qui existent déjà gardent leur place.
func addToOBS(id, slot string) (string, error) {
	createMu.Lock()
	defer createMu.Unlock()
	app.refreshCanvas()
	scene, err := currentScene()
	if err != nil {
		return "", err
	}
	app.mu.Lock()
	h := app.find(id)
	if h == nil {
		app.mu.Unlock()
		return "", errors.New("Cette shasse n'existe plus.")
	}
	es, name := slices.Clone(h.Elements), h.Name
	app.mu.Unlock()
	siblings := slices.Clone(es)
	if slot != "" { // un seul élément
		es = slices.DeleteFunc(es, func(e Element) bool { return e.Slot != slot })
	}
	if len(es) == 0 {
		return "", errors.New("Ajoute d'abord un élément.")
	}
	used, err := usedNames()
	if err != nil {
		return "", err
	}
	have, made := ourSources(), 0
	for _, e := range es {
		var it struct {
			ID int `json:"sceneItemId"`
		}
		if ns := have[e.Slot]; len(ns) > 0 {
			if obs.Call("GetSceneItemId", map[string]any{"sceneName": scene, "sourceName": ns[0].Name}, &it) == nil {
				continue
			}
			err = obs.Call("CreateSceneItem", map[string]any{"sceneName": scene, "sourceName": ns[0].Name}, &it)
		} else {
			app.mu.Lock()
			want := sourceName(e, name)
			app.mu.Unlock()
			n := freeName(want, used)
			kind, set := elementSettings(e, nativeOK(e))
			err = obs.Call("CreateInput", map[string]any{"sceneName": scene, "inputName": n, "inputKind": kind, "inputSettings": set}, &it)
		}
		if err != nil {
			return "", err
		}
		// ancrage au milieu du bas (ou à gauche / à droite pour un texte aligné) : un nouveau sprite garde les pieds au même endroit
		align := 8
		if e.Type == "texte" {
			align += map[string]int{"left": 1, "right": 2}[e.Align]
		}
		obs.Call("SetSceneItemTransform", map[string]any{"sceneName": scene, "sceneItemId": it.ID,
			"sceneItemTransform": map[string]any{"positionX": e.X, "positionY": e.Y, "alignment": align}}, nil)
		if slot != "" && strings.HasPrefix(e.Src, "decor/") { // un décor ajouté après coup passe sous les autres éléments
			low := -1
			for _, o := range siblings {
				if ns := have[o.Slot]; o.Slot != slot && len(ns) > 0 {
					var x struct {
						ID    int `json:"sceneItemId"`
						Index int `json:"sceneItemIndex"`
					}
					if obs.Call("GetSceneItemId", map[string]any{"sceneName": scene, "sourceName": ns[0].Name}, &x) == nil &&
						obs.Call("GetSceneItemIndex", map[string]any{"sceneName": scene, "sceneItemId": x.ID}, &x) == nil && (low < 0 || x.Index < low) {
						low = x.Index
					}
				}
			}
			if low >= 0 {
				obs.Call("SetSceneItemIndex", map[string]any{"sceneName": scene, "sceneItemId": it.ID, "sceneItemIndex": low}, nil)
			}
		}
		made++
	}
	applyPoint()
	ourSources() // met à jour la liste des sources connues
	if made == 0 {
		return "Tout est déjà dans la scène « " + scene + " ».", nil
	}
	return fmt.Sprintf("%d source(s) ajoutée(s) à la scène « %s ».", made, scene), nil
}

// forSlot choisit la shasse affichée par une source : la dernière lancée, sinon celle en cours de réglage, sinon la dernière gardée à l'écran (mu tenu).
func (a *App) forSlot(slot string) (*Hunt, *Element) {
	get := func(h *Hunt) *Element {
		if h != nil {
			for i := range h.Elements {
				if h.Elements[i].Slot == slot {
					return &h.Elements[i]
				}
			}
		}
		return nil
	}
	if a.ved != nil { // la shasse du shiny passe devant les autres
		if h := a.find(a.ved.Hunt); get(h) != nil {
			return h, get(h)
		}
	}
	for i := len(a.order) - 1; i >= 0; i-- {
		if a.active[a.order[i]] != nil {
			if h := a.find(a.order[i]); get(h) != nil {
				return h, get(h)
			}
		}
	}
	if time.Since(a.previewAt) < 3*time.Second {
		if h := a.find(a.preview); get(h) != nil {
			return h, get(h)
		}
	}
	for i := len(a.order) - 1; i >= 0; i-- {
		if h := a.find(a.order[i]); get(h) != nil && h.Keep {
			return h, get(h)
		}
	}
	all := a.every()
	for i := len(all) - 1; i >= 0; i-- {
		if h := all[i]; h.Keep && get(h) != nil {
			return h, get(h)
		}
	}
	return nil, nil
}

// slotFree : plus aucune shasse n'utilise cet emplacement (mu tenu).
func (a *App) slotFree(slot string) bool {
	for _, h := range a.every() {
		for _, e := range h.Elements {
			if e.Slot == slot {
				return false
			}
		}
	}
	return true
}

func removeSource(slot string) {
	for _, n := range ourSources()[slot] {
		dropInput(n.Name)
	}
}

var httpc = &http.Client{Timeout: 20 * time.Second}

func serveSprite(w http.ResponseWriter, r *http.Request) {
	url, local, ok := findSprite(strings.TrimPrefix(r.URL.Path, "/"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(local); err != nil {
		if err := fetchSprite(url, local); err != nil {
			log.Println("sprite :", err)
			http.Error(w, "Sprite indisponible : vérifie ta connexion Internet.", 502)
			return
		}
	}
	w.Header().Set("Cache-Control", "max-age=604800")
	http.ServeFile(w, r, local)
}

func fetchSprite(url, local string) error {
	res, err := httpc.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s : %s", url, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	if err != nil {
		return err
	}
	if !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return errors.New("réponse inattendue")
	}
	spriteMu.Lock()
	defer spriteMu.Unlock()
	os.MkdirAll(filepath.Dir(local), 0o755)
	if err := os.WriteFile(local+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(local+".tmp", local)
}

func upload(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 25<<20))
	if err != nil {
		reply(w, nil, errors.New("Image trop lourde (25 Mo maximum)."))
		return
	}
	ext := map[string]string{"image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "image/jpeg": ".jpg"}[http.DetectContentType(b)]
	if ext == "" {
		reply(w, nil, errors.New("Format non pris en charge : utilise PNG, GIF, WebP ou JPG."))
		return
	}
	n := r.URL.Query().Get("nom")
	n = strings.TrimSuffix(n, filepath.Ext(n))
	n = strings.Trim(regexp.MustCompile(`[^\p{L}\p{N} _-]+`).ReplaceAllString(n, "_"), " ")
	if c := []rune(n); len(c) > 50 {
		n = string(c[:50])
	}
	if n == "" {
		n = "image"
	}
	name := n + ext
	for i := 2; ; i++ {
		old, err := os.ReadFile(filepath.Join(app.dir, "perso", name))
		if err != nil || bytes.Equal(old, b) {
			break
		}
		name = fmt.Sprintf("%s-%d%s", n, i, ext)
	}
	err = os.WriteFile(filepath.Join(app.dir, "perso", name), b, 0o644)
	reply(w, map[string]string{"src": "perso/" + name}, err)
}

func overlayRoutes(m *http.ServeMux) {
	serve := func(path, file, ct string) {
		m.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			b, _ := files.ReadFile("ui/" + file)
			w.Header().Set("Content-Type", ct)
			w.Write(b)
		})
	}
	serve("/element", "element.html", "text/html; charset=utf-8")
	serve("/overlay", "overlay.html", "text/html; charset=utf-8")
	serve("/editeur", "editeur.html", "text/html; charset=utf-8")
	serve("/commun.js", "commun.js", "text/javascript; charset=utf-8")
	serve("/catalogue.json", "catalogue.json", "application/json")
	m.HandleFunc("GET /sprite/", serveSprite)
	m.HandleFunc("GET /decor/{n}", func(w http.ResponseWriter, r *http.Request) {
		b, err := files.ReadFile("ui/decor/" + r.PathValue("n"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(b)
	})
	m.HandleFunc("GET /perso/{n}", func(w http.ResponseWriter, r *http.Request) {
		if n := r.PathValue("n"); fileRe.MatchString(n) {
			http.ServeFile(w, r, filepath.Join(app.dir, "perso", n))
			return
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("GET /scene.jpg", func(w http.ResponseWriter, r *http.Request) {
		s, err := currentScene()
		var b []byte
		if err == nil {
			b, err = obs.ShotAt(s, 1280, 80)
		}
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(b)
	})
	m.HandleFunc("GET /api/overlay", func(w http.ResponseWriter, r *http.Request) {
		type oh struct {
			ID       string         `json:"id"`
			Name     string         `json:"name"`
			Pokemon  string         `json:"pokemon"`
			Count    int            `json:"count"`
			Active   bool           `json:"active"`
			Keep     bool           `json:"keep"`
			Elements []Element      `json:"elements"`
			Info     map[string]any `json:"info"`
		}
		all := r.URL.Query().Has("tout")
		app.mu.Lock()
		if p := r.URL.Query().Get("apercu"); p != "" {
			app.preview, app.previewAt = p, time.Now()
		}
		out := []oh{}
		hs := app.s.Hunts
		if all {
			app.common()
			hs = app.every()
		}
		for _, h := range hs {
			on := app.active[h.ID] != nil
			if all || on || h.Keep {
				es := append([]Element{}, h.Elements...)
				if !all { // ancien overlay plein écran : sans les éléments devenus des sources OBS
					es = slices.DeleteFunc(es, func(e Element) bool { return len(app.srcs[e.Slot]) > 0 })
				}
				out = append(out, oh{h.ID, h.Name, firstPoke(h), h.Count, on, h.Keep, es, app.huntView(h)})
			}
		}
		c, lang, clock, heavy := canvas, app.s.Lang, app.clockShown(), 0
		if all {
			heavy = len(app.heavy())
		}
		app.mu.Unlock()
		reply(w, map[string]any{"w": c[0], "h": c[1], "hunts": out, "lang": lang, "clock": clock, "heavy": heavy}, nil)
	})
	m.HandleFunc("GET /api/biblio", func(w http.ResponseWriter, r *http.Request) {
		decor, perso, labels := []string{}, []string{}, map[string]string{}
		var list [][2]string
		b, _ := files.ReadFile("ui/decor/liste.json")
		json.Unmarshal(b, &list)
		for _, d := range list {
			decor = append(decor, "decor/"+d[0])
			labels["decor/"+d[0]] = d[1]
		}
		ps, _ := os.ReadDir(filepath.Join(app.dir, "perso"))
		for _, e := range ps {
			if fileRe.MatchString(e.Name()) {
				perso = append(perso, "perso/"+e.Name())
			}
		}
		reply(w, map[string]any{"decor": decor, "perso": perso, "labels": labels, "fonts": fonts()}, nil)
	})
	m.HandleFunc("POST /api/upload", upload)
	post(m, "/api/elements", func(b struct {
		ID       string
		Elements []Element
		Keep     bool
	}) (any, error) {
		if err := checkElements(b.Elements); err != nil {
			return nil, err
		}
		app.mu.Lock()
		defer app.mu.Unlock()
		h := app.find(b.ID)
		if h == nil {
			return nil, errors.New("Cette shasse n'existe plus.")
		}
		h.Elements, h.Keep = b.Elements, b.Keep
		app.save()
		app.kickNames()
		return map[string]bool{"ok": true}, nil
	})
	post(m, "/api/obs-overlay", func(b struct{ ID, Slot string }) (any, error) {
		s, err := addToOBS(b.ID, b.Slot)
		return map[string]string{"message": s}, err
	})
	post(m, "/api/taille", func(b struct {
		Slot string
		W, H int
	}) (any, error) { // la page mesure son contenu, la source OBS s'y ajuste
		if !slotRe.MatchString(b.Slot) || b.W < 1 || b.H < 1 || b.W > 6000 || b.H > 6000 {
			return nil, errors.New("taille invalide")
		}
		app.mu.Lock()
		ns := app.srcs[b.Slot]
		app.mu.Unlock()
		if len(ns) == 0 {
			ns = ourSources()[b.Slot]
		}
		for _, n := range ns {
			if n.Native {
				continue
			}
			if err := obs.Call("SetInputSettings", map[string]any{"inputName": n.Name, "inputSettings": map[string]int{"width": b.W, "height": b.H}, "overlay": true}, nil); err != nil {
				return nil, err
			}
		}
		return map[string]bool{"ok": true}, nil
	})
	post(m, "/api/retirer", func(b struct{ Slot string }) (any, error) {
		app.mu.Lock()
		free := slotRe.MatchString(b.Slot) && app.slotFree(b.Slot)
		app.mu.Unlock()
		if free {
			removeSource(b.Slot)
		}
		return map[string]bool{"retire": free}, nil
	})
	m.HandleFunc("GET /ws", serveSlot)
	post(m, "/api/alleger", func(struct{}) (any, error) {
		s, err := lighten()
		return map[string]string{"message": s}, err
	})
	m.HandleFunc("GET /api/element", func(w http.ResponseWriter, r *http.Request) {
		app.mu.Lock()
		var out any
		if h, e := app.forSlot(r.URL.Query().Get("s")); e != nil {
			v := app.huntView(h)
			v["e"] = *e
			out = v
		}
		app.mu.Unlock()
		reply(w, out, nil)
	})
}
