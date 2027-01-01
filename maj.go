package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mise à jour depuis les versions publiées sur GitHub. Le fichier maj.json décrit la dernière version et
// l'empreinte de ses fichiers ; il est signé, et rien n'est installé si la signature ou une empreinte est fausse.

var (
	version = "27.01a"
	majBase = "https://github.com/cobaltpkmn/SHOBS/releases"
	majKey  = "aSMxqYdDLUic+ruzMv55c4elvcf81/XqIeX/DKqeYLo="
)

// fichiers que la mise à jour peut écrire -> nom sur le disque
var majFiles = map[string]string{"SHOBS.exe": "SHOBS-maj.exe", "SHOBS.lua": "SHOBS.lua", "panneau.html": "panneau.html", "LISEZMOI.txt": "LISEZMOI.txt", "README.txt": "README.txt"}

type majInfo struct {
	Version string              `json:"version"`
	Notes   map[string][]string `json:"notes"` // par langue
	Files   map[string]majFile  `json:"files"`
}
type majFile struct {
	Sha256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

var (
	majMu    sync.Mutex // état
	majRun   sync.Mutex // une seule opération à la fois
	majLast  *majInfo
	majReady string // version téléchargée, installée au prochain démarrage d'OBS
	majc     = &http.Client{Timeout: 5 * time.Minute}
)

var verRe = regexp.MustCompile(`^(\d\d)\.(\d\d)([a-z]{1,2})$`)

// verNum : « 27.01a » = année 2027, janvier, première version du mois (puis b, c... z, aa).
func verNum(s string) (n int, ok bool) {
	p := verRe.FindStringSubmatch(s)
	if p == nil {
		return 0, false
	}
	y, _ := strconv.Atoi(p[1])
	m, _ := strconv.Atoi(p[2])
	l := 0
	for _, c := range p[3] {
		l = l*26 + int(c-'a') + 1
	}
	return (y*100+m)*1000 + l, m >= 1 && m <= 12
}

func newer(a, b string) bool { // a plus récente que b
	x, ok := verNum(a)
	y, ok2 := verNum(b)
	return ok && ok2 && x > y
}

func readMaj(body, sig []byte) (*majInfo, error) {
	bad := errors.New("La mise à jour n'a pas la bonne signature : elle n'a pas été installée.")
	k, err := base64.StdEncoding.DecodeString(majKey)
	s, err2 := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || err2 != nil || len(k) != ed25519.PublicKeySize || !ed25519.Verify(k, body, s) {
		return nil, bad
	}
	var m majInfo
	if json.Unmarshal(body, &m) != nil {
		return nil, bad
	}
	if _, ok := verNum(m.Version); !ok || m.Files["SHOBS.exe"].Sha256 == "" {
		return nil, bad
	}
	return &m, nil
}

var errNone = errors.New("Aucune version n'est encore publiée.")

func majGet(u string, limit int64) ([]byte, error) {
	r, err := majc.Get(u)
	if err != nil {
		log.Println("maj :", err)
		return nil, errors.New("GitHub ne répond pas. Vérifie ta connexion, puis réessaie.")
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return nil, errNone
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub a répondu par une erreur (%d). Réessaie plus tard.", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, errors.New("Le téléchargement s'est interrompu. Réessaie.")
	}
	if int64(len(b)) > limit {
		return nil, errors.New("Un fichier de la mise à jour n'a pas la bonne taille : rien n'a été installé.")
	}
	return b, nil
}

func majCheck() error {
	majRun.Lock()
	defer majRun.Unlock()
	body, err := majGet(majBase+"/latest/download/maj.json", 1<<20)
	if err != nil {
		return err
	}
	sig, err := majGet(majBase+"/latest/download/maj.json.sig", 1<<10)
	if err != nil {
		return err
	}
	m, err := readMaj(body, sig)
	if err != nil {
		return err
	}
	majMu.Lock()
	majLast = m
	majMu.Unlock()
	return nil
}

func exeDir() string { p, _ := os.Executable(); return filepath.Dir(p) }

// majInstall télécharge et vérifie tout avant d'écrire le moindre fichier.
func majInstall(dir string) error {
	majRun.Lock()
	defer majRun.Unlock()
	majMu.Lock()
	m, ready := majLast, majReady
	majMu.Unlock()
	if m == nil || !newer(m.Version, version) {
		return errors.New("Tu as déjà la dernière version.")
	}
	if ready == m.Version {
		return nil
	}
	got := map[string][]byte{}
	for n, f := range m.Files {
		dst, ok := majFiles[n]
		if !ok || f.Size <= 0 || f.Size > 100<<20 {
			continue
		}
		if old, err := os.ReadFile(filepath.Join(dir, dst)); err == nil && n != "SHOBS.exe" && empreinte(old) == f.Sha256 {
			continue
		}
		b, err := majGet(majBase+"/download/v"+m.Version+"/"+n, f.Size)
		if err != nil {
			return err
		}
		if empreinte(b) != f.Sha256 {
			return errors.New("Un fichier téléchargé est incomplet ou modifié : rien n'a été installé. Réessaie.")
		}
		got[n] = b
	}
	if got["SHOBS.exe"] == nil {
		return errors.New("Cette mise à jour est incomplète : rien n'a été installé.")
	}
	denied := errors.New("SHOBS ne peut pas écrire dans son dossier. Déplace-le hors de Program Files, par exemple dans Documents.")
	for n, b := range got {
		if err := os.WriteFile(filepath.Join(dir, majFiles[n]+".tmp"), b, 0o755); err != nil {
			log.Println("maj :", err)
			return denied
		}
	}
	for _, n := range []string{"SHOBS.lua", "panneau.html", "LISEZMOI.txt", "README.txt", "SHOBS.exe"} { // le programme en dernier
		if got[n] == nil {
			continue
		}
		p := filepath.Join(dir, majFiles[n])
		if err := os.Rename(p+".tmp", p); err != nil {
			log.Println("maj :", err)
			return denied
		}
	}
	majMu.Lock()
	majReady = m.Version
	majMu.Unlock()
	log.Println("mise à jour prête :", m.Version)
	return nil
}

func empreinte(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func majState() map[string]any {
	majMu.Lock()
	defer majMu.Unlock()
	s := map[string]any{"version": version, "ready": majReady}
	if majLast != nil && newer(majLast.Version, version) {
		s["next"], s["notes"] = majLast.Version, majLast.Notes
	}
	return s
}

func majWatch() {
	time.Sleep(15 * time.Second)
	for {
		if err := majCheck(); err != nil && err != errNone {
			log.Println("maj :", err)
		}
		time.Sleep(6 * time.Hour)
	}
}

func majRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/maj", func(w http.ResponseWriter, r *http.Request) { reply(w, majState(), nil) })
	post(m, "/api/maj", func(b struct{ Op string }) (any, error) {
		var err error
		if b.Op == "install" {
			err = majInstall(exeDir())
		} else {
			err = majCheck()
		}
		return majState(), err
	})
}
