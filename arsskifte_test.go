//-*- coding: utf-8 -*-

package main

import (
	"database/sql"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

// budgetRow returnerar Jan … Dec för budgetposten typ.
func budgetRow(t *testing.T, db *sql.DB, typ string) [12]decimal.Decimal {
	t.Helper()
	var b [12][]byte
	err := db.QueryRow(`SELECT Jan,Feb,Mar,Apr,Maj,Jun,Jul,Aug,Sep,Okt,Nov,Dec FROM Budget WHERE Typ = ?`, typ).
		Scan(&b[0], &b[1], &b[2], &b[3], &b[4], &b[5], &b[6], &b[7], &b[8], &b[9], &b[10], &b[11])
	if err != nil {
		t.Fatal(err)
	}
	var ret [12]decimal.Decimal
	for i := range b {
		ret[i] = addDecStr(decimal.Zero, toUtf8(b[i]))
	}
	return ret
}

func setBudgetAll(t *testing.T, db *sql.DB, typ string, v string) {
	t.Helper()
	args := make([]any, 0, 13)
	for range monthNames {
		args = append(args, AmountStr2DBStr(v))
	}
	args = append(args, typ)
	if _, err := db.Exec(`UPDATE Budget SET `+budgetMonthsSQL()+` WHERE Typ = ?`, args...); err != nil {
		t.Fatal(err)
	}
}

func checkKontoArsskifte(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.Query(`SELECT Benämning, Saldo, SaldoArsskifte, ArsskifteManad FROM Konton`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var namn, saldo, sas, man []byte
		if err := rows.Scan(&namn, &saldo, &sas, &man); err != nil {
			t.Fatal(err)
		}
		n++
		s := addDecStr(decimal.Zero, toUtf8(saldo))
		a := addDecStr(decimal.Zero, toUtf8(sas))
		if !s.Equal(a) {
			t.Errorf("%s: SaldoArsskifte %s != Saldo %s", toUtf8(namn), a, s)
		}
		if toUtf8(man) != "Jan" {
			t.Errorf("%s: ArsskifteManad %q", toUtf8(namn), toUtf8(man))
		}
	}
	if n == 0 {
		t.Error("inga konton")
	}
}

func prepArsskifteDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	db := newTestDB(t, name)
	if err := addKonto("Lönekonto", decimal.RequireFromString("1000"), "Mar", db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE Konton SET Saldo = ?, ArsskifteManad = 'Mar' WHERE Benämning = 'Lönekonto'`,
		AmountStr2DBStr("2345.5")); err != nil {
		t.Fatal(err)
	}
	setBudgetAll(t, db, "Livsmedel", "500")
	setBudgetAll(t, db, "Bil", "300")
	for _, tr := range []struct {
		typ, datum, vad, belopp string
	}{
		{"Inköp", "2025-01-15", "Livsmedel", "100.25"},
		{"Inköp", "2025-01-20", "Livsmedel", "50"},
		{"Fast Utgift", "2025-12-31", "Livsmedel", "10"},
		{"Inköp", "2024-12-31", "Livsmedel", "999"}, // fel år
		{"Inköp", "2026-01-01", "Livsmedel", "888"}, // fel år
		{"Insättning", "2025-06-25", "Lön efter skatt", "25000"},
	} {
		addTransaktionSQL(db, tr.typ, "Lönekonto", "ICA", tr.datum, tr.vad, "Gemensamt",
			decimal.RequireFromString(tr.belopp), "")
	}
	return db
}

func TestArsskifteBudgetUtfall(t *testing.T) {
	t.Parallel()
	db := prepArsskifteDB(t, "ars1")

	res, err := utforArsskifte(db, arsskifteBudgetUtfall, 2025)
	if err != nil {
		t.Fatal(err)
	}
	if res.BudgetNollade != int64(antalBudgetposter(db)) {
		t.Errorf("nollade %d rader, förväntade %d", res.BudgetNollade, antalBudgetposter(db))
	}
	if res.BudgetUtfall != 2 {
		t.Errorf("BudgetUtfall = %d, förväntade 2", res.BudgetUtfall)
	}
	checkKontoArsskifte(t, db)

	liv := budgetRow(t, db, "Livsmedel")
	want := map[int]string{0: "150.25", 11: "10"}
	for i, v := range liv {
		w := decimal.Zero
		if s, ok := want[i]; ok {
			w = decimal.RequireFromString(s)
		}
		if !v.Equal(w) {
			t.Errorf("Livsmedel %s = %s, förväntade %s", monthNames[i], v, w)
		}
	}
	lon := budgetRow(t, db, "Lön efter skatt")
	if !lon[5].Equal(decimal.RequireFromString("25000")) {
		t.Errorf("Lön Jun = %s", lon[5])
	}
	for i, v := range budgetRow(t, db, "Bil") {
		if !v.IsZero() {
			t.Errorf("Bil %s = %s, förväntade 0", monthNames[i], v)
		}
	}
}

func TestArsskifteBudgetNoll(t *testing.T) {
	t.Parallel()
	db := prepArsskifteDB(t, "ars2")
	if _, err := utforArsskifte(db, arsskifteBudgetNoll, 0); err != nil {
		t.Fatal(err)
	}
	checkKontoArsskifte(t, db)
	for _, typ := range []string{"Livsmedel", "Bil"} {
		for i, v := range budgetRow(t, db, typ) {
			if !v.IsZero() {
				t.Errorf("%s %s = %s, förväntade 0", typ, monthNames[i], v)
			}
		}
	}
	var antal int
	if err := db.QueryRow(`SELECT COUNT(*) FROM Budget WHERE Inkomst = 'N' AND Typ = 'Bil'`).Scan(&antal); err != nil || antal != 1 {
		t.Errorf("budgetraden Bil ska finnas kvar oförändrad i övrigt: %d %v", antal, err)
	}
}

func TestArsskifteBudgetBehall(t *testing.T) {
	t.Parallel()
	db := prepArsskifteDB(t, "ars3")
	if _, err := utforArsskifte(db, arsskifteBudgetBudget, 0); err != nil {
		t.Fatal(err)
	}
	checkKontoArsskifte(t, db)
	for i, v := range budgetRow(t, db, "Bil") {
		if !v.Equal(decimal.RequireFromString("300")) {
			t.Errorf("Bil %s = %s, förväntade 300", monthNames[i], v)
		}
	}
	if _, err := utforArsskifte(db, "annat", 0); err == nil {
		t.Error("okänt budgetval ska ge fel")
	}
}

func TestParseArsskifteYear(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.Local)
	for in, want := range map[string]int{"2025": 2025, "2026": 2026, "95": 1995, " 2024 ": 2024} {
		got, err := parseArsskifteYear(in, now)
		if err != nil || got != want {
			t.Errorf("parseArsskifteYear(%q) = %d, %v; förväntade %d", in, got, err, want)
		}
	}
	for _, in := range []string{"2027", "202", "abcd", "", "-202", "20255"} {
		if _, err := parseArsskifteYear(in, now); err == nil {
			t.Errorf("parseArsskifteYear(%q) ska ge fel", in)
		}
	}
	if y := arsskifteDefaultYear(now); y != 2026 {
		t.Errorf("december: %d", y)
	}
	if y := arsskifteDefaultYear(time.Date(2027, 1, 3, 0, 0, 0, 0, time.Local)); y != 2026 {
		t.Errorf("januari: %d", y)
	}
}

func TestSakerhetskopiera(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "hem.db")
	if err := os.WriteFile(src, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 11, 14, 5, 9, 0, time.Local)
	backup, err := sakerhetskopiera(src, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "hem_20261211_140509.db"); backup != want {
		t.Errorf("filnamn %s, förväntade %s", backup, want)
	}
	if b, err := os.ReadFile(backup); err != nil || string(b) != "data" {
		t.Errorf("innehåll %q %v", b, err)
	}
	if _, err := sakerhetskopiera(src, now); err == nil {
		t.Error("befintlig kopia ska inte skrivas över")
	}
}

// Använder globala db: inte parallell.
func TestArsskifteHandler(t *testing.T) {
	keepGlobals(t)
	db = prepArsskifteDB(t, "ars4")

	rec := httptest.NewRecorder()
	hanteraArsskifte(rec, httptest.NewRequest("GET", "/arsskifte", nil))
	if body := rec.Body.String(); !strings.Contains(body, "Utför årsskiftesrutin") || !strings.Contains(body, `value="budget" checked`) {
		t.Errorf("sidan saknar formulär: %s", body)
	}

	post := func(form url.Values) string {
		req := httptest.NewRequest("POST", "/arsskifte", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		hanteraArsskifte(rec, req)
		return rec.Body.String()
	}

	if body := post(url.Values{"action": {"utfor"}, "budget": {"utfall"}, "year": {"2999"}}); !strings.Contains(body, "Ogiltigt årtal") && !strings.Contains(body, "ogiltigt årtal") {
		t.Errorf("förväntade fel om årtal: %s", body)
	}
	if !budgetRow(t, db, "Bil")[0].Equal(decimal.RequireFromString("300")) {
		t.Error("budgeten ändrades trots ogiltigt år")
	}

	body := post(url.Values{"action": {"utfor"}, "budget": {"utfall"}, "year": {"2025"}})
	if !strings.Contains(body, "Årsskiftesrutinen är klar") || strings.Contains(body, "<html") {
		t.Errorf("oväntat svar: %s", body)
	}
	if !budgetRow(t, db, "Livsmedel")[0].Equal(decimal.RequireFromString("150.25")) {
		t.Error("budgeten uppdaterades inte")
	}
	checkKontoArsskifte(t, db)
}
