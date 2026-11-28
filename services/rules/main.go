package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	_ "github.com/lib/pq"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Rule struct {
	ID         int64     `json:"id"`
	Summary    string    `json:"summary"`
	Context    string    `json:"context"`
	Category   string    `json:"category"`
	Location   string    `json:"location"`
	Course     string    `json:"course"`
	Role       string    `json:"author_role"`
	Cohort     string    `json:"cohort"`
	Sample     bool      `json:"is_sample"`
	Created    time.Time `json:"created_at"`
	Helpful    int       `json:"helpful"`
	True       int       `json:"true"`
	Outdated   int       `json:"outdated"`
	ReplyCount int       `json:"reply_count"`
	Replies    []Reply   `json:"replies"`
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	respond(w, status, map[string]string{"error": msg})
}
func valid(r Rule) bool {
	return len(r.Summary) >= 5 && len(r.Summary) <= 160 && len(r.Context) >= 10 && len(r.Context) <= 2000 && len(r.Location) <= 120 && len(r.Course) <= 120 && len(r.Cohort) <= 40 && contains([]string{"Academics", "Campus", "Career", "Life"}, r.Category) && contains([]string{"New Student", "Upperclassman", "Alumni", "Staff"}, r.Role)
}
func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
func handler(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	registerAuth(mux, db)
	registerReplies(mux, db)
	registerConcerns(mux, db)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if db.PingContext(ctx) != nil {
			fail(w, 503, "Database unavailable")
			return
		}
		respond(w, 200, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("POST /api/rules", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireUser(db, w, r)
		if !ok {
			return
		}
		var v Rule
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		d.DisallowUnknownFields()
		// Decode only writable fields, so clients cannot set counts or sample status.
		var input struct {
			Summary  string `json:"summary"`
			Context  string `json:"context"`
			Category string `json:"category"`
			Location string `json:"location"`
			Course   string `json:"course"`
			Role     string `json:"author_role"`
			Cohort   string `json:"cohort"`
		}
		if d.Decode(&input) != nil {
			fail(w, 400, "Invalid rule JSON")
			return
		}
		v = Rule{Summary: strings.TrimSpace(input.Summary), Context: strings.TrimSpace(input.Context), Category: input.Category, Location: strings.TrimSpace(input.Location), Course: strings.TrimSpace(input.Course), Role: input.Role, Cohort: strings.TrimSpace(input.Cohort)}
		if !valid(v) {
			fail(w, 400, "Check required fields and length limits")
			return
		}
		err := db.QueryRowContext(r.Context(), `INSERT INTO rules(summary,context,category,location,course,author_role,cohort,owner_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id,created_at`, v.Summary, v.Context, v.Category, v.Location, v.Course, v.Role, v.Cohort, user.ID).Scan(&v.ID, &v.Created)
		if err != nil {
			log.Print(err)
			fail(w, 500, "Could not save rule")
			return
		}
		respond(w, 201, v)
	})
	selectSQL := `SELECT r.id,r.summary,r.context,r.category,r.location,r.course,r.author_role,r.cohort,r.is_sample,r.created_at,COALESCE(s.helpful,0),COALESCE(s.still_true,0),COALESCE(s.outdated,0) FROM rules r LEFT JOIN (SELECT rule_id,count(*) FILTER(WHERE kind='helpful') helpful,count(*) FILTER(WHERE kind='true') still_true,count(*) FILTER(WHERE kind='outdated') outdated FROM signals GROUP BY rule_id) s ON s.rule_id=r.id `
	scan := func(s interface{ Scan(...any) error }) (Rule, error) {
		var v Rule
		err := s.Scan(&v.ID, &v.Summary, &v.Context, &v.Category, &v.Location, &v.Course, &v.Role, &v.Cohort, &v.Sample, &v.Created, &v.Helpful, &v.True, &v.Outdated)
		return v, err
	}
	mux.HandleFunc("GET /api/rules", func(w http.ResponseWriter, r *http.Request) {
		sort := r.URL.Query().Get("sort")
		order := "COALESCE(s.helpful,0) DESC,r.created_at DESC,r.id DESC"
		if sort == "new" {
			order = "r.created_at DESC,r.id DESC"
		} else if sort == "fresh" {
			order = "(COALESCE(s.still_true,0)-COALESCE(s.outdated,0)) DESC,r.created_at DESC,r.id DESC"
		} else if sort != "" && sort != "helpful" {
			fail(w, 400, "Unknown sort")
			return
		}
		q := r.URL.Query().Get("q")
		cat := r.URL.Query().Get("category")
		var owner int64
		mine := r.URL.Query().Get("mine") == "true"
		if mine {
			user, ok := requireUser(db, w, r)
			if !ok {
				return
			}
			owner = user.ID
		}
		rows, err := db.QueryContext(r.Context(), selectSQL+`WHERE ($1='' OR strpos(lower(r.summary||' '||r.context||' '||r.location||' '||r.course),lower($1))>0) AND ($2='' OR r.category=$2) AND (NOT $3 OR r.owner_id=$4) ORDER BY `+order+` LIMIT 200`, q, cat, mine, owner)
		if err != nil {
			log.Print(err)
			fail(w, 500, "Could not load rules")
			return
		}
		defer rows.Close()
		out := []Rule{}
		for rows.Next() {
			v, err := scan(rows)
			if err != nil {
				fail(w, 500, "Could not read rules")
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			fail(w, 500, "Could not read rules")
			return
		}
		rows.Close()
		if err := addReplyPreviews(db, r, out); err != nil {
			log.Print(err)
			fail(w, 500, "Could not load reply previews")
			return
		}
		respond(w, 200, out)
	})
	mux.HandleFunc("GET /api/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			fail(w, 400, "Invalid rule ID")
			return
		}
		v, err := scan(db.QueryRowContext(r.Context(), selectSQL+" WHERE r.id=$1", id))
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "Rule not found")
			return
		}
		if err != nil {
			fail(w, 500, "Could not load rule")
			return
		}
		withReplies := []Rule{v}
		if err := addReplyPreviews(db, r, withReplies); err != nil {
			fail(w, 500, "Could not load reply previews")
			return
		}
		respond(w, 200, withReplies[0])
	})
	mux.HandleFunc("PUT /api/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireUser(db, w, r)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			fail(w, 400, "Invalid rule ID")
			return
		}
		var input struct {
			Summary  string `json:"summary"`
			Context  string `json:"context"`
			Category string `json:"category"`
			Location string `json:"location"`
			Course   string `json:"course"`
			Role     string `json:"author_role"`
			Cohort   string `json:"cohort"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		v := Rule{Summary: strings.TrimSpace(input.Summary), Context: strings.TrimSpace(input.Context), Category: input.Category, Location: strings.TrimSpace(input.Location), Course: strings.TrimSpace(input.Course), Role: input.Role, Cohort: strings.TrimSpace(input.Cohort)}
		if !valid(v) {
			fail(w, 400, "Check required fields and length limits")
			return
		}
		err = db.QueryRowContext(r.Context(), `UPDATE rules SET summary=$1,context=$2,category=$3,location=$4,course=$5,author_role=$6,cohort=$7 WHERE id=$8 AND owner_id=$9 RETURNING id,created_at`, v.Summary, v.Context, v.Category, v.Location, v.Course, v.Role, v.Cohort, id, user.ID).Scan(&v.ID, &v.Created)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "Your rule was not found")
			return
		}
		if err != nil {
			fail(w, 500, "Could not update rule")
			return
		}
		respond(w, 200, v)
	})
	mux.HandleFunc("DELETE /api/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireUser(db, w, r)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			fail(w, 400, "Invalid rule ID")
			return
		}
		result, err := db.ExecContext(r.Context(), `DELETE FROM rules WHERE id=$1 AND owner_id=$2`, id, user.ID)
		if err != nil {
			fail(w, 500, "Could not delete rule")
			return
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			fail(w, 404, "Your rule was not found")
			return
		}
		respond(w, 200, map[string]bool{"ok": true})
	})
	return sameSiteWrites(mux)
}
func main() {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	// Transactional, idempotent migration upgrades existing volumes without deleting data.
	tx, err := db.Begin()
	if err != nil {
		log.Fatal(err)
	}
	if _, err = tx.Exec(`SELECT pg_advisory_xact_lock(734026)`); err != nil {
		log.Fatal(err)
	}
	if _, err = tx.Exec(accountsSchema); err != nil {
		tx.Rollback()
		log.Fatal(err)
	}
	if _, err = tx.Exec(repliesSchema); err != nil {
		tx.Rollback()
		log.Fatal(err)
	}
	if _, err = tx.Exec(concernsSchema); err != nil {
		tx.Rollback()
		log.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Addr: ":8080", Handler: handler(db), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
