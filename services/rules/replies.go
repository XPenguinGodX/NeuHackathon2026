package main

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed replies.sql
var repliesSchema string

type Reply struct {
	ID                   int64     `json:"id"`
	Body                 string    `json:"body"`
	Created              time.Time `json:"created_at"`
	Upvotes              int       `json:"upvotes"`
	Outdated             int       `json:"outdated"`
	DifferentPerspective bool      `json:"different_perspective"`
}

func validReply(body string) bool {
	return utf8.ValidString(body) && utf8.RuneCountInString(body) > 0 && utf8.RuneCountInString(body) <= 240 && !strings.ContainsAny(body, "\r\n")
}
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "Invalid rule ID")
		return 0, false
	}
	return id, true
}

const replySelect = `SELECT c.id,c.body,c.created_at,c.different_perspective,
 (SELECT count(*) FROM reply_signals s WHERE s.reply_id=c.id AND s.kind='upvote'),
 (SELECT count(*) FROM reply_signals s WHERE s.reply_id=c.id AND s.kind='outdated') FROM replies c `

// One batched query supplies previews for the entire feed, rather than one call per rule.
func addReplyPreviews(db *sql.DB, r *http.Request, rules []Rule) error {
	for i := range rules {
		rules[i].Replies = []Reply{}
	}
	if len(rules) == 0 {
		return nil
	}
	ids := make([]int64, len(rules))
	indices := map[int64]int{}
	for i, v := range rules {
		ids[i] = v.ID
		indices[v.ID] = i
	}
	data, _ := json.Marshal(ids)
	rows, err := db.QueryContext(r.Context(), `WITH ranked AS (
 SELECT c.*,row_number() OVER(PARTITION BY rule_id ORDER BY id DESC) rn,count(*) OVER(PARTITION BY rule_id) total
 FROM replies c WHERE rule_id IN (SELECT value::bigint FROM jsonb_array_elements_text($1::jsonb))
 ) SELECT c.rule_id,c.total,c.id,c.body,c.created_at,c.different_perspective,
 (SELECT count(*) FROM reply_signals s WHERE s.reply_id=c.id AND s.kind='upvote'),
 (SELECT count(*) FROM reply_signals s WHERE s.reply_id=c.id AND s.kind='outdated')
 FROM ranked c WHERE rn<=2 ORDER BY c.rule_id,c.id DESC`, string(data))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ruleID int64
		var total int
		var v Reply
		if err := rows.Scan(&ruleID, &total, &v.ID, &v.Body, &v.Created, &v.DifferentPerspective, &v.Upvotes, &v.Outdated); err != nil {
			return err
		}
		i := indices[ruleID]
		rules[i].ReplyCount = total
		rules[i].Replies = append(rules[i].Replies, v)
	}
	return rows.Err()
}
func registerReplies(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("POST /api/rules/{id}/replies", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireUser(db, w, r)
		if !ok {
			return
		}
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var input struct {
			Body                 string `json:"body"`
			DifferentPerspective bool   `json:"different_perspective"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		input.Body = strings.TrimSpace(input.Body)
		if !validReply(input.Body) {
			fail(w, 400, "Write one short reply, 1–240 characters, without line breaks")
			return
		}
		var v Reply
		err := db.QueryRowContext(r.Context(), `INSERT INTO replies(rule_id,owner_id,body,different_perspective) SELECT id,$2,$3,$4 FROM rules WHERE id=$1 RETURNING id,body,created_at,different_perspective`, id, user.ID, input.Body, input.DifferentPerspective).Scan(&v.ID, &v.Body, &v.Created, &v.DifferentPerspective)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "Rule not found")
			return
		}
		if err != nil {
			fail(w, 500, "Could not save reply")
			return
		}
		respond(w, 201, v)
	})
	mux.HandleFunc("GET /api/rules/{id}/replies", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var before int64
		var err error
		if raw := r.URL.Query().Get("before"); raw != "" {
			before, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || before < 1 {
				fail(w, 400, "Invalid reply cursor")
				return
			}
		}
		var exists bool
		if err = db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM rules WHERE id=$1)`, id).Scan(&exists); err != nil {
			fail(w, 500, "Could not load rule")
			return
		}
		if !exists {
			fail(w, 404, "Rule not found")
			return
		}
		rows, err := db.QueryContext(r.Context(), replySelect+`WHERE c.rule_id=$1 AND ($2::bigint=0 OR c.id<$2) ORDER BY c.id DESC LIMIT 21`, id, before)
		if err != nil {
			fail(w, 500, "Could not load replies")
			return
		}
		defer rows.Close()
		out := []Reply{}
		for rows.Next() {
			var v Reply
			if err := rows.Scan(&v.ID, &v.Body, &v.Created, &v.DifferentPerspective, &v.Upvotes, &v.Outdated); err != nil {
				fail(w, 500, "Could not read replies")
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			fail(w, 500, "Could not read replies")
			return
		}
		var cursor int64
		if len(out) > 20 {
			out = out[:20]
			cursor = out[len(out)-1].ID
		}
		respond(w, 200, map[string]any{"replies": out, "next_before": cursor})
	})
}
