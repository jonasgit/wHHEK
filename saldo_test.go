package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// sparatSaldo är Konton.Saldo för kontot.
func sparatSaldo(t *testing.T, konto string) decimal.Decimal {
	t.Helper()
	var s []byte
	if err := db.QueryRow("SELECT Saldo FROM Konton WHERE Benämning = ?", konto).Scan(&s); err != nil {
		t.Fatal(err)
	}
	d, err := decimal.NewFromString(SanitizeAmountb(s))
	if err != nil {
		t.Fatalf("saldo %q: %v", s, err)
	}
	return d
}

// kollaSaldon kontrollerar att det sparade saldot är det förväntade och
// stämmer med det beräknade.
func kollaSaldon(t *testing.T, när string, förväntat map[string]int64) {
	t.Helper()
	for konto, v := range förväntat {
		sparat, beräknat := sparatSaldo(t, konto), saldoKonto(db, konto, "")
		if !sparat.Equal(decimal.NewFromInt(v)) || !beräknat.Equal(decimal.NewFromInt(v)) {
			t.Errorf("%s: %s sparat %s, beräknat %s, förväntat %d", när, konto, sparat, beräknat, v)
		}
	}
}

func saldoDB(t *testing.T, namn string) {
	t.Helper()
	keepGlobals(t)
	db = newTestDB(t, namn)
	_ = addKonto("Lönekonto", decimal.NewFromInt(1000), "Jan", db)
	_ = addKonto("Sparkonto", decimal.NewFromInt(0), "Jan", db)
	_ = skapaPlats(db, "Mack", "", false, "")
}

// Att ändra eller radera en transaktion räknar om saldot för de konton den
// gällde före och efter ändringen.
// Använder globala db: inte parallell.
func TestSaldoNarTransaktionAndrasOchRaderas(t *testing.T) {
	saldoDB(t, "saldoandra")
	addTransaktionUttag(db, "Lönekonto", "2026-12-01", "Gemensamt", decimal.NewFromInt(300), "")
	kollaSaldon(t, "efter uttag", map[string]int64{"Lönekonto": 700, "Plånboken": 300})

	_ = updateTransactionSQL(1, db, "Lönekonto", "Plånboken", "Uttag", "2026-12-01", "---", "Gemensamt", "50", false, "")
	kollaSaldon(t, "efter nytt belopp", map[string]int64{"Lönekonto": 950, "Plånboken": 50})

	// Flytta transaktionen till ett annat konto.
	_ = updateTransactionSQL(1, db, "Sparkonto", "Plånboken", "Uttag", "2026-12-01", "---", "Gemensamt", "50", false, "")
	kollaSaldon(t, "efter byte av konto", map[string]int64{"Lönekonto": 1000, "Sparkonto": -50, "Plånboken": 50})

	body := postFast(t, transactions, "/transactions", url.Values{"action": {"radera"}, "lopnr": {"1"}})
	if !strings.Contains(body, "Transaktion med löpnr 1 raderad") {
		t.Errorf("raderades inte: %s", body)
	}
	kollaSaldon(t, "efter radering", map[string]int64{"Lönekonto": 1000, "Sparkonto": 0, "Plånboken": 0})
}

// Inköp: platsen är inget konto och hoppas över när saldot räknas om.
// Använder globala db: inte parallell.
func TestSaldoInkopMedPlats(t *testing.T) {
	saldoDB(t, "saldoinkop")
	addTransaktionInköp(db, "Lönekonto", "Mack", "2026-12-01", "Bil", "Gemensamt", decimal.NewFromInt(200), "", false)
	_ = updateTransactionSQL(1, db, "Lönekonto", "Mack", "Inköp", "2026-12-01", "Bil", "Gemensamt", "250", false, "")
	kollaSaldon(t, "efter ändrat inköp", map[string]int64{"Lönekonto": 750})
}

// Ett ändrat startsaldo ändrar kontots saldo.
// Använder globala db: inte parallell.
func TestSaldoNarStartsaldoAndras(t *testing.T) {
	saldoDB(t, "saldostart")
	addTransaktionUttag(db, "Lönekonto", "2026-12-01", "Gemensamt", decimal.NewFromInt(300), "")
	lopnr := hämtakontoID(db, "Lönekonto")
	if msg := updateKonto(lopnr, "Lönekonto", "1500", "Jan", db); !strings.Contains(msg, "uppdaterad") {
		t.Fatal(msg)
	}
	kollaSaldon(t, "efter nytt startsaldo", map[string]int64{"Lönekonto": 1200})
}

// Knappen Räkna om saldon rättar saldon som blivit fel och säger vilka.
// Använder globala db: inte parallell.
func TestRaknaOmSaldon(t *testing.T) {
	saldoDB(t, "saldoknapp")
	addTransaktionUttag(db, "Lönekonto", "2026-12-01", "Gemensamt", decimal.NewFromInt(300), "")
	// Som efter en ändring i en äldre version av wHHEK.
	if _, err := db.Exec(`UPDATE Konton SET Saldo = 123 WHERE Benämning = 'Lönekonto'`); err != nil {
		t.Fatal(err)
	}

	body := postFast(t, hanterakonton, "/konton", nil)
	if !strings.Contains(body, `value="raknaom"`) || !strings.Contains(body, "Räkna om saldon") {
		t.Errorf("knappen saknas: %s", body)
	}

	body = postFast(t, hanterakonton, "/konton", url.Values{"action": {"raknaom"}})
	if !strings.Contains(body, "Ändrade saldon: Lönekonto (123,00 blev 700,00).") {
		t.Errorf("fel meddelande: %s", body)
	}
	kollaSaldon(t, "efter omräkning", map[string]int64{"Lönekonto": 700, "Plånboken": 300, "Sparkonto": 0})

	body = postFast(t, hanterakonton, "/konton", url.Values{"action": {"raknaom"}})
	if !strings.Contains(body, "Alla saldon stämde redan.") {
		t.Errorf("fel meddelande andra gången: %s", body)
	}
}
