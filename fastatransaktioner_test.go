//-*- coding: utf-8 -*-

package main

import (
	"database/sql"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

func TestFastTransaktionTomDB1(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrt1")

	// Denna testen
	antal := antalFastaTransaktioner(db)

	if antal != 0 {
		t.Error("Antal fasta transaktioner != (0).")
	} else {
		t.Log("Antal fasta transaktioner ok (0).")
	}

}

func compareDates(t *testing.T, t1 time.Time, t2 time.Time) bool {
	/*	t.Log("t1.Year: ", t1.Year())
		t.Log("t1.Month: ", int(t1.Month()))
		t.Log("t1.Day: ", t1.Day())
		t.Log("t2.Year: ", t2.Year())
		t.Log("t2.Month: ", int(t2.Month()))
		t.Log("t2.Day: ", t2.Day())*/

	if t1.Year() != t2.Year() {
		//t.Log("False")
		return false
	}
	if int(t1.Month()) != int(t2.Month()) {
		//t.Log("False")
		return false
	}
	if t1.Day() != t2.Day() {
		//t.Log("False")
		return false
	}
	t.Log("True")
	return true
}

func TestFastTransaktionTomDB2(t *testing.T) {
	t.Parallel()
	// Förbered test
	db := newTestDB(t, "ftrt2")
	_ = skapaPlats(db, "Mack", "", false, "")

	antal := antalTransaktioner(db)
	if antal != 0 {
		t.Error("Antal transaktioner != (0).")
	} else {
		t.Log("Antal transaktioner ok (0).")
	}

	// Denna testen: Fast utgift, månadsvis, testa datum slut på månad
	// Skapa ny fast transaktion, datum 2021-01-31, månadsvis
	summa := decimal.NewFromInt(1)

	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", summa, "2021-01-31", "Varje månad")

	antal = antalFastaTransaktioner(db)
	if antal != 1 {
		t.Error("Antal fasta transaktioner != (1).")
	} else {
		t.Log("Antal fasta transaktioner ok (1).")
	}

	// Registrera denna 1 gång
	t.Log("pre-reg 1.")
	registreraFastTransaktion(db, 1)
	t.Log("post-reg 1.")
	antal = antalFastaTransaktioner(db)
	if antal != 1 {
		t.Error("Antal fasta transaktioner != (1).")
	} else {
		t.Log("Antal fasta transaktioner ok (1).")
	}
	antal = antalTransaktioner(db)
	if antal != 1 {
		t.Error("Antal transaktioner != (1).")
	} else {
		t.Log("Antal transaktioner ok (1).")
	}
	// Kontrollera resultatet, nästa datum = 2021-02-28
	ft := hämtaFastTransaktion(db, 1)
	expectedDate, _ := time.Parse("2006-01-02", "2021-02-28")
	if compareDates(t, ft.date, expectedDate) {
		t.Log("Förväntat datum ok (2021-02-28).")
	} else {
		t.Error("Förväntat datum 2021-02-28 != ", ft.date)
	}
	// Registrera denna 1 gång
	registreraFastTransaktion(db, 1)
	antal = antalTransaktioner(db)
	if antal != 2 {
		t.Error("Antal transaktioner != (2).")
	} else {
		t.Log("Antal transaktioner ok (2).")
	}
	// Kontrollera resultatet, nästa datum = 2021-03-28
	// Registrera denna 1 gång
	registreraFastTransaktion(db, 1)
	antal = antalTransaktioner(db)
	// Kontrollera resultatet, datum = 2021-03-28, saldo -3kr
	if antal != 3 {
		t.Error("Antal transaktioner != (3).")
	} else {
		t.Log("Antal transaktioner ok (3).")
	}
	expectedDate, _ = time.Parse("2006-01-02", "2021-04-28")
	ft = hämtaFastTransaktion(db, 1)
	if compareDates(t, ft.date, expectedDate) {
		t.Log("Förväntat datum ok (2021-04-28).")
	} else {
		t.Error("Förväntat datum 2021-04-28 != ", ft.date)
	}

	currentTime := time.Now()
	currDate := currentTime.Format("2006-01-02")
	_, totSaldo := saldonKonto(db, "Plånboken", currDate)
	expSaldo := decimal.NewFromInt(-3)
	if totSaldo.Equal(expSaldo) {
		t.Log("Förväntat saldo ok (-3,00).")
	} else {
		t.Error("Förväntat saldo -3,00 != ", totSaldo, expSaldo)
	}

}

func TestFastTransaktionTomDB3(t *testing.T) {
	t.Parallel()
	// Förbered test
	db := newTestDB(t, "ftrt3")
	_ = skapaPlats(db, "Mack", "", false, "")

	antal := antalTransaktioner(db)
	if antal != 0 {
		t.Error("Antal transaktioner != (0).")
	} else {
		t.Log("Antal transaktioner ok (0).")
	}

	// Denna testen: Fast utgift, kvartalsvis, testa datum slut på månad

	// Skapa ny fast transaktion, datum 2020-11-30, kvartalsvis
	summa := decimal.NewFromInt(1)

	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", summa, "2020-11-30", "Varje kvartal")

	antal = antalFastaTransaktioner(db)
	if antal != 1 {
		t.Error("Antal fasta transaktioner != (1).")
	} else {
		t.Log("Antal fasta transaktioner ok (1).")
	}

	// Registrera denna 1 gång
	registreraFastTransaktion(db, 1)
	antal = antalFastaTransaktioner(db)
	if antal != 1 {
		t.Error("Antal fasta transaktioner != (1).")
	} else {
		t.Log("Antal fasta transaktioner ok (1).")
	}
	antal = antalTransaktioner(db)
	if antal != 1 {
		t.Error("Antal transaktioner != (1).")
	} else {
		t.Log("Antal transaktioner ok (1).")
	}
	// Kontrollera resultatet, nästa datum = 2021-02-28
	ft := hämtaFastTransaktion(db, 1)
	expectedDate, _ := time.Parse("2006-01-02", "2021-02-28")
	if compareDates(t, ft.date, expectedDate) {
		t.Log("Förväntat datum ok (2021-02-28).")
	} else {
		t.Error("Förväntat datum 2021-02-28 != ", ft.date)
	}
	// Registrera denna 1 gång
	registreraFastTransaktion(db, 1)
	antal = antalTransaktioner(db)
	if antal != 2 {
		t.Error("Antal transaktioner != (2).")
	} else {
		t.Log("Antal transaktioner ok (2).")
	}
	// Kontrollera resultatet, nästa datum = 2021-05-28
	// Registrera denna 1 gång
	registreraFastTransaktion(db, 1)
	antal = antalTransaktioner(db)
	// Kontrollera resultatet, datum = 2021-05-28, saldo -3kr
	if antal != 3 {
		t.Error("Antal transaktioner != (3).")
	} else {
		t.Log("Antal transaktioner ok (3).")
	}
	expectedDate, _ = time.Parse("2006-01-02", "2021-08-28")
	ft = hämtaFastTransaktion(db, 1)
	if compareDates(t, ft.date, expectedDate) {
		t.Log("Förväntat datum ok (2021-08-28).")
	} else {
		t.Error("Förväntat datum 2021-08-28 != ", ft.date)
	}

	currentTime := time.Now()
	currDate := currentTime.Format("2006-01-02")
	_, totSaldo := saldonKonto(db, "Plånboken", currDate)
	expSaldo := decimal.NewFromInt(-3)
	if totSaldo.Equal(expSaldo) {
		t.Log("Förväntat saldo ok (-3,00).")
	} else {
		t.Error("Förväntat saldo -3,00 != ", totSaldo, expSaldo)
	}

}

func TestNextFixedDate(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ datum, hurofta, want string }{
		{"2021-01-31", "Varje månad", "2021-02-28"},
		{"2021-1-31", "varje månad", "2021-02-28"},
		{" 2021-01-15 ", " VARANNAN VECKA ", "2021-01-29"},
		{"2020-11-30", "Varje kvartal", "2021-02-28"},
		{"2021-01-15", "12", "2022-01-15"},
		{"2021-01-31", "Månadsvis", ""},
		{"31/1 2021", "Varje månad", ""},
		{"", "Varje månad", ""},
	} {
		got, err := nextFixedDate(c.datum, c.hurofta)
		if c.want == "" {
			if err == nil {
				t.Errorf("nextFixedDate(%q, %q) = %q, förväntade fel", c.datum, c.hurofta, got)
			}
		} else if err != nil || got != c.want {
			t.Errorf("nextFixedDate(%q, %q) = %q, %v; förväntade %q", c.datum, c.hurofta, got, err, c.want)
		}
	}
}

func TestFastTransaktionOkändPeriodRegistrerasInte(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrt4")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad")
	// Äldre data eller annan källa: okänd periodicitet i databasen.
	if _, err := db.Exec("UPDATE Överföringar SET HurOfta = 'Månadsvis' WHERE Löpnr = 1"); err != nil {
		t.Fatal(err)
	}

	if err := registreraFastTransaktion(db, 1); err == nil {
		t.Error("förväntade fel för okänd periodicitet")
	}
	if antal := antalTransaktioner(db); antal != 0 {
		t.Errorf("ingen transaktion ska registreras, fick %d", antal)
	}
	if ft := hämtaFastTransaktion(db, 1); !compareDates(t, ft.date, time.Date(2021, 1, 31, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("datumet ska inte flyttas fram, fick %v", ft.date)
	}
}

func TestFastTransaktionGammaltDatumformat(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrt5")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-1-31", "varje månad")

	if err := registreraFastTransaktion(db, 1); err != nil {
		t.Fatal(err)
	}
	if tr := hämtaTransaktion(db, 1); tr.date.Format("2006-01-02") != "2021-01-31" {
		t.Errorf("transaktionen ska få datumet 2021-01-31, fick %q", tr.date)
	}
	if ft := hämtaFastTransaktion(db, 1); !compareDates(t, ft.date, time.Date(2021, 2, 28, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("nästa datum ska vara 2021-02-28, fick %v", ft.date)
	}
}

func TestUpdateFastUtgNormaliserar(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrt6")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad")

	if err := updateFastUtgSQL(1, db, "Plånboken", "Mack", "2021-3-5", "varje kvartal", "", "Bil", "Gemensamt", "1", "N"); err != nil {
		t.Fatal(err)
	}
	var datum, hurofta string
	_ = db.QueryRow("SELECT Datum, HurOfta FROM Överföringar WHERE Löpnr = 1").Scan(&datum, &hurofta)
	if datum != "2021-03-05" || hurofta != "Varje kvartal" {
		t.Errorf("förväntade 2021-03-05 / Varje kvartal, fick %q / %q", datum, hurofta)
	}

	if err := updateFastUtgSQL(1, db, "Plånboken", "Mack", "2021-03-05", "Månadsvis", "", "Bil", "Gemensamt", "1", "N"); err == nil {
		t.Error("förväntade fel för okänd periodicitet")
	}
	_ = db.QueryRow("SELECT HurOfta FROM Överföringar WHERE Löpnr = 1").Scan(&hurofta)
	if hurofta != "Varje kvartal" {
		t.Errorf("ogiltig ändring ska inte sparas, fick %q", hurofta)
	}
}

func TestFixedIsDue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		datum string
		want  bool
	}{
		{"2026-11-09", true},
		{"2026-11-10", false},
		{"2026-9-01", true}, // som text är "2026-9-01" > "2026-11-09"
		{"2026-1-5", true},
		{"2027-1-5", false},
		{"---", true}, // ogiltigt: visas så att det kan rättas
	} {
		if got := fixedIsDue(tc.datum, "---", "2026-11-09"); got != tc.want {
			t.Errorf("fixedIsDue(%q) = %v, förväntade %v", tc.datum, got, tc.want)
		}
	}
}

// Gamla rader med datum som 2021-9-01 ska räknas och visas som att de ska registreras.
func TestFastTransaktionGammaltDatumVisas(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrold")
	_ = skapaPlats(db, "Mack", "", false, "")
	if err := skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-9-01", "Varje månad"); err != nil {
		t.Fatal(err)
	}
	if err := skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(2), "2999-1-01", "Varje månad"); err != nil {
		t.Fatal(err)
	}
	if n := GetCountPendingÖverföringar(db, "2021-11-30"); n != 1 {
		t.Errorf("förväntade 1 att registrera, fick %d", n)
	}

	rec := httptest.NewRecorder()
	showFastaTransaktioner(rec, db, false)
	body := rec.Body.String()
	if !strings.Contains(body, "2021-9-01") {
		t.Errorf("transaktionen med datum 2021-9-01 visas inte: %q", body)
	}
	if strings.Contains(body, "2999-1-01") {
		t.Errorf("transaktion i framtiden visas: %q", body)
	}
}

// Registreringssidan renderas från html/fasta_registrera.html.
func TestRegistreraFastTransaktionHTML(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrhtml")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack <&>", decimal.NewFromInt(1), "2021-1-31", "Varje månad")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(2), "2021-01-31", "Varje månad")
	if _, err := db.Exec("UPDATE Överföringar SET HurOfta = 'Månadsvis' WHERE Löpnr = 2"); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	registreraFastTransaktionHTML(rec, 1, db)
	body := rec.Body.String()
	for _, want := range []string{"Läser ut fast transaktion#1", "Registrerar Fast Utgift...", "<td>2021-01-31</td>", "<td>Fast Utgift</td>", "Mack &lt;&amp;&gt;"} {
		if !strings.Contains(body, want) {
			t.Errorf("saknar %q i %q", want, body)
		}
	}

	rec = httptest.NewRecorder()
	registreraFastTransaktionHTML(rec, 2, db)
	body = rec.Body.String()
	if !strings.Contains(body, "Kan inte registrera: okänd periodicitet") || strings.Contains(body, "Registrerar") {
		t.Errorf("fel utskrift för okänd periodicitet: %q", body)
	}

	rec = httptest.NewRecorder()
	registreraFastTransaktionHTML(rec, 1, nil)
	if body := rec.Body.String(); !strings.Contains(body, "No database open") {
		t.Errorf("fel utskrift utan databas: %q", body)
	}
}

// Hogia Hemekonomi har även Varje vecka och Varje tertial.
func TestFastaPerioderSomHemeko(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ hurofta, want string }{
		{"Varje vecka", "2021-02-07"},
		{"Varannan vecka", "2021-02-14"},
		{"Varje tertial", "2021-05-31"},
		{"varje tertial", "2021-05-31"},
	} {
		got, err := nextFixedDate("2021-01-31", tc.hurofta)
		if err != nil || got != tc.want {
			t.Errorf("nextFixedDate(2021-01-31, %q) = %q, %v; förväntade %q", tc.hurofta, got, err, tc.want)
		}
	}
	if got := periodNames(fixedUtgift); strings.Contains(strings.Join(got, ","), "vecka") {
		t.Errorf("veckovis ska inte finnas för utgifter: %v", got)
	}
	if got := strings.Join(periodNames(fixedInkomst), ","); !strings.Contains(got, "Varannan vecka") || strings.Contains(got, "Varje vecka") {
		t.Errorf("inkomster ska ha varannan vecka men inte varje vecka: %v", got)
	}
	if got := periodOptions("Månadsvis", fixedUtgift); got[0] != "Månadsvis" {
		t.Errorf("okänt sparat värde ska visas först: %v", got)
	}
}

// En fast utgift som passerat sitt slutdatum (TillDatum) ska inte registreras.
func TestFastTransaktionTillDatum(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrslut")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad")
	if _, err := db.Exec("UPDATE Överföringar SET TillDatum = '2021-02-28' WHERE Löpnr = 1"); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, true, false} {
		if n := GetCountPendingÖverföringar(db, "2021-12-31"); (n == 1) != want {
			t.Errorf("varv %d: väntande %d, förväntade %v", i, n, want)
		}
		err := registreraFastTransaktion(db, 1)
		if (err == nil) != want {
			t.Errorf("varv %d: registrering gav %v, förväntade lyckad=%v", i, err, want)
		}
	}
	if n := antalTransaktioner(db); n != 2 {
		t.Errorf("förväntade 2 registrerade transaktioner, fick %d", n)
	}
	if fixedEnded("2021-03-31", "---") || fixedEnded("2021-03-31", "") {
		t.Error("--- och tomt betyder inget slutdatum")
	}
}

// Fasta inkomster registreras med Typ "Fast Inkomst" som i Hogia Hemekonomi, och
// räkningar (Rakning J) som vanliga fasta utgifter.
func TestFastTransaktionTyper(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrtyp")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastInkomst(db, "Lön", "Plånboken", "Gemensamt", "---", decimal.NewFromInt(100), "2021-01-25", "Varje månad")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad")
	_, _ = db.Exec("UPDATE Överföringar SET Rakning = 'J' WHERE Löpnr = 2")
	for id, want := range map[int]string{1: "Fast Inkomst", 2: "Fast Utgift"} {
		if err := registreraFastTransaktion(db, id); err != nil {
			t.Fatal(err)
		}
		var typ string
		_ = db.QueryRow("SELECT Typ FROM Transaktioner ORDER BY Löpnr DESC").Scan(&typ)
		if typ != want {
			t.Errorf("#%d registrerades som %q, förväntade %q", id, typ, want)
		}
	}
	if s := saldoKonto(db, "Plånboken", ""); !s.Equal(decimal.NewFromInt(99)) {
		t.Errorf("saldo %v, förväntade 99", s)
	}

	rec := httptest.NewRecorder()
	showFastaTransaktioner(rec, db, true)
	body := rec.Body.String()
	for _, want := range []string{`action="/editfastink"`, `action="/editfastutg"`, "Fast Utgift (räkning)"} {
		if !strings.Contains(body, want) {
			t.Errorf("saknar %q i listan: %q", want, body)
		}
	}
}

// Ändring av fast inkomst och överföring ska inte röra TillDatum och sätta Rakning N.
// Fast utgift måste ha Rakning J eller N och tomt TillDatum blir "---".
func TestUpdateFastaRakningTillDatum(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrupd")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastInkomst(db, "Lön", "Plånboken", "Gemensamt", "---", decimal.NewFromInt(100), "2021-01-25", "Varje månad")
	_ = skapaFastOverforing(db, "Plånboken", "Sparkonto", "Gemensamt", decimal.NewFromInt(5), "2021-01-25", "Varje vecka")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad")

	if err := updateFastInkSQL(1, db, "Plånboken", "2021-02-25", "Varje tertial", "Lön", "Gemensamt", "200"); err != nil {
		t.Fatal(err)
	}
	if err := updateFastOvfSQL(2, db, "Plånboken", "Sparkonto", "2021-02-01", "Varje vecka", "Gemensamt", "6"); err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 2; id++ {
		var tilldatum, rakning string
		_ = db.QueryRow("SELECT TillDatum, Rakning FROM Överföringar WHERE Löpnr = ?", id).Scan(&tilldatum, &rakning)
		if tilldatum != "---" || rakning != "N" {
			t.Errorf("#%d: TillDatum %q Rakning %q, förväntade --- och N", id, tilldatum, rakning)
		}
	}

	if err := updateFastUtgSQL(3, db, "Plånboken", "Mack", "2021-01-31", "Varje månad", "", "Bil", "Gemensamt", "1", " "); err == nil {
		t.Error("förväntade fel när Rakning saknas")
	}
	if err := updateFastUtgSQL(3, db, "Plånboken", "Mack", "2021-01-31", "Varje månad", "", "Bil", "Gemensamt", "1", "j"); err != nil {
		t.Fatal(err)
	}
	var tilldatum, rakning string
	_ = db.QueryRow("SELECT TillDatum, Rakning FROM Överföringar WHERE Löpnr = 3").Scan(&tilldatum, &rakning)
	if tilldatum != "---" || rakning != "J" {
		t.Errorf("TillDatum %q Rakning %q, förväntade --- och J", tilldatum, rakning)
	}
}

// Formulären för fasta transaktioner skickas till sidan själv, som sparar ändringen.
// Använder globala db: inte parallell.
func TestEditFastInkFormular(t *testing.T) {
	keepGlobals(t)
	db = newTestDB(t, "ftrform")
	_ = skapaFastInkomst(db, "Lön", "Plånboken", "Gemensamt", "---", decimal.NewFromInt(100), "2021-01-25", "Varje månad")

	req := httptest.NewRequest("POST", "/editfastink", strings.NewReader("transtyp=FastTrans&transid=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	editfastink(rec, req, db)
	body := rec.Body.String()
	for _, want := range []string{`action="/editfastink"`, `<option selected value="Varje månad">`, `value="Varje tertial"`} {
		if !strings.Contains(body, want) {
			t.Errorf("saknar %q i formuläret: %q", want, body)
		}
	}
	if strings.Contains(body, "Varje vecka") || strings.Contains(body, "rakning") {
		t.Errorf("inkomst ska inte ha veckovis eller räkning: %q", body)
	}

	form := "toAcc=Plånboken&date=2021-03-25&hurofta=Varje+kvartal&what=Lön&who=Gemensamt&amount=150&lopnr=1&action=update"
	req = httptest.NewRequest("POST", "/editfastink", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if msg := r_e_fastink(req, db); msg != "" {
		t.Fatal(msg)
	}
	ft := hämtaFastTransaktion(db, 1)
	if ft.HurOfta != "Varje kvartal" || ft.fromAcc != "---" {
		t.Errorf("sparades inte rätt: %+v", ft)
	}
}

// Hogia Hemekonomi känner igen en fast överföring på att Kontrollnr är NULL, och
// numrerar fasta inkomster och utgifter i följd (testat i Hemeko.exe).
func TestFastaKontrollnrSomHemeko(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrkontr")
	_ = skapaPlats(db, "Mack", "", false, "")
	if err := skapaFastInkomst(db, "Lön", "Plånboken", "Gemensamt", "---", decimal.NewFromInt(100), "2021-01-25", "Varje månad"); err != nil {
		t.Fatal(err)
	}
	if err := skapaFastOverforing(db, "Plånboken", "Sparkonto", "Gemensamt", decimal.NewFromInt(5), "2021-01-25", "Varje månad"); err != nil {
		t.Fatal(err)
	}
	if err := skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad"); err != nil {
		t.Fatal(err)
	}
	// En gammal överföring från wHHEK med Kontrollnr 1 rättas när den sparas.
	if _, err := db.Exec("UPDATE Överföringar SET Kontrollnr = 1 WHERE Löpnr = 2"); err != nil {
		t.Fatal(err)
	}
	if err := updateFastOvfSQL(2, db, "Plånboken", "Sparkonto", "2021-01-25", "Varje månad", "Gemensamt", "5"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]string{1: "1", 2: "NULL", 3: "2"} {
		var k sql.NullInt64
		if err := db.QueryRow("SELECT Kontrollnr FROM Överföringar WHERE Löpnr = ?", id).Scan(&k); err != nil {
			t.Fatal(err)
		}
		got := "NULL"
		if k.Valid {
			got = strconv.FormatInt(k.Int64, 10)
		}
		if got != want {
			t.Errorf("#%d: Kontrollnr %s, förväntade %s", id, got, want)
		}
	}
}

// En rad med Kontrollnr NULL (överföring från Hogia Hemekonomi) får inte göra att
// TillDatum och Rakning läses fel för raden, och en rad efter den med passerat
// slutdatum ska inte visas som att den ska registreras.
func TestFastaKontrollnrNullLasesRatt(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "ftrnull")
	_ = skapaPlats(db, "Mack", "", false, "")
	_ = skapaFastUtgift(db, "TV", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad")
	_ = skapaFastOverforing(db, "Plånboken", "Sparkonto", "Gemensamt", decimal.NewFromInt(5), "2021-01-25", "Varje månad")
	_ = skapaFastUtgift(db, "Bil", "Plånboken", "Gemensamt", "Mack", decimal.NewFromInt(1), "2021-01-31", "Varje månad")
	if _, err := db.Exec("UPDATE Överföringar SET TillDatum = '2020-12-31', Rakning = 'J' WHERE Löpnr = 1"); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	showFastaTransaktioner(rec, db, true)
	body := rec.Body.String()
	if strings.Count(body, "2020-12-31") != 1 || strings.Count(body, "(räkning)") != 1 {
		t.Errorf("TillDatum/Rakning från rad 1 följer med till andra rader: %q", body)
	}
	if n := GetCountPendingÖverföringar(db, "2021-02-01"); n != 2 {
		t.Errorf("förväntade 2 att registrera, fick %d", n)
	}
	ft := hämtaFastTransaktion(db, 2)
	if ft.vernum != 0 || ft.toAcc != "Sparkonto" {
		t.Errorf("fel vid läsning av överföring: %+v", ft)
	}
}
