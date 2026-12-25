// Package app contains the product modules.
package app

import "github.com/imranbru99/leon-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Corvid", Tagline: "An assistant you teach yourself",
	Description: "Corvid is a self-hosted voice and text assistant built from skills. Speak or type, get timers, lists, reminders, weather and answers, and add your own skills with example phrases and web requests.",
	Repo:        "https://github.com/imranbru99/leon-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "chat", Title: "Speak or type", Text: "Use the microphone in the browser, a wake word, the text box or the API. Answers can be read aloud."},
		{Icon: "brain", Title: "Skills from examples", Text: "Write a few phrases with blanks such as {item}. The skill works as soon as you save it."},
		{Icon: "plug", Title: "Connect any service", Text: "A skill can call a web address, pick a value from the JSON answer and say it in a sentence."},
		{Icon: "book", Title: "Learns from misses", Text: "Phrases it did not understand are collected. Assign one to a skill and it is understood from then on."},
		{Icon: "check", Title: "Test bench", Text: "See which skill a phrase would trigger, how sure the match is and what goes in each blank, without running it."},
		{Icon: "layers", Title: "Skill packs", Text: "Install ready-made packs, or export your skills as a file and share them."},
	},
	FAQ: []platform.QA{
		{Q: "Does it need a language model?", A: "No. Skills are matched by their example phrases on your server. A connected model is only asked when no skill fits."},
		{Q: "Where does speech recognition happen?", A: "In your browser. Some browsers, such as Chrome, send the sound to their maker's servers for this. The Corvid server only receives text."},
		{Q: "Which skills are included?", A: "Clock, calculator, timers, reminders, lists, weather, encyclopedia lookups and small talk. Packs add more."},
		{Q: "Does it use outside services?", A: "Weather comes from Open-Meteo and lookups from Wikipedia. Only the place or topic is sent. Check their terms before commercial use, or pause these skills."},
		{Q: "Is Corvid the same as Leon?", A: "No. It is an independent project with its own code and has no connection to the Leon project."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Nest", Blurb: "For one home.", Limits: map[string]int64{"requests": 1000, "seats": 3, "skills": 25}, Perks: []string{"1,000 requests a month", "25 skills", "3 seats"}},
		{Key: "plus", Name: "Flock", Blurb: "For families and small teams.", Price: 1200, Limits: map[string]int64{"requests": 30000, "seats": 15, "skills": 200}, Perks: []string{"30,000 requests a month", "200 skills", "15 seats"}},
		{Key: "pro", Name: "Colony", Blurb: "For many devices and rooms.", Price: 5900, Limits: map[string]int64{"requests": -1, "seats": -1, "skills": -1}, Perks: []string{"Unlimited requests", "Unlimited skills", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/skills", Label: "Skills", Icon: "brain", Min: "viewer"}, {Href: "/app/bench", Label: "Test bench", Icon: "check", Min: "viewer"}, {Href: "/app/missed", Label: "Missed phrases", Icon: "help", Min: "editor"}, {Href: "/app/packs", Label: "Skill packs", Icon: "layers", Min: "manager"},
		{Href: "/app/items", Label: "Lists", Icon: "list", Min: "viewer"}, {Href: "/app/alarms", Label: "Timers", Icon: "clock", Min: "viewer"}, {Href: "/app/requests", Label: "History", Icon: "chart", Min: "viewer"},
	},
	Metrics: map[string]string{"requests": "requests"},
	Post: platform.Post{Title: "Teach it the way people really talk", Summary: "Good voice commands come from missed ones.",
		Body: "Nobody says “activate illumination”. People say “light, please”, “it is dark in here” or just “lamp”.\n\nBegin with three phrases for each skill and use it for a week. Then read the list of sentences that were not understood. It is the best teacher you have, because it contains the words your family or your team really use.\n\nAdd those sentences and test the old ones again. Corvid keeps missed sentences for this reason, and its test bench shows which skill a phrase would start, without running it."},
	About:     []string{"Crows learn by watching. Corvid learns from examples: a phrase you write, or one it missed yesterday.", "Everything it can do is a skill you can open, change, pause or delete."},
	DocsIntro: "Send phrases from any device, read the answer and manage skills, lists and timers.",
}
