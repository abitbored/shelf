package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Identity struct {
	provider *oidc.Provider
	oauth    oauth2.Config
	issuer   string
}

func (a *App) initIdentity(ctx context.Context) error {
	issuer := os.Getenv("OIDC_ISSUER")
	if issuer == "" {
		return nil
	}
	u, e := url.Parse(a.origin)
	if e != nil {
		return e
	}
	local := u.Scheme == "http" && u.Hostname() == "localhost" && issuer == "http://shelf.localhost:5556/dex"
	if !local && (u.Scheme != "https" || !strings.HasPrefix(issuer, "https://")) {
		return errors.New("hosted identity requires HTTPS")
	}
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	p, e := oidc.NewProvider(c, issuer)
	if e != nil {
		return e
	}
	a.identity = &Identity{p, oauth2.Config{ClientID: os.Getenv("OIDC_CLIENT_ID"), ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"), Endpoint: p.Endpoint(), RedirectURL: a.origin + "/auth/callback", Scopes: []string{oidc.ScopeOpenID}}, issuer}
	return nil
}
func (a *App) cookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: strings.HasPrefix(a.origin, "https://"), SameSite: http.SameSiteLaxMode})
}
func (a *App) login(w http.ResponseWriter, r *http.Request) error {
	if a.identity == nil {
		return problem{503, "identity_unconfigured"}
	}
	state, nonce, verifier := token(), token(), oauth2.GenerateVerifier()
	_, e := a.db.Exec(r.Context(), "INSERT INTO login_attempts VALUES($1,$2,$3,now()+interval '5 minutes')", hash(state), nonce, verifier)
	if e != nil {
		return e
	}
	a.cookie(w, "shelf_login", state, 300)
	http.Redirect(w, r, a.identity.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce), oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0")), 302)
	return nil
}
func (a *App) callback(w http.ResponseWriter, r *http.Request) error {
	if a.identity == nil {
		return problem{503, "identity_unconfigured"}
	}
	state := r.URL.Query().Get("state")
	cookie, e := r.Cookie("shelf_login")
	if e != nil || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(cookie.Value)) != 1 {
		return problem{403, "invalid_state"}
	}
	var nonce, verifier string
	ctx := r.Context()
	e = a.db.QueryRow(ctx, "DELETE FROM login_attempts WHERE state_hash=$1 AND expires_at>now() RETURNING nonce,verifier", hash(state)).Scan(&nonce, &verifier)
	if e != nil {
		return problem{403, "invalid_state"}
	}
	a.cookie(w, "shelf_login", "", -1)
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tok, e := a.identity.oauth.Exchange(c, r.URL.Query().Get("code"), oauth2.VerifierOption(verifier))
	if e != nil {
		return problem{403, "identity_exchange_failed"}
	}
	raw, _ := tok.Extra("id_token").(string)
	id, e := a.identity.provider.Verifier(&oidc.Config{ClientID: a.identity.oauth.ClientID}).Verify(c, raw)
	if e != nil || id.Subject == "" || id.Nonce != nonce {
		return problem{403, "invalid_identity"}
	}
	var claims struct {
		AuthTime int64 `json:"auth_time"`
	}
	if e = id.Claims(&claims); e != nil {
		return problem{403, "invalid_identity"}
	}
	// The loopback-only Dex mock connector issues a fresh synthetic identity
	// on every redirect and omits auth_time. Hosted issuers must supply it.
	if claims.AuthTime == 0 && a.origin == "http://localhost:8080" && id.Issuer == "http://shelf.localhost:5556/dex" {
		claims.AuthTime = id.IssuedAt.Unix()
	}
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", id.Issuer+"|"+id.Subject); e != nil {
		return e
	}
	var uid string
	e = tx.QueryRow(ctx, "SELECT user_id FROM identities WHERE issuer=$1 AND subject=$2", id.Issuer, id.Subject).Scan(&uid)
	if errors.Is(e, pgx.ErrNoRows) {
		if e = tx.QueryRow(ctx, "INSERT INTO users(handle) VALUES($1) RETURNING id", "reader-"+strings.ToLower(token()[:12])).Scan(&uid); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "INSERT INTO identities VALUES($1,$2,$3)", id.Issuer, id.Subject, uid)
	}
	if e != nil {
		return e
	}
	if old, e := r.Cookie("shelf_session"); e == nil {
		if _, e = tx.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", hash(old.Value)); e != nil {
			return e
		}
	}
	secret := token()
	_, e = tx.Exec(ctx, "INSERT INTO sessions VALUES($1,$2,$3,$4,now()+interval '7 days')", hash(secret), uid, token(), time.Unix(claims.AuthTime, 0))
	if e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	a.cookie(w, "shelf_session", secret, 7*86400)
	http.Redirect(w, r, "/", 303)
	return nil
}
