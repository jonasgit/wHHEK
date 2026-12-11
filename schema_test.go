//-*- coding: utf-8 -*-

package main

import (
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func mustExec(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func harKolumn(t *testing.T, db *sql.DB, table, kolumn string) bool {
	t.Helper()
	kolumner, finns, err := tabellensKolumner(db, table)
	if err != nil || !finns {
		t.Fatalf("tabellen %s: finns=%v %v", table, finns, err)
	}
	for _, k := range kolumner {
		if strings.EqualFold(k, kolumn) {
			return true
		}
	}
	return false
}

func räknaRader(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM [" + table + "]").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// En ny databas (TOMDB.MDB för Access, InitiateDB för SQLite) är komplett.
// Saknade delar läggs till, och dubbletter som hindrar ett unikt index
// rapporteras som varning.
func TestKompletteraDB(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "schema1")
	jet := JetDBSupport

	r, err := kompletteraDB(db, jet)
	if err != nil || len(r.Ändringar) != 0 || len(r.Varningar) != 0 {
		t.Fatalf("ny databas är inte komplett: %+v %v", r, err)
	}

	dropIndex := func(sqliteNamn, jetNamn, table string) string {
		if jet {
			return "DROP INDEX [" + jetNamn + "] ON [" + table + "]"
		}
		return "DROP INDEX [" + sqliteNamn + "]"
	}
	mustExec(t, db,
		"DROP TABLE [BetalKonton]",
		"ALTER TABLE [Konton] DROP COLUMN [SaldoArsskifte]",
		dropIndex("idxKontonBenämning", "idxBenämning", "Konton"),
		dropIndex("idxPlatserNamn", "idxNamn", "Platser"),
		"INSERT INTO [Platser] ([Namn]) VALUES ('ICA')",
		"INSERT INTO [Platser] ([Namn]) VALUES ('ICA')",
		"DELETE FROM [DtbVer]",
	)

	r, err = kompletteraDB(db, jet)
	if err != nil {
		t.Fatal(err)
	}
	allt := strings.Join(r.Ändringar, "\n")
	indexÄndring := "Indexet idxKontonBenämning skapades"
	if jet {
		indexÄndring = "Indexet idxBenämning på Konton skapades"
	}
	for _, want := range []string{"Tabellen BetalKonton skapades", "Kolumnen Konton.SaldoArsskifte lades till",
		indexÄndring, "Startdata (1 rader) lades in i DtbVer"} {
		if !strings.Contains(allt, want) {
			t.Errorf("saknar %q i ändringarna:\n%s", want, allt)
		}
	}
	if len(r.Varningar) != 1 || !strings.Contains(r.Varningar[0], "dubbletter") || !strings.Contains(r.Varningar[0], "Platser") {
		t.Errorf("förväntade en varning om dubbletter i Platser: %q", r.Varningar)
	}
	if !harKolumn(t, db, "Konton", "SaldoArsskifte") || !harKolumn(t, db, "BetalKonton", "Sigillnummer") {
		t.Error("kolumner saknas fortfarande")
	}
	// Befintliga konton får ett värde i den nya kolumnen, inte NULL (som Hemeko inte klarar).
	var nollor int
	if err := db.QueryRow("SELECT COUNT(*) FROM Konton WHERE SaldoArsskifte IS NULL").Scan(&nollor); err != nil || nollor != 0 {
		t.Errorf("SaldoArsskifte är NULL i %d konton (%v)", nollor, err)
	}
	if räknaRader(t, db, "DtbVer") != 1 {
		t.Error("DtbVer saknar rad")
	}
	if getdbpw(db) != " " {
		t.Errorf("lösenord %q", getdbpw(db))
	}

	// Unikt index skapat igen: dubblett av konto nekas av databasen.
	if _, err := db.Exec("INSERT INTO [Konton] ([Benämning]) VALUES ('Plånboken')"); err == nil {
		t.Error("indexet på Konton.Benämning skapades inte")
	}
	// Den nya tabellen har Löpnr som räknas upp.
	mustExec(t, db, "INSERT INTO [BetalKonton] ([Konto]) VALUES ('A')", "INSERT INTO [BetalKonton] ([Konto]) VALUES ('B')")
	var lopnr int
	if err := db.QueryRow("SELECT MAX(Löpnr) FROM BetalKonton").Scan(&lopnr); err != nil || lopnr != 2 {
		t.Errorf("Löpnr i ny tabell: %d %v", lopnr, err)
	}

	// Andra gången: inga ändringar, samma varning tills dubbletten är borta.
	r, err = kompletteraDB(db, jet)
	if err != nil || len(r.Ändringar) != 0 || len(r.Varningar) != 1 {
		t.Errorf("andra körningen: %+v %v", r, err)
	}
	mustExec(t, db, "DELETE FROM [Platser] WHERE Löpnr = (SELECT MAX(Löpnr) FROM Platser)")
	r, err = kompletteraDB(db, jet)
	if err != nil || len(r.Ändringar) != 1 || len(r.Varningar) != 0 {
		t.Errorf("efter att dubbletten tagits bort: %+v %v", r, err)
	}
}

// En SQLite-databas utan DtbVer öppnas utan lösenordsfråga och kompletteras.
// Använder globala db: inte parallell.
func TestAktiveraDBUtanDtbVer(t *testing.T) {
	if JetDBSupport {
		t.Skip("gäller SQLite")
	}
	keepGlobals(t)
	filename := filepath.Join(t.TempDir(), "gammal.db")
	conn, err := sql.Open("sqlite3", filename)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := InitiateDB(conn); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, "DROP TABLE DtbVer", "DROP INDEX idxTransaktionerDatum")

	if pwd := getdbpw(conn); pwd != " " {
		t.Fatalf("lösenord utan DtbVer: %q", pwd)
	}
	aktiveraDB(conn)
	if len(schemaRapport.Varningar) != 0 || len(schemaRapport.Ändringar) != 4 { // tabell, startdata, 2 index
		t.Errorf("rapport: %+v", schemaRapport)
	}

	rec := httptest.NewRecorder()
	generateSummary(rec, httptest.NewRequest("GET", "/summary", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "Databasen saknade delar") || !strings.Contains(body, "Tabellen DtbVer skapades.") {
		t.Errorf("startsidan visar inte rapporten: %s", body)
	}
}

// Belopp som äldre versioner sparade som text i SQLite görs om till tal.
func TestBeloppTillTal(t *testing.T) {
	t.Parallel()
	if JetDBSupport {
		t.Skip("gäller SQLite")
	}
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "belopp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := InitiateDB(db); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"50,25", "1 000,50", "", "100", "abc"} {
		mustExec(t, db, "INSERT INTO Transaktioner (Typ, Belopp) VALUES ('Inköp', '"+b+"')")
	}
	mustExec(t, db, "UPDATE Konton SET Saldo = '-42,30'")

	r, err := kompletteraDB(db, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Ändringar) != 2 || !strings.Contains(r.Ändringar[0], "3 belopp i Transaktioner.Belopp") ||
		!strings.Contains(r.Ändringar[1], "1 belopp i Konton.Saldo") {
		t.Errorf("ändringar: %q", r.Ändringar)
	}
	if len(r.Varningar) != 1 || !strings.Contains(r.Varningar[0], `"abc"`) {
		t.Errorf("varningar: %q", r.Varningar)
	}

	var text int
	var summa float64
	if err := db.QueryRow("SELECT COUNT(*) FROM Transaktioner WHERE typeof(Belopp) = 'text'").Scan(&text); err != nil || text != 1 {
		t.Errorf("belopp kvar som text: %d %v", text, err)
	}
	if err := db.QueryRow("SELECT SUM(Belopp) FROM Transaktioner WHERE Belopp <> 'abc'").Scan(&summa); err != nil || summa != 1150.75 {
		t.Errorf("summa %v, förväntade 1150.75 (%v)", summa, err)
	}
	var saldo float64
	if err := db.QueryRow("SELECT Saldo FROM Konton").Scan(&saldo); err != nil || saldo != -42.3 {
		t.Errorf("saldo %v (%v)", saldo, err)
	}

	// Andra gången finns inget att göra om, men varningen står kvar.
	r, err = kompletteraDB(db, false)
	if err != nil || len(r.Ändringar) != 0 || len(r.Varningar) != 1 {
		t.Errorf("andra körningen: %+v %v", r, err)
	}
}
