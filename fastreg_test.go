//-*- coding: utf-8 -*-

package main

import (
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

// regDB ger en databas med en veckovis överföring (#1) och en månatlig fast
// utgift (#2), båda från 2026-11-02.
func regDB(t *testing.T, name string) {
	t.Helper()
	nyFastDB(t, name)
	if err := skapaFastOverforing(db, "Lönekonto", "Sparkonto", "Gemensamt", decimal.NewFromInt(500), "2026-11-02", "Varje vecka"); err != nil {
		t.Fatal(err)
	}
	if err := skapaFastUtgift(db, "Hushålls-el", "Lönekonto", "Gemensamt", "Mack", decimal.NewFromInt(600), "2026-11-02", "Varje månad"); err != nil {
		t.Fatal(err)
	}
}

// regForm bygger formuläret som sidan skickar, för tillfällena i lista, med
// ändringar per rad (fält v, d, b, t).
func regForm(lista []FastTillfälle, ändra map[int]map[string]string) url.Values {
	f := url.Values{"action": {"registrera"}, "n": {strconv.Itoa(len(lista))}}
	for i, x := range lista {
		r := strconv.Itoa(i)
		f.Set("l"+r, strconv.Itoa(x.Lopnr))
		f.Set("s"+r, x.Schemalagt)
		f.Set("v"+r, x.Val)
		f.Set("d"+r, x.RegDatum)
		f.Set("b"+r, x.Belopp)
		f.Set("t"+r, x.Text)
		for k, v := range ändra[i] {
			f.Set(k+r, v)
		}
	}
	return f
}

func postReg(t *testing.T, form url.Values) ([]FastTillfälle, error) {
	t.Helper()
	req := httptest.NewRequest("POST", "/fixedtrans", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = req.ParseForm()
	res, _, err := registreraFormulär(req, db)
	return res, err
}

func transaktionerText(t *testing.T) string {
	t.Helper()
	rows, err := db.Query(`SELECT Typ,Datum,Belopp,Text FROM Transaktioner ORDER BY Löpnr`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var typ, datum, belopp, text []byte
		_ = rows.Scan(&typ, &datum, &belopp, &text)
		b, _ := decimal.NewFromString(SanitizeAmountb(belopp))
		out = append(out, toUtf8(typ)+" "+toUtf8(datum)+" "+b.String()+" "+toUtf8(text))
	}
	return strings.Join(out, "; ")
}

func fastDatum(t *testing.T, lopnr int) (string, string) {
	t.Helper()
	var datum string
	var belopp []byte
	if err := db.QueryRow(`SELECT Datum, Belopp FROM Överföringar WHERE Löpnr = ?`, lopnr).Scan(&datum, &belopp); err != nil {
		t.Fatal(err)
	}
	b, _ := decimal.NewFromString(SanitizeAmountb(belopp))
	return datum, b.String()
}

// En fast transaktion som ska registreras flera gånger ger ett tillfälle per gång,
// i datumordning, och slutdatum (TillDatum) respekteras.
func TestVäntandeTillfällen(t *testing.T) {
	regDB(t, "freglista")
	if _, err := db.Exec(`UPDATE Överföringar SET TillDatum = '2026-11-30' WHERE Löpnr = 2`); err != nil {
		t.Fatal(err)
	}
	lista, err := väntandeTillfällen(db, "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range lista {
		got = append(got, strconv.Itoa(f.Lopnr)+":"+f.Schemalagt)
	}
	want := "1:2026-11-02 2:2026-11-02 1:2026-11-09 1:2026-11-16 1:2026-11-23 1:2026-11-30 1:2026-12-07"
	if strings.Join(got, " ") != want {
		t.Errorf("tillfällen\n %s\nförväntade\n %s", strings.Join(got, " "), want)
	}
}

// Datum, belopp och text kan ändras vid registreringen. Det ändrar inte den fasta
// transaktionen, och nästa datum räknas från det schemalagda datumet.
func TestRegistreraMedÄndringar(t *testing.T) {
	regDB(t, "fregändra")
	lista, _ := väntandeTillfällen(db, "2026-11-09")
	// 0: #1 2026-11-02, 1: #2 2026-11-02, 2: #1 2026-11-09
	res, err := postReg(t, regForm(lista, map[int]map[string]string{
		1: {"d": "2026-11-05", "b": "642,50", "t": "El november"},
		2: {"v": "hoppa"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var resultat []string
	for _, f := range res {
		resultat = append(resultat, f.Resultat)
	}
	if got := strings.Join(resultat, "|"); got != "Registrerad som Överföring|Registrerad som Fast Utgift|Hoppades över" {
		t.Errorf("resultat %q", got)
	}
	if got := transaktionerText(t); got != "Överföring 2026-11-02 500 Fast transaktion wHHEK; Fast Utgift 2026-11-05 642.5 El november" {
		t.Errorf("transaktioner %q", got)
	}
	if d, b := fastDatum(t, 2); d != "2026-12-02" || b != "600" {
		t.Errorf("fast utgift: datum %s belopp %s, förväntade 2026-12-02 600", d, b)
	}
	if d, _ := fastDatum(t, 1); d != "2026-11-16" {
		t.Errorf("överföringens datum %s, förväntade 2026-11-16 (två veckor fram)", d)
	}
	if s := saldoKonto(db, "Lönekonto", ""); !s.Equal(decimal.RequireFromString("-1142.5")) {
		t.Errorf("saldo %v", s)
	}

	// Samma formulär igen registrerar ingenting en gång till.
	res, err = postReg(t, regForm(lista, nil))
	if err != nil {
		t.Fatal(err)
	}
	if n := antalTransaktioner(db); n != 2 {
		t.Errorf("%d transaktioner efter dubbel inskickning, förväntade 2", n)
	}
	if !strings.Contains(res[0].Resultat, "redan hanterat") {
		t.Errorf("resultat %q", res[0].Resultat)
	}
}

// Vänta låter tillfället och senare tillfällen av samma fasta transaktion vara kvar.
func TestRegistreraVänta(t *testing.T) {
	regDB(t, "fregvänta")
	lista, _ := väntandeTillfällen(db, "2026-11-09")
	res, err := postReg(t, regForm(lista, map[int]map[string]string{0: {"v": "vänta"}}))
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Resultat != "Väntar" || res[2].Resultat != "Väntar (ett tidigare tillfälle väntar)" || res[1].Resultat != "Registrerad som Fast Utgift" {
		t.Errorf("resultat %q %q %q", res[0].Resultat, res[1].Resultat, res[2].Resultat)
	}
	if d, _ := fastDatum(t, 1); d != "2026-11-02" {
		t.Errorf("överföringens datum ändrades till %s", d)
	}
}

// Är något fält fel registreras ingenting, och sidan visar det som skrevs.
func TestRegistreraFel(t *testing.T) {
	regDB(t, "fregfel")
	lista, _ := väntandeTillfällen(db, "2026-11-09")
	form := regForm(lista, map[int]map[string]string{1: {"b": "mycket", "t": "Min text"}})
	if _, err := postReg(t, form); err == nil || !strings.Contains(err.Error(), "Rad 2: Belopp") {
		t.Errorf("förväntade fel för belopp på rad 2, fick %v", err)
	}
	if n := antalTransaktioner(db); n != 0 {
		t.Errorf("%d transaktioner registrerades trots fel", n)
	}
	if d, _ := fastDatum(t, 1); d != "2026-11-02" {
		t.Errorf("datum ändrades trots fel: %s", d)
	}
}

// Sidan visar ett formulär med ett tillfälle per gång, och ett tillfälle som inte
// kan registreras visas med en länk för att rätta det.
func TestRegistreraSida(t *testing.T) {
	nyFastDB(t, "fregsida")
	idag := time.Now().Format("2006-01-02")
	_ = skapaFastUtgift(db, "Bil", "Lönekonto", "Gemensamt", "Mack", decimal.NewFromInt(300), idag, "Varje månad")
	_ = skapaFastUtgift(db, "Bil", "Lönekonto", "Gemensamt", "Mack", decimal.NewFromInt(1), idag, "Varje månad")
	_, _ = db.Exec(`UPDATE Överföringar SET HurOfta = 'Månadsvis' WHERE Löpnr = 2`)
	_, _ = db.Exec(`UPDATE Överföringar SET Rakning = 'J' WHERE Löpnr = 1`)

	req := httptest.NewRequest("GET", "/fixedtrans", nil)
	rec := httptest.NewRecorder()
	fixedtransactionHTML(rec, req)
	body := rec.Body.String()
	for _, want := range []string{`name="n" value="2"`, `name="b0" value="300"`, `name="d0" value="` + idag + `"`,
		"Fast Utgift (räkning)", "Kan inte registreras: okänd periodicitet",
		`href="/editfastutg?transtyp=FastTrans&amp;transid=2"`, `name="v1" value="vänta"`, `value="Fast transaktion wHHEK"`} {
		if !strings.Contains(body, want) {
			t.Errorf("saknar %q: %s", want, body)
		}
	}

	// Efter ett fel visas det som skrevs.
	lista, _ := väntandeTillfällen(db, registreringsTill())
	form := regForm(lista, map[int]map[string]string{0: {"b": "x", "t": "Skrivet <&>"}})
	req = httptest.NewRequest("POST", "/fixedtrans", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	fixedtransactionHTML(rec, req)
	body = rec.Body.String()
	if !strings.Contains(body, "Ingenting registrerades") || !strings.Contains(body, `value="Skrivet &lt;&amp;&gt;"`) {
		t.Errorf("det skrivna visas inte efter fel: %s", body)
	}

	// Registrera via sidan: den ogiltiga raden väntar, den andra registreras.
	lista, _ = väntandeTillfällen(db, registreringsTill())
	form = regForm(lista, nil)
	req = httptest.NewRequest("POST", "/fixedtrans", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	fixedtransactionHTML(rec, req)
	body = rec.Body.String()
	if !strings.Contains(body, "Registrerad som Fast Utgift") || antalTransaktioner(db) != 1 {
		t.Errorf("registrerades inte: %s", body)
	}
}
