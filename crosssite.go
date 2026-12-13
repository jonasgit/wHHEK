//-*- coding: utf-8 -*-

package main

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Programmet lyssnar bara på 127.0.0.1, men en annan webbplats som är öppen i
// samma webbläsare kan ändå skicka förfrågningar hit. protectCrossSite avvisar
// dem, så att en främmande sida inte kan ändra eller radera data, eller avsluta
// programmet.
//
//   - POST m.fl. från en annan webbplats avvisas (http.CrossOriginProtection,
//     som använder Sec-Fetch-Site och Origin).
//   - Formulären läser även fält ur adressen (req.FormValue), och Stäng databas
//     och Avsluta är vanliga länkar. Därför avvisas också GET från en annan
//     webbplats, utom till startsidan "/" utan parametrar, så att en länk hit
//     från en annan sida fortfarande fungerar.
//   - Host måste vara localhost, så att ett domännamn som pekar på 127.0.0.1
//     (DNS rebinding) inte räknas som samma webbplats.
//   - Sidorna får inte visas i en ram på en annan webbplats (clickjacking).
//
// Webbläsare som varken skickar Sec-Fetch-Site eller Origin (mycket gamla) och
// program som curl släpps igenom, liksom av http.CrossOriginProtection.
func protectCrossSite(next http.Handler) http.Handler {
	deny := func(w http.ResponseWriter, req *http.Request, why string) {
		log.Printf("Avvisade %s %s från annan webbplats (%s, Sec-Fetch-Site %q, Origin %q, Host %q)",
			req.Method, req.URL.Path, why, req.Header.Get("Sec-Fetch-Site"), req.Header.Get("Origin"), req.Host)
		http.Error(w, "Förfrågan från en annan webbplats avvisades.", http.StatusForbidden)
	}

	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		deny(w, req, "formulär")
	}))

	inner := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !isLocalHost(req.Host) {
			deny(w, req, "okänd Host")
			return
		}
		switch req.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			if isCrossSiteFetch(req) && (req.URL.Path != "/" || req.URL.RawQuery != "") {
				deny(w, req, "GET")
				return
			}
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		next.ServeHTTP(w, req)
	})
	return cop.Handler(inner)
}

// isLocalHost säger om Host-huvudet (med eller utan port) är den här datorn.
func isLocalHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// isCrossSiteFetch säger om webbläsaren gör förfrågan åt en annan webbplats.
// "same-site" räknas också, eftersom t.ex. localhost:3000 är en annan sida.
// Saknas Sec-Fetch-Site används Origin, om den finns.
func isCrossSiteFetch(req *http.Request) bool {
	switch req.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return false
	case "cross-site", "same-site":
		return true
	}
	origin := req.Header.Get("Origin")
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	return err != nil || !strings.EqualFold(u.Host, req.Host)
}
