# Neumont Unwritten Rules

A campus survival board for the hackathon theme **First week, again**.

Deadline: November 28, 2026, 4:30 PM Mountain Time.

## MVP

- Browse, search, filter, and sort campus tips.
- Submit a rule with context, category, optional location/course, role, and cohort.
- React with Saved My Life, Still True, or Outdated.
- Display separate role and cohort tags, for example Upperclassman and Cohort 40. These are self-reported.
- Start the complete app with `docker compose up --build`.

## Proposed layout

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

Nginx serves static files and routes `/api/rules` to Rules and `/api/signals` and `/api/prompts` to Signals. Only the gateway publishes a host port. PostgreSQL uses a named volume and pg_isready healthcheck; both services expose readiness checks and wait for the database. SQL initialization scripts run on the first creation of the database volume.

## Proposed API

| Method | Path | Behavior |
| --- | --- | --- |
| GET | /api/rules?q=&category=&sort=helpful | Browse; sort by helpful, fresh, or new |
| POST | /api/rules | Create a rule with role and cohort |
| GET | /api/rules/{id} | Rule and reaction totals |
| POST | /api/signals/{ruleID} | Set helpful reaction or true/outdated freshness assessment |
| GET | /api/prompts | Rotating submission prompt |
| GET | /healthz | Service readiness, including database connectivity |

## Proposed data model

- `rules`: ID, summary, context, category, optional location/course, author role, cohort, created timestamp.
- `signals`: rule ID, anonymous visitor ID, signal kind, updated timestamp. Unique rule/visitor/kind prevents duplicate helpful votes; true and outdated share a single freshness slot so a visitor can change their assessment.
- `prompts`: ID and prompt text.
- Seed 20–25 clearly labeled sample tips relevant to Neumont; confirm specific campus claims before presenting them as established facts.

For the MVP, an opaque random visitor cookie identifies a browser without an account. Server-side uniqueness handles retries and duplicate clicks. Clearing cookies or switching browsers allows another vote; this does not establish one human per vote. School email verification would be needed for stronger identity enforcement.

## Build order

1. Container infrastructure, database schema, seed data, readiness checks.
2. Working feed API and frontend.
3. Submission form with role/cohort tags and prompts.
4. Persistent reactions and freshness indicators.
5. Clean-start Compose verification and mobile demo polish.

Implementation is pending; the Compose launch command is the target interface.
