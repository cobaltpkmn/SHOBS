package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMaj(t *testing.T) {
	if !newer("27.01b", "27.01a") || !newer("27.02a", "27.01z") || !newer("28.01a", "27.12c") || !newer("27.01aa", "27.01z") || newer("27.01a", "27.01a") || newer("27.13a", "27.01a") || newer("2", "27.01a") {
		t.Fatal("ordre des versions")
	}
	pub, priv, _ := ed25519.GenerateKey(nil)
	files := map[string][]byte{"SHOBS.exe": []byte("programme"), "SHOBS.lua": []byte("script")}
	m := majInfo{Version: "99.01a", Files: map[string]majFile{"../mal.exe": {"00", 3}}}
	for n, b := range files {
		m.Files[n] = majFile{empreinte(b), int64(len(b))}
	}
	body, _ := json.Marshal(m)
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, body)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch b := files[filepath.Base(r.URL.Path)]; {
		case r.URL.Path == "/latest/download/maj.json":
			w.Write(body)
		case r.URL.Path == "/latest/download/maj.json.sig":
			w.Write(sig)
		case b != nil && filepath.Dir(r.URL.Path) == "/download/v99.01a":
			w.Write(b)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	base, key := majBase, majKey
	defer func() { majBase, majKey, majLast, majReady = base, key, nil, "" }()
	majBase = srv.URL
	if majCheck() == nil {
		t.Fatal("signature d'un autre acceptée")
	}
	majKey = base64.StdEncoding.EncodeToString(pub)
	if err := majCheck(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	good := files["SHOBS.exe"]
	files["SHOBS.exe"] = []byte("programmf") // même taille, contenu modifié
	if majInstall(dir) == nil {
		t.Fatal("fichier modifié accepté")
	}
	if l, _ := os.ReadDir(dir); len(l) != 0 {
		t.Fatal("rien ne devait être écrit", l)
	}
	files["SHOBS.exe"] = good
	if err := majInstall(dir); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(filepath.Join(dir, "SHOBS-maj.exe"))
	b, _ := os.ReadFile(filepath.Join(dir, "SHOBS.lua"))
	if l, _ := os.ReadDir(dir); string(a) != "programme" || string(b) != "script" || len(l) != 2 {
		t.Fatal("fichiers installés", l)
	}
}
