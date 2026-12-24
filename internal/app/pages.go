package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/leon-alternative-source-code/internal/platform"
)

func (s *service) talk(c *ctx) (string, Row, error) {
	rs, err := s.a.DB.All("SELECT * FROM turns WHERE workspace_id=? AND user_id=? ORDER BY id DESC LIMIT 6", c.WSID(), c.UID())
	if err != nil {
		return "", nil, err
	}
	slices.Reverse(rs)
	al, _ := s.a.DB.All("SELECT * FROM alarms WHERE workspace_id=? AND created_by=? AND status='waiting' ORDER BY fire_at LIMIT 4", c.WSID(), c.UID())
	ls, _ := s.a.DB.All("SELECT list,COUNT(*) AS n FROM items WHERE workspace_id=? AND status='open' GROUP BY list ORDER BY n DESC LIMIT 5", c.WSID())
	hints := []string{}
	for _, k := range s.skills(c.WSID()) {
		ex, _, _ := strings.Cut(strings.ReplaceAll(k.S("examples"), "\r", ""), "\n")
		if len(Slots(ex)) == 0 && len(hints) < 4 {
			hints = append(hints, ex)
		}
	}
	return "dash", Row{"Title": "Talk", "Turns": rs, "Alarms": al, "Lists": ls, "Hints": hints, "Missed": s.a.DB.Int("SELECT COUNT(*) FROM turns WHERE workspace_id=? AND status='missed' AND handled=0", c.WSID())}, nil
}

func (s *service) showSkill(c *ctx, r Row) error {
	ts, err := s.a.DB.All("SELECT * FROM turns WHERE skill_id=? AND workspace_id=? ORDER BY id DESC LIMIT 8", r.I("id"), c.WSID())
	if err != nil {
		return err
	}
	ex := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(r.S("examples"), "\r", ""), "\n") {
		if strings.TrimSpace(l) != "" {
			ex = append(ex, l)
		}
	}
	return c.Render("skill", Row{"Title": r.S("name"), "K": r, "Examples": ex, "Turns": ts, "Uses": s.a.DB.Int("SELECT COUNT(*) FROM turns WHERE skill_id=? AND workspace_id=?", r.I("id"), c.WSID())})
}

func (s *service) routes() {
	a := s.a
	a.Member("POST /app/say", "editor", func(c *ctx) error {
		src := "text"
		if c.F("voice") != "" {
			src = "voice"
		}
		t, err := s.say(c.R.Context(), c.WS, c.User, c.F("text"), src)
		if strings.Contains(c.R.Header.Get("Accept"), "application/json") {
			if err != nil {
				if ue, ok := err.(platform.UserError); ok {
					return c.JSON(422, Row{"error": ue.Error()})
				}
				return c.JSON(500, Row{"error": "Something went wrong."})
			}
			return c.JSON(200, Row{"reply": t["reply"], "skill": t["skill"], "confidence": t["confidence"], "status": t["status"]})
		}
		if err != nil {
			return err
		}
		return c.Go("/app", "")
	})
	a.Member("GET /app/bench", "viewer", func(c *ctx) error {
		q, sks := c.F("q"), s.skills(c.WSID())
		d := Row{"Title": "Test bench", "Q": q, "Count": len(sks), "Need": int(threshold * 100)}
		if q != "" {
			r := Rank(platform.Trunc(1000, q), sks, time.Now().In(s.zone(c.User)))
			d["Found"], d["Ran"] = r[:min(5, len(r))], len(r) > 0 && r[0].Score >= threshold
		}
		return c.Render("bench", d)
	})
	a.Member("GET /app/missed", "editor", func(c *ctx) error {
		rs, err := a.DB.All("SELECT MAX(id) AS id,said,COUNT(*) AS n,MAX(created_at) AS created_at FROM turns WHERE workspace_id=? AND status='missed' AND handled=0 GROUP BY lower(said) ORDER BY n DESC,id DESC LIMIT 100", c.WSID())
		if err != nil {
			return err
		}
		ks := []Row{}
		for _, k := range s.skills(c.WSID()) {
			if len(needs[k.S("action")]) == 0 {
				ks = append(ks, k)
			}
		}
		return c.Render("missed", Row{"Title": "Missed phrases", "Rows": rs, "Skills": ks})
	})
	a.Member("POST /app/missed/{id}", "editor", func(c *ctx) error {
		t, err := a.Record("turns", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		msg, said := "Phrase dismissed.", platform.Trunc(300, strings.Join(strings.Fields(strings.NewReplacer("{", "", "}", "").Replace(t.S("said"))), " "))
		if c.F("teach") != "" {
			n, _ := strconv.ParseInt(c.F("skill"), 10, 64)
			k, err := a.Record("skills", c.WSID(), n)
			if err != nil {
				return platform.UserError("Choose a skill.")
			}
			k["examples"] = strings.TrimRight(k.S("examples"), "\r\n ") + "\n" + said
			if err := checkSkill(k); err != nil {
				return err
			}
			if _, err := a.DB.Run("UPDATE skills SET examples=?,updated_at=? WHERE id=?", k["examples"], platform.Now(), n); err != nil {
				return err
			}
			c.Audit("skill.teach", k.S("name")+": "+said)
			msg = "Learned. “" + said + "” now starts " + k.S("name") + "."
		}
		if _, err := a.DB.Run("UPDATE turns SET handled=1 WHERE workspace_id=? AND status='missed' AND lower(said)=lower(?)", c.WSID(), t.S("said")); err != nil {
			return err
		}
		return c.Go("/app/missed", msg)
	})
	a.Member("GET /app/requests", "viewer", func(c *ctx) error {
		q, args := "SELECT t.*,u.name FROM turns t LEFT JOIN users u ON u.id=t.user_id WHERE t.workspace_id=?", []any{c.WSID()}
		if !c.Can("manager") {
			q, args = q+" AND t.user_id=?", append(args, c.UID())
		}
		if v := c.F("status"); v != "" {
			q, args = q+" AND t.status=?", append(args, v)
		}
		if v := c.F("q"); v != "" {
			q, args = q+" AND t.said LIKE ?", append(args, "%"+v+"%")
		}
		rs, err := a.DB.All(q+" ORDER BY t.id DESC LIMIT 100", args...)
		if err != nil {
			return err
		}
		return c.Render("requests", Row{"Title": "History", "Rows": rs, "Q": c.F("q"), "Status": c.F("status"), "Statuses": []string{"answered", "missed", "failed"}, "Chart": a.Daily("turns", "workspace_id=? AND created_at>?", 14, c.WSID(), platform.Now()-14*86400)})
	})
	a.Member("POST /app/requests/clear", "viewer", func(c *ctx) error {
		if _, err := a.DB.Run("DELETE FROM turns WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID()); err != nil {
			return err
		}
		return c.Go("/app/requests", "Your history has been deleted.")
	})
	a.Member("GET /app/packs", "manager", func(c *ctx) error { return c.Render("packs", Row{"Title": "Skill packs", "Packs": packs}) })
	a.Member("GET /app/packs/export.json", "manager", func(c *ctx) error {
		rs, err := a.DB.All("SELECT name,examples,action,reply,url,method,body,path,status FROM skills WHERE workspace_id=? ORDER BY id", c.WSID())
		if err != nil {
			return err
		}
		c.W.Header().Set("Content-Disposition", `attachment; filename="skills.json"`)
		return c.JSON(200, Row{"skills": rs})
	})
	a.Member("POST /app/packs", "manager", func(c *ctx) error {
		var in struct {
			Skills []map[string]any `json:"skills"`
		}
		add := []Row{}
		for _, p := range packs {
			if p.Key == c.F("pack") {
				add = p.Skills
			}
		}
		if len(add) == 0 {
			if json.Unmarshal([]byte(c.F("json")), &in) != nil || len(in.Skills) == 0 || len(in.Skills) > 200 {
				return platform.UserError("Paste the text of an exported skill file with up to 200 skills.")
			}
			for _, x := range in.Skills {
				r := Row(x)
				if r.S("status") != "active" {
					r["status"] = "paused"
				}
				if r.S("method") != "POST" {
					r["method"] = "GET"
				}
				if r.S("name") == "" || len(r.S("name")) > 500 || !slices.Contains(actions, r.S("action")) || (r.S("url") != "" && !strings.HasPrefix(r.S("url"), "http://") && !strings.HasPrefix(r.S("url"), "https://")) {
					return platform.UserError("The skill “" + platform.Trunc(60, r.S("name")) + "” is not complete.")
				}
				if err := checkSkill(r); err != nil {
					return platform.UserError(r.S("name") + ": " + err.Error())
				}
				add = append(add, r)
			}
		}
		if n := c.Plan().Limits["skills"]; n >= 0 && a.DB.Int("SELECT COUNT(*) FROM skills WHERE workspace_id=?", c.WSID())+int64(len(add)) > n {
			return platform.UserError(fmt.Sprintf("Your plan includes %d skills. Upgrade to add this pack.", n))
		}
		n, err := s.install(c.WSID(), c.UID(), add)
		if err != nil {
			return err
		}
		c.Audit("skills.install", strconv.Itoa(n))
		return c.Go("/app/skills", fmt.Sprintf("Skills added: %d. Skipped because the name exists: %d.", n, len(add)-n))
	})
	a.API("POST /api/v1/say", "editor", func(c *ctx) error {
		var in struct {
			Text   string `json:"text"`
			Device string `json:"device"`
		}
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return platform.UserError("Send a JSON object with text.")
		}
		if in.Device == "" {
			in.Device = "api"
		}
		t, err := s.say(c.R.Context(), c.WS, c.User, in.Text, platform.Trunc(40, in.Device))
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"reply": t["reply"], "status": t["status"], "skill": t["skill"], "confidence": t["confidence"], "slots": json.RawMessage(t.S("slots"))})
	})
}
