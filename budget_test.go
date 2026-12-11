//-*- coding: utf-8 -*-

package main

import (
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/shopspring/decimal" // MIT License
)

func TestBudgetTomMDB1(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "bdg1")
	if db == nil {
		t.Fatal("Ingen databas.")
	}

	// Denna testen
	antal := antalBudgetposter(db)

	if antal != 34 {
		t.Error("Antal Budgetrader != 34:", antal)
	} else {
		t.Log("Antal budgetrader ok.")
	}

	// loopa över listan med budgettyper och kolla:
	// QUERY = select typ, inkomst from budget order by inkomst, typ
	typdata := [34 * 2]string{
		"Arbetslöshetsersättning", "J",
		"Barnbidrag", "J",
		"Bidragsförskott", "J",
		"Bostadsbidrag", "J",
		"Föräldrapenning", "J",
		"Lön efter skatt", "J",
		"Pension", "J",
		"Sjukpenning", "J",
		"Studiestöd", "J",
		"Underhållsbidrag", "J",
		"Utbildningsbidrag", "J",
		"Övriga inkomster", "J",
		"Amorteringar", "N",
		"Arbetslunch", "N",
		"Barnomsorg", "N",
		"Bil", "N",
		"Bostad/hyra utan lån och ränta", "N",
		"Bostadslån och ränta", "N",
		"Dagstidning, Tel, TV-licens", "N",
		"Fackavgifter", "N",
		"Förbrukn.varor", "N",
		"Hemförsäkring", "N",
		"Hushålls-el", "N",
		"Hygien", "N",
		"Kläder och skor", "N",
		"Kollektiva resor", "N",
		"Lek och fritid", "N",
		"Livsmedel", "N",
		"Läkare/tandläkare/medicin", "N",
		"Möbler, husgeråd, TV, radio", "N",
		"Räntor", "N",
		"Underhåll till barn", "N",
		"Övriga utg.-lån", "N",
		"Övriga utgifter", "N",
	}
	budgetposter := getAllBudgetposter(db)

	for i, s := range budgetposter {
		if (typdata[i*2] == s[0]) &&
			(typdata[i*2+1] == s[1]) {
			t.Log("Budgetpost ok. ", typdata[i*2])
		} else {
			t.Error("Budgetpost stämmer inte överens:", typdata[i*2], s[0], typdata[i*2+1], s[1])
		}
	}
}

func TestBudgetUppdateraDecimal(t *testing.T) {
	t.Parallel()
	db := newTestDB(t, "bdg2")
	var lopnr int
	if err := db.QueryRow("SELECT Löpnr FROM Budget WHERE Typ = 'Livsmedel'").Scan(&lopnr); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"Typ": {"Livsmedel"}, "Inkomst": {"N"}, "HurOfta": {"1"}, "StartMånad": {"Jan"},
		"Jan": {"100.50"}, "Feb": {"1 000,25"}}
	for _, m := range []string{"Mar", "Apr", "Maj", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dec"} {
		form.Set(m, "0")
	}
	req := httptest.NewRequest("POST", "/budget", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := req.ParseForm(); err != nil {
		t.Fatal(err)
	}
	if _, err := updateBudget(lopnr, req, db); err != nil {
		t.Fatal(err)
	}
	if got, want := getKatYearSum(db, "Livsmedel"), decimal.RequireFromString("1100.75"); !got.Equal(want) {
		t.Errorf("årssumma: förväntade %s, fick %s", want, got)
	}

	if JetDBSupport && dbdecimaldot {
		return // Med decimalpunkt i Windows tolkar Access '50,25' som 5025. Gamla kommatecken fanns bara i SQLite.
	}

	// Så sparade updateBudget tidigare belopp i SQLite: ska läsas utan krasch.
	if _, err := db.Exec("UPDATE Budget SET Mar = '50,25' WHERE Löpnr = ?", lopnr); err != nil {
		t.Fatal(err)
	}
	if got, want := getKatYearSum(db, "Livsmedel"), decimal.RequireFromString("1151"); !got.Equal(want) {
		t.Errorf("årssumma med gammalt kommatecken: förväntade %s, fick %s", want, got)
	}
}

func postBudget(t *testing.T, form url.Values) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/budget", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	hanteraBudget(rec, req)
	return rec.Body.String()
}

// Använder globala db: inte parallell.
func TestBudgetNyPost(t *testing.T) {
	keepGlobals(t)
	db = newTestDB(t, "bdg3")
	före := antalBudgetposter(db)

	body := postBudget(t, url.Values{"action": {"addform"}})
	if !strings.Contains(body, "Ny budgetpost") || !strings.Contains(body, `value="add"`) || strings.Contains(body, "Okänd åtgärd") {
		t.Fatalf("formulär för ny post saknas: %s", body)
	}

	form := url.Values{"action": {"add"}, "Typ": {"Husdjur"}, "Inkomst": {"N"}, "HurOfta": {"1"}, "StartMånad": {"1"},
		"Jan": {"250,50"}, "Dec": {"1 000"}}
	body = postBudget(t, form)
	if !strings.Contains(body, "Budgetpost Husdjur tillagd.") {
		t.Fatalf("posten lades inte till: %s", body)
	}
	if got := antalBudgetposter(db); got != före+1 {
		t.Errorf("antal budgetposter %d, förväntade %d", got, före+1)
	}
	if got, want := getKatYearSum(db, "Husdjur"), decimal.RequireFromString("1250.5"); !got.Equal(want) {
		t.Errorf("årssumma %s, förväntade %s", got, want)
	}

	// Samma Typ igen: fel, och formuläret visas igen med det som skrevs.
	body = postBudget(t, form)
	if !strings.Contains(body, "finns redan") || !strings.Contains(body, `value="Husdjur"`) {
		t.Errorf("förväntade fel om dubblett: %s", body)
	}
	// Felaktiga värden: inget läggs till.
	body = postBudget(t, url.Values{"action": {"add"}, "Typ": {"Resor"}, "Inkomst": {"X"}, "HurOfta": {"1"}, "StartMånad": {"1"}})
	if !strings.Contains(body, "lades inte till") {
		t.Errorf("förväntade valideringsfel: %s", body)
	}
	if got := antalBudgetposter(db); got != före+1 {
		t.Errorf("antal budgetposter %d efter felaktiga försök, förväntade %d", got, före+1)
	}
}

// Använder globala db: inte parallell.
func TestBudgetRedigeraDubblett(t *testing.T) {
	keepGlobals(t)
	db = newTestDB(t, "bdg4")
	var lopnr int
	if err := db.QueryRow("SELECT Löpnr FROM Budget WHERE Typ = 'Bil'").Scan(&lopnr); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"action": {"update"}, "lopnr": {strconv.Itoa(lopnr)}, "Typ": {"Livsmedel"}, "Inkomst": {"N"},
		"HurOfta": {"1"}, "StartMånad": {"1"}, "Jan": {"123"}}

	// Byta namn till en annan posts Typ: fel, formuläret visas igen.
	body := postBudget(t, form)
	if !strings.Contains(body, "finns redan en budgetpost Livsmedel") || !strings.Contains(body, `value="update"`) || !strings.Contains(body, `value="123"`) {
		t.Errorf("förväntade fel om dubblett med formuläret kvar: %s", body)
	}
	var antal int
	if err := db.QueryRow("SELECT COUNT(*) FROM Budget WHERE Typ = 'Bil'").Scan(&antal); err != nil || antal != 1 {
		t.Errorf("Bil ska finnas kvar: %d %v", antal, err)
	}

	// Behålla sin egen Typ går bra.
	form.Set("Typ", "Bil")
	if body := postBudget(t, form); !strings.Contains(body, "Budgetpost Bil uppdaterad.") {
		t.Errorf("uppdatering med samma Typ misslyckades: %s", body)
	}
	if got := getKatYearSum(db, "Bil"); !got.Equal(decimal.RequireFromString("123")) {
		t.Errorf("årssumma Bil %s, förväntade 123", got)
	}
}
