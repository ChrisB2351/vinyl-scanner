package main

import (
	"net/http"
	"net/url"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"golang.org/x/crypto/bcrypt"
)

// Sessions are stateless JWTs stored in a cookie. Logging out only deletes the
// cookie: a token cannot be revoked and stays valid until it expires, unless the
// JWT secret is changed, which invalidates all sessions. Therefore, this server
// is not meant to be exposed on public networks.
const (
	sessionSubject string = "Vinyl Scanner Session"
)

func (s *server) loginGet(w http.ResponseWriter, r *http.Request) {
	if s.isLoggedIn(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	s.renderTemplate(w, http.StatusOK, "login.html", map[string]any{
		"Title": "Login",
	})
}

func (s *server) loginPost(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		s.renderTemplate(w, http.StatusBadRequest, "login.html", map[string]any{
			"Title": "Login",
			"Error": err.Error(),
		})
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")
	correctPassword := bcrypt.CompareHashAndPassword([]byte(s.password), []byte(password)) == nil

	if username != s.username || !correctPassword {
		s.renderTemplate(w, http.StatusUnauthorized, "login.html", map[string]any{
			"Title": "Login",
			"Error": "Invalid credentials.",
		})
		return
	}

	expiration := time.Now().Add(time.Hour * 24 * 7)

	token, err := jwt.NewBuilder().
		Subject(sessionSubject).
		IssuedAt(time.Now()).
		Expiration(expiration).
		Build()
	var signed []byte
	if err == nil {
		signed, err = jwt.Sign(token, jwt.WithKey(jwa.HS256(), s.jwtSecret))
	}
	if err != nil {
		s.renderTemplate(w, http.StatusInternalServerError, "login.html", map[string]any{
			"Title": "Login",
			"Error": err.Error(),
		})
		return
	}

	cookie := &http.Cookie{
		Name:     "jwt",
		Value:    string(signed),
		Expires:  expiration,
		Secure:   r.URL.Scheme == "https",
		HttpOnly: true,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
	}

	http.SetCookie(w, cookie)

	redirect := r.URL.Query().Get("redirect")
	if redirect == "" {
		redirect = "/"
	}

	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

func (s *server) logoutGet(w http.ResponseWriter, r *http.Request) {
	cookie := http.Cookie{
		Name:     "jwt",
		Value:    "",
		MaxAge:   -1,
		Secure:   r.URL.Scheme == "https",
		Path:     "/",
		HttpOnly: true,
	}
	http.SetCookie(w, &cookie)
	if redirect := r.URL.Query().Get("redirect"); redirect != "" {
		http.Redirect(w, r, redirect, http.StatusSeeOther)
	} else {
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func (s *server) mustLoggedIn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isLoggedIn(r) {
			newPath := "/login?redirect=" + url.QueryEscape(r.URL.String())
			http.Redirect(w, r, newPath, http.StatusSeeOther)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *server) isLoggedIn(r *http.Request) bool {
	token, err := jwt.ParseCookie(r, "jwt", jwt.WithKey(jwa.HS256(), s.jwtSecret))
	if err != nil {
		return false
	}

	if subject, _ := token.Subject(); subject != sessionSubject {
		return false
	}

	return true
}
