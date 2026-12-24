package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/leon-alternative-source-code/internal/agent"
	"github.com/imranbru99/leon-alternative-source-code/internal/platform"
)

func (s *service) skills(ws int64) []Row {
	rs, _ := s.a.DB.All("SELECT * FROM skills WHERE workspace_id=? AND status='active' ORDER BY id LIMIT 1000", ws)
	return rs
}

func fill(t string, in map[string]string, esc func(string) string) string {
	return slotRe.ReplaceAllStringFunc(t, func(m string) string { return esc(in[m[1:len(m)-1]]) })
}

func plain(s string) string { return s }

// say answers one phrase and stores the exchange.
func (s *service) say(c context.Context, ws, u Row, said, source string) (Row, error) {
	said = strings.TrimSpace(said)
	if said == "" || len(said) > 1000 {
		return nil, platform.UserError("Say something, up to 1,000 characters.")
	}
	if err := s.a.CheckQuota(ws.I("id"), "requests"); err != nil {
		return nil, err
	}
	s.a.Meter(ws.I("id"), "requests", 1)
	at, now := time.Now(), time.Now().In(s.zone(u))
	t := Row{"workspace_id": ws.I("id"), "user_id": u.I("id"), "source": source, "said": said, "slots": "{}", "status": "missed", "reply": "I do not know that yet. You can teach me under Missed phrases."}
	sks := s.skills(ws.I("id"))
	run := func(m Match) {
		b, _ := json.Marshal(m.Slots)
		t["skill_id"], t["skill"], t["confidence"], t["slots"], t["status"] = m.Skill.I("id"), m.Skill.S("name"), m.Percent(), string(b), "answered"
		out, err := s.act(c, ws, u, m, sks, now)
		if err != nil {
			slog.Warn("skill failed", "skill", m.Skill.S("name"), "err", err)
			t["status"], out = "failed", "That did not work: "+platform.Trunc(200, err.Error())
		}
		t["reply"] = platform.Trunc(4000, out)
	}
	if r := Rank(said, sks, now); len(r) > 0 && r[0].Score >= threshold {
		run(r[0])
	} else if m := s.model(ws); m.Ready() {
		s.think(c, m, ws, u, said, sks, now, t, run)
	}
	t["millis"], t["created_at"] = time.Since(at).Milliseconds(), platform.Now()
	id, err := s.a.DB.Insert("turns", t)
	t["id"] = id
	return t, err
}

func (s *service) model(ws Row) agent.Model {
	if ws.S("llm_base") != "" && ws.S("llm_model") != "" {
		return agent.Model{Base: ws.S("llm_base"), Name: ws.S("llm_model"), Key: s.a.Open(ws.S("llm_key")), AllowPrivate: s.a.Cfg.AllowPrivateNet}
	}
	return agent.Model{Base: s.a.Cfg.LLMBase, Name: s.a.Cfg.LLMModel, Key: s.a.Cfg.LLMKey, AllowPrivate: true}
}

// think asks the connected model to pick a skill or answer directly.
func (s *service) think(c context.Context, m agent.Model, ws, u Row, said string, sks []Row, now time.Time, t Row, run func(Match)) {
	c, cancel := context.WithTimeout(c, 45*time.Second)
	defer cancel()
	tools := []agent.Tool{}
	for _, k := range sks {
		if len(tools) == 60 {
			break
		}
		p := map[string]string{}
		for _, n := range Slots(strings.ToLower(k.S("examples"))) {
			p[n] = "The " + n + " mentioned by the person"
		}
		tools = append(tools, agent.Tool{Name: "skill_" + k.S("id"), Desc: k.S("name") + ". For example: " + platform.Trunc(200, strings.ReplaceAll(k.S("examples"), "\n", "; ")), Params: p})
	}
	msgs := []agent.Message{{Role: "system", Content: "You are Corvid, a spoken assistant. It is " + now.Format("Monday, 2 January 2006 15:04") + ". Use a skill if one fits. Otherwise answer in one or two short sentences without formatting."}}
	old, _ := s.a.DB.All("SELECT said,reply FROM turns WHERE workspace_id=? AND user_id=? AND created_at>? ORDER BY id DESC LIMIT 4", ws.I("id"), u.I("id"), platform.Now()-600)
	for i := len(old) - 1; i >= 0; i-- {
		msgs = append(msgs, agent.Message{Role: "user", Content: old[i].S("said")}, agent.Message{Role: "assistant", Content: old[i].S("reply")})
	}
	r, _, err := m.Chat(c, append(msgs, agent.Message{Role: "user", Content: said}), tools)
	if err != nil {
		slog.Warn("model failed", "err", err)
		return
	}
	for _, tc := range r.ToolCalls {
		for _, k := range sks {
			if tc.Function.Name != "skill_"+k.S("id") {
				continue
			}
			raw, in := map[string]any{}, map[string]string{}
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &raw)
			for n, v := range raw {
				in[n] = platform.Trunc(500, fmt.Sprint(v))
			}
			if usable(k.S("action"), in, now) {
				run(Match{Skill: k, Slots: in})
				return
			}
		}
	}
	if v := strings.TrimSpace(r.Content); v != "" {
		t["reply"], t["status"], t["skill"] = platform.Trunc(4000, v), "answered", m.Name
	}
}

func join(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// act runs the skill and returns the sentence to say.
func (s *service) act(c context.Context, ws, u Row, m Match, all []Row, now time.Time) (string, error) {
	k, in, wid := m.Skill, map[string]string{}, ws.I("id")
	for n, v := range m.Slots {
		in[n] = v
	}
	if in["list"] == "" {
		in["list"] = "shopping"
	}
	in["list"] = strings.ToLower(in["list"])
	base := Row{"workspace_id": wid, "created_by": u.I("id"), "created_at": platform.Now()}
	add := func(table string, r Row) error {
		for n, v := range base {
			r[n] = v
		}
		_, err := s.a.DB.Insert(table, r)
		return err
	}
	res := ""
	switch k.S("action") {
	case "clock":
		res = now.Format("It is 15:04 on Monday, 2 January.")
	case "calculate":
		v, err := agent.Eval(sum(in["sum"]))
		if err != nil {
			return "", err
		}
		res = in["sum"] + " is " + strconv.FormatFloat(v, 'g', 12, 64) + "."
	case "timer", "reminder":
		t, err := When(in["time"], now)
		if err != nil {
			return "", err
		}
		label, day := in["task"], ""
		if t.Format("2006-01-02") != now.Format("2006-01-02") {
			day = t.Format(" on Monday, 2 January")
		}
		res = "I will remind you to " + label + " at " + t.Format("15:04") + day + "."
		if k.S("action") == "timer" {
			label = in["time"]
			res = "Timer set for " + label + ". It rings at " + t.Format("15:04:05") + day + "."
		}
		if err := add("alarms", Row{"label": platform.Trunc(300, label), "kind": k.S("action"), "due": t.Format("2 Jan 2006 15:04"), "status": "waiting", "fire_at": t.Unix()}); err != nil {
			return "", err
		}
	case "list_add":
		if err := add("items", Row{"item": platform.Trunc(300, in["item"]), "list": in["list"], "status": "open"}); err != nil {
			return "", err
		}
		res = "Added " + in["item"] + " to the " + in["list"] + " list."
	case "list_read":
		rs, err := s.a.DB.All("SELECT item FROM items WHERE workspace_id=? AND list=? AND status='open' ORDER BY id LIMIT 50", wid, in["list"])
		if err != nil {
			return "", err
		}
		xs := []string{}
		for _, r := range rs {
			xs = append(xs, r.S("item"))
		}
		res = "The " + in["list"] + " list is empty."
		if len(xs) > 0 {
			res = "On the " + in["list"] + " list: " + join(xs) + "."
		}
	case "list_remove":
		n, err := s.a.DB.Changed("UPDATE items SET status='done' WHERE workspace_id=? AND list=? AND status='open' AND lower(item)=lower(?)", wid, in["list"], in["item"])
		if err != nil {
			return "", err
		}
		res = "Removed " + in["item"] + " from the " + in["list"] + " list."
		if n == 0 {
			return "There is no " + in["item"] + " on the " + in["list"] + " list.", nil
		}
	case "help":
		xs := []string{}
		for _, x := range all {
			ex, _, _ := strings.Cut(strings.ReplaceAll(x.S("examples"), "\r", ""), "\n")
			if x.I("id") != k.I("id") && len(xs) < 12 {
				xs = append(xs, "“"+slotRe.ReplaceAllString(ex, "…")+"”")
			}
		}
		res = "You can say " + join(xs) + "."
	case "weather":
		v, err := s.weather(c, in["city"])
		if err != nil {
			return "", err
		}
		res = v
	case "lookup":
		v, err := agent.Encyclopedia().Run(c, map[string]string{"query": in["topic"]})
		if err != nil {
			return "", err
		}
		p := strings.Split(strings.SplitN(v, "\n\n", 2)[0], "\n")
		if len(p) < 3 {
			return "I found nothing about " + in["topic"] + ".", nil
		}
		res = platform.Trunc(420, strings.Join(p[1:len(p)-1], " ")) + "\n" + p[len(p)-1]
	case "web_request":
		v, err := s.fetch(c, k, in)
		if err != nil {
			return "", err
		}
		res = v
	}
	in["result"] = res
	ls := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(k.S("reply"), "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			ls = append(ls, l)
		}
	}
	if len(ls) == 0 {
		if res == "" {
			res = "Done."
		}
		return res, nil
	}
	return fill(ls[rand.IntN(len(ls))], in, plain), nil
}

func getJSON(c context.Context, private bool, rq *http.Request) (any, []byte, error) {
	c, cancel := context.WithTimeout(c, 15*time.Second)
	defer cancel()
	rs, err := agent.Client(private, 15*time.Second).Do(rq.WithContext(c))
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the address may contain private details
		}
		return nil, nil, err
	}
	defer rs.Body.Close()
	b, err := io.ReadAll(io.LimitReader(rs.Body, 1<<20))
	if err != nil {
		return nil, nil, err
	}
	if rs.StatusCode >= 400 {
		return nil, nil, fmt.Errorf("the service answered with status %d", rs.StatusCode)
	}
	var v any
	_ = json.Unmarshal(b, &v)
	return v, b, nil
}

func (s *service) fetch(c context.Context, k Row, in map[string]string) (string, error) {
	var body io.Reader
	if k.S("method") == "POST" {
		body = strings.NewReader(fill(k.S("body"), in, func(v string) string { b, _ := json.Marshal(v); return string(b[1 : len(b)-1]) }))
	}
	head, query, hasQuery := strings.Cut(k.S("url"), "?")
	u := fill(head, in, url.PathEscape)
	if hasQuery {
		u += "?" + fill(query, in, url.QueryEscape)
	}
	rq, err := http.NewRequestWithContext(c, map[bool]string{true: "POST", false: "GET"}[k.S("method") == "POST"], u, body)
	if err != nil {
		return "", errors.New("the web address is not valid")
	}
	if body != nil {
		rq.Header.Set("Content-Type", "application/json")
	}
	if a := s.a.Open(k.S("auth")); a != "" {
		rq.Header.Set("Authorization", a)
	}
	v, raw, err := getJSON(c, s.a.Cfg.AllowPrivateNet, rq)
	if err != nil {
		return "", err
	}
	if p := k.S("path"); p != "" {
		x, ok := Dig(v, p)
		if !ok {
			return "", errors.New("the answer has no value at " + p)
		}
		return platform.Trunc(1000, x), nil
	}
	if v == nil {
		return platform.Trunc(300, strings.TrimSpace(string(raw))), nil
	}
	return "", nil
}

var sky = map[int]string{0: "clear", 1: "mostly clear", 2: "partly cloudy", 3: "cloudy", 45: "foggy", 48: "foggy", 51: "light drizzle", 53: "drizzle", 55: "heavy drizzle", 61: "light rain", 63: "rain", 65: "heavy rain", 71: "light snow", 73: "snow", 75: "heavy snow", 80: "light showers", 81: "showers", 82: "heavy showers", 95: "thunderstorms", 96: "thunderstorms with hail", 99: "thunderstorms with hail"}

// weather reads the current weather from Open-Meteo.
func (s *service) weather(c context.Context, city string) (string, error) {
	get := func(u string) (any, error) {
		rq, err := http.NewRequestWithContext(c, "GET", u, nil)
		if err != nil {
			return nil, err
		}
		v, _, err := getJSON(c, false, rq)
		return v, err
	}
	g, err := get("https://geocoding-api.open-meteo.com/v1/search?count=1&name=" + url.QueryEscape(platform.Trunc(100, city)))
	if err != nil {
		return "", err
	}
	lat, ok := Dig(g, "results.0.latitude")
	if !ok {
		return "I do not know a place called " + city + ".", nil
	}
	lon, _ := Dig(g, "results.0.longitude")
	name, _ := Dig(g, "results.0.name")
	w, err := get("https://api.open-meteo.com/v1/forecast?current=temperature_2m,weather_code&daily=temperature_2m_max,temperature_2m_min&forecast_days=1&timezone=auto&latitude=" + lat + "&longitude=" + lon)
	if err != nil {
		return "", err
	}
	t, ok := Dig(w, "current.temperature_2m")
	if !ok {
		return "", errors.New("the weather service gave no temperature")
	}
	code, _ := Dig(w, "current.weather_code")
	hi, _ := Dig(w, "daily.temperature_2m_max.0")
	lo, _ := Dig(w, "daily.temperature_2m_min.0")
	n, _ := strconv.Atoi(code)
	kind := sky[n]
	if kind == "" {
		kind = "changeable"
	}
	return fmt.Sprintf("In %s it is %s degrees and %s. Today goes from %s to %s.", name, t, kind, lo, hi), nil
}
