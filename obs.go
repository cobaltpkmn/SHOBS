package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Client minimal du protocole obs-websocket 5 (intégré à OBS depuis la version 28).
type OBS struct {
	mu      sync.Mutex
	conn    *websocket.Conn
	writeMu sync.Mutex
	pending map[string]chan obsResp
	next    int
	status  string // "ok", "attente", "motdepasse", "refus"
	seen    bool
	lostAt  time.Time
}

type obsResp struct {
	Status struct {
		Result  bool   `json:"result"`
		Code    int    `json:"code"`
		Comment string `json:"comment"`
	} `json:"requestStatus"`
	ID   string          `json:"requestId"`
	Data json.RawMessage `json:"responseData"`
}

type obsMsg struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

var errOffline = errors.New("OBS n'est pas connecté")

func (o *OBS) Status() string { o.mu.Lock(); defer o.mu.Unlock(); return o.status }
func (o *OBS) setStatus(s string) {
	o.mu.Lock()
	o.status = s
	o.mu.Unlock()
}

// obsLocalConfig lit le port et le mot de passe dans la configuration d'OBS de cet ordinateur.
func obsLocalConfig() (port int, pass string) {
	base, err := os.UserConfigDir()
	if err != nil {
		return
	}
	base = filepath.Join(base, "obs-studio")
	if b, err := os.ReadFile(filepath.Join(base, "plugin_config", "obs-websocket", "config.json")); err == nil {
		var c struct {
			Port int    `json:"server_port"`
			Pass string `json:"server_password"`
			Auth bool   `json:"auth_required"`
		}
		if json.Unmarshal(b, &c) == nil {
			return c.Port, c.Pass
		}
	}
	if b, err := os.ReadFile(filepath.Join(base, "global.ini")); err == nil {
		in := false
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(strings.TrimPrefix(l, "\ufeff"))
			if strings.HasPrefix(l, "[") {
				in = l == "[OBSWebSocket]"
			} else if in {
				k, v, _ := strings.Cut(l, "=")
				switch k {
				case "ServerPort":
					port, _ = strconv.Atoi(v)
				case "ServerPassword":
					pass = v
				}
			}
		}
	}
	return
}

func (o *OBS) Run(settings func() (int, string)) {
	for {
		port, pass := settings()
		lp, lpass := obsLocalConfig()
		if port == 0 {
			port = lp
		}
		if port == 0 {
			port = 4455
		}
		if pass == "" {
			pass = lpass
		}
		o.session(fmt.Sprintf("ws://127.0.0.1:%d", port), pass)
		time.Sleep(1500 * time.Millisecond)
	}
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return base64.StdEncoding.EncodeToString(h[:])
}

func (o *OBS) session(url, pass string) {
	d := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	c, _, err := d.Dial(url, nil)
	if err != nil {
		o.setStatus("refus")
		return
	}
	defer c.Close()
	c.SetReadLimit(64 << 20)
	ready := false
	for {
		var m obsMsg
		if err := c.ReadJSON(&m); err != nil {
			st := "attente"
			if websocket.IsCloseError(err, 4009) {
				st = "motdepasse"
			}
			o.mu.Lock()
			o.status = st
			o.conn = nil
			if ready {
				o.lostAt = time.Now()
			}
			for _, ch := range o.pending {
				close(ch)
			}
			o.pending = nil
			o.mu.Unlock()
			return
		}
		switch m.Op {
		case 0:
			var h struct {
				Auth *struct{ Challenge, Salt string } `json:"authentication"`
			}
			json.Unmarshal(m.D, &h)
			id := map[string]any{"rpcVersion": 1, "eventSubscriptions": 0}
			if h.Auth != nil {
				id["authentication"] = hash(hash(pass+h.Auth.Salt) + h.Auth.Challenge)
			}
			c.WriteJSON(map[string]any{"op": 1, "d": id})
		case 2:
			ready = true
			o.mu.Lock()
			o.conn, o.pending, o.status, o.seen = c, map[string]chan obsResp{}, "ok", true
			o.mu.Unlock()
			app.republish()
			go app.onOBS()
		case 7:
			var r obsResp
			if json.Unmarshal(m.D, &r) == nil {
				o.mu.Lock()
				if ch := o.pending[r.ID]; ch != nil {
					delete(o.pending, r.ID)
					ch <- r
				}
				o.mu.Unlock()
			}
		}
	}
}

func (o *OBS) Call(kind string, data any, out any) error {
	o.mu.Lock()
	if o.conn == nil {
		o.mu.Unlock()
		return errOffline
	}
	o.next++
	id, c, ch := strconv.Itoa(o.next), o.conn, make(chan obsResp, 1)
	o.pending[id] = ch
	o.mu.Unlock()
	o.writeMu.Lock()
	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err := c.WriteJSON(map[string]any{"op": 6, "d": map[string]any{"requestType": kind, "requestId": id, "requestData": data}})
	o.writeMu.Unlock()
	if err != nil {
		return err
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return errOffline
		}
		if !r.Status.Result {
			return fmt.Errorf("OBS : %s (%d)", r.Status.Comment, r.Status.Code)
		}
		if out != nil {
			return json.Unmarshal(r.Data, out)
		}
		return nil
	case <-time.After(6 * time.Second):
		o.mu.Lock()
		delete(o.pending, id)
		o.mu.Unlock()
		return errors.New("OBS ne répond pas")
	}
}

const frameWidth = 480

// Shot récupère l'image d'une source directement dans OBS, sans projecteur.
func (o *OBS) Shot(source string) ([]byte, error) { return o.ShotAt(source, frameWidth, 92) }

func (o *OBS) ShotAt(source string, width, quality int) ([]byte, error) {
	var r struct {
		Data string `json:"imageData"`
	}
	err := o.Call("GetSourceScreenshot", map[string]any{"sourceName": source, "imageFormat": "jpg",
		"imageWidth": width, "imageCompressionQuality": quality}, &r)
	if err != nil {
		return nil, err
	}
	_, b, _ := strings.Cut(r.Data, ",")
	return base64.StdEncoding.DecodeString(b)
}
