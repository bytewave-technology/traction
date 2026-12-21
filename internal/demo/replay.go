package demo

import (
	"encoding/json"
	"slices"
	"time"
)

// Replays are rrweb recordings built by hand: one page of Fieldnote per
// pageview, with a cursor that moves to what the session's events did.

const (
	replayCount = 16
	viewW       = 1280
	viewH       = 760
)

// pickRecorded chooses the sessions that get a replay: the latest ones, on a
// desktop, with a few pages in them.
func (s *seeder) pickRecorded() {
	latest := slices.Clone(s.sessions)
	slices.SortFunc(latest, func(a, b *session) int { return b.events[0].Timestamp.Compare(a.events[0].Timestamp) })
	for _, ss := range latest {
		if len(ss.events) >= 5 && ss.user.workspace != "" && ss.user.device == "desktop" {
			if s.recorded = append(s.recorded, ss); len(s.recorded) == replayCount {
				return
			}
		}
	}
}

type obj = map[string]any

type page struct{ id int }

func (p *page) next() int { p.id++; return p.id }

func (p *page) el(tag, class string, kids ...any) obj {
	attrs := obj{}
	if class != "" {
		attrs["class"] = class
	}
	children := make([]any, 0, len(kids))
	for _, k := range kids {
		if t, ok := k.(string); ok {
			k = obj{"type": 3, "textContent": t, "id": p.next()}
		}
		children = append(children, k)
	}
	return obj{"type": 2, "tagName": tag, "attributes": attrs, "childNodes": children, "id": p.next()}
}

const css = `*{box-sizing:border-box;margin:0}body{font:15px/1.6 ui-sans-serif,system-ui,sans-serif;color:#23261f;background:#fbfaf6}
.shell{display:flex;min-height:100vh}.side{width:232px;background:#f1efe6;padding:22px 16px}.logo{font-weight:700;font-size:17px;margin-bottom:26px}
.nav{padding:8px 10px;border-radius:7px;color:#5c6153}.on{background:#dfe6cf;color:#23261f;font-weight:600}.main{flex:1;padding:54px 72px;max-width:940px}
h1{font-size:34px;line-height:1.2;margin-bottom:10px}p{color:#5c6153;margin-bottom:16px;max-width:62ch}.row{display:flex;gap:16px;margin:26px 0}
.card{flex:1;border:1px solid #e2dfd2;border-radius:12px;padding:18px;background:#fff}.card b{display:block;margin-bottom:4px}.btn{display:inline-block;background:#4a6b2a;color:#fff;border-radius:8px;padding:10px 18px;font-weight:600;border:0;font-size:15px}
.err{margin-top:20px;border:1px solid #e9b8a6;background:#fcefe9;color:#8c3517;border-radius:10px;padding:12px 16px}`

func (p *page) document(path string) (obj, int) {
	title, body := "Home", "Pick up where your team left off."
	action := "New document"
	switch path {
	case "/app/docs":
		title, body, action = "Q4 planning", "Three bets for the quarter: faster search, a calmer editor, and invitations that people accept.", "Share"
	case "/app/search":
		title, body, action = "Search", "Results for “roadmap” across every document you can open.", "Open first result"
	case "/app/settings", "/app/settings/members":
		title, body, action = "Members", "Everyone in this workspace can create and edit documents.", "Invite teammate"
	case "/app/settings/billing":
		title, body, action = "Billing", "One price per workspace. Change or cancel at any time.", "Upgrade to Team"
	case "/signup":
		title, body, action = "Create your account", "Free for small teams. No card needed.", "Continue with Google"
	case "/pricing":
		title, body, action = "Simple pricing for every team", "Start free, upgrade when the whole team is in.", "Start free"
	case "/":
		title, body, action = "Notes your whole team reads", "Fieldnote keeps decisions, plans and meeting notes in one calm place.", "Start free"
	}
	nav := func(label, at string) obj {
		class := "nav"
		if at == path {
			class = "nav on"
		}
		return p.el("div", class, label)
	}
	btn := p.el("button", "btn", action)
	style := p.el("style", "", css)
	html := p.el("html", "",
		p.el("head", "", style),
		p.el("body", "", p.el("div", "shell",
			p.el("div", "side", p.el("div", "logo", "Fieldnote"), nav("Home", "/app"), nav("Documents", "/app/docs"), nav("Search", "/app/search"), nav("Members", "/app/settings/members"), nav("Billing", "/app/settings/billing")),
			p.el("div", "main",
				p.el("h1", "", title), p.el("p", "", body), btn,
				p.el("div", "row",
					p.el("div", "card", p.el("b", "", "Weekly sync"), "Edited 12 minutes ago"),
					p.el("div", "card", p.el("b", "", "Research notes"), "Edited yesterday"),
					p.el("div", "card", p.el("b", "", "Launch checklist"), "Edited on Monday"),
				),
				p.el("p", "", "Decisions live next to the discussion that led to them, so nobody has to ask twice."),
			),
		)),
	)
	doc := obj{"type": 0, "childNodes": []any{
		obj{"type": 1, "name": "html", "publicId": "", "systemId": "", "id": p.next()}, html,
	}, "id": p.next()}
	return doc, btn["id"].(int)
}

func (s *seeder) replays() error {
	s.pickRecorded()
	type frame struct {
		at  time.Time
		raw json.RawMessage
	}
	for n, ss := range s.recorded {
		var frames []frame
		emit := func(at time.Time, typ int, data obj) {
			b, _ := json.Marshal(obj{"type": typ, "data": data, "timestamp": at.UnixMilli()})
			frames = append(frames, frame{at, b})
		}
		start := ss.events[0].Timestamp
		end := start
		hasErr := n%3 == 0
		x, y := 640.0, 420.0
		btnID := 0
		for _, ev := range ss.events {
			at := ev.Timestamp
			if at.After(end) {
				end = at
			}
			if ev.EventName == "$pageview" {
				p := &page{}
				doc, btn := p.document(ev.Pathname)
				btnID = btn
				emit(at, 4, obj{"href": ev.URL, "width": viewW, "height": viewH})
				emit(at, 2, obj{"node": doc, "initialOffset": obj{"top": 0, "left": 0}})
			}
			// Drift over the page, then go to the button and click it.
			tx, ty := 352.0+s.rng.Float64()*40, 192.0+s.rng.Float64()*10
			if ev.EventName == "$pageview" {
				tx, ty = 320+s.rng.Float64()*560, 180+s.rng.Float64()*320
			}
			var pos []obj
			const steps = 14
			for i := 1; i <= steps; i++ {
				f := float64(i) / steps
				f = f * f * (3 - 2*f)
				pos = append(pos, obj{"x": int(x + (tx-x)*f), "y": int(y + (ty-y)*f), "id": btnID, "timeOffset": -50 * (steps - i)})
			}
			x, y = tx, ty
			moved := at.Add(1400 * time.Millisecond)
			emit(moved, 3, obj{"source": 1, "positions": pos})
			if ev.EventName != "$pageview" && ev.EventName != "$feature_flag_called" {
				for _, kind := range []int{1, 0, 2} { // down, up, click
					emit(moved.Add(180*time.Millisecond), 3, obj{"source": 2, "type": kind, "id": btnID, "x": int(x), "y": int(y)})
				}
				emit(moved.Add(260*time.Millisecond), 5, obj{"tag": "traction:network", "payload": obj{"method": "POST", "url": "/api/docs", "status": 200, "duration_ms": 80 + s.rng.Intn(240)}})
			}
			end = moved.Add(time.Second)
		}
		if hasErr {
			emit(end, 5, obj{"tag": "traction:console", "payload": obj{"level": "error", "message": "TypeError: Cannot read properties of undefined (reading 'blocks')"}})
			end = end.Add(2 * time.Second)
			emit(end, 3, obj{"source": 1, "positions": []obj{{"x": int(x), "y": int(y + 6), "id": btnID, "timeOffset": 0}}})
		}
		slices.SortStableFunc(frames, func(a, b frame) int { return a.at.Compare(b.at) })
		out := make([]json.RawMessage, len(frames))
		for i, f := range frames {
			out[i] = f.raw
		}
		if _, _, err := s.b.Replays.AppendReplayEvents(s.ctx, s.projectID, ss.id, ss.user.id, out, hasErr, start, end); err != nil {
			return err
		}
	}
	return nil
}
