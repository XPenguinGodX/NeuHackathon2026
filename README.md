# Neumont Unwritten Rules

A campus survival board for the hackathon theme **First week, again**.

Deadline: November 28, 2026, 4:30 PM Mountain Time.

## MVP

- Browse, search, filter, and sort campus tips.
- Anyone can browse and vote without an account.
- Create a private account to submit a rule with context, category, optional location/course, role, and cohort.
- Open **My Rules** to edit or delete only the rules owned by your account.
- React with Saved My Life, Still True, or Outdated.
- Add short, publicly anonymous replies while signed in (up to 240 Unicode characters).
- Optionally mark a reply **Different perspective**; its badge appears in feed previews and full conversations.
- Open **Is it just me?** for anonymous campus concerns, public Been there acknowledgments, and short replies with optional links to helpful rules.
- Anyone can Upvote or mark a reply Outdated; each browser has one changeable choice per reply.
- See the latest two replies in the feed, or open a rule to read the full conversation.
- Display separate role and cohort tags, for example Upperclassman and Cohort 40. These are self-reported.
- Start the complete app with `docker compose up --build`.

## Layout

```text
docker-compose.yml
nginx/nginx.conf
web/index.html
web/styles.css
web/app.js
services/rules/           # Go module, Dockerfile, net/http handlers
services/signals/         # Go module, Dockerfile, net/http handlers
db/init/001_schema.sql
db/init/002_seed.sql
```

Nginx serves static files and routes `/api/rules` and `/api/auth/` to Rules and `/api/signals` and `/api/prompts` to Signals. `/my-rules` loads the account-specific view; `/rules/{id}` loads a shareable rule/conversation page, including on direct navigation or reload. Only the gateway publishes a host port. PostgreSQL uses a named volume and pg_isready healthcheck; both services expose readiness checks and wait for the database. SQL initialization scripts run on the first creation of the database volume. The Rules service applies its embedded, idempotent `accounts.sql` and `replies.sql` migrations under a transactional advisory lock on every startup, upgrading existing volumes without deleting existing data. Signals waits for Rules readiness so reply tables exist before accepting votes; the gateway waits for both services.

## API

| Method | Path | Behavior |
| --- | --- | --- |
| GET | /api/rules?q=&category=&sort=helpful | Browse; sort by helpful, fresh, or new |
| POST | /api/rules | Create a rule owned by the signed-in account |
| PUT | /api/rules/{id} | Update a rule; authenticated owner only |
| DELETE | /api/rules/{id} | Delete a rule, replies, and all their signals; authenticated owner only |
| GET | /api/rules?mine=true | List only the signed-in account's rules |
| GET | /api/rules/{id} | Rule and reaction totals |
| POST | /api/signals/{ruleID} | Set helpful reaction or true/outdated freshness assessment |
| POST | /api/rules/{id}/replies | Signed-in users submit JSON `body`, 1–240 Unicode characters, no line breaks |
| GET | /api/rules/{id}/replies?before= | Public replies, newest first, 20 per page; follow `next_before` until zero |
| POST | /api/signals/replies/{replyID} | Public JSON `kind`: `upvote` or `outdated`; one changeable choice per visitor |
| GET | /api/prompts | Rotating submission prompt |
| GET | /healthz | Service readiness, including database connectivity |
| GET / POST | /api/concerns | Public concern feed (20/page) / signed-in creation, JSON `body` (5–240 characters) |
| GET | /api/concerns/{id} | Public concern with Been there count, current browser acknowledgment, and reply count |
| GET / POST | /api/concerns/{id}/replies | Public replies (20/page) / signed-in short reply with optional `linked_rule_id` |
| POST | /api/signals/concerns/{id} | Public JSON `kind: "been_there"`; unique acknowledgment per browser |

Account endpoints: `POST /api/auth/signup`, `POST /api/auth/login`,
`POST /api/auth/logout`, and `GET /api/auth/me`. Signup/login accept JSON
`username` and `password`. Usernames are case-insensitive, 3–32 ASCII letters,
digits, or underscores. Passwords are 12–72 bytes and stored as bcrypt hashes.
Sessions use random tokens in HttpOnly, SameSite cookies; only token hashes are
stored in PostgreSQL, with a 30-day expiry. Logout revokes the server-side session.
Write endpoints enforce same-origin requests and JSON bodies. Signup/login have
a per-IP, in-memory limit of 20 attempts per 15 minutes; this resets on restart.

Usernames and ownership IDs are never returned by public rule endpoints. Role and
cohort tags remain public and self-reported. Accounts are local username/password
accounts with no email verification or password recovery in this demo. Existing
anonymous and sample rules retain no owner and cannot be claimed or managed by a
new account. Database administrators can still access the ownership relationship.
Replies are likewise anonymous publicly; their private author ID comes from the
session, never from client input. Reply editing/deletion and nested threads are
outside this iteration. Deleting a parent rule cascades to replies and their votes.
Reply creation accepts an optional boolean `different_perspective`, defaulting to
`false`. This value is returned on replies and previews. Existing replies remain
untagged after the automatic migration. The composer checkbox resets after posting.
Feed and rule responses include `reply_count` and the latest two `replies`, fetched
in a single batched query for the feed. Full conversations use stable ID cursors.

## Is it just me?

Open `/is-it-just-me` from the main navigation. Anyone can browse the separate
concern feed and its shareable `/is-it-just-me/{id}` discussions, or say Been there
once per browser. There is no opposing reaction. Clearing cookies or changing
browsers permits another acknowledgment, just as with public rule votes.

Signed-in users can share a 5–240-character concern or a 1–240-character reply.
Both are single-line text, publicly anonymous, with private ownership stored in
the database. A reply can optionally link an existing campus rule: search by text,
select a rule, and post. Readers see a clickable rule preview. If that rule is
deleted, the reply remains and shows that the linked rule is unavailable.
Concern editing/deletion, moderation, and reply voting are outside this iteration;
rule ownership controls remain on My Rules. No concerns are pre-seeded.

Concern feeds and replies are ordered newest first with `before` cursors; follow
`next_before` until zero. The embedded `concerns.sql` migration runs transactionally
alongside accounts/replies on both existing and fresh database volumes. The new
page reuses private account sessions and the public visitor cookie.

## Data model

- `rules`: ID, summary, context, category, optional location/course, author role, cohort, created timestamp.
- `signals`: rule ID, anonymous visitor ID, signal kind, updated timestamp. Unique rule/visitor/kind prevents duplicate helpful votes; true and outdated share a single freshness slot so a visitor can change their assessment.
- `prompts`: ID and prompt text.
- `users` and `sessions`: private credentials and expiring sessions; `rules.owner_id` establishes ownership.
- `replies`: rule, private owner, short body, created time. `reply_signals` stores one Upvote/Outdated choice per reply/visitor, separately from rule votes.
- `concerns`, `concern_replies`, and `concern_signals`: separate anonymous discussions, optional rule references with `ON DELETE SET NULL`, and unique Been there acknowledgments.
- Start with no sample tips; `db/init/002_seed.sql` is intentionally empty so students can supply their own content.

For the MVP, an opaque random visitor cookie identifies a browser without an account. Server-side uniqueness handles retries and duplicate clicks. Clearing cookies or switching browsers allows another vote; this does not establish one human per vote. School email verification would be needed for stronger identity enforcement.

## Build order

1. Container infrastructure, database schema, seed data, readiness checks.
2. Working feed API and frontend.
3. Submission form with role/cohort tags and prompts.
4. Persistent reactions and freshness indicators.
5. Clean-start Compose verification and mobile demo polish.

## Run locally

Requirements: Docker Desktop with the Compose plugin. From this directory:

```sh
docker compose up --build -d --wait
```

Open http://localhost:8080. Only Nginx exposes a host port. The two Go services
and PostgreSQL communicate over the private Compose network. The default database
password is for local demos; set `POSTGRES_PASSWORD` in `.env` before first startup
if you need a different password. Existing volumes retain their original credentials.
For an HTTPS deployment, set `COOKIE_SECURE=true` so account cookies require TLS.
After updating an already-running checkout's Nginx configuration, run
`docker compose restart gateway` to reload its routes.

The database starts without posts. Three submission prompts are initialized only
when its volume is first created. Submissions and reactions persist across restarts.
`docker compose down` stops the app while preserving its data. Do not remove the
database volume unless you intend to erase its contents.

## Verification and demo

The interface uses a campus bulletin-board theme: charcoal Studio Wall texture with coral accents,
paper field notes with category tabs, taped prompt notes, clipped-on helpful-rule
links, and purple margin notes for Different perspective replies. New contributions
settle into place, reaction controls briefly highlight, and a first Been there
acknowledgment lands as a stamp. All effects respect `prefers-reduced-motion`;
counts and status messages also communicate feedback without animation.
Helpful rules and upvoted replies have a coral left rail, warmer paper, and a
high-contrast Community pick ribbon. Rules appear worn when Outdated
votes exceed Still True; replies appear worn when Outdated exceeds Upvote.
The outdated treatment takes precedence over highlighting, with a visible “May be outdated”
label and readable text. Ties retain the helpful treatment if helpful votes exist.

```sh
python scripts/smoke.py --project neuhackathon2026 --restart
python scripts/concerns-smoke.py --project neuhackathon2026 --restart
```

The integration check exercises readiness, search, category filtering,
sorting, valid and invalid submissions, duplicate reactions, changing freshness,
independent visitors, gateway delivery, and persistence across a restart. It creates
temporary accounts and a rule, checks ownership isolation, login/logout, session
revocation, anonymous voting, and the My Rules route, and removes its test data
afterward using the selected Compose database.
Reply checks cover authentication, blank/over-limit/multiline rejection, 240-character
Unicode input, 25 replies across two pages, preview counts, public vote deduplication,
changing vote choice, independent browsers, parent vote isolation, restart persistence,
and cascade deletion.
Pass `--project` if you launched Compose with a different project name, and omit
`--restart` to avoid interrupting the running app.

Optional browser QA on Windows with Edge installed:

```sh
npm install --prefix .qa playwright
node scripts/browser-smoke.cjs
node scripts/concerns-browser.cjs
```

Set `COMPOSE_PROJECT_NAME` when using a different project. This checks guest voting,
signup, posting, My Rules, editing, reload persistence, delete confirmation/cancel,
logout/login, mobile widths, and modal focus/Escape. `.qa` is ignored by Git.
It also checks the reply composer/counter, public reply reactions, 23-reply pagination,
two feed previews, direct rule links, and rendering HTML-like reply text safely.

For a demo: browse and vote while signed out, click Drop knowledge and create an
account, share a rule, then open My Rules to edit it. Reload, cancel a deletion,
then confirm deletion. Sign out and show that browsing/voting still works while
posting and My Rules require sign-in. Role/cohort tags stay public; usernames do not.
Then open a rule by its title, submit a short reply, and browse its conversation.
With more than two replies the feed offers View all; the rule page loads additional
replies 20 at a time. Sign out and show that reply voting works without an account,
and that changing Upvote to Outdated moves the vote rather than adding another.
For the new hook: share an Is it just me? concern, acknowledge Been there from a
signed-out browser, then reply from an account with a helpful rule attached.
Open the rule preview to show the connection back to the survival board.

The UI includes loading, empty, error/retry and submission feedback states. All
user-written content is rendered as text. There are no moderation tools
in this MVP. Role and cohort tags are self-reported, and sample campus suggestions
must be confirmed before being treated as established facts. The feed returns up to
200 matching notes. Automated browser checks cover 390px, 768px and 1280px layouts
and dialog focus/Escape; a final human visual review and demo rehearsal remain.
