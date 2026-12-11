//-*- coding: utf-8 -*-

package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/shopspring/decimal" // MIT License
)

// Använder globala db: testerna här är inte parallella.
func nyFastDB(t *testing.T, name string) {
	t.Helper()
	keepGlobals(t)
	db = newTestDB(t, name)
	if err := addKonto("Lönekonto", decimal.NewFromInt(0), "Jan", db); err != nil {
		t.Fatal(err)
	}
	if err := addKonto("Sparkonto", decimal.NewFromInt(0), "Jan", db); err != nil {
		t.Fatal(err)
	}
	if err := skapaPlats(db, "Mack", "", false, ""); err != nil {
		t.Fatal(err)
	}
}

func postFast(t *testing.T, handler http.HandlerFunc, path string, form url.Values) string {
	t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec.Body.String()
}

// budgetRad läser en budgetpost: månadernas belopp (heltal), HurOfta, StartMånad och Kontrollnr.
func budgetRad(t *testing.T, typ string) (månader []string, hurofta, start, kontrollnr string) {
	t.Helper()
	var m [12][]byte
	var h, s, k []byte
	dest := []any{}
	for i := range m {
		dest = append(dest, &m[i])
	}
	dest = append(dest, &h, &s, &k)
	if err := db.QueryRow(`SELECT Jan,Feb,Mar,Apr,Maj,Jun,Jul,Aug,Sep,Okt,Nov,Dec,HurOfta,StartMånad,Kontrollnr FROM Budget WHERE Typ = ?`, typ).Scan(dest...); err != nil {
		t.Fatal(err)
	}
	for i := range m {
		d, _ := decimal.NewFromString(SanitizeAmountb(m[i]))
		månader = append(månader, d.StringFixed(0))
	}
	k2 := "NULL"
	if k != nil {
		k2 = toUtf8(k)
	}
	return månader, toUtf8(h), toUtf8(s), k2
}

func fastRad(t *testing.T, lopnr int) (frånKonto, vad, hurofta, tilldatum, rakning, kontrollnr string) {
	t.Helper()
	var k sql.NullInt64
	var f, v, h, td, r []byte
	if err := db.QueryRow(`SELECT FrånKonto,Vad,HurOfta,TillDatum,Rakning,Kontrollnr FROM Överföringar WHERE Löpnr = ?`, lopnr).Scan(&f, &v, &h, &td, &r, &k); err != nil {
		t.Fatal(err)
	}
	kontrollnr = "NULL"
	if k.Valid {
		kontrollnr = decimal.NewFromInt(k.Int64).String()
	}
	return toUtf8(f), toUtf8(v), toUtf8(h), toUtf8(td), toUtf8(r), kontrollnr
}

// Uppdatera budget fungerar som i Hogia Hemekonomi (testat i Hemeko.exe): beloppet
// läggs till i startmånaden och varje period till och med december, oavsett år,
// och budgetpostens HurOfta, StartMånad och Kontrollnr sätts från den fasta raden.
func TestNyFastUtgiftUppdateraBudget(t *testing.T) {
	nyFastDB(t, "fnyutg")
	utg := url.Values{"action": {"add"}, "fromAcc": {"Lönekonto"}, "toAcc": {"Mack"}, "what": {"Barnomsorg"},
		"who": {"Gemensamt"}, "amount": {"150"}, "date": {"2026-12-06"}, "hurofta": {"Varje kvartal"},
		"rakning": {"N"}, "tilldatum": {""}, "budget": {"J"}}
	if body := postFast(t, editfastutgHTML, "/editfastutg", utg); !strings.Contains(body, "Ny fast utgift sparad (löpnr 1). Budgeten är uppdaterad.") {
		t.Fatalf("fel svar: %s", body)
	}
	månader, _, _, _ := budgetRad(t, "Barnomsorg")
	if got := strings.Join(månader, " "); got != "0 0 0 0 0 0 0 0 0 0 0 150" {
		t.Errorf("kvartal från december: %s", got)
	}

	utg.Set("amount", "100")
	utg.Set("date", "2027-3-10")
	utg.Set("hurofta", "Varje månad")
	utg.Set("rakning", "J")
	utg.Set("tilldatum", "2027-12-31")
	postFast(t, editfastutgHTML, "/editfastutg", utg)
	månader, hurofta, start, kontrollnr := budgetRad(t, "Barnomsorg")
	if got := strings.Join(månader, " "); got != "0 0 100 100 100 100 100 100 100 100 100 250" {
		t.Errorf("varje månad från mars: %s", got)
	}
	if hurofta != "1" || start != "3" || kontrollnr != "2" {
		t.Errorf("budgetpost HurOfta %s StartMånad %s Kontrollnr %s, förväntade 1, 3, 2", hurofta, start, kontrollnr)
	}
	från, vad, h, td, r, k := fastRad(t, 2)
	if från != "Lönekonto" || vad != "Barnomsorg" || h != "Varje månad" || td != "2027-12-31" || r != "J" || k != "2" {
		t.Errorf("fel fast utgift: %s %s %s %s %s %s", från, vad, h, td, r, k)
	}
	var datum string
	_ = db.QueryRow(`SELECT Datum FROM Överföringar WHERE Löpnr = 2`).Scan(&datum)
	if datum != "2027-03-10" {
		t.Errorf("datum %q, förväntade 2027-03-10", datum)
	}
}

func TestNyFastInkomstUppdateraBudget(t *testing.T) {
	nyFastDB(t, "fnyink")
	ink := url.Values{"action": {"add"}, "toAcc": {"Lönekonto"}, "what": {"Pension"}, "who": {"Gemensamt"},
		"amount": {"1000"}, "date": {"2027-02-15"}, "hurofta": {"Varannan månad"}, "budget": {"J"}}
	postFast(t, editfastinkHTML, "/editfastink", ink)
	månader, hurofta, start, kontrollnr := budgetRad(t, "Pension")
	if got := strings.Join(månader, " "); got != "0 1000 0 1000 0 1000 0 1000 0 1000 0 1000" {
		t.Errorf("varannan månad från februari: %s", got)
	}
	if hurofta != "2" || start != "2" || kontrollnr != "1" {
		t.Errorf("budgetpost HurOfta %s StartMånad %s Kontrollnr %s", hurofta, start, kontrollnr)
	}
	från, vad, h, td, r, k := fastRad(t, 1)
	if från != "---" || vad != "Pension" || h != "Varannan månad" || td != "---" || r != "N" || k != "1" {
		t.Errorf("fel fast inkomst: %s %s %s %s %s %s", från, vad, h, td, r, k)
	}

	// Varannan vecka räknas två gånger i månaden, som i Hemeko.
	ink = url.Values{"action": {"add"}, "toAcc": {"Lönekonto"}, "what": {"Sjukpenning"}, "who": {"Gemensamt"},
		"amount": {"500"}, "date": {"2026-12-01"}, "hurofta": {"Varannan vecka"}, "budget": {"J"}}
	postFast(t, editfastinkHTML, "/editfastink", ink)
	månader, hurofta, start, _ = budgetRad(t, "Sjukpenning")
	if got := strings.Join(månader, " "); got != "0 0 0 0 0 0 0 0 0 0 0 1000" || hurofta != "1" || start != "12" {
		t.Errorf("varannan vecka: %s HurOfta %s StartMånad %s", got, hurofta, start)
	}

	// Utan Uppdatera budget ändras inte budgeten, men raden får Kontrollnr.
	ink = url.Values{"action": {"add"}, "toAcc": {"Lönekonto"}, "what": {"Barnbidrag"}, "who": {"Gemensamt"},
		"amount": {"1250"}, "date": {"2027-01-20"}, "hurofta": {"Varje månad"}}
	postFast(t, editfastinkHTML, "/editfastink", ink)
	månader, _, _, kontrollnr = budgetRad(t, "Barnbidrag")
	if got := strings.Join(månader, " "); got != "0 0 0 0 0 0 0 0 0 0 0 0" || kontrollnr != "NULL" {
		t.Errorf("budgeten ändrades utan Uppdatera budget: %s Kontrollnr %s", got, kontrollnr)
	}
	if _, _, _, _, _, k := fastRad(t, 3); k != "3" {
		t.Errorf("Kontrollnr %s, förväntade 3", k)
	}
}

func TestNyFastOverforing(t *testing.T) {
	nyFastDB(t, "fnyovf")
	ovf := url.Values{"action": {"add"}, "fromAcc": {"Lönekonto"}, "toAcc": {"Sparkonto"}, "who": {"Gemensamt"},
		"amount": {"500"}, "date": {"2026-12-01"}, "hurofta": {"Varje vecka"}, "budget": {"J"}}
	if body := postFast(t, editfastovfHTML, "/editfastovf", ovf); strings.Contains(body, "Budgeten är uppdaterad") || !strings.Contains(body, "Ny fast överföring sparad") {
		t.Errorf("fel svar: %s", body)
	}
	från, vad, h, td, r, k := fastRad(t, 1)
	if från != "Lönekonto" || vad != "---" || h != "Varje vecka" || td != "---" || r != "N" || k != "NULL" {
		t.Errorf("fel fast överföring: %s %s %s %s %s %s", från, vad, h, td, r, k)
	}
	if err := registreraFastTransaktion(db, 1); err != nil {
		t.Fatal(err)
	}
	var typ []byte
	_ = db.QueryRow(`SELECT Typ FROM Transaktioner`).Scan(&typ)
	if toUtf8(typ) != "Överföring" {
		t.Errorf("registrerades som %q", toUtf8(typ))
	}
}

// Felaktiga uppgifter sparas inte, och formuläret visas igen med det som skrevs.
func TestNyFastFel(t *testing.T) {
	nyFastDB(t, "fnyfel")
	for _, tc := range []struct {
		handler http.HandlerFunc
		path    string
		form    url.Values
		fel     string
	}{
		{editfastutgHTML, "/editfastutg", url.Values{"fromAcc": {"Okänt"}, "toAcc": {"Mack"}, "what": {"Bil"}, "who": {"Gemensamt"},
			"amount": {"1"}, "date": {"2027-01-01"}, "hurofta": {"Varje månad"}, "rakning": {"N"}}, "Från konto &#39;Okänt&#39; finns inte"},
		{editfastutgHTML, "/editfastutg", url.Values{"fromAcc": {"Lönekonto"}, "toAcc": {"Mack"}, "what": {"Bil"}, "who": {"Gemensamt"},
			"amount": {"1"}, "date": {"2027-01-01"}, "hurofta": {"Varje vecka"}, "rakning": {"N"}}, "går inte att välja för en fast utgift"},
		{editfastutgHTML, "/editfastutg", url.Values{"fromAcc": {"Lönekonto"}, "toAcc": {"Mack"}, "what": {"Bil"}, "who": {"Gemensamt"},
			"amount": {"1"}, "date": {"2027-01-01"}, "hurofta": {"Varje månad"}}, "räkning (J) eller registreras (N)"},
		{editfastutgHTML, "/editfastutg", url.Values{"fromAcc": {"Lönekonto"}, "toAcc": {"Mack"}, "what": {"Pension"}, "who": {"Gemensamt"},
			"amount": {"1"}, "date": {"2027-01-01"}, "hurofta": {"Varje månad"}, "rakning": {"N"}}, "Utgift &#39;Pension&#39; finns inte"},
		{editfastinkHTML, "/editfastink", url.Values{"toAcc": {"Lönekonto"}, "what": {"Pension"}, "who": {"Gemensamt"},
			"amount": {""}, "date": {"2027-01-01"}, "hurofta": {"Varje månad"}}, "Belopp"},
		{editfastovfHTML, "/editfastovf", url.Values{"fromAcc": {"Lönekonto"}, "toAcc": {"Lönekonto"}, "who": {"Gemensamt"},
			"amount": {"1"}, "date": {"2027-01-01"}, "hurofta": {"Varje månad"}}, "från och till konto är samma"},
	} {
		tc.form.Set("action", "add")
		tc.form.Set("budget", "J")
		body := postFast(t, tc.handler, tc.path, tc.form)
		if !strings.Contains(body, tc.fel) || !strings.Contains(body, `value="add"`) {
			t.Errorf("%s %v: saknar felet %q eller formuläret: %s", tc.path, tc.form, tc.fel, body)
		}
	}
	if n := antalFastaTransaktioner(db); n != 0 {
		t.Errorf("%d fasta transaktioner sparades trots fel", n)
	}
	if månader, _, _, _ := budgetRad(t, "Bil"); strings.Join(månader, "") != "000000000000" {
		t.Errorf("budgeten ändrades trots fel: %v", månader)
	}
}

// Ta bort tar bara bort den fasta raden, inte budgeten (som Hemeko), och bara på
// sidan för rätt sort.
func TestTaBortFast(t *testing.T) {
	nyFastDB(t, "fnybort")
	postFast(t, editfastutgHTML, "/editfastutg", url.Values{"action": {"add"}, "fromAcc": {"Lönekonto"}, "toAcc": {"Mack"},
		"what": {"Bil"}, "who": {"Gemensamt"}, "amount": {"300"}, "date": {"2027-01-02"}, "hurofta": {"Varje månad"},
		"rakning": {"N"}, "budget": {"J"}})
	postFast(t, editfastinkHTML, "/editfastink", url.Values{"action": {"add"}, "toAcc": {"Lönekonto"}, "what": {"Pension"},
		"who": {"Gemensamt"}, "amount": {"1000"}, "date": {"2027-01-25"}, "hurofta": {"Varje månad"}})

	body := postFast(t, editfastutgHTML, "/editfastutg", url.Values{"action": {"delete"}, "lopnr": {"2"}})
	if !strings.Contains(body, "Ingenting togs bort: löpnr 2 är inte en fast utgift") {
		t.Errorf("fel sort togs bort: %s", body)
	}
	body = postFast(t, editfastutgHTML, "/editfastutg", url.Values{"action": {"delete"}, "lopnr": {"1"}})
	if !strings.Contains(body, "Den fasta utgiften (löpnr 1) är borttagen. Budgeten ändras inte") {
		t.Errorf("fel svar: %s", body)
	}
	if n := antalFastaTransaktioner(db); n != 1 {
		t.Errorf("%d fasta transaktioner kvar, förväntade 1", n)
	}
	if månader, _, _, _ := budgetRad(t, "Bil"); månader[0] != "300" {
		t.Errorf("budgeten ändrades när den fasta utgiften togs bort: %v", månader)
	}
}

// Sidorna har knappen Ny, formuläret för en ny fast transaktion och Ta bort i listan.
func TestNyFastFormular(t *testing.T) {
	nyFastDB(t, "fnyform")
	_ = skapaFastUtgift(db, "Bil", "Lönekonto", "Gemensamt", "Mack", decimal.NewFromInt(1), "2027-01-01", "Varje månad")
	body := postFast(t, editfastutgHTML, "/editfastutg", url.Values{"transtyp": {"Ny"}})
	for _, want := range []string{`value="Ny fast utgift"`, "<p>Ny fast utgift</p>", `value="add"`, `name="budget"`,
		`value="Lägg till"`, `<option selected value="Varje månad">`, `<option selected value="N">Registrera</option>`,
		`value="delete"`, "Är du säker på att du vill ta bort den fasta utgiften?"} {
		if !strings.Contains(body, want) {
			t.Errorf("saknar %q: %s", want, body)
		}
	}
	body = postFast(t, editfastovfHTML, "/editfastovf", url.Values{"transtyp": {"Ny"}})
	if !strings.Contains(body, "<p>Ny fast överföring</p>") || strings.Contains(body, `name="budget"`) || !strings.Contains(body, `value="Varje vecka"`) {
		t.Errorf("fel formulär för ny överföring: %s", body)
	}
	body = postFast(t, editfastinkHTML, "/editfastink", url.Values{"transtyp": {"Ny"}})
	if !strings.Contains(body, `name="budget"`) || !strings.Contains(body, `value="Varannan vecka"`) || strings.Contains(body, `value="Varje vecka"`) {
		t.Errorf("fel formulär för ny inkomst: %s", body)
	}
}
