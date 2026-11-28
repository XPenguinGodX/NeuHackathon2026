package main

import (
	"database/sql"
	_ "embed"
	"errors"
	"github.com/lib/pq"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed concerns.sql
var concernsSchema string

type Concern struct {
	ID           int64     `json:"id"`
	Body         string    `json:"body"`
	Created      time.Time `json:"created_at"`
	BeenThere    int       `json:"been_there"`
	Acknowledged bool      `json:"acknowledged"`
	ReplyCount   int       `json:"reply_count"`
}
type ConcernReply struct {
	ID          int64     `json:"id"`
	Body        string    `json:"body"`
	Created     time.Time `json:"created_at"`
	RuleID      *int64    `json:"linked_rule_id"`
	RuleSummary *string   `json:"rule_summary"`
	HadLink     bool      `json:"had_link"`
}

func cursor(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.URL.Query().Get("before")
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 {
		fail(w, 400, "Invalid page cursor")
		return 0, false
	}
	return n, true
}

const concernSelect = `SELECT c.id,c.body,c.created_at,(SELECT count(*) FROM concern_signals s WHERE s.concern_id=c.id),EXISTS(SELECT 1 FROM concern_signals s WHERE s.concern_id=c.id AND s.visitor_id=$1),(SELECT count(*) FROM concern_replies x WHERE x.concern_id=c.id) FROM concerns c `

func scanConcern(row interface{ Scan(...any) error }) (Concern, error) {
	var c Concern
	err := row.Scan(&c.ID, &c.Body, &c.Created, &c.BeenThere, &c.Acknowledged, &c.ReplyCount)
	return c, err
}
func concernVisitor(r *http.Request) string {
	if c, err := r.Cookie("campus_visitor"); err == nil {
		return c.Value
	}
	return ""
}
func registerConcerns(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("POST /api/concerns", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireUser(db, w, r)
		if !ok {
			return
		}
		var input struct {
			Body string `json:"body"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		input.Body = strings.TrimSpace(input.Body)
		if !validReply(input.Body) || utf8.RuneCountInString(input.Body) < 5 {
			fail(w, 400, "Share a concern in 5–240 characters, without line breaks")
			return
		}
		var c Concern
		err := db.QueryRowContext(r.Context(), `INSERT INTO concerns(owner_id,body) VALUES($1,$2) RETURNING id,body,created_at`, user.ID, input.Body).Scan(&c.ID, &c.Body, &c.Created)
		if err != nil {
			fail(w, 500, "Could not share concern")
			return
		}
		respond(w, 201, c)
	})
	mux.HandleFunc("GET /api/concerns", func(w http.ResponseWriter, r *http.Request) {
		before, ok := cursor(w, r)
		if !ok {
			return
		}
		rows, err := db.QueryContext(r.Context(), concernSelect+`WHERE ($2::bigint=0 OR c.id<$2) ORDER BY c.id DESC LIMIT 21`, concernVisitor(r), before)
		if err != nil {
			fail(w, 500, "Could not load concerns")
			return
		}
		defer rows.Close()
		out := []Concern{}
		for rows.Next() {
			c, err := scanConcern(rows)
			if err != nil {
				fail(w, 500, "Could not read concerns")
				return
			}
			out = append(out, c)
		}
		if rows.Err() != nil {
			fail(w, 500, "Could not read concerns")
			return
		}
		var next int64
		if len(out) > 20 {
			out = out[:20]
			next = out[19].ID
		}
		respond(w, 200, map[string]any{"concerns": out, "next_before": next})
	})
	mux.HandleFunc("GET /api/concerns/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		c, err := scanConcern(db.QueryRowContext(r.Context(), concernSelect+`WHERE c.id=$2`, concernVisitor(r), id))
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "Concern not found")
			return
		}
		if err != nil {
			fail(w, 500, "Could not load concern")
			return
		}
		respond(w, 200, c)
	})
	mux.HandleFunc("POST /api/concerns/{id}/replies", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireUser(db, w, r)
		if !ok {
			return
		}
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var input struct {
			Body   string `json:"body"`
			RuleID *int64 `json:"linked_rule_id"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		input.Body = strings.TrimSpace(input.Body)
		if !validReply(input.Body) {
			fail(w, 400, "Write a reply in 1–240 characters, without line breaks")
			return
		}
		if input.RuleID != nil {
			var exists bool
			if *input.RuleID < 1 {
				fail(w, 400, "Choose an existing rule")
				return
			}
			if err := db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM rules WHERE id=$1)`, *input.RuleID).Scan(&exists); err != nil {
				fail(w, 500, "Could not check linked rule")
				return
			}
			if !exists {
				fail(w, 400, "That rule is no longer available")
				return
			}
		}
		var v ConcernReply
		v.RuleID = input.RuleID
		v.HadLink = input.RuleID != nil
		err := db.QueryRowContext(r.Context(), `INSERT INTO concern_replies(concern_id,owner_id,body,linked_rule_id,had_link) SELECT id,$2,$3,$4,$5 FROM concerns WHERE id=$1 RETURNING id,body,created_at`, id, user.ID, input.Body, input.RuleID, v.HadLink).Scan(&v.ID, &v.Body, &v.Created)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "Concern not found")
			return
		}
		if err != nil {
			var pg *pq.Error
			if errors.As(err, &pg) && pg.Code == "23503" {
				fail(w, 400, "That rule is no longer available")
				return
			}
			fail(w, 500, "Could not post reply")
			return
		}
		respond(w, 201, v)
	})
	mux.HandleFunc("GET /api/concerns/{id}/replies", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		before, ok := cursor(w, r)
		if !ok {
			return
		}
		var exists bool
		if err := db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM concerns WHERE id=$1)`, id).Scan(&exists); err != nil {
			fail(w, 500, "Could not load concern")
			return
		}
		if !exists {
			fail(w, 404, "Concern not found")
			return
		}
		rows, err := db.QueryContext(r.Context(), `SELECT x.id,x.body,x.created_at,x.linked_rule_id,r.summary,x.had_link FROM concern_replies x LEFT JOIN rules r ON r.id=x.linked_rule_id WHERE x.concern_id=$1 AND ($2::bigint=0 OR x.id<$2) ORDER BY x.id DESC LIMIT 21`, id, before)
		if err != nil {
			fail(w, 500, "Could not load replies")
			return
		}
		defer rows.Close()
		out := []ConcernReply{}
		for rows.Next() {
			var v ConcernReply
			if err := rows.Scan(&v.ID, &v.Body, &v.Created, &v.RuleID, &v.RuleSummary, &v.HadLink); err != nil {
				fail(w, 500, "Could not read replies")
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			fail(w, 500, "Could not read replies")
			return
		}
		var next int64
		if len(out) > 20 {
			out = out[:20]
			next = out[19].ID
		}
		respond(w, 200, map[string]any{"replies": out, "next_before": next})
	})
}
