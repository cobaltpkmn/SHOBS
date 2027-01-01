// signer prépare maj.json et sa signature pour une version.
//
//	go run ./outils/signer -cle CHEMIN -nouvelle            crée la clé privée et affiche la clé publique
//	go run ./outils/signer -cle CHEMIN -version 27.01a -dossier SORTIE   lit notes.fr.txt et notes.en.txt (une ligne par nouveauté)
package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	key := flag.String("cle", "", "fichier de la clé privée")
	create := flag.Bool("nouvelle", false, "créer la clé")
	ver := flag.String("version", "", "version")
	dir := flag.String("dossier", ".", "dossier des fichiers de la version")
	notes := flag.String("notes", "publication", "dossier des nouveautés")
	out := flag.String("sortie", "publication", "où écrire maj.json")
	flag.Parse()
	if *create {
		_, k, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		f, err := os.OpenFile(*key, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		check(err)
		_, err = f.WriteString(base64.StdEncoding.EncodeToString(k.Seed()) + "\n")
		check(err)
		check(f.Close())
		fmt.Println(base64.StdEncoding.EncodeToString(k.Public().(ed25519.PublicKey)))
		return
	}
	b, err := os.ReadFile(*key)
	check(err)
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	check(err)
	k := ed25519.NewKeyFromSeed(seed)
	type file struct {
		Sha256 string `json:"sha256"`
		Size   int    `json:"size"`
	}
	files := map[string]file{}
	for _, n := range []string{"SHOBS.exe", "SHOBS.lua", "panneau.html", "LISEZMOI.txt", "README.txt"} {
		b, err := os.ReadFile(filepath.Join(*dir, n))
		check(err)
		h := sha256.Sum256(b)
		files[n] = file{hex.EncodeToString(h[:]), len(b)}
	}
	news := map[string][]string{}
	for _, l := range []string{"en", "fr"} {
		f, err := os.Open(filepath.Join(*notes, "notes."+l+".txt"))
		check(err)
		for s := bufio.NewScanner(f); s.Scan(); {
			if t := strings.TrimSpace(s.Text()); t != "" {
				news[l] = append(news[l], t)
			}
		}
	}
	j, err := json.MarshalIndent(map[string]any{"version": *ver, "notes": news, "files": files}, "", "  ")
	check(err)
	check(os.WriteFile(filepath.Join(*out, "maj.json"), j, 0o644))
	check(os.WriteFile(filepath.Join(*out, "maj.json.sig"), []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(k, j))+"\n"), 0o644))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
