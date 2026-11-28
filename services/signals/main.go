package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	_ "github.com/lib/pq"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}
func visitor(w http.ResponseWriter, r *http.Request) (string, error) {
	if c, err := r.Cookie("campus_visitor"); err == nil {
		if b, e := hex.DecodeString(c.Value); e == nil && len(b) == 32 {
			return c.Value, nil
		}
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: "campus_visitor", Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, MaxAge: 31536000})
	return id, nil
}
func handler(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/signals/concerns/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			failure(w, 400, "Invalid concern ID")
			return
		}
		var input struct {
			Kind string `json:"kind"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil || d.Decode(&struct{}{}) != io.EOF || input.Kind != "been_there" {
			failure(w, 400, "Choose Been there")
			return
		}
		who, err := visitor(w, r)
		if err != nil {
			failure(w, 500, "Could not initialize visitor")
			return
		}
		var exists bool
		if err = db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM concerns WHERE id=$1)`, id).Scan(&exists); err != nil {
			failure(w, 500, "Could not load concern")
			return
		}
		if !exists {
			failure(w, 404, "Concern not found")
			return
		}
		if _, err = db.ExecContext(r.Context(), `INSERT INTO concern_signals(concern_id,visitor_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, who); err != nil {
			failure(w, 500, "Could not save acknowledgment")
			return
		}
		var count int
		if err = db.QueryRowContext(r.Context(), `SELECT count(*) FROM concern_signals WHERE concern_id=$1`, id).Scan(&count); err != nil {
			failure(w, 500, "Could not read acknowledgments")
			return
		}
		reply(w, 200, map[string]any{"been_there": count, "acknowledged": true})
	})
	mux.HandleFunc("POST /api/signals/replies/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			failure(w, 400, "Invalid reply ID")
			return
		}
		var input struct {
			Kind string `json:"kind"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil || d.Decode(&struct{}{}) != io.EOF {
			failure(w, 400, "Invalid signal JSON")
			return
		}
		if input.Kind != "upvote" && input.Kind != "outdated" {
			failure(w, 400, "Choose Upvote or Outdated")
			return
		}
		who, err := visitor(w, r)
		if err != nil {
			failure(w, 500, "Could not initialize visitor")
			return
		}
		result, err := db.ExecContext(r.Context(), `INSERT INTO reply_signals(reply_id,visitor_id,kind) SELECT id,$2,$3 FROM replies WHERE id=$1 ON CONFLICT(reply_id,visitor_id) DO UPDATE SET kind=excluded.kind,updated_at=now()`, id, who, input.Kind)
		if err != nil {
			log.Print(err)
			failure(w, 500, "Could not save reply reaction")
			return
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			failure(w, 404, "Reply not found")
			return
		}
		var upvotes, outdated int
		if err = db.QueryRowContext(r.Context(), `SELECT count(*) FILTER(WHERE kind='upvote'),count(*) FILTER(WHERE kind='outdated') FROM reply_signals WHERE reply_id=$1`, id).Scan(&upvotes, &outdated); err != nil {
			failure(w, 500, "Could not read reply votes")
			return
		}
		reply(w, 200, map[string]any{"kind": input.Kind, "upvotes": upvotes, "outdated": outdated})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if db.PingContext(ctx) != nil {
			failure(w, 503, "Database unavailable")
			return
		}
		reply(w, 200, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("GET /api/prompts", func(w http.ResponseWriter, r *http.Request) {
		if _, err := visitor(w, r); err != nil {
			failure(w, 500, "Could not initialize visitor")
			return
		}
		var text string
		if err := db.QueryRowContext(r.Context(), "SELECT text FROM prompts ORDER BY random() LIMIT 1").Scan(&text); err != nil {
			failure(w, 500, "Could not load prompt")
			return
		}
		reply(w, 200, map[string]string{"text": text})
	})
	mux.HandleFunc("POST /api/signals/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			failure(w, 403, "Use the campus board to react")
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			failure(w, 400, "Invalid rule ID")
			return
		}
		var input struct {
			Kind string `json:"kind"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			failure(w, 400, "Invalid signal JSON")
			return
		}
		slot := "freshness"
		switch input.Kind {
		case "helpful":
			slot = "helpful"
		case "true", "outdated":
		default:
			failure(w, 400, "Unknown signal")
			return
		}
		who, err := visitor(w, r)
		if err != nil {
			failure(w, 500, "Could not initialize visitor")
			return
		}
		result, err := db.ExecContext(r.Context(), `INSERT INTO signals(rule_id,visitor_id,slot,kind) SELECT id,$2,$3,$4 FROM rules WHERE id=$1 ON CONFLICT(rule_id,visitor_id,slot) DO UPDATE SET kind=excluded.kind,updated_at=now()`, id, who, slot, input.Kind)
		if err != nil {
			log.Print(err)
			failure(w, 500, "Could not save reaction")
			return
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			failure(w, 404, "Rule not found")
			return
		}
		reply(w, 200, map[string]string{"kind": input.Kind})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == "POST" {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				failure(w, 403, "Use the campus board to react")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host || (u.Scheme != "http" && u.Scheme != "https") {
					failure(w, 403, "Use the campus board to react")
					return
				}
			}
			kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || kind != "application/json" {
				failure(w, 415, "Send application/json")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func main() {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	log.Fatal((&http.Server{Addr: ":8080", Handler: handler(db), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}
