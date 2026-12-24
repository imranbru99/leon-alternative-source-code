package app

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRank(t *testing.T) {
	now := time.Date(2026, 3, 4, 14, 0, 0, 0, time.UTC)
	sk := []Row{
		{"name": "lookup", "action": "lookup", "examples": "what is {topic}\nwho is {topic}"},
		{"name": "sum", "action": "calculate", "examples": "what is {sum}\ncalculate {sum}"},
		{"name": "clock", "action": "clock", "examples": "what time is it\nwhat is the time"},
		{"name": "add", "action": "list_add", "examples": "add {item} to the {list} list\nadd {item}"},
		{"name": "remind", "action": "reminder", "examples": "remind me to {task} at {time}\nremind me to {task} in {time}"},
		{"name": "hi", "action": "reply", "examples": "good morning"},
	}
	for in, want := range map[string]string{
		"What is the time?": "clock", "what tmie is it": "clock", "What is 12 times 4?": "sum", "what is a heron": "lookup",
		"Hey Corvid, please add oat milk to the shopping list": "add", "remind me to call Mila at 6pm": "remind", "good mornin": "hi",
		"open the garage": "", "remind me to eat at some point": "",
	} {
		got := ""
		if r := Rank(in, sk, now); len(r) > 0 && r[0].Score >= threshold {
			got = r[0].Skill.S("name")
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if s := Rank("add oat milk to the shopping list", sk, now)[0].Slots; s["item"] != "oat milk" || s["list"] != "shopping" {
		t.Error(s)
	}
}

func TestReminderDay(t *testing.T) {
	now := time.Date(2026, 3, 4, 7, 0, 0, 0, time.UTC)
	sk := []Row{packs[0].Skills[3]}
	for in, want := range map[string]string{"remind me to call the plumber tomorrow at 9": "call the plumber|05 09:00", "remind me to pay on friday at 6pm": "pay|06 18:00", "remind me to stretch in 10 minutes": "stretch|04 07:10", "remind me tomorrow at 8 to run": "run|05 08:00", "remind me to call mum tomorrow at noon": "call mum|05 12:00"} {
		got := ""
		if r := Rank(in, sk, now); len(r) > 0 && r[0].Score >= threshold {
			at, _ := When(r[0].Slots["time"], now)
			got = r[0].Slots["task"] + "|" + at.Format("02 15:04")
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2026, 3, 4, 14, 0, 0, 0, time.UTC) // Wednesday
	for in, want := range map[string]string{"10 minutes": "04 14:10", "in an hour": "04 15:00", "half an hour": "04 14:30", "6pm": "04 18:00", "at 9:30": "04 21:30", "tomorrow at 9": "05 09:00", "9am tomorrow": "05 09:00", "friday 13:15": "06 13:15", "noon": "05 12:00", "": "", "25:00": "", "soon": "", "0 minutes": "", "today at 1pm": ""} {
		got, err := When(in, now)
		if s := got.Format("02 15:04"); (err == nil && s != want) || (err != nil && want != "") {
			t.Errorf("%q: got %s %v, want %s", in, s, err, want)
		}
	}
}

func TestDig(t *testing.T) {
	var v any
	_ = json.Unmarshal([]byte(`{"a":[{"b":1.5},{"b":"x"}],"c":true}`), &v)
	for p, want := range map[string]string{"a.0.b": "1.5", "a.1.b": "x", "c": "true", "a.7.b": "", "a": "", "a.b": ""} {
		if got, _ := Dig(v, p); got != want {
			t.Errorf("%s: %q", p, got)
		}
	}
}
