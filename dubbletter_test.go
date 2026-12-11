//-*- coding: utf-8 -*-

package main

import (
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shopspring/decimal" // MIT License
)

func lopnrFor(t *testing.T, db *sql.DB, query, namn string) int {
	t.Helper()
	var lopnr int
	if err := db.QueryRow(query, namn).Scan(&lopnr); err != nil {
		t.Fatal(err)
	}
	return lopnr
}

// En ny SQLite-databas ska ha de unika indexen från Hogias schema.
func TestInitiateDBIndex(t *testing.T) {
	t.Parallel()
	if JetDBSupport {
		t.Skip("gäller SQLite")
	}
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := InitiateDB(db); err != nil {
		t.Fatal(err)
	}

	var antal int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name LIKE 'idx%'`).Scan(&antal); err != nil {
		t.Fatal(err)
	}
	förväntat := 0
	for _, ix := range dbIndexLista {
		if !(len(ix.Kolumner) == 1 && ix.Kolumner[0] == "Löpnr") {
			förväntat++
		}
	}
	if antal != förväntat {
		t.Errorf("%d index, förväntade %d", antal, förväntat)
	}

	for _, stmt := range []string{
		`INSERT INTO Konton (Benämning) VALUES ('Plånboken')`,
		`INSERT INTO Platser (Namn) VALUES ('ICA'), ('ICA')`,
		`INSERT INTO Budget (Typ) VALUES ('Livsmedel')`,
		`INSERT INTO DtbVer (VerNum) VALUES ('3.01')`,
		`INSERT INTO BetalKonton (Konto) VALUES ('A'), ('A')`,
	} {
		if _, err := db.Exec(stmt); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
			t.Errorf("%s: förväntade UNIQUE-fel, fick %v", stmt, err)
		}
	}

	// En komplett databas ska inte ändras.
	r, err := kompletteraDB(db, false)
	if err != nil || len(r.Ändringar) != 0 || len(r.Varningar) != 0 {
		t.Errorf("komplett databas ändrades: %+v %v", r, err)
	}
}

func TestKontoDubblett(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "dub1")
	if err := addKonto("Lönekonto", decimal.Zero, "Jan", db); err != nil {
		t.Fatal(err)
	}
	if err := addKonto("Lönekonto", decimal.Zero, "Jan", db); err == nil || !strings.Contains(err.Error(), "finns redan") {
		t.Errorf("dubblett av konto: %v", err)
	}
	if n := antalKonton(db); n != 2 { // Plånboken + Lönekonto
		t.Errorf("antal konton %d, förväntade 2", n)
	}

	lopnr := lopnrFor(t, db, `SELECT Löpnr FROM Konton WHERE Benämning = ?`, "Lönekonto")
	if msg := updateKonto(lopnr, "Plånboken", "0", "Jan", db); !strings.Contains(msg, "finns redan") {
		t.Errorf("byta namn till befintligt konto: %s", msg)
	}
	if msg := updateKonto(lopnr, "Lönekonto", "100", "Feb", db); !strings.Contains(msg, "uppdaterad") {
		t.Errorf("uppdatera med samma namn: %s", msg)
	}
}

func TestPlatsDubblettUppdatera(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "dub2")
	for _, namn := range []string{"ICA", "Coop"} {
		if err := skapaPlats(db, namn, "", false, ""); err != nil {
			t.Fatal(err)
		}
	}
	lopnr := lopnrFor(t, db, `SELECT Löpnr FROM Platser WHERE Namn = ?`, "Coop")
	if err := updatePlats(db, lopnr, "ICA", " ", "", " "); err == nil {
		t.Error("byta namn till befintlig plats gav inget fel")
	}
	if err := updatePlats(db, lopnr, "Coop", "123-4", "", " "); err != nil {
		t.Errorf("uppdatera med samma namn: %v", err)
	}
}

func TestPersonDubblettUppdatera(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "dub3")
	if err := skapaPerson(db, "Anna", 1980, "Kvinna"); err != nil {
		t.Fatal(err)
	}
	lopnr := lopnrFor(t, db, `SELECT Löpnr FROM Personer WHERE Namn = ?`, "Anna")

	rec := httptest.NewRecorder()
	updatePerson(rec, lopnr, "Gemensamt", "1980", "Kvinna", db)
	if !strings.Contains(rec.Body.String(), "finns redan") {
		t.Errorf("byta namn till befintlig person: %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	updatePerson(rec, lopnr, "Anna", "1981", "Kvinna", db)
	if !strings.Contains(rec.Body.String(), "uppdaterad") {
		t.Errorf("uppdatera med samma namn: %s", rec.Body.String())
	}
}
