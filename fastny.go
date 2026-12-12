//-*- coding: utf-8 -*-

package main

// Lägga till och ta bort fasta inkomster, utgifter och överföringar, och
// uppdatera budgeten med en ny fast inkomst eller utgift, som i Hogia
// Hemekonomi (Hushåll, Ny inkomst/Ny utgift/Ny överföring och Ta bort).

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

// fastSida beskriver sidan för en sort av fasta transaktioner. Metoderna
// används av mallarna i html/fasta.html.
type fastSida struct {
	kind    string // fixedInkomst, fixedUtgift eller fixedÖverföring
	url     string
	namn    string // t.ex. "fast utgift"
	bestämd string // t.ex. "den fasta utgiften"
	plural  string // t.ex. "fasta utgifter"
	rubrik  string
	where   string // villkoret för sorten i Överföringar
}

var fastSidor = map[string]*fastSida{
	fixedInkomst: {kind: fixedInkomst, url: "/editfastink", namn: "fast inkomst", bestämd: "den fasta inkomsten",
		plural: "fasta inkomster", rubrik: "Hantera Fasta inkomster", where: "Vad <> '---' and FrånKonto = '---'"},
	fixedUtgift: {kind: fixedUtgift, url: "/editfastutg", namn: "fast utgift", bestämd: "den fasta utgiften",
		plural: "fasta utgifter", rubrik: "Hantera Fasta utgifter", where: "Vad <> '---' and FrånKonto <> '---'"},
	fixedÖverföring: {kind: fixedÖverföring, url: "/editfastovf", namn: "fast överföring", bestämd: "den fasta överföringen",
		plural: "fasta överföringar", rubrik: "Hantera Fasta överföringar", where: "Vad = '---' and FrånKonto <> '---'"},
}

func (s *fastSida) URL() string      { return s.url }
func (s *fastSida) Namn() string     { return s.namn }
func (s *fastSida) Bestämd() string  { return s.bestämd }
func (s *fastSida) Plural() string   { return s.plural }
func (s *fastSida) Inkomst() bool    { return s.kind == fixedInkomst }
func (s *fastSida) Utgift() bool     { return s.kind == fixedUtgift }
func (s *fastSida) Överföring() bool { return s.kind == fixedÖverföring }

// sida är hela sidan för sorten: knappen Ny, formuläret (ny, ändra eller ta
// bort) och listan med alla fasta transaktioner av sorten.
func (s *fastSida) sida(w http.ResponseWriter, req *http.Request) {
	visaFasta(w, "huvud", FastaHuvud{CurrDBName: currentDatabase, Rubrik: s.rubrik, Sida: s})
	if !s.hanteraNyOchTaBort(w, req, db) {
		if msg := s.spara(req, db); msg != "" {
			writeMessage(w, msg)
		}
		s.redigera(w, req, db)
	}
	s.visaLista(w, db)
	visaFasta(w, "fot", nil)
}

// spara sparar en ändrad fast transaktion (action "update") och returnerar ett
// meddelande att visa (tomt om allt gick bra eller inget skulle sparas).
func (s *fastSida) spara(req *http.Request, db *sql.DB) string {
	if err := req.ParseForm(); err != nil {
		return "Kunde inte läsa formulärdata."
	}
	if req.FormValue("action") != "update" {
		return ""
	}
	lopnr, err := fixedTransID(req, "lopnr")
	if err == nil {
		switch s.kind {
		case fixedInkomst:
			err = updateFastInkHTML(lopnr, req, db)
		case fixedUtgift:
			err = updateFastUtgHTML(lopnr, req, db)
		case fixedÖverföring:
			err = updateFastOvfHTML(lopnr, req, db)
		}
	}
	if err != nil {
		return "Ändringen sparades inte: " + err.Error()
	}
	return ""
}

// FastaListaData är data till mallen "lista".
type FastaListaData struct {
	Sida          *fastSida
	Antal         string
	Transaktioner []transType
}

// visaLista visar de fasta transaktionerna av sidans sort, om det finns några.
func (s *fastSida) visaLista(w http.ResponseWriter, db *sql.DB) {
	lista, err := läsFasta(db, " WHERE "+s.where)
	if err != nil {
		writeMessage(w, "Kunde inte läsa de fasta transaktionerna: "+err.Error())
		return
	}
	if len(lista) > 0 {
		visaFasta(w, "lista", FastaListaData{Sida: s, Antal: strconv.Itoa(len(lista)), Transaktioner: lista})
	}
}

// Fasta6Data är data till mallen "formulär".
type Fasta6Data struct {
	Sida            *fastSida
	Ny              bool // ny fast transaktion (action "add") i stället för ändring ("update")
	UppdateraBudget bool
	Transaktion     transType
	KontonamnLista  []string
	PlatserLista    []string
	PersonerLista   []string
	VadInkomstLista []string
	VadUtgiftLista  []string
	PeriodLista     []string
	Lopnr           int
}

func (s *fastSida) formulärData(t transType, ny bool, budget bool) Fasta6Data {
	return Fasta6Data{
		Sida:            s,
		Ny:              ny,
		UppdateraBudget: budget,
		Transaktion:     t,
		KontonamnLista:  getAccNames(),
		PlatserLista:    getPlaceNames(),
		PersonerLista:   getPersonNames(),
		VadInkomstLista: getTypeInNames(),
		VadUtgiftLista:  getTypeOutNames(),
		PeriodLista:     periodOptions(t.HurOfta, s.kind),
	}
}

func (s *fastSida) visaFormulär(w http.ResponseWriter, data Fasta6Data) {
	visaFasta(w, "formulär", data)
}

// redigera visar formuläret för en ny fast transaktion (transtyp Ny) eller för
// att ändra en befintlig (transtyp FastTrans, transid).
func (s *fastSida) redigera(w http.ResponseWriter, req *http.Request, db *sql.DB) {
	if !parseFormOrFail(w, req) {
		return
	}
	switch req.FormValue("transtyp") {
	case "Ny":
		t := transType{Datum: time.Now().Format("2006-01-02"), HurOfta: "Varje månad", Rakning: "N"}
		s.visaFormulär(w, s.formulärData(t, true, false))
	case "FastTrans":
		transidnum, err := fixedTransID(req, "transid")
		if err != nil {
			writeMessage(w, "Ogiltig transaktion: "+err.Error()+".")
			return
		}
		t, err := läsFastTransaktion(db, transidnum)
		if err != nil {
			log.Println("Hittade inte fast transaktion ", transidnum, ": ", err)
			writeMessage(w, "Den fasta transaktionen hittades inte.")
			return
		}
		data := s.formulärData(t, false, false)
		data.Lopnr = transidnum
		s.visaFormulär(w, data)
	}
}

// hanteraNyOchTaBort tar hand om action "add" och "delete". Den returnerar
// false för andra action, som hanteras av sidan själv.
func (s *fastSida) hanteraNyOchTaBort(w http.ResponseWriter, req *http.Request, db *sql.DB) bool {
	if err := req.ParseForm(); err != nil {
		return false
	}
	switch req.FormValue("action") {
	case "add":
		msg, err := s.läggTill(req, db)
		if err != nil {
			writeMessage(w, "Ingen ny "+s.namn+" lades till: "+err.Error())
			// Visa formuläret igen med det som skrevs.
			f := req.FormValue
			t := transType{FranKonto: f("fromAcc"), TillKonto: f("toAcc"), Belopp: f("amount"), Datum: f("date"),
				HurOfta: f("hurofta"), Vad: f("what"), Vem: f("who"), TillDatum: f("tilldatum"), Rakning: f("rakning")}
			s.visaFormulär(w, s.formulärData(t, true, f("budget") != ""))
			return true
		}
		writeMessage(w, msg)
		return true
	case "delete":
		lopnr, err := fixedTransID(req, "lopnr")
		if err == nil {
			var msg string
			msg, err = s.taBort(lopnr, db)
			if err == nil {
				writeMessage(w, msg)
				return true
			}
		}
		writeMessage(w, "Ingenting togs bort: "+err.Error())
		return true
	}
	return false
}

// kontrollera säger fel om formuläret inte går att spara som en ny fast
// transaktion av sidans sort: namnen måste finnas i listorna i formuläret.
func (s *fastSida) kontrollera(f fixedForm) error {
	finns := func(lista []string, värde, fält string) error {
		if värde == "" {
			return fmt.Errorf("%s saknas", fält)
		}
		if !slices.Contains(lista, värde) {
			return fmt.Errorf("%s '%s' finns inte", fält, värde)
		}
		return nil
	}
	var fel []error
	konton := getAccNames()
	switch s.kind {
	case fixedInkomst:
		fel = append(fel, finns(konton, f.toAcc, "Till konto"), finns(getTypeInNames(), f.what, "Inkomst"))
	case fixedUtgift:
		fel = append(fel, finns(konton, f.fromAcc, "Från konto"), finns(getPlaceNames(), f.toAcc, "Plats"),
			finns(getTypeOutNames(), f.what, "Utgift"))
		if _, err := normalizeRakning(f.rakning); err != nil {
			fel = append(fel, err)
		}
	case fixedÖverföring:
		fel = append(fel, finns(konton, f.fromAcc, "Från konto"), finns(konton, f.toAcc, "Till konto"))
		if f.fromAcc != "" && f.fromAcc == f.toAcc {
			fel = append(fel, fmt.Errorf("från och till konto är samma"))
		}
	}
	fel = append(fel, finns(getPersonNames(), f.who, "Vem"))
	if !slices.Contains(periodNames(s.kind), f.hurofta) {
		if p, _, _, err := normalizePeriod(f.hurofta); err != nil || !slices.Contains(periodNames(s.kind), p) {
			fel = append(fel, fmt.Errorf("'%s' går inte att välja för en %s", f.hurofta, s.namn))
		}
	}
	for _, err := range fel {
		if err != nil {
			return err
		}
	}
	return nil
}

// läggTill sparar en ny fast transaktion från formuläret, och uppdaterar budgeten
// om rutan Uppdatera budget är ikryssad (bara inkomster och utgifter).
func (s *fastSida) läggTill(req *http.Request, db *sql.DB) (string, error) {
	if db == nil {
		return "", fmt.Errorf("ingen databas är öppen")
	}
	f, err := parseFixedForm(req)
	if err != nil {
		return "", err
	}
	if err := s.kontrollera(f); err != nil {
		return "", err
	}
	budget := req.FormValue("budget") != "" && s.kind != fixedÖverföring
	ny, err := nyFastTransaktion(db, s.kind, f, budget)
	if err != nil {
		return "", err
	}
	msg := fmt.Sprintf("Ny %s sparad (löpnr %d).", s.namn, ny)
	if budget {
		msg += " Budgeten är uppdaterad."
	}
	return msg, nil
}

// nyFastTransaktion sparar en ny fast transaktion av sorten kind som Hogia
// Hemekonomi: en överföring har Vad "---" och Kontrollnr NULL, en inkomst FrånKonto
// "---", och inkomster och utgifter får nästa lediga Kontrollnr. Med budget läggs
// beloppet också in i budgeten (se uppdateraBudgetMedFast). Löpnr för den nya
// raden returneras.
func nyFastTransaktion(db *sql.DB, kind string, f fixedForm, budget bool) (int, error) {
	datum, period, err := normalizeFixed(f.date, f.hurofta)
	if err != nil {
		return 0, err
	}
	amount, err := decimal.NewFromString(SanitizeAmount(f.amount))
	if err != nil {
		return 0, fmt.Errorf("ogiltigt belopp '%s'", f.amount)
	}

	från, till, vad, tilldatum, rakning := f.fromAcc, f.toAcc, f.what, "---", "N"
	var kontrollnr any
	switch kind {
	case fixedInkomst:
		från = "---"
		kontrollnr = nästaKontrollnr(db)
	case fixedUtgift:
		tilldatum = normalizeTillDatum(f.tilldatum)
		if rakning, err = normalizeRakning(f.rakning); err != nil {
			return 0, err
		}
		kontrollnr = nästaKontrollnr(db)
	case fixedÖverföring:
		vad = "---"
	}

	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.Exec(`INSERT INTO Överföringar (FrånKonto,TillKonto,Belopp,Datum,HurOfta,Vad,Vem,Kontrollnr,TillDatum,Rakning) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		från, till, AmountDec2DBStr(amount), datum, period, vad, f.who, kontrollnr, tilldatum, rakning)
	if err != nil {
		return 0, fmt.Errorf("kunde inte spara: %w", err)
	}
	var löpnr int
	if err := tx.QueryRow(`SELECT MAX(Löpnr) FROM Överföringar`).Scan(&löpnr); err != nil {
		return 0, fmt.Errorf("kunde inte läsa löpnr: %w", err)
	}
	if budget {
		if err := uppdateraBudgetMedFast(tx, vad, kind == fixedInkomst, amount, datum, period, kontrollnr.(int64)); err != nil {
			return 0, err
		}
	}
	return löpnr, tx.Commit()
}

// budgetPeriod är antal månader mellan posterna i budgeten och hur många gånger
// beloppet räknas per sådan månad. Varannan vecka blir två gånger varje månad,
// som i Hogia Hemekonomi.
func budgetPeriod(period string) (steg int, gånger int64, err error) {
	_, veckor, månader, err := normalizePeriod(period)
	if err != nil {
		return 0, 0, err
	}
	switch {
	case månader > 0:
		return månader, 1, nil
	case veckor == 2:
		return 1, 2, nil
	}
	return 0, 0, fmt.Errorf("budgeten kan inte uppdateras för '%s'", period)
}

// uppdateraBudgetMedFast lägger beloppet för en ny fast inkomst eller utgift till
// budgetposten med samma Typ, som Hogia Hemekonomi gör när man svarar Ja på
// "Vill du uppdatera din budget": i startmånaden och sedan varje period till och
// med december, oavsett år. Budgetpostens HurOfta, StartMånad och Kontrollnr
// sätts till den fasta transaktionens.
func uppdateraBudgetMedFast(tx *sql.Tx, typ string, inkomst bool, belopp decimal.Decimal, datum string, period string, kontrollnr int64) error {
	steg, gånger, err := budgetPeriod(period)
	if err != nil {
		return err
	}
	start, err := parseFixedDate(datum)
	if err != nil {
		return err
	}
	ink := "N"
	if inkomst {
		ink = "J"
	}

	var löpnr int
	var månad [12][]byte
	dest := []any{&löpnr}
	for i := range månad {
		dest = append(dest, &månad[i])
	}
	err = tx.QueryRow(`SELECT Löpnr,Jan,Feb,Mar,Apr,Maj,Jun,Jul,Aug,Sep,Okt,Nov,Dec FROM Budget WHERE Typ = ? AND Inkomst = ?`, typ, ink).Scan(dest...)
	if err == sql.ErrNoRows {
		return fmt.Errorf("det finns ingen budgetpost %s", typ)
	}
	if err != nil {
		return fmt.Errorf("kunde inte läsa budgeten: %w", err)
	}

	args := make([]any, 0, 16)
	for i := range månad {
		v, _ := decimal.NewFromString(SanitizeAmountb(månad[i]))
		if m := i + 1; m >= int(start.Month()) && (m-int(start.Month()))%steg == 0 {
			v = v.Add(belopp.Mul(decimal.NewFromInt(gånger)))
		}
		args = append(args, AmountDec2DBStr(v))
	}
	args = append(args, steg, strconv.Itoa(int(start.Month())), kontrollnr, löpnr)
	_, err = tx.Exec(`UPDATE Budget SET Jan = ?, Feb = ?, Mar = ?, Apr = ?, Maj = ?, Jun = ?, Jul = ?, Aug = ?, Sep = ?, Okt = ?, Nov = ?, Dec = ?, HurOfta = ?, StartMånad = ?, Kontrollnr = ? WHERE Löpnr = ?`, args...)
	if err != nil {
		return fmt.Errorf("kunde inte uppdatera budgeten: %w", err)
	}
	return nil
}

// taBort tar bort en fast transaktion av sidans sort. Som i Hogia Hemekonomi
// ändras inte budgeten.
func (s *fastSida) taBort(lopnr int, db *sql.DB) (string, error) {
	if db == nil {
		return "", fmt.Errorf("ingen databas är öppen")
	}
	t, err := läsFastTransaktion(db, lopnr)
	if err != nil {
		return "", fmt.Errorf("%s hittades inte", s.bestämd)
	}
	if k := fixedKind(t.FranKonto, t.Vad); k != s.kind {
		return "", fmt.Errorf("löpnr %d är inte en %s", lopnr, s.namn)
	}
	if _, err := db.Exec(`DELETE FROM Överföringar WHERE Löpnr = ?`, lopnr); err != nil {
		return "", fmt.Errorf("kunde inte ta bort: %w", err)
	}
	msg := fmt.Sprintf("%s (löpnr %d) är borttagen.", s.bestämd, lopnr)
	if s.kind != fixedÖverföring {
		msg += " Budgeten ändras inte: ändra den på budgetsidan om det behövs."
	}
	return upperFirst(msg), nil
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 && r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return string(r)
}
