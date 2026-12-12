package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// Ett fel i en handler ska visas i svaret, inte avsluta programmet.
func TestRecoverPanics(t *testing.T) {
	h := recoverPanics(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		panic("databasen är låst")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if body := rec.Body.String(); !strings.Contains(body, "Ett fel inträffade: databasen är låst") {
		t.Errorf("felet visas inte: %q", body)
	}
}

// Redigera en transaktion som inte finns (t.ex. redan raderad) ger ett meddelande.
// Använder globala db: inte parallell.
func TestEditformTransaktionFinnsInte(t *testing.T) {
	keepGlobals(t)
	db = newTestDB(t, "editform404")
	body := postFast(t, r_e_transaction, "/r/e/transaction", url.Values{"action": {"editform"}, "lopnr": {"999"}})
	if !strings.Contains(body, "Transaktion med löpnr 999 finns inte") {
		t.Errorf("fel svar: %q", body)
	}
}

// Årsresultat och månadsutdrag fungerar i en databas utan transaktioner.
// Använder globala db: inte parallell.
func TestResultatTomDatabas(t *testing.T) {
	keepGlobals(t)
	db = newTestDB(t, "tomres")
	_ = addKonto("Lönekonto", decimal.NewFromInt(0), "Jan", db)
	for _, tc := range []struct {
		h    http.HandlerFunc
		path string
		want string
	}{
		{hanteraYResult, "/yresult", "Årsresultat"},
		{monthly, "/monthly", "Kontonamn:"},
	} {
		rec := httptest.NewRecorder()
		tc.h(rec, httptest.NewRequest("GET", tc.path, nil))
		if body := rec.Body.String(); !strings.Contains(body, tc.want) {
			t.Errorf("%s: saknar %q: %q", tc.path, tc.want, body)
		}
	}
}

// Resultatsidorna avrundar sina egna divisioner och ändrar inte
// decimal.DivisionPrecision för resten av programmet.
// Använder globala db: inte parallell.
func TestResultatAndrarInteDivisionPrecision(t *testing.T) {
	keepGlobals(t)
	db = newTestDB(t, "divprec")
	_ = addKonto("Lönekonto", decimal.NewFromInt(0), "Jan", db)
	addTransaktionUttag(db, "Lönekonto", "2026-12-01", "Gemensamt", decimal.NewFromInt(1), "")
	före := decimal.DivisionPrecision
	hanteraYResult(httptest.NewRecorder(), httptest.NewRequest("GET", "/yresult", nil))
	hanteraYBR(httptest.NewRecorder(), httptest.NewRequest("GET", "/ybr", nil))
	if decimal.DivisionPrecision != före {
		t.Errorf("DivisionPrecision ändrades från %d till %d", före, decimal.DivisionPrecision)
	}
}

// Varje rad i listorna har en egen OK-ruta, så att etiketten hör till rätt rad.
// Använder globala db: inte parallell.
func TestOKRutorUnikaPerRad(t *testing.T) {
	keepGlobals(t)
	db = newTestDB(t, "okrutor")
	_ = addKonto("Lönekonto", decimal.NewFromInt(0), "Jan", db)
	_ = addKonto("Sparkonto", decimal.NewFromInt(0), "Jan", db)
	_ = skapaPerson(db, "Anna", 1980, "Kvinna")
	_ = skapaPerson(db, "Bo", 1975, "Man")
	addTransaktionUttag(db, "Lönekonto", "2026-12-01", "Anna", decimal.NewFromInt(1), "")
	addTransaktionUttag(db, "Lönekonto", "2026-12-02", "Anna", decimal.NewFromInt(2), "")

	sidor := map[string]string{
		"transaktioner": postFast(t, htransactions, "/htransactions", url.Values{"startdate": {"2026-12-01"}, "enddate": {"2027-01-01"}}),
		"personer":      postFast(t, hanterapersoner, "/personer", nil),
		"konton":        postFast(t, hanterakonton, "/konton", nil),
	}
	for namn, body := range sidor {
		if strings.Contains(body, `id="OK"`) {
			t.Errorf("%s: OK-rutor utan radnummer: %s", namn, body)
		}
		for _, id := range []string{"OK1", "OK2"} {
			if !strings.Contains(body, `id="`+id+`"`) || !strings.Contains(body, `for="`+id+`"`) {
				t.Errorf("%s: saknar OK-ruta %s med etikett", namn, id)
			}
		}
	}
	if body := sidor["personer"]; strings.Contains(body, "</td></tr>") {
		t.Errorf("personer: extra </tr>: %s", body)
	}
}
