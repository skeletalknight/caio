package web

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/model"
)

// notices tells phones when a session waits for the user or has finished. Somebody who sits at the computer sees that
// anyway, so it waits a little and gives up when the session is used there.
type notices struct {
	server *server

	mu    sync.Mutex
	last  map[string]model.Session // running sessions as last seen, by key
	began map[string]time.Time     // when they started to work on the present turn, which questions may interrupt
	due   map[string]*time.Timer
}

const (
	noticeAfter = 12 * time.Second // time to answer at the computer
	awayAfter   = 90 * time.Second // without a key press there
	longTurn    = 20 * time.Second // the end of a shorter one is no news
)

func newNotices(s *server) *notices {
	return &notices{server: s, last: map[string]model.Session{}, began: map[string]time.Time{}, due: map[string]*time.Timer{}}
}

type notice struct {
	Title, Key string
	Body       [2]string // in Chinese and in English
}

// look compares the sessions of a machine with what they were before.
func (n *notices) look(machine string, sessions []model.Session) {
	n.mu.Lock()
	defer n.mu.Unlock()
	here := map[string]bool{}
	for _, s := range sessions {
		if s.Host == "" {
			continue
		}
		if s.State == model.Working && s.Reason == "shell" { // it has answered; only a command goes on in the background
			s.State, s.Unseen = model.Idle, s.Watched.IsZero()
		}
		key := s.Key()
		here[key] = true
		was, known := n.last[key]
		n.last[key] = s
		if s.State == model.Working {
			if !known {
				n.began[key] = s.Since
			} else if was.State != model.Working && was.State != model.Waiting {
				n.began[key] = time.Now()
			}
		}
		if !known || was.State == s.State {
			continue
		}
		n.cancel(key)
		switch {
		case s.State == model.Waiting, s.State == model.Exited:
			n.plan(key, s.State, noticeAfter)
		case s.State == model.Idle && was.State == model.Working && time.Since(n.began[key]) > longTurn:
			n.plan(key, s.State, 2*time.Second)
		}
	}
	for key, s := range n.last {
		if s.Machine == machine && !here[key] { // it has been closed
			n.cancel(key)
			delete(n.last, key)
			delete(n.began, key)
		}
	}
}

func (n *notices) cancel(key string) {
	if t := n.due[key]; t != nil {
		t.Stop()
		delete(n.due, key)
	}
}

// plan sends a notice later if nothing has changed by then.
func (n *notices) plan(key string, state model.State, after time.Duration) {
	n.due[key] = time.AfterFunc(after, func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		s := n.last[key]
		delete(n.due, key)
		if s.State != state || s.Host == "" {
			return
		}
		// Times of use are rounded to minutes.
		if used := time.Since(s.Watched); used < awayAfter {
			if state != model.Idle || s.Unseen {
				n.plan(key, state, awayAfter-used+time.Second)
			}
			return
		}
		go n.broadcast(noticeOf(key, s))
	})
}

func noticeOf(key string, s model.Session) notice {
	what := map[model.State][2]string{model.Waiting: {"在等你", "Waits for you"}, model.Idle: {"已完成", "Finished"}, model.Exited: {"异常退出", "Failed"}}[s.State]
	if s.State == model.Waiting && s.Reason == "permission" {
		what = [2]string{"等你批准", "Needs your approval"}
	}
	// The text passes other computers, though encrypted, and shows on a locked screen. So it says no more than which session.
	return notice{Title: model.Line(cmp.Or(s.Title, s.Prompt, string(s.CLI)), 80), Body: what, Key: key}
}

func (n *notices) broadcast(v notice) {
	for _, d := range n.server.devices.all() {
		if d.Push == nil {
			continue
		}
		err := n.deliver(d, v)
		if errors.Is(err, errUnsubscribed) {
			_ = n.server.devices.change(d.ID, func(d *Device) error { d.Push = nil; return nil })
		} else if err != nil {
			fmt.Println(time.Now().Format("01-02 15:04:05"), "notify", d.Name+":", err)
		}
	}
}

// deliver sends a notice in the declarative format, which Safari shows by itself. sw.js reads the same for other browsers.
func (n *notices) deliver(d Device, v notice) error {
	where := strings.TrimSuffix(n.server.config.Address(), "/") + "/"
	if v.Key != "" {
		where += "#s=" + url.QueryEscape(v.Key)
	}
	body, lang := v.Body[0], "zh"
	if d.English {
		body, lang = v.Body[1], "en"
	}
	raw, err := json.Marshal(map[string]any{"web_push": 8030, "notification": map[string]any{
		"title": v.Title, "body": body, "navigate": where, "tag": cmp.Or(v.Key, "test"), "lang": lang}})
	if err != nil {
		return err
	}
	topic := ""
	if v.Key != "" {
		topic = hash(v.Key)[:24]
	}
	return n.server.push.send(*d.Push, raw, topic)
}
