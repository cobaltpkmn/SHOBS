package main

import (
	"testing"
	"time"
)

// Une image qui reste affichée 20 s ne compte qu'une fois ; deux passages comptent deux fois.
func TestTrigger(t *testing.T) {
	var g Trigger
	now := time.Now()
	n := 0
	feed := func(s float64, sec float64) {
		for i := 0; i < int(sec*5); i++ {
			if g.Feed(s, 85, now, 4*time.Second) {
				n++
			}
			now = now.Add(200 * time.Millisecond)
		}
	}
	feed(97, 3) // lancée en plein combat : pas compté
	if n != 0 {
		t.Fatal("compté au lancement")
	}
	feed(10, 2)
	feed(97, 20)
	feed(10, 5)
	feed(97, 1)
	if n != 2 {
		t.Fatal(n)
	}
	feed(10, 1)
	feed(97, 1) // trop tôt : dans la pause
	if n != 2 {
		t.Fatal("pause ignorée", n)
	}
}
