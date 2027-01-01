package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Console struct {
	Source    string  `json:"source"`
	Img       string  `json:"img"`
	X         float64 `json:"x"` // position relative dans la source (0 à 1)
	Y         float64 `json:"y"`
	W         float64 `json:"w"`
	H         float64 `json:"h"`
	FrameH    int     `json:"frameH"`
	Threshold int     `json:"threshold"`
}

type Hunt struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Color    string    `json:"color"`
	Count    int       `json:"count"`
	Step     int       `json:"step"`
	Method   string    `json:"method"`
	Pause    float64   `json:"pause"` // secondes
	Consoles []Console `json:"consoles"`
	Text     string    `json:"text"` // source texte OBS
	File     string    `json:"file"` // .txt choisi par l'utilisateur
	Group    string    `json:"group"`
	Zone     string    `json:"zone"`    // zone de rencontres
	Odds     int       `json:"odds"`    // 1 chance sur N d'être shiny
	Elapsed  float64   `json:"elapsed"` // secondes, shasse lancée
	Timed    int       `json:"timed"`   // rencontres comptées pendant ce temps
	Elements []Element `json:"elements,omitempty"`
	Keep     bool      `json:"keep"` // overlay visible même à l'arrêt
}

type Group struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Closed bool    `json:"closed"`
	Game   string  `json:"game,omitempty"`
	Scene  string  `json:"scene,omitempty"` // scène affichée au shiny
	Assets []Asset `json:"assets,omitempty"`
}

type Store struct {
	Groups         []*Group            `json:"groups,omitempty"`
	Zones          []*Zone             `json:"zones,omitempty"`
	Found          []Found             `json:"found,omitempty"`
	Common         *Hunt               `json:"common,omitempty"`
	ShinyScene     string              `json:"shinyScene,omitempty"`
	Serials        map[string][]string `json:"serials,omitempty"` // numéros déjà vus pour chaque source
	Hidden         []string            `json:"hidden,omitempty"`  // sources retirées de l'onglet Consoles
	ManualConsoles bool                `json:"manualConsoles,omitempty"`
	Lang           string              `json:"lang,omitempty"` // noms des Pokémon : "" français, "en" anglais
	UI             string              `json:"ui"`             // langue du panneau : "en" par défaut, ou "fr"
	Hunts          []*Hunt             `json:"hunts"`
	Last           []string            `json:"last"`
	Port           int                 `json:"port,omitempty"`
	Password       string              `json:"password,omitempty"`
}

type live struct { // état d'une console pendant une shasse
	trig  Trigger
	tpl   *Frame
	score float64
	err   string
	hits  int
}

type App struct {
	mu     sync.Mutex
	dir    string
	s      Store
	active map[string][]*live
	owner  map[string]string // source texte -> shasse affichée
	sent   map[string]string
	kick   chan struct{}
	busy   map[string]bool
	shotMu sync.Mutex
	shots  map[int][]byte
	shotN  int

	order     []string // shasses, de la plus ancienne à la dernière lancée
	ved       *vedette // console mise en avant au shiny
	preview   string   // shasse en cours de réglage dans le panneau
	previewAt time.Time
	rename    chan struct{}
	srcs      map[string][]srcInfo // emplacement -> sources d'OBS
	srcGen    int
}

var (
	app   *App
	obs   = &OBS{status: "attente"}
	imgRe = regexp.MustCompile(`^[0-9a-f]{16}\.png$`)
	bad   = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
)

func newID() string { b := make([]byte, 8); rand.Read(b); return hex.EncodeToString(b) }

func newApp(dir string) (*App, error) {
	a := &App{dir: dir, active: map[string][]*live{}, owner: map[string]string{}, sent: map[string]string{},
		kick: make(chan struct{}, 1), rename: make(chan struct{}, 1), busy: map[string]bool{}, shots: map[int][]byte{}}
	for _, d := range []string{"images", "compteurs", "commandes", "perso", "sprites"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return nil, err
		}
	}
	p := filepath.Join(dir, "shasses.json")
	b, err := os.ReadFile(p)
	if err == nil {
		if err = json.Unmarshal(b, &a.s); err != nil {
			// fichier abîmé : on le met de côté plutôt que de l'écraser
			os.Rename(p, p+".abime-"+time.Now().Format("20060102-150405"))
			a.s = Store{}
			if b, e := os.ReadFile(p + ".bak"); e == nil {
				json.Unmarshal(b, &a.s)
			}
		}
	}
	if a.s.UI != "fr" && a.s.UI != "en" {
		a.s.UI = "en"
		if len(a.s.Hunts)+len(a.s.Groups) > 0 { // versions d'avant le choix de la langue : elles étaient en français
			a.s.UI = "fr"
		} else {
			a.s.Lang = "en"
		}
	}
	a.writeLang()
	a.order = slices.Clone(a.s.Last) // après un redémarrage, on réaffiche la dernière session
	for _, h := range a.every() {    // fichiers des versions précédentes
		for i := range h.Elements {
			migrate(&h.Elements[i])
		}
	}
	return a, nil
}

// writeLang indique la langue au script d'OBS, pour le nom des raccourcis.
func (a *App) writeLang() {
	os.WriteFile(filepath.Join(a.dir, "langue.txt"), []byte(a.s.UI), 0o644)
}

// tr choisit le texte que SHOBS écrit dans OBS ou dans les données (mu tenu).
func tr(fr, en string) string {
	if app != nil && app.s.UI == "fr" {
		return fr
	}
	return en
}

func (a *App) save() { // mu tenu
	b, _ := json.MarshalIndent(a.s, "", "  ")
	p := filepath.Join(a.dir, "shasses.json")
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		log.Println("sauvegarde :", err)
		return
	}
	os.Remove(p + ".bak")
	os.Rename(p, p+".bak")
	if err := os.Rename(p+".tmp", p); err != nil {
		log.Println("sauvegarde :", err)
	}
}

func (a *App) find(id string) *Hunt {
	if id == commonID {
		return a.common()
	}
	for _, h := range a.s.Hunts {
		if h.ID == id {
			return h
		}
	}
	return nil
}

// sortHunts range les shasses comme à l'écran (groupes puis reste) : les numéros des raccourcis suivent (mu tenu).
func (a *App) sortHunts() {
	rank := map[string]int{}
	for i, g := range a.s.Groups {
		rank[g.ID] = i - len(a.s.Groups)
	}
	for _, h := range a.s.Hunts {
		if rank[h.Group] == 0 {
			h.Group = ""
		}
	}
	slices.SortStableFunc(a.s.Hunts, func(x, y *Hunt) int { return rank[x.Group] - rank[y.Group] })
}

// Move range une shasse avant ou après une autre, ou à la fin d'un groupe ("" : hors groupe).
func (a *App) Move(id, target, group string, after bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	h, t := a.find(id), a.find(target)
	if h == nil || id == commonID || target == commonID || id == target {
		return errors.New("déplacement impossible")
	}
	a.s.Hunts = slices.DeleteFunc(a.s.Hunts, func(x *Hunt) bool { return x == h })
	if t != nil {
		i := slices.Index(a.s.Hunts, t)
		if after {
			i++
		}
		h.Group = t.Group
		a.s.Hunts = slices.Insert(a.s.Hunts, i, h)
	} else {
		if group != "" && a.group(group) == nil {
			group = ""
		}
		h.Group = group
		a.s.Hunts = append(a.s.Hunts, h)
	}
	a.changed()
	return nil
}

func (a *App) GroupAction(id, op, name string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if op == "new" {
		used := map[string]bool{}
		for _, g := range a.s.Groups {
			used[g.Name] = true
		}
		g := &Group{ID: newID(), Name: freeName("Shiny Quest", used)}
		a.s.Groups = append(a.s.Groups, g)
		a.changed()
		return g.ID, nil
	}
	i := slices.IndexFunc(a.s.Groups, func(g *Group) bool { return g.ID == id })
	if i < 0 {
		return "", errors.New("Ce groupe n'existe plus.")
	}
	g := a.s.Groups[i]
	switch op {
	case "rename":
		if name = strings.TrimSpace(name); name == "" || len([]rune(name)) > 60 {
			return "", errors.New("Nom de groupe invalide.")
		}
		g.Name = name
	case "game":
		if len([]rune(name)) > 40 {
			return "", errors.New("action inconnue")
		}
		g.Game = name
	case "fold":
		g.Closed = !g.Closed
	case "up":
		if i > 0 {
			a.s.Groups[i], a.s.Groups[i-1] = a.s.Groups[i-1], g
		}
	case "delete": // les shasses sont gardées, hors groupe
		a.s.Groups = slices.Delete(a.s.Groups, i, i+1)
	case "start":
		for _, h := range a.s.Hunts {
			if h.Group == id {
				a.start(h)
			}
		}
		a.rememberSession()
	case "stop":
		for _, h := range a.s.Hunts {
			if h.Group == id {
				a.stop(h.ID)
			}
		}
	default:
		return "", errors.New("action inconnue")
	}
	a.changed()
	return id, nil
}

func (a *App) changed() {
	a.sortHunts()
	a.save()
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func (a *App) republish() {
	a.mu.Lock()
	for k := range a.sent {
		if strings.HasPrefix(k, "t:") {
			delete(a.sent, k)
		}
	}
	a.mu.Unlock()
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func (a *App) txtPath(h *Hunt) string {
	if h.File != "" {
		return h.File
	}
	return filepath.Join(a.dir, "compteurs", strings.Trim(bad.ReplaceAllString(h.Name, "_"), ". ")+"-"+h.ID[:4]+".txt")
}

// publisher écrit les compteurs, dans l'ordre, dans les .txt et les sources texte d'OBS.
func (a *App) publisher() {
	type job struct{ key, target, val string }
	for {
		select {
		case <-a.kick:
		case <-time.After(3 * time.Second): // nouvel essai si une écriture a échoué
		}
		var jobs []job
		a.mu.Lock()
		for _, h := range a.s.Hunts {
			v := strconv.Itoa(h.Count)
			p := a.txtPath(h)
			if a.sent["f:"+p] != v {
				jobs = append(jobs, job{"f:" + p, p, v})
			}
			if h.Text != "" && a.owner[h.Text] == h.ID && a.sent["t:"+h.Text] != v {
				jobs = append(jobs, job{"t:" + h.Text, h.Text, v})
			}
		}
		a.mu.Unlock()
		for _, j := range jobs {
			var err error
			if j.key[0] == 'f' {
				err = os.WriteFile(j.target, []byte(j.val), 0o644)
			} else {
				err = setText(j.target, j.val)
			}
			if err == nil {
				a.mu.Lock()
				a.sent[j.key] = j.val
				a.mu.Unlock()
			} else if err != errOffline {
				log.Println("affichage", j.target, ":", err)
			}
		}
	}
}

func setText(source, val string) error {
	var cur struct {
		Kind string `json:"inputKind"`
	}
	if err := obs.Call("GetInputSettings", map[string]any{"inputName": source}, &cur); err != nil {
		return err
	}
	set := map[string]any{"text": val}
	if strings.Contains(cur.Kind, "gdiplus") {
		set["read_from_file"] = false
	} else {
		set["from_file"] = false
	}
	return obs.Call("SetInputSettings", map[string]any{"inputName": source, "inputSettings": set, "overlay": true}, nil)
}

func (a *App) start(h *Hunt) error { // mu tenu
	if a.active[h.ID] != nil {
		return nil
	}
	ls := []*live{}
	for _, c := range h.Consoles {
		l := &live{}
		t, err := loadFrame(filepath.Join(a.dir, "images", c.Img))
		if err != nil {
			l.err = "Image à recapturer"
		} else {
			l.tpl = t
		}
		ls = append(ls, l)
	}
	a.active[h.ID] = ls
	a.kickNames()
	a.order = append(slices.DeleteFunc(a.order, func(x string) bool { return x == h.ID }), h.ID)
	if h.Text != "" {
		a.owner[h.Text] = h.ID
		delete(a.sent, "t:"+h.Text)
	}
	return nil
}

func (a *App) stop(id string) { delete(a.active, id) }

func (a *App) rememberSession() {
	if len(a.active) > 0 {
		a.s.Last = a.s.Last[:0]
		for _, h := range a.s.Hunts {
			if a.active[h.ID] != nil {
				a.s.Last = append(a.s.Last, h.ID)
			}
		}
	}
}

func (a *App) Action(id, op string, val int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch op {
	case "stopall":
		a.active = map[string][]*live{}
		return nil
	case "resume":
		for _, l := range a.s.Last {
			if h := a.find(l); h != nil {
				a.start(h)
			}
		}
		a.changed()
		return nil
	case "allplus", "allminus":
		for _, h := range a.s.Hunts {
			if a.active[h.ID] != nil {
				if op == "allplus" {
					a.bump(h, 1)
				} else {
					a.bump(h, -1)
				}
			}
		}
		a.changed()
		return nil
	}
	h := a.find(id)
	if h == nil || id == commonID {
		return errors.New("shasse introuvable")
	}
	claim := func() {
		if h.Text != "" && a.owner[h.Text] == "" {
			a.owner[h.Text] = h.ID
		}
	}
	switch op {
	case "toggle":
		if a.active[id] != nil {
			a.stop(id)
		} else {
			a.start(h)
			a.rememberSession()
		}
	case "plus":
		a.bump(h, 1)
		claim()
	case "minus":
		a.bump(h, -1)
		claim()
	case "set":
		if val < 0 || val > 99999999 {
			return errors.New("nombre invalide")
		}
		h.Count = val
		if val == 0 { // nouveau départ
			h.Elapsed, h.Timed = 0, 0
		}
		claim()
	case "color":
		if val < 0 || val > 0xffffff {
			return errors.New("couleur invalide")
		}
		h.Color = fmt.Sprintf("#%06x", val)
	case "up":
		i := slices.Index(a.s.Hunts, h)
		if i > 0 && a.s.Hunts[i-1].Group == h.Group {
			a.s.Hunts[i], a.s.Hunts[i-1] = a.s.Hunts[i-1], a.s.Hunts[i]
		}
	case "duplicate":
		n := *h
		n.ID, n.Name, n.Count, n.File = newID(), h.Name+tr(" (copie)", " (copy)"), 0, ""
		n.Elapsed, n.Timed = 0, 0
		n.Consoles, n.Elements = slices.Clone(h.Consoles), slices.Clone(h.Elements) // mêmes sources OBS
		a.s.Hunts = append(a.s.Hunts, &n)
	case "delete":
		a.stop(id)
		for t, o := range a.owner {
			if o == id {
				delete(a.owner, t)
			}
		}
		a.s.Hunts = slices.DeleteFunc(a.s.Hunts, func(x *Hunt) bool { return x == h })
	default:
		return errors.New("action inconnue")
	}
	a.changed()
	return nil
}

func (a *App) SaveHunt(n *Hunt, readFile bool, pick *spritePick) (*Hunt, error) {
	if pick != nil {
		a.refreshCanvas()
	}
	n.Name = strings.TrimSpace(n.Name)
	if n.Name == "" {
		return nil, errors.New("Donne un nom à la shasse.")
	}
	if len([]rune(n.Name)) > 60 {
		return nil, errors.New("Le nom est trop long (60 caractères maximum).")
	}
	n.File = strings.Trim(strings.TrimSpace(n.File), `"`)
	if n.File != "" && (!strings.EqualFold(filepath.Ext(n.File), ".txt") || !filepath.IsAbs(n.File)) {
		return nil, errors.New("Le fichier compteur doit être un chemin complet vers un .txt.")
	}
	if n.File != "" {
		b, err := os.ReadFile(n.File)
		if err != nil {
			if _, e := os.Stat(filepath.Dir(n.File)); e != nil {
				return nil, errors.New("Le dossier du fichier compteur n'existe pas.")
			}
		} else {
			v, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")))
			if err != nil && strings.TrimSpace(string(b)) != "" {
				return nil, errors.New("Ce .txt contient autre chose qu'un nombre, je n'y touche pas.")
			}
			if readFile && err == nil {
				n.Count = max(0, v)
			}
		}
	}
	if n.Step < 1 || n.Step > 1000 {
		return nil, errors.New("L'incrément doit être entre 1 et 1000.")
	}
	n.Pause = math.Min(600, math.Max(0, n.Pause))
	n.Count = max(0, n.Count)
	n.Odds = min(10000000, max(0, n.Odds))
	if n.ID == commonID {
		return nil, errors.New("shasse introuvable")
	}
	for i := range n.Consoles {
		c := &n.Consoles[i]
		if c.Source == "" {
			return nil, errors.New("Choisis la source OBS de chaque console.")
		}
		if !imgRe.MatchString(c.Img) || !(c.X >= 0 && c.Y >= 0 && c.W > 0 && c.H > 0 && c.X+c.W <= 1.01 && c.Y+c.H <= 1.01) {
			return nil, fmt.Errorf("Capture l'image à détecter sur « %s ».", c.Source)
		}
		c.Threshold = min(99, max(50, c.Threshold))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	old := a.find(n.ID)
	n.Elapsed, n.Timed = 0, 0
	n.Elements, n.Keep = nil, true // l'overlay se modifie dans l'éditeur
	if old != nil {
		n.Elements, n.Keep = old.Elements, old.Keep
		n.Elapsed, n.Timed = old.Elapsed, old.Timed
	}
	a.applySprite(n, pick)
	if old == nil {
		n.ID = newID()
		a.s.Hunts = append(a.s.Hunts, n)
	} else {
		if old.Text != "" && old.Text != n.Text && a.owner[old.Text] == old.ID {
			delete(a.owner, old.Text)
		}
		on := a.active[n.ID] != nil
		a.stop(n.ID)
		*old = *n
		if on {
			a.start(old)
		}
	}
	a.changed()
	a.kickNames()
	return n, nil
}

func (a *App) Capture(shot, x, y, w, h int) (map[string]any, error) {
	a.shotMu.Lock()
	b := a.shots[shot]
	a.shotMu.Unlock()
	if b == nil {
		return nil, errors.New("Cette image a expiré, refais la capture.")
	}
	f, err := decodeFrame(b)
	if err != nil {
		return nil, err
	}
	x, y = max(0, x), max(0, y)
	w, h = min(w, f.W-x), min(h, f.H-y)
	if w < 12 || h < 12 {
		return nil, errors.New("La zone est trop petite.")
	}
	im := f.crop(x, y, w, h)
	name := newID() + ".png"
	if err := savePNG(filepath.Join(a.dir, "images", name), im); err != nil {
		return nil, err
	}
	warn := ""
	if contrast(toFrame(im)) < flatContrast {
		warn = "Zone presque unie : un fondu noir ou blanc pourrait compter pour une rencontre. Inclus un texte ou un dessin."
	}
	fw, fh := float64(f.W), float64(f.H)
	return map[string]any{"img": name, "x": float64(x) / fw, "y": float64(y) / fh, "w": float64(w) / fw, "h": float64(h) / fh, "frameH": f.H, "warn": warn}, nil
}

func (a *App) AddShot(b []byte) int {
	a.shotMu.Lock()
	defer a.shotMu.Unlock()
	a.shotN++
	a.shots[a.shotN] = b
	delete(a.shots, a.shotN-120)
	return a.shotN
}

// detector analyse chaque source active cinq fois par seconde. Une source partagée n'est lue qu'une fois.
func (a *App) detector() {
	for range time.Tick(200 * time.Millisecond) {
		a.mu.Lock()
		want := map[string]bool{}
		for _, h := range a.s.Hunts {
			if a.active[h.ID] != nil {
				for _, c := range h.Consoles {
					want[c.Source] = true
				}
			}
		}
		for src := range want {
			if !a.busy[src] {
				a.busy[src] = true
				go a.scan(src)
			}
		}
		a.mu.Unlock()
	}
}

func (a *App) scan(src string) {
	defer func() { a.mu.Lock(); delete(a.busy, src); a.mu.Unlock() }()
	b, err := obs.Shot(src)
	var f *Frame
	if err == nil {
		f, err = decodeFrame(b)
	}
	type item struct {
		c Console
		l *live
		s float64
	}
	var items []item
	a.mu.Lock()
	for _, h := range a.s.Hunts {
		for i, l := range a.active[h.ID] {
			if h.Consoles[i].Source != src {
				continue
			}
			if err != nil {
				l.score, l.err = 0, "Pas d'image de cette source"
			} else if l.tpl == nil {
				l.err = "Image à recapturer"
			} else if d := h.Consoles[i].FrameH - f.H; d < -2 || d > 2 {
				l.score, l.err = 0, "Format de la source changé : recapture l'image"
			} else {
				items = append(items, item{h.Consoles[i], l, 0})
			}
		}
	}
	a.mu.Unlock()
	for i := range items {
		it := &items[i]
		it.s = score(f, it.l.tpl, int(math.Round(it.c.X*float64(f.W))), int(math.Round(it.c.Y*float64(f.H))))
	}
	now, dirty := time.Now(), false
	a.mu.Lock()
	for _, h := range a.s.Hunts {
		for i, l := range a.active[h.ID] {
			for _, it := range items {
				if it.l != l { // la shasse a pu être arrêtée ou modifiée entre-temps
					continue
				}
				l.score, l.err = it.s, ""
				if l.trig.Feed(it.s, float64(h.Consoles[i].Threshold), now, time.Duration(h.Pause*float64(time.Second))) {
					a.bump(h, h.Step)
					log.Printf("rencontre : %s, %s, %.0f %% -> %d", h.Name, src, it.s, h.Count)
					l.hits++
					dirty = true
				}
			}
		}
	}
	if dirty {
		a.changed()
	}
	a.mu.Unlock()
}
