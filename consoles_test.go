package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Faux OBS : quatre captures de fenêtre, dont une dont la console est fermée.
func TestConsoles(t *testing.T) {
	val := func(s string) string { return "DS Capture - Top  #3A#3A  [" + s + "]:cls:3ds_capture.exe" }
	set := map[string]map[string]any{"UP1": {"window": val("868006C9"), "priority": 2}, "UP2": {"window": val("ca219609")}, "Navigateur": {"window": "Ma page:x:chrome.exe"}}
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := up.Upgrade(w, r, nil)
		c.WriteJSON(map[string]any{"op": 0, "d": map[string]any{}})
		for {
			var m struct {
				Op int
				D  struct {
					RequestType, RequestID string
					RequestData            map[string]any
				}
			}
			if c.ReadJSON(&m) != nil {
				return
			}
			if m.Op == 1 {
				c.WriteJSON(map[string]any{"op": 2, "d": map[string]any{}})
				continue
			}
			var out any
			n, _ := m.D.RequestData["inputName"].(string)
			switch m.D.RequestType {
			case "GetInputList":
				if m.D.RequestData["inputKind"] == nil {
					l := []any{}
					for k := range set {
						l = append(l, map[string]any{"inputName": k, "unversionedInputKind": "window_capture"})
					}
					out = map[string]any{"inputs": l}
				}
			case "GetInputSettings":
				out = map[string]any{"inputSettings": set[n]}
			case "SetInputSettings":
				for k, v := range m.D.RequestData["inputSettings"].(map[string]any) {
					set[n][k] = v
				}
			case "GetInputPropertiesListPropertyItems":
				l := []any{map[string]any{"itemName": "[3ds_capture.exe]: A", "itemValue": val("868006C9"), "itemEnabled": true}, map[string]any{"itemName": "[3ds_capture.exe]: B", "itemValue": val("ca570060"), "itemEnabled": true}}
				if n == "UP2" {
					l = append([]any{map[string]any{"itemName": "fermée", "itemValue": val("ca219609"), "itemEnabled": false}}, l...)
				}
				out = map[string]any{"propertyItems": l}
			}
			c.WriteJSON(map[string]any{"op": 7, "d": map[string]any{"requestId": m.D.RequestID, "requestStatus": map[string]any{"result": true, "code": 100}, "responseData": out}})
		}
	}))
	defer srv.Close()
	var err error
	if app, err = newApp(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	go obs.session(strings.Replace(srv.URL, "http", "ws", 1), "")
	for i := 0; i < 50 && obs.Status() != "ok"; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	find := func(n string) winSource {
		ss, ws, err := listConsoles()
		if err != nil || len(ws) != 2 {
			t.Fatal(err, ws)
		}
		for _, s := range ss {
			if s.Name == n {
				return s
			}
		}
		t.Fatal(n)
		return winSource{}
	}
	if s := find("UP2"); s.Open || s.Locked || !s.Serial || !strings.Contains(s.Title, "::") {
		t.Fatal(s)
	}
	call := func(b string) {
		r := httptest.NewRequest("POST", "http://"+addr+"/api/console", strings.NewReader(b))
		r.Header.Set("Origin", "http://"+addr)
		w := httptest.NewRecorder()
		handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	call(`{"op":"lockall"}`)
	if !find("UP1").Locked || !find("UP2").Locked || find("Navigateur").Locked {
		t.Fatal("verrouillage", set)
	}
	b, _ := json.Marshal(map[string]string{"op": "window", "source": "UP2", "window": val("ca570060")})
	call(string(b))
	if s := find("UP2"); !s.Open || !s.Locked {
		t.Fatal(s)
	}
}
