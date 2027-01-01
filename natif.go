package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// Les Pokémon et décors sont dessinés ici puis affichés par une source Image d'OBS :
// pas de navigateur, donc beaucoup moins de mémoire et de processeur.
// Une page web reste utilisée pour les textes, les zones et les éléments animés par un effet.

type srcInfo struct {
	Name   string
	Native bool
}

func elementFile(src string) ([]byte, error) {
	if url, local, ok := findSprite(src); ok {
		if _, err := os.Stat(local); err != nil {
			if err := fetchSprite(url, local); err != nil {
				return nil, err
			}
		}
		return os.ReadFile(local)
	}
	if n, ok := strings.CutPrefix(src, "decor/"); ok {
		return files.ReadFile("ui/decor/" + n)
	}
	return os.ReadFile(app.assetPath(src))
}

// nativeOK : l'élément peut être une simple image. Le format GIF n'a pas de transparence partielle.
func nativeOK(e Element) bool {
	if e.Type != "sprite" && e.Type != "image" || e.Anim != "" {
		return false
	}
	ext := filepath.Ext(e.Src)
	if url, _, ok := findSprite(e.Src); ok {
		ext = filepath.Ext(url)
		if strings.Contains(e.Src, "-animated/") && ext == ".png" { // PNG animé
			return false
		}
	}
	return ext == ".png" || ext == ".jpg" || ext == ".gif" && !e.Shadow && e.Opacity >= 1
}

type effect struct {
	scale, opacity float64
	line, shadow   int
	col            color.NRGBA
	flip, smooth   bool
}

func effectOf(e Element) effect {
	c := color.NRGBA{255, 255, 255, 255}
	fmt.Sscanf(e.LineCol, "#%02x%02x%02x", &c.R, &c.G, &c.B)
	f := effect{scale: e.Scale, opacity: e.Opacity, line: int(math.Round(e.Line)), col: c, flip: e.Flip, smooth: e.Smooth}
	if e.Shadow { // mêmes valeurs que la page web
		f.shadow = 4
		if !e.Smooth {
			f.shadow = max(1, int(math.Round(e.Scale)))
		}
	}
	return f
}

func (f effect) apply(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	w, h := max(1, int(math.Round(float64(b.Dx())*f.scale))), max(1, int(math.Round(float64(b.Dy())*f.scale)))
	pad := 2 + f.line + f.shadow
	out := image.NewNRGBA(image.Rect(0, 0, w+2*pad, h+2*pad))
	big := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx := x
			if f.flip {
				sx = w - 1 - x
			}
			big.SetNRGBA(x, y, sample(src, sx, y, f.scale, f.smooth))
		}
	}
	solid := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < w && y < h && big.Pix[y*big.Stride+x*4+3] > 127
	}
	// silhouette élargie : contour. Largeurs horizontale et verticale, comme un trait de pixel art.
	mask := make([]bool, out.Rect.Dx()*out.Rect.Dy())
	W := out.Rect.Dx()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !solid(x, y) {
				continue
			}
			edge := f.line > 0 && !(solid(x-1, y) && solid(x+1, y) && solid(x, y-1) && solid(x, y+1))
			mask[(y+pad)*W+x+pad] = true
			if edge {
				for d := -f.line; d <= f.line; d++ {
					for k := -f.line; k <= f.line; k++ {
						mask[(y+pad+d)*W+x+pad+k] = true
					}
				}
			}
		}
	}
	if f.shadow > 0 {
		for y := 0; y < out.Rect.Dy()-f.shadow; y++ {
			for x := 0; x < W-f.shadow; x++ {
				if mask[y*W+x] {
					out.SetNRGBA(x+f.shadow, y+f.shadow, color.NRGBA{0, 0, 0, 136})
				}
			}
		}
	}
	if f.line > 0 {
		for i, m := range mask {
			if m {
				out.SetNRGBA(i%W, i/W, f.col)
			}
		}
	}
	draw.Draw(out, image.Rect(pad, pad, pad+w, pad+h), big, image.Point{}, draw.Over)
	if f.opacity < 1 {
		for i := 3; i < len(out.Pix); i += 4 {
			out.Pix[i] = uint8(float64(out.Pix[i]) * f.opacity)
		}
	}
	return out
}

// sample : pixel net (voisin le plus proche) ou moyenne de la zone couverte si l'image est lissée.
func sample(src *image.NRGBA, x, y int, k float64, smooth bool) color.NRGBA {
	W, H := src.Rect.Dx(), src.Rect.Dy()
	if !smooth {
		return src.NRGBAAt(min(W-1, int((float64(x)+.5)/k)), min(H-1, int((float64(y)+.5)/k)))
	}
	n := 1
	if k < 1 {
		n = min(6, int(math.Ceil(1/k)))
	}
	var r, g, b, a, c float64
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			fx, fy := (float64(x)+(float64(i)+.5)/float64(n))/k-.5, (float64(y)+(float64(j)+.5)/float64(n))/k-.5
			x0, y0 := math.Floor(fx), math.Floor(fy)
			for _, q := range [4][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				w := math.Abs(1-q[0]-(fx-x0)) * math.Abs(1-q[1]-(fy-y0))
				p := src.NRGBAAt(min(W-1, max(0, int(x0+q[0]))), min(H-1, max(0, int(y0+q[1]))))
				al := w * float64(p.A)
				r += al * float64(p.R)
				g += al * float64(p.G)
				b += al * float64(p.B)
				a += al
				c += w
			}
		}
	}
	if a == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{uint8(r/a + .5), uint8(g/a + .5), uint8(b/a + .5), uint8(a/c + .5)}
}

func toNRGBA(im image.Image) *image.NRGBA {
	b := im.Bounds()
	o := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(o, o.Rect, im, b.Min, draw.Src)
	return o
}

var errColors = errors.New("trop de couleurs pour un GIF")

func renderGIF(b []byte, f effect) ([]byte, error) {
	g, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	w, h := g.Config.Width, g.Config.Height
	if w == 0 || h == 0 {
		w, h = g.Image[0].Bounds().Dx(), g.Image[0].Bounds().Dy()
	}
	cv := image.NewNRGBA(image.Rect(0, 0, w, h))
	out := &gif.GIF{LoopCount: g.LoopCount}
	for i, fr := range g.Image {
		var back *image.NRGBA
		if g.Disposal[i] == gif.DisposalPrevious {
			back = &image.NRGBA{Pix: slices.Clone(cv.Pix), Stride: cv.Stride, Rect: cv.Rect}
		}
		draw.Draw(cv, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		im := f.apply(cv)
		pal, idx := color.Palette{color.NRGBA{}}, map[color.NRGBA]uint8{}
		p := image.NewPaletted(im.Rect, nil)
		for y := 0; y < im.Rect.Dy(); y++ {
			for x := 0; x < im.Rect.Dx(); x++ {
				c := im.NRGBAAt(x, y)
				if c.A < 128 {
					continue
				}
				c.A = 255
				k, ok := idx[c]
				if !ok {
					if len(pal) > 255 {
						return nil, errColors
					}
					k = uint8(len(pal))
					idx[c] = k
					pal = append(pal, c)
				}
				p.Pix[y*p.Stride+x] = k
			}
		}
		p.Palette = pal
		out.Image = append(out.Image, p)
		out.Delay = append(out.Delay, max(2, g.Delay[i]))
		out.Disposal = append(out.Disposal, gif.DisposalBackground)
		if back != nil {
			cv = back
		} else if g.Disposal[i] == gif.DisposalBackground {
			draw.Draw(cv, fr.Bounds(), image.Transparent, image.Point{}, draw.Src)
		}
	}
	out.Config = image.Config{Width: out.Image[0].Rect.Dx(), Height: out.Image[0].Rect.Dy()}
	var buf bytes.Buffer
	err = gif.EncodeAll(&buf, out)
	return buf.Bytes(), err
}

// render dessine l'élément et renvoie le fichier à donner à OBS.
func render(e Element) (string, error) {
	f := effectOf(e)
	dir := filepath.Join(app.dir, "rendu")
	sum := sha1.Sum([]byte(fmt.Sprintf("2|%s|%+v", e.Src, f)))
	base := filepath.Join(dir, fmt.Sprintf("%x", sum[:10]))
	for _, x := range []string{".png", ".gif"} {
		if _, err := os.Stat(base + x); err == nil {
			return base + x, nil
		}
	}
	b, err := elementFile(e.Src)
	if err != nil {
		return "", err
	}
	os.MkdirAll(dir, 0o755)
	var out []byte
	ext := ".png"
	if bytes.HasPrefix(b, []byte("GIF8")) {
		ext = ".gif"
		out, err = renderGIF(b, f)
	} else {
		var im image.Image
		if im, _, err = image.Decode(bytes.NewReader(b)); err == nil {
			var buf bytes.Buffer
			err = png.Encode(&buf, f.apply(toNRGBA(im)))
			out = buf.Bytes()
		}
	}
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(base+".tmp", out, 0o644); err != nil {
		return "", err
	}
	return base + ext, os.Rename(base+".tmp", base+ext)
}

func cleanRenders() { // fichiers d'aperçus plus utilisés
	fs, _ := filepath.Glob(filepath.Join(app.dir, "rendu", "*"))
	for _, f := range fs {
		if i, err := os.Stat(f); err == nil && time.Since(i.ModTime()) > 30*24*time.Hour {
			os.Remove(f)
		}
	}
}

// natives tient à jour les sources Image : rien n'est envoyé tant que rien ne change.
func (a *App) natives() {
	sent := map[string]string{}
	gen := -1
	for range time.Tick(200 * time.Millisecond) {
		type job struct {
			name, slot string
			e          *Element
		}
		var jobs []job
		a.mu.Lock()
		if a.srcGen != gen { // liste des sources relue : tout revérifier
			gen, sent = a.srcGen, map[string]string{}
		}
		for slot, ss := range a.srcs {
			for _, s := range ss {
				if s.Native {
					j := job{name: s.Name, slot: slot}
					if _, e := a.forSlot(slot); e != nil && !e.Hidden {
						c := *e
						j.e = &c
					}
					jobs = append(jobs, j)
				}
			}
		}
		a.mu.Unlock()
		for _, j := range jobs {
			key := ""
			if j.e != nil {
				c := *j.e
				c.X, c.Y, c.ID = 0, 0, ""
				b, _ := json.Marshal(c)
				key = string(b)
			}
			if k, ok := sent[j.name]; ok && k == key {
				continue
			}
			file := ""
			if j.e != nil {
				var err error
				if nativeOK(*j.e) {
					file, err = render(*j.e)
				} else {
					err = errColors
				}
				if err == errColors { // effet impossible en image simple : on repasse en page web
					if err = convert(j.slot, j.name, *j.e, false); err == nil {
						ourSources()
						break
					}
				}
				if err != nil {
					log.Println("image de", j.name, ":", err)
					sent[j.name] = key
					continue
				}
			}
			if obs.Call("SetInputSettings", map[string]any{"inputName": j.name, "inputSettings": map[string]any{"file": file}, "overlay": true}, nil) == nil {
				sent[j.name] = key
			}
		}
	}
}

func elementSettings(e Element, native bool) (string, map[string]any) {
	if native {
		file, err := render(e)
		if err == nil {
			return "image_source", map[string]any{"file": file, "shasse_slot": e.Slot, "shasse_type": pixelKind(e)}
		}
		log.Println("image native :", err)
	}
	return "browser_source", map[string]any{"url": elementURL + e.Slot, "shasse_type": pixelKind(e), "width": 300, "height": 200, "shutdown": false, "restart_when_active": false}
}

// convert remplace une source par l'autre type, avec les mêmes places, filtres et nom.
func convert(slot, name string, e Element, native bool) error {
	kind, set := elementSettings(e, native)
	if native && kind != "image_source" {
		return errors.New("image impossible à dessiner")
	}
	type place struct {
		scene   string
		id, idx int
		t       map[string]any
		on, lck bool
	}
	var ps []place
	for _, sc := range sceneNames() {
		var r struct {
			Items []struct {
				ID      int            `json:"sceneItemId"`
				Index   int            `json:"sceneItemIndex"`
				Name    string         `json:"sourceName"`
				On      bool           `json:"sceneItemEnabled"`
				Locked  bool           `json:"sceneItemLocked"`
				T       map[string]any `json:"sceneItemTransform"`
				IsGroup *bool          `json:"isGroup"`
			} `json:"sceneItems"`
		}
		if err := obs.Call("GetSceneItemList", map[string]any{"sceneName": sc}, &r); err != nil {
			return err
		}
		for _, i := range r.Items {
			if i.Name == name {
				ps = append(ps, place{sc, i.ID, i.Index, keepPlace(i.T), i.On, i.Locked})
			} else if i.IsGroup != nil && *i.IsGroup {
				for _, g := range groupItems(i.Name) {
					if g == name {
						return errors.New("« " + name + " » est dans un groupe OBS : sors-la du groupe pour l'alléger.")
					}
				}
			}
		}
	}
	if len(ps) == 0 {
		return errors.New("« " + name + " » n'est dans aucune scène.")
	}
	var fl struct {
		Filters []struct {
			Name string         `json:"filterName"`
			Kind string         `json:"filterKind"`
			On   bool           `json:"filterEnabled"`
			Set  map[string]any `json:"filterSettings"`
		} `json:"filters"`
	}
	obs.Call("GetSourceFilterList", map[string]any{"sourceName": name}, &fl)
	used, err := usedNames()
	if err != nil {
		return err
	}
	tmp := freeName(name+" ~", used)
	undo := func(err error) error { dropInput(tmp); return err }
	for n, p := range ps {
		var it struct {
			ID int `json:"sceneItemId"`
		}
		var err error
		if n == 0 {
			err = obs.Call("CreateInput", map[string]any{"sceneName": p.scene, "inputName": tmp, "inputKind": kind, "inputSettings": set, "sceneItemEnabled": false}, &it)
		} else {
			err = obs.Call("CreateSceneItem", map[string]any{"sceneName": p.scene, "sourceName": tmp, "sceneItemEnabled": false}, &it)
		}
		if err != nil {
			return undo(err)
		}
		ref := func(k string, v any) map[string]any {
			return map[string]any{"sceneName": p.scene, "sceneItemId": it.ID, k: v}
		}
		if err := obs.Call("SetSceneItemTransform", ref("sceneItemTransform", p.t), nil); err != nil {
			return undo(err)
		}
		obs.Call("SetSceneItemIndex", ref("sceneItemIndex", p.idx+1), nil)
		obs.Call("SetSceneItemEnabled", ref("sceneItemEnabled", p.on), nil)
		obs.Call("SetSceneItemLocked", ref("sceneItemLocked", p.lck), nil)
	}
	for _, f := range fl.Filters {
		obs.Call("CreateSourceFilter", map[string]any{"sourceName": tmp, "filterName": f.Name, "filterKind": f.Kind, "filterSettings": f.Set}, nil)
		obs.Call("SetSourceFilterEnabled", map[string]any{"sourceName": tmp, "filterName": f.Name, "filterEnabled": f.On}, nil)
	}
	if err := dropInput(name); err != nil {
		return undo(err)
	}
	for i := 0; i < 20; i++ { // OBS libère l'ancien nom avec un léger délai
		if obs.Call("SetInputName", map[string]any{"inputName": tmp, "newInputName": name}, nil) == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	applyPoint()
	return nil
}

// dropInput supprime une source. OBS ne la retire des scènes non affichées que plus tard : on le fait d'abord nous-mêmes.
func dropInput(name string) error {
	for _, sc := range sceneNames() {
		for _, i := range sceneItems(sc) {
			if i.Name == name {
				obs.Call("RemoveSceneItem", map[string]any{"sceneName": sc, "sceneItemId": i.ID}, nil)
			}
		}
	}
	err := obs.Call("RemoveInput", map[string]any{"inputName": name}, nil)
	if err != nil && strings.Contains(err.Error(), "(600)") { // déjà libérée avec sa dernière place
		return nil
	}
	return err
}

func groupItems(g string) []string {
	var r struct {
		Items []sceneItem `json:"sceneItems"`
	}
	obs.Call("GetGroupSceneItemList", map[string]any{"sceneName": g}, &r)
	out := []string{}
	for _, i := range r.Items {
		out = append(out, i.Name)
	}
	return out
}

// heavy : sources en page web qui pourraient être de simples images (mu tenu).
func (a *App) heavy() map[string]Element {
	out := map[string]Element{}
	for slot, ss := range a.srcs {
		for _, s := range ss {
			if _, e := a.forSlot(slot); slot != "" && !s.Native && e != nil && nativeOK(*e) {
				out[slot] = *e
			}
		}
	}
	return out
}

func lighten() (string, error) {
	createMu.Lock()
	defer createMu.Unlock()
	ourSources()
	app.mu.Lock()
	todo, srcs := app.heavy(), app.srcs
	app.mu.Unlock()
	n := 0
	var last error
	for slot, e := range todo {
		for _, s := range srcs[slot] {
			if s.Native {
				continue
			}
			if err := convert(slot, s.Name, e, true); err != nil {
				last = err
			} else {
				n++
			}
		}
	}
	ourSources()
	if last != nil {
		return "", fmt.Errorf("%d source(s) allégée(s). %w", n, last)
	}
	return fmt.Sprintf("%d source(s) allégée(s), sans changer leur place.", n), nil
}

/* ---------- Pages web : les changements sont envoyés, la page ne demande plus rien ---------- */

var upgrader = websocket.Upgrader{}

func (a *App) slotView(slot string) []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	h, e := a.forSlot(slot)
	if e == nil {
		return []byte("null")
	}
	v := a.huntView(h)
	if !strings.Contains(e.Text, "{duree}") && !strings.Contains(e.Text, "{parheure}") {
		delete(v, "elapsed") // sinon un envoi par seconde pour rien
		delete(v, "timed")
	}
	if e.Type != "zone" && !strings.Contains(e.Text, "{zone}") {
		delete(v, "zone")
	}
	v["e"] = *e
	b, _ := json.Marshal(v)
	return b
}

func serveSlot(w http.ResponseWriter, r *http.Request) {
	slot := r.URL.Query().Get("s")
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	var last []byte
	for {
		if b := app.slotView(slot); !bytes.Equal(b, last) {
			c.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if c.WriteMessage(websocket.TextMessage, b) != nil {
				return
			}
			last = b
		}
		select {
		case <-gone:
			return
		case <-t.C:
		}
	}
}
