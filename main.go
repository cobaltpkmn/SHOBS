package main

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const addr = "127.0.0.1:4878"

func main() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	// une seule instance : le port sert de verrou (l'ancienne peut être en train de se fermer)
	var ln net.Listener
	for i := 0; i < 20; i++ {
		if ln, err = net.Listen("tcp", addr); err == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if err != nil {
		return
	}
	old := filepath.Join(filepath.Dir(exe), "donnees", "commandes") // ancien script encore chargé
	dir := dataDir(filepath.Dir(exe))
	if f, e := os.Create(filepath.Join(dir, "journal.txt")); e == nil {
		log.SetOutput(f)
	}
	if app, err = newApp(dir); err != nil {
		log.Fatal(err)
	}
	loadCatalog()
	cmds := filepath.Join(dir, "commandes")
	left, _ := filepath.Glob(filepath.Join(cmds, "*.cmd"))
	for _, f := range left {
		os.Remove(f)
	}
	go obs.Run(func() (int, string) { app.mu.Lock(); defer app.mu.Unlock(); return app.s.Port, app.s.Password })
	go app.publisher()
	go app.detector()
	go app.namer()
	go app.clock()
	go app.awake()
	go app.natives()
	go app.consoleWatch()
	go app.watchNames()
	go cleanRenders()
	go watchCommands(cmds)
	if filepath.Dir(old) != dir {
		go watchCommands(old)
	}
	go app.backups()
	go majWatch()
	if slices.Contains(os.Args[1:], "--obs") {
		go func() { // se ferme si OBS a disparu
			for range time.Tick(5 * time.Second) {
				obs.mu.Lock()
				gone := obs.seen && obs.conn == nil && time.Since(obs.lostAt) > time.Minute
				obs.mu.Unlock()
				if gone {
					quit()
				}
			}
		}()
	}
	log.Println("SHOBS", version, "prêt sur", addr)
	log.Fatal(http.Serve(ln, handler()))
}

// Types de sources proposés pour les consoles (Windows, puis équivalents Linux).
var (
	captureOrder = []string{"Capture vidéo", "Capture de jeu", "Capture de fenêtre", "Capture d'écran", "Navigateur Web"}
	captureKinds = map[string]string{
		"dshow_input": captureOrder[0], "game_capture": captureOrder[1], "window_capture": captureOrder[2],
		"monitor_capture": captureOrder[3], "browser_source": captureOrder[4],
		"v4l2_input": captureOrder[0], "xcomposite_input": captureOrder[2], "xshm_input": captureOrder[3],
	}
)

func quit() { app.mu.Lock(); app.save(); os.Exit(0) }

// Raccourcis OBS : le script Lua dépose un petit fichier par appui.
func watchCommands(dir string) {
	for range time.Tick(40 * time.Millisecond) {
		es, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range es {
			if filepath.Ext(e.Name()) != ".cmd" {
				continue
			}
			p := filepath.Join(dir, e.Name())
			b, err := os.ReadFile(p)
			t := string(b)
			if err != nil || !strings.HasSuffix(t, ";") { // écriture pas terminée
				if i, e2 := e.Info(); e2 == nil && time.Since(i.ModTime()) > 5*time.Second {
					os.Remove(p)
				}
				continue
			}
			if os.Remove(p) != nil {
				continue // sera relu : ne pas compter deux fois
			}
			op, n, _ := strings.Cut(strings.TrimSuffix(t, ";"), " ")
			if op == "quit" {
				quit()
			}
			if op == "vedette" || op == "retour" { // parle à OBS : ne pas bloquer les autres raccourcis
				k, _ := strconv.Atoi(n)
				go func() {
					err := endVedette
					if op == "vedette" {
						err = func() error { return vedetteKey(k) }
					}
					if e := err(); e != nil {
						log.Println("raccourci", op, ":", e)
					}
				}()
				continue
			}
			id := ""
			if i, err := strconv.Atoi(n); err == nil {
				app.mu.Lock()
				if i >= 1 && i <= len(app.s.Hunts) {
					id = app.s.Hunts[i-1].ID
				}
				app.mu.Unlock()
			}
			if err := app.Action(id, op, 0); err != nil {
				log.Println("raccourci", t, err)
			}
		}
	}
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		w.WriteHeader(400)
		v = map[string]string{"error": err.Error()}
	}
	json.NewEncoder(w).Encode(v)
}

func handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		page, _ := files.ReadFile("ui/index.html")
		w.Write(page)
	})
	m.HandleFunc("GET /ping.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>`)
	})
	m.HandleFunc("GET /img/{name}", func(w http.ResponseWriter, r *http.Request) {
		if n := r.PathValue("name"); imgRe.MatchString(n) {
			http.ServeFile(w, r, filepath.Join(app.dir, "images", n))
			return
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("GET /shot/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		app.shotMu.Lock()
		b := app.shots[id]
		app.shotMu.Unlock()
		if b == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(b)
	})
	m.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		type lv struct {
			Score int    `json:"score"`
			Err   string `json:"err"`
			Hits  int    `json:"hits"`
		}
		type ht struct {
			*Hunt
			Active bool   `json:"active"`
			Live   []lv   `json:"live"`
			Path   string `json:"path"`
			Scene  string `json:"scene"`
			Shown  bool   `json:"shown"`
		}
		app.mu.Lock()
		out := []ht{}
		last := 0
		for _, h := range app.s.Hunts {
			c := *h
			c.Consoles, c.Elements = slices.Clone(h.Consoles), slices.Clone(h.Elements)
			x := ht{Hunt: &c, Active: app.active[h.ID] != nil, Path: app.txtPath(h), Scene: app.shinyScene(h), Live: []lv{}, Shown: h.Text == "" || app.owner[h.Text] == h.ID}
			for _, l := range app.active[h.ID] {
				x.Live = append(x.Live, lv{int(l.score), l.err, l.hits})
			}
			if slices.Contains(app.s.Last, h.ID) {
				last++
			}
			out = append(out, x)
		}
		groups, lang, ui := []Group{}, app.s.Lang, app.s.UI
		clock := app.clockShown()
		var ved *vedette
		if app.ved != nil {
			v := *app.ved
			ved = &v
		}
		zones := [][2]string{}
		for _, z := range app.s.Zones {
			zones = append(zones, [2]string{z.ID, z.Name})
		}
		for _, g := range app.s.Groups {
			groups = append(groups, *g)
		}
		app.mu.Unlock()
		reply(w, map[string]any{"obs": obs.Status(), "hunts": out, "last": last, "groups": groups, "lang": lang, "ui": ui, "zones": zones, "ved": ved, "maj": majState(), "clock": clock}, nil)
	})
	m.HandleFunc("GET /api/sources", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Inputs []struct {
				Name string `json:"inputName"`
				Kind string `json:"unversionedInputKind"`
			} `json:"inputs"`
		}
		err := obs.Call("GetInputList", nil, &in)
		ours := map[string]bool{}
		for _, ns := range ourSources() {
			for _, n := range ns {
				ours[n.Name] = true
			}
		}
		video, texts := map[string][]string{}, []string{}
		for _, i := range in.Inputs {
			if strings.HasPrefix(i.Kind, "text_") {
				texts = append(texts, i.Name)
			} else if g := captureKinds[i.Kind]; g != "" && !ours[i.Name] {
				video[g] = append(video[g], i.Name)
			}
		}
		groups := []any{}
		for _, g := range captureOrder {
			slices.Sort(video[g])
			if len(video[g]) > 0 {
				groups = append(groups, []any{g, video[g]})
			}
		}
		slices.Sort(texts)
		reply(w, map[string]any{"video": groups, "texts": texts}, err)
	})
	overlayRoutes(m)
	extraRoutes(m)
	dataRoutes(m)
	vedetteRoutes(m)
	majRoutes(m)
	exchangeRoutes(m)
	post(m, "/api/deplacer", func(b struct {
		ID, Target, Group string
		After             bool
	}) (any, error) {
		return map[string]bool{"ok": true}, app.Move(b.ID, b.Target, b.Group, b.After)
	})
	post(m, "/api/shot", func(b struct{ Source string }) (any, error) {
		s, err := obs.Shot(b.Source)
		if err != nil {
			return nil, err
		}
		return map[string]int{"id": app.AddShot(s)}, nil
	})
	post(m, "/api/capture", func(b struct{ Shot, X, Y, W, H int }) (any, error) {
		return app.Capture(b.Shot, b.X, b.Y, b.W, b.H)
	})
	post(m, "/api/hunt", func(b struct {
		Hunt     Hunt
		ReadFile bool
		Sprite   *spritePick
	}) (any, error) {
		return app.SaveHunt(&b.Hunt, b.ReadFile, b.Sprite)
	})
	post(m, "/api/action", func(b struct {
		ID, Op string
		Value  int
	}) (any, error) {
		return map[string]bool{"ok": true}, app.Action(b.ID, b.Op, b.Value)
	})
	post(m, "/api/groupe", func(b struct{ ID, Op, Name string }) (any, error) {
		id, err := app.GroupAction(b.ID, b.Op, b.Name)
		return map[string]string{"id": id}, err
	})
	post(m, "/api/langue", func(b struct{ Lang, UI *string }) (any, error) {
		app.mu.Lock()
		if b.Lang != nil { // noms des Pokémon
			app.s.Lang = map[bool]string{true: "en"}[*b.Lang == "en"]
		}
		if b.UI != nil {
			app.s.UI = map[bool]string{true: "fr", false: "en"}[*b.UI == "fr"]
			app.writeLang()
		}
		app.save()
		app.mu.Unlock()
		app.kickNames() // le nom des sources « Sprite » suit la langue
		return map[string]bool{"ok": true}, nil
	})
	post(m, "/api/settings", func(b struct {
		Port     int
		Password string
	}) (any, error) {
		app.mu.Lock()
		app.s.Port, app.s.Password = b.Port, b.Password
		app.save()
		app.mu.Unlock()
		return map[string]bool{"ok": true}, nil
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Seule cette page peut piloter l'outil : un site web ouvert ailleurs ne le peut pas.
		if r.Host != addr && r.Host != "localhost:4878" {
			http.Error(w, "refusé", 403)
			return
		}
		if o := r.Header.Get("Origin"); r.Method != "GET" && o != "http://"+r.Host {
			http.Error(w, "refusé", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		m.ServeHTTP(w, r)
	})
}

func post[T any](m *http.ServeMux, path string, f func(T) (any, error)) {
	m.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		var b T
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&b); err != nil {
			reply(w, nil, err)
			return
		}
		v, err := f(b)
		reply(w, v, err)
	})
}
