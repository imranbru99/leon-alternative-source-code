<p align="center"><img src="web/static/icon.svg" width="72" alt="Corvid logo"></p>
<h1 align="center">Corvid: Leon AI alternative in Go</h1>
<p align="center">A self-hosted voice and text assistant built from skills you teach with example phrases.<br>Full source code: public site, user panel, team roles, billing, support desk and admin.</p>

![Talking to Corvid](docs/screenshots/talk.jpg)

## What it does

Speak or type a request. Corvid finds the matching skill, fills in the blanks and answers. Anything it can do is a skill you can open, change or pause.

- **Voice in the browser**: microphone button, wake word, answers read aloud, seven speech languages
- **Skills from examples**: write `add {item} to the {list} list` and it works as soon as you save
- **Built-in actions**: clock, calculator, timers, reminders, lists, weather, Wikipedia lookups, fixed or random answers
- **Web requests**: call your own service, read one value from the JSON answer and say it in a sentence
- **Missed phrases**: what it did not understand is collected, and one click teaches it to a skill
- **Test bench**: see the matching skill, the confidence and the blanks without running anything
- **Typing errors** in fixed phrases are tolerated
- **Skill packs**: ready-made sets, plus import and export as JSON without secrets
- **Any device**: one API call from a phone shortcut, a Raspberry Pi or a home automation system

The built-in skills listen for English phrases. You can write phrases in other languages. Speech recognition runs in the browser and needs Chrome, Edge or Safari; some browsers send the sound to their maker's servers. Corvid itself only receives text.

## Screenshots

| Test bench | Missed phrases |
| --- | --- |
| ![Test bench](docs/screenshots/bench.jpg) | ![Teaching missed phrases](docs/screenshots/missed.jpg) |

| Skills | One skill |
| --- | --- |
| ![Skill list](docs/screenshots/skills.jpg) | ![Skill details](docs/screenshots/skill.jpg) |

| Skill packs | History |
| --- | --- |
| ![Skill packs](docs/screenshots/packs.jpg) | ![Request history](docs/screenshots/history.jpg) |

| Public site | Mobile |
| --- | --- |
| ![Home page](docs/screenshots/home.jpg) | <img src="docs/screenshots/mobile.jpg" width="260" alt="Talk page on a phone"> |

## API example

Say something from any device:

```bash
curl -X POST http://127.0.0.1:8080/api/v1/say \
  -H "Authorization: Bearer $API_KEY" \
  -d '{"text": "add lemons to the shopping list", "device": "kitchen"}'
```

Add a skill that reads a sensor:

```bash
curl -X POST http://127.0.0.1:8080/api/v1/skills \
  -H "Authorization: Bearer $API_KEY" \
  -d '{"name": "Room temperature", "action": "web_request",
       "examples": "how warm is the {room}",
       "url": "https://sensors.example.com/{room}", "path": "current.temperature",
       "reply": "It is {result} degrees in the {room}."}'
```

Services on your own network need `ALLOW_PRIVATE_NETWORK=true`. Weather data comes from [Open-Meteo](https://open-meteo.com) and lookups from Wikipedia. Check their terms before commercial use.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Team, API keys, model connection, activity log, all modules |
| Editor | Create and change records, start work |
| Viewer | Read and export |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/leon-alternative-source-code.git
cd leon-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Skills work without a model. When no skill fits, Corvid can ask any endpoint that follows the OpenAI chat completions format (OpenAI, OpenRouter, Groq, vLLM, Ollama and others). The model may choose one of your skills or answer in a sentence. It needs tool calling support to choose skills.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Corvid is an independent project with its own code and design. It is not affiliated with, endorsed by or derived from Leon or its authors. That name is used only to describe the kind of software this is an alternative to.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
