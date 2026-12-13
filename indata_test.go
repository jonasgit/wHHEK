//-*- coding: utf-8 -*-

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// En för stor förfrågan ger fel i stället för att läsas in i minnet.
func TestLimitRequestBody(t *testing.T) {
	t.Parallel()
	var parsed bool
	h := limitRequestBody(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		parsed = parseFormOrFail(w, req)
	}))

	// Content-Length anger för mycket: avvisas direkt.
	body := "a=" + strings.Repeat("x", maxRequestBody)
	req := httptest.NewRequest("POST", "/konton", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge || parsed {
		t.Errorf("stor förfrågan: status %d, parsed %v", rec.Code, parsed)
	}

	// Okänd längd (chunked): MaxBytesReader stoppar läsningen.
	req = httptest.NewRequest("POST", "/konton", strings.NewReader(body))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || parsed || !strings.Contains(rec.Body.String(), "för stort") {
		t.Errorf("chunked förfrågan: status %d, parsed %v, svar %q", rec.Code, parsed, rec.Body.String())
	}

	// Ett vanligt formulär går igenom.
	req = httptest.NewRequest("POST", "/konton", strings.NewReader("a=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !parsed {
		t.Errorf("litet formulär: status %d", rec.Code)
	}
}

// Rader i bankens fil som är för korta eller trasiga ger ingen panic utan
// hoppas över.
func TestLäsUtdragRaderTrasigaRader(t *testing.T) {
	t.Parallel()
	records := [][]string{
		{"rubrik"},
		{"2026-01-05", "", "", "", "", "", "", "", "-12,50"}, // rad 2: ok
		{"2026-01-06"}, // rad 3: belopp saknas
		{},             // rad 4: tom
		{"inget datum", "", "", "", "", "", "", "", "5"},  // rad 5: datum fel
		{"2026-01-07", "", "", "", "", "", "", "", "100"}, // rad 6: ok
	}
	rader, fel := läsUtdragRader(records, "lunarcsv")
	if len(rader) != 2 || rader[0].radnr != 1 || rader[0].amount.String() != "-12.5" || rader[1].radnr != 5 {
		t.Errorf("rader = %+v", rader)
	}
	if got := fmt.Sprint(fel); got != "[3 4 5]" {
		t.Errorf("felrader = %v", fel)
	}
	first, last := utdragDatumIntervall(rader)
	if first.Format("2006-01-02") != "2026-01-05" || last.Format("2006-01-02") != "2026-01-07" {
		t.Errorf("intervall %v – %v", first, last)
	}

	// Alla filtyper klarar tomma rader.
	for _, typ := range acccompFileTypes {
		rader, _ := läsUtdragRader([][]string{{}, {}, {}, {}, {}, {}, {"x"}}, typ)
		if len(rader) != 0 {
			t.Errorf("%s: %d rader ur tomma rader", typ, len(rader))
		}
	}
}

func TestParsedateSweTrasigt(t *testing.T) {
	t.Parallel()
	if got := parsedateSwe("29 feb 2024").Format("2006-01-02"); got != "2024-02-29" {
		t.Errorf("giltigt datum = %s", got)
	}
	for _, in := range []string{"", "29", "29 feb", "x feb 2024", "29 xyz 2024", "0 jan 2024", "1 jan 2024 extra"} {
		if got := parsedateSwe(in); !got.Equal(time.Unix(0, 0)) {
			t.Errorf("parsedateSwe(%q) = %v, vill ha fel", in, got)
		}
	}
}

// Löpnr och schemalagt datum måste finnas på varje rad i registreringsformuläret.
func TestRegistreraKräverDoldaFält(t *testing.T) {
	regDB(t, "fregdolda")
	lista, err := väntandeTillfällen(db, "2026-11-02")
	if err != nil || len(lista) == 0 {
		t.Fatal(err, len(lista))
	}
	for _, fält := range []string{"l", "s"} {
		form := regForm(lista, nil)
		form.Del(fält + "0")
		if _, err := postReg(t, form); err == nil || !strings.Contains(err.Error(), "Rad 1") {
			t.Errorf("utan %s0: fel %v", fält, err)
		}
	}
	form := regForm(lista, map[int]map[string]string{0: {"l": "-3"}})
	if _, err := postReg(t, form); err == nil {
		t.Error("negativt löpnr godtogs")
	}
	if got := transaktionerText(t); got != "" {
		t.Errorf("registrerades trots fel: %s", got)
	}
}
