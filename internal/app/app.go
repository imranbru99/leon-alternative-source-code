package app

import (
	"context"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/leon-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

const schema = `
CREATE TABLE IF NOT EXISTS turns(id INTEGER PRIMARY KEY, workspace_id INTEGER NOT NULL, user_id INTEGER NOT NULL, source TEXT NOT NULL, said TEXT NOT NULL, skill_id INTEGER NOT NULL DEFAULT 0, skill TEXT NOT NULL DEFAULT '', confidence INTEGER NOT NULL DEFAULT 0, slots TEXT NOT NULL DEFAULT '{}', reply TEXT NOT NULL, status TEXT NOT NULL, millis INTEGER NOT NULL DEFAULT 0, handled INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_turns ON turns(workspace_id,id);
`

type service struct{ a *platform.App }

// Setup registers modules, pages and the alarm clock.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a}
	for _, m := range s.modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	if a.DB.Int("SELECT COUNT(*) FROM pragma_table_info('alarms') WHERE name='fire_at'") == 0 {
		if _, err := a.DB.Exec("ALTER TABLE alarms ADD COLUMN fire_at INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	s.routes()
	a.Dashboard = s.talk
	a.Starter = func(ws, owner int64) error { _, err := s.install(ws, owner, packs[0].Skills); return err }
	a.Every(bg, time.Second, func(context.Context) { s.ring() })
	return nil
}

var actions = []string{"reply", "web_request", "clock", "calculate", "timer", "reminder", "list_add", "list_read", "list_remove", "weather", "lookup", "help"}

// needs lists the blanks an action cannot work without.
var needs = map[string][]string{"calculate": {"sum"}, "timer": {"time"}, "reminder": {"task", "time"}, "list_add": {"item"}, "list_remove": {"item"}, "weather": {"city"}, "lookup": {"topic"}}

func (s *service) modules() []*platform.Resource {
	return []*platform.Resource{
		{Key: "skills", Title: "Skills", Singular: "skill", Limit: "skills", Order: "status='paused', id", Desc: "What the assistant can do, and the phrases that start it.", Show: s.showSkill, Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "examples", Label: "Example phrases, one per line", Type: "textarea", Required: true, Help: "Use blanks for the parts that change, such as: add {item} to the {list} list"},
			{Name: "action", Label: "Action", Type: "select", Options: actions, Default: "reply", List: true, Help: "Calculate needs {sum}, timer {time}, reminder {task} and {time}, lists {item}, weather {city}, lookup {topic}."},
			{Name: "reply", Label: "Answer", Type: "textarea", Help: "Blanks and {result} can be used. With several lines, one is picked at random. Leave empty for the standard answer."},
			{Name: "url", Label: "Web address", Type: "url", Help: "For web requests. Blanks may be used after the host name."},
			{Name: "method", Label: "Method", Type: "select", Options: []string{"GET", "POST"}, Default: "GET"},
			{Name: "body", Label: "JSON to send", Type: "textarea", Help: `For POST, for example {"room": "{room}"}`},
			{Name: "auth", Label: "Authorization header", Type: "secret", Help: "For example: Bearer abc123. Stored encrypted."},
			{Name: "path", Label: "Value to read from the JSON answer", Type: "text", Help: "For example current.temperature or items.0.name"},
			{Name: "status", Label: "Status", Type: "select", Options: []string{"active", "paused"}, Default: "active", List: true},
		}, Check: func(_ *ctx, r Row) error { return checkSkill(r) }},
		{Key: "items", Title: "Lists", Singular: "item", Order: "status='done', list, id DESC", Desc: "Shopping, packing and any other list you name.", Fields: []platform.Field{
			{Name: "item", Label: "Item", Type: "text", Required: true, List: true},
			{Name: "list", Label: "List", Type: "text", Default: "shopping", List: true},
			{Name: "status", Label: "Status", Type: "select", Options: []string{"open", "done"}, Default: "open", List: true},
		}, Check: func(_ *ctx, r Row) error { r["list"] = strings.ToLower(r.S("list")); return nil }, Actions: []platform.Action{{Name: "tick", Label: "Tick off", Min: "editor", Do: func(_ *ctx, r Row) (string, error) {
			_, err := s.a.DB.Run("UPDATE items SET status='done' WHERE id=?", r.I("id"))
			return "/app/items", err
		}}}},
		{Key: "alarms", Title: "Timers and reminders", Singular: "timer", NoCreate: true, Order: "status='done', fire_at", Desc: "Set by voice, for example: remind me to call Mila at 6pm.", Fields: []platform.Field{
			{Name: "label", Label: "About", Type: "text", Required: true, List: true},
			{Name: "kind", Label: "Kind", Type: "text", Internal: true, List: true},
			{Name: "due", Label: "Rings at", Type: "text", Internal: true, List: true},
			{Name: "status", Label: "Status", Type: "select", Options: []string{"waiting", "done"}, Default: "waiting", List: true},
		}},
	}
}

func checkSkill(r Row) error {
	ex, act := r.S("examples"), r.S("action")
	if act == "" {
		act = "reply"
	}
	n, slots := 0, Slots(strings.ToLower(ex))
	for _, l := range strings.Split(strings.ReplaceAll(ex, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if re, fixed := pattern(l); re == nil || fixed < 2 {
			return platform.UserError("The phrase “" + platform.Trunc(60, l) + "” needs some words outside the blanks.")
		}
		for _, k := range needs[act] {
			if !slices.Contains(Slots(strings.ToLower(l)), k) {
				return platform.UserError("The phrase “" + platform.Trunc(60, l) + "” needs the blank {" + k + "}.")
			}
		}
		n++
	}
	if n == 0 || n > 100 {
		return platform.UserError("Add between 1 and 100 example phrases.")
	}
	if act == "reply" && r.S("reply") == "" {
		return platform.UserError("Write the answer.")
	}
	if act == "web_request" {
		u, err := url.Parse(slotRe.ReplaceAllString(r.S("url"), "x"))
		if err != nil || u.Host == "" {
			return platform.UserError("Enter the web address.")
		}
		if v := r.S("url"); strings.Contains(strings.SplitN(strings.SplitN(v, "://", 2)[1], "/", 2)[0], "{") {
			return platform.UserError("Blanks cannot be used in the host name.")
		}
	}
	known := append([]string{"result", "list"}, slots...)
	for _, k := range Slots(r.S("reply") + r.S("url") + r.S("body")) {
		if !slices.Contains(known, k) {
			return platform.UserError("The blank {" + k + "} is not used in any example phrase.")
		}
	}
	return nil
}

func (s *service) zone(u Row) *time.Location {
	if l, err := time.LoadLocation(u.S("timezone")); err == nil {
		return l
	}
	return time.UTC
}

// ring announces timers and reminders that are due.
func (s *service) ring() {
	rs, err := s.a.DB.All("UPDATE alarms SET status='done' WHERE status='waiting' AND fire_at>0 AND fire_at<=? RETURNING *", platform.Now())
	if err != nil {
		slog.Error("alarms", "err", err)
	}
	for _, r := range rs {
		t := "Reminder: " + r.S("label")
		if r.S("kind") == "timer" {
			t = "Time is up: " + r.S("label")
		}
		s.a.Notify(r.I("created_by"), platform.Trunc(200, t), "/app/alarms")
	}
}

// Pack is a set of ready-made skills.
type Pack struct {
	Key, Name, Text string
	Skills          []Row
}

func sk(name, action, examples, reply string) Row {
	return Row{"name": name, "action": action, "examples": examples, "reply": reply, "method": "GET", "status": "active"}
}

var packs = []Pack{
	{"basics", "Basics", "Clock, sums, timers, reminders, lists, weather and lookups.", []Row{
		sk("Clock", "clock", "what time is it\nwhat is the time\nwhat day is it\nwhat is the date today", ""),
		sk("Calculator", "calculate", "what is {sum}\nhow much is {sum}\ncalculate {sum}", ""),
		sk("Timer", "timer", "set a timer for {time}\nstart a timer for {time}\ntimer {time}", ""),
		sk("Reminder", "reminder", "remind me to {task} at {time}\nremind me to {task} in {time}\nremind me in {time} to {task}\nremind me to {task} {time}\nremind me {time} to {task}", ""),
		sk("Add to a list", "list_add", "add {item} to the {list} list\nadd {item} to my {list} list\nput {item} on the {list} list\nadd {item}", ""),
		sk("Read a list", "list_read", "what is on the {list} list\nread the {list} list\nwhat do i need to buy", ""),
		sk("Remove from a list", "list_remove", "remove {item} from the {list} list\ntake {item} off the {list} list", ""),
		sk("Weather", "weather", "what is the weather in {city}\nhow is the weather in {city}\nweather in {city}", ""),
		sk("Lookup", "lookup", "who is {topic}\nwho was {topic}\nwhat is {topic}\ntell me about {topic}", ""),
		sk("Greeting", "reply", "hello\ngood morning\ngood evening\nhow are you", "Hello. What can I do for you?\nHi there. I am listening."),
		sk("Help", "help", "what can you do\nhelp\nwhat are your skills", ""),
	}},
	{"office", "Front desk", "Answers for visitors and new colleagues. Change the texts to fit your office.", []Row{
		sk("Wi-Fi", "reply", "what is the wifi password\nhow do i get on the wifi\nwifi for guests", "The guest network is called Guest. The password is on the card at the front desk."),
		sk("Opening hours", "reply", "when are you open\nwhat are the opening hours\nwhen do you close", "We are open from nine to five on weekdays."),
		sk("Find a room", "reply", "where is the {room}\nhow do i get to the {room}", "The {room} is signposted from the stairs. Ask at the front desk if you cannot find it."),
	}},
	{"kitchen", "Kitchen", "Conversions and a coin for hard choices.", []Row{
		sk("Egg times", "reply", "how long do i boil an egg\nhow long for a soft egg", "Six minutes for soft, eight for medium, ten for hard."),
		sk("Tablespoons", "reply", "how many teaspoons in a tablespoon\nhow big is a tablespoon", "Three teaspoons, or fifteen millilitres."),
		sk("Flip a coin", "reply", "flip a coin\nheads or tails", "Heads.\nTails."),
	}},
}

// install adds skills that do not exist yet and returns how many were added.
func (s *service) install(ws, user int64, skills []Row) (int, error) {
	n := 0
	for _, k := range skills {
		if s.a.DB.Int("SELECT COUNT(*) FROM skills WHERE workspace_id=? AND name=?", ws, k.S("name")) > 0 {
			continue
		}
		r := Row{"workspace_id": ws, "created_by": user, "created_at": platform.Now()}
		for _, f := range []string{"name", "examples", "action", "reply", "url", "method", "body", "path", "status"} {
			r[f] = k.S(f)
		}
		if _, err := s.a.DB.Insert("skills", r); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Seed adds sample records for the demo.
func Seed(a *platform.App, ws, owner int64) error {
	s := &service{a}
	for _, p := range packs[:2] {
		if _, err := s.install(ws, owner, p.Skills); err != nil {
			return err
		}
	}
	w := sk("Meeting room light", "web_request", "turn the light {state} in the {room}\nlight {state} in the {room}", "The light in the {room} is {state}.")
	w["url"], w["method"], w["body"], w["status"] = "https://example.com/rooms/{room}/light", "POST", `{"state": "{state}"}`, "paused"
	if _, err := s.install(ws, owner, []Row{w}); err != nil {
		return err
	}
	for _, x := range [][2]string{{"oat milk", "shopping"}, {"coffee filters", "shopping"}, {"charger", "packing"}, {"rain jacket", "packing"}} {
		if _, err := a.DB.Insert("items", Row{"workspace_id": ws, "created_by": owner, "created_at": platform.Now(), "item": x[0], "list": x[1], "status": "open"}); err != nil {
			return err
		}
	}
	w0, err := a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
	if err != nil {
		return err
	}
	u, err := a.DB.One("SELECT * FROM users WHERE id=?", owner)
	if err != nil {
		return err
	}
	for _, t := range []string{"is the printer working again", "how is the coffee today", "good morning", "add lemons to the shopping list", "what is 18 percent of 240", "remind me to call the plumber tomorrow at 9", "what is on the shopping list"} {
		if _, err := s.say(context.Background(), w0, u, t, "demo"); err != nil {
			return err
		}
	}
	return nil
}
