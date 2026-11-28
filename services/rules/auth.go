package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

//go:embed accounts.sql
var accountsSchema string

type account struct {
	ID       int64  `json:"-"`
	Username string `json:"username"`
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func currentUser(db *sql.DB, r *http.Request) (account, error) {
	var user account
	c, err := r.Cookie("campus_session")
	if err != nil {
		return user, sql.ErrNoRows
	}
	if b, e := hex.DecodeString(c.Value); e != nil || len(b) != 32 {
		return user, sql.ErrNoRows
	}
	err = db.QueryRowContext(r.Context(), `SELECT u.id,u.username FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()`, tokenHash(c.Value)).Scan(&user.ID, &user.Username)
	return user, err
}
func requireUser(db *sql.DB, w http.ResponseWriter, r *http.Request) (account, bool) {
	user, err := currentUser(db, r)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 401, "Sign in to manage your rules")
		return user, false
	}
	if err != nil {
		fail(w, 503, "Account service unavailable")
		return user, false
	}
	return user, true
}
func secureCookie(r *http.Request) bool { return r.TLS != nil || os.Getenv("COOKIE_SECURE") == "true" }
func sessionCookie(w http.ResponseWriter, r *http.Request, token string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "campus_session", Value: token, Path: "/", HttpOnly: true, Secure: secureCookie(r), SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func startSession(db *sql.DB, w http.ResponseWriter, r *http.Request, user account) error {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	token := hex.EncodeToString(b)
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if c, e := r.Cookie("campus_session"); e == nil {
		if _, err = tx.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, tokenHash(c.Value)); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(r.Context(), `DELETE FROM sessions WHERE expires_at<=now()`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '30 days')`, tokenHash(token), user.ID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	sessionCookie(w, r, token, 30*86400)
	return nil
}
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(&struct{}{}) != io.EOF {
		fail(w, 400, "Invalid JSON body")
		return false
	}
	return true
}
func sameSiteWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				fail(w, 403, "Cross-site requests are not allowed")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host || (u.Scheme != "http" && u.Scheme != "https") {
					fail(w, 403, "Cross-site requests are not allowed")
					return
				}
			}
			if r.Method != "DELETE" {
				kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || kind != "application/json" {
					fail(w, 415, "Send application/json")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
func registerAuth(mux *http.ServeMux, db *sql.DB) {
	var mu sync.Mutex
	type window struct {
		Count int
		Until time.Time
	}
	attempts := map[string]window{}
	allowed := func(key string) bool {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		for k, v := range attempts {
			if now.After(v.Until) {
				delete(attempts, k)
			}
		}
		v := attempts[key]
		if v.Count == 0 {
			v.Until = now.Add(15 * time.Minute)
		}
		v.Count++
		attempts[key] = v
		return v.Count <= 20
	}
	usernamePattern := regexp.MustCompile(`^[a-z0-9_]{3,32}$`)
	// A valid fixed hash makes unknown-user checks do the same password work.
	dummy, _ := bcrypt.GenerateFromPassword([]byte("unused-placeholder-password"), bcrypt.DefaultCost)
	for _, action := range []string{"signup", "login"} {
		mux.HandleFunc("POST /api/auth/"+action, func(w http.ResponseWriter, r *http.Request) {
			if !allowed(r.Header.Get("X-Real-IP")) {
				fail(w, 429, "Too many attempts. Try again in 15 minutes.")
				return
			}
			var input struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
			if !decodeJSON(w, r, &input) {
				return
			}
			input.Username = strings.ToLower(strings.TrimSpace(input.Username))
			if !usernamePattern.MatchString(input.Username) || len(input.Password) < 12 || len(input.Password) > 72 {
				fail(w, 400, "Use a 3–32 character username (letters, digits, underscores) and a 12–72 byte password")
				return
			}
			user := account{Username: input.Username}
			if action == "signup" {
				hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
				if err != nil {
					fail(w, 500, "Could not create account")
					return
				}
				err = db.QueryRowContext(r.Context(), `INSERT INTO users(username,password_hash) VALUES($1,$2) RETURNING id`, input.Username, string(hash)).Scan(&user.ID)
				if err != nil {
					var pg *pq.Error
					if errors.As(err, &pg) && pg.Code == "23505" {
						fail(w, 409, "That username is unavailable")
					} else {
						fail(w, 500, "Could not create account")
					}
					return
				}
			} else {
				var hash string
				err := db.QueryRowContext(r.Context(), `SELECT id,password_hash FROM users WHERE username=$1`, input.Username).Scan(&user.ID, &hash)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					fail(w, 503, "Account service unavailable")
					return
				}
				if errors.Is(err, sql.ErrNoRows) {
					hash = string(dummy)
				}
				check := bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password))
				if err != nil || check != nil {
					fail(w, 401, "Incorrect username or password")
					return
				}
			}
			if err := startSession(db, w, r, user); err != nil {
				fail(w, 500, "Could not start session")
				return
			}
			status := 200
			if action == "signup" {
				status = 201
			}
			respond(w, status, user)
		})
	}
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		user, err := currentUser(db, r)
		if errors.Is(err, sql.ErrNoRows) {
			respond(w, 200, map[string]any{"user": nil})
			return
		}
		if err != nil {
			fail(w, 503, "Account service unavailable")
			return
		}
		respond(w, 200, map[string]any{"user": user})
	})
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("campus_session"); err == nil {
			if _, err = db.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, tokenHash(c.Value)); err != nil {
				fail(w, 503, "Could not sign out")
				return
			}
		}
		sessionCookie(w, r, "", -1)
		respond(w, 200, map[string]bool{"ok": true})
	})
}
