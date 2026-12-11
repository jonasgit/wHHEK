//-*- coding: utf-8 -*-

package main

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

type fixedtransaction struct {
	lopnr   int
	vernum  int
	fromAcc string
	toAcc   string
	what    string
	date    time.Time
	todate  time.Time
	who     string
	amount  decimal.Decimal
	HurOfta string
	rakning bool
}

func CurrDate() string {
	now := time.Now()
	currDate := now.Format("2006-01-02")
	return currDate
}

// parseFixedDate tolkar ett datum som "2021-01-31" eller "2021-1-31".
func parseFixedDate(datum string) (time.Time, error) {
	datum = strings.TrimSpace(datum)
	for _, layout := range []string{"2006-01-02", "2006-1-2"} {
		if t, err := time.Parse(layout, datum); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("ogiltigt datum '%s' (ska vara ÅÅÅÅ-MM-DD)", datum)
}

// IncrDate räknar fram datumet veckor/månader efter datum. Hamnar en månadsökning
// på en dag som inte finns (t.ex. 31 feb) blir det sista dagen i månaden.
func IncrDate(datum string, veckor int, månader int) (string, error) {
	if månader != 0 && veckor != 0 {
		return "", fmt.Errorf("inte tillåtet med både veckor och månader")
	}
	t, err := parseFixedDate(datum)
	if err != nil {
		return "", err
	}
	day := t.Day()
	t = time.Date(t.Year(), t.Month(), day, 12, 0, 0, 0, time.FixedZone("CET", 0))
	nytt := t.AddDate(0, månader, veckor*7)
	//fix date at end of month spilling over to next month
	if månader != 0 && nytt.Day() != day {
		nytt = BeginningOfMonth(nytt)
		nytt = nytt.AddDate(0, 0, -1)
	}
	return nytt.Format("2006-01-02"), nil
}

// fixedPeriods är de periodiciteter som finns för fasta transaktioner, som
// veckor och månader. Både text och Hogias sifferkoder förekommer i databasen.
var fixedPeriods = []struct {
	names           []string
	veckor, månader int
}{
	{[]string{"Varje vecka"}, 1, 0},
	{[]string{"Varannan vecka"}, 2, 0},
	{[]string{"Varje månad", "1"}, 0, 1},
	{[]string{"Varannan månad", "2"}, 0, 2},
	{[]string{"Varje kvartal", "3"}, 0, 3},
	{[]string{"Varje tertial", "4"}, 0, 4},
	{[]string{"Varje halvår", "6"}, 0, 6},
	{[]string{"Varje år", "12"}, 0, 12},
}

// normalizePeriod känner igen en periodicitet oavsett skiftläge och mellanslag
// runt omkring och returnerar den som den ska sparas, t.ex. "varje månad" ->
// "Varje månad". Sifferkoderna behålls som de är.
func normalizePeriod(hurofta string) (string, int, int, error) {
	s := strings.TrimSpace(hurofta)
	for _, p := range fixedPeriods {
		for _, name := range p.names {
			if strings.EqualFold(s, name) {
				return name, p.veckor, p.månader, nil
			}
		}
	}
	return "", 0, 0, fmt.Errorf("okänd periodicitet '%s' (giltiga: %s)", hurofta,
		strings.Join(periodNames(""), ", "))
}

// periodNames är periodiciteterna som går att välja för sorten kind, som i Hogia
// Hemekonomi: veckovis för överföringar, varannan vecka även för inkomster och
// bara månadsvis eller glesare för utgifter. Tom kind ger alla.
func periodNames(kind string) []string {
	var names []string
	for _, p := range fixedPeriods {
		ok := p.veckor == 0 || kind == "" || kind == fixedÖverföring ||
			(kind == fixedInkomst && p.veckor == 2)
		if ok {
			names = append(names, p.names[0])
		}
	}
	return names
}

// periodOptions är valen i formuläret. Ett sparat värde som inte finns i listan
// läggs först så att det inte ändras utan att användaren väljer om.
func periodOptions(current string, kind string) []string {
	names := periodNames(kind)
	for _, n := range names {
		if n == current {
			return names
		}
	}
	if current == "" {
		return names
	}
	return append([]string{current}, names...)
}

// normalizeRakning gör om valet Räkning/Registrera till J/N som i Hogia Hemekonomi.
func normalizeRakning(rakning string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(rakning)) {
	case "J":
		return "J", nil
	case "N":
		return "N", nil
	}
	return "", fmt.Errorf("välj om den fasta utgiften ska bli en räkning (J) eller registreras (N)")
}

// normalizeTillDatum gör om ett tomt slutdatum till "---" (inget slutdatum).
func normalizeTillDatum(tilldatum string) string {
	tilldatum = strings.TrimSpace(tilldatum)
	if tilldatum == "" {
		return "---"
	}
	return tilldatum
}

// nextFixedDate räknar fram nästa datum för en fast transaktion.
func nextFixedDate(datum string, hurofta string) (string, error) {
	_, veckor, månader, err := normalizePeriod(hurofta)
	if err != nil {
		return "", err
	}
	return IncrDate(datum, veckor, månader)
}

// normalizeFixed kontrollerar och snyggar till datum och periodicitet innan en
// fast transaktion sparas, så att den går att registrera senare.
func normalizeFixed(datum string, hurofta string) (string, string, error) {
	t, err := parseFixedDate(datum)
	if err != nil {
		return "", "", err
	}
	period, _, _, err := normalizePeriod(hurofta)
	if err != nil {
		return "", "", err
	}
	return t.Format("2006-01-02"), period, nil
}

// fixedEnded säger om en fast transaktion har passerat sitt slutdatum (TillDatum,
// Periodisering i Hogia Hemekonomi). "---", tomt och andra ogiltiga värden betyder
// att det inte finns något slutdatum.
func fixedEnded(datum string, tilldatum string) bool {
	slut, err := parseFixedDate(tilldatum)
	if err != nil {
		return false
	}
	d, err := parseFixedDate(datum)
	if err != nil {
		return false
	}
	return d.After(slut)
}

// fixedIsDue säger om en fast transaktion med datum datum ska registreras senast
// currDate (ÅÅÅÅ-MM-DD). Datumen jämförs som datum, så att även gamla rader som
// 2026-9-01 kommer med. Ett ogiltigt datum räknas som att det ska registreras, så att
// transaktionen visas och kan rättas. En transaktion som passerat sitt slutdatum
// ska inte registreras.
func fixedIsDue(datum string, tilldatum string, currDate string) bool {
	d, err := parseFixedDate(datum)
	if err != nil {
		return true
	}
	if fixedEnded(datum, tilldatum) {
		return false
	}
	c, err := parseFixedDate(currDate)
	if err != nil {
		return false
	}
	return !d.After(c)
}

func BeginningOfMonth(date time.Time) time.Time {
	return date.AddDate(0, 0, -date.Day()+1)
}

func EndOfMonth(date time.Time) time.Time {
	return date.AddDate(0, 1, -date.Day())
}

type transType struct {
	Löpnr      string
	FranKonto  string
	TillKonto  string
	Belopp     string
	Datum      string
	HurOfta    string
	Vad        string
	Vem        string
	Kontrollnr string
	TillDatum  string
	Rakning    string
}

// Sorterna av fasta transaktioner, och Typ i Transaktioner när de registreras.
const (
	fixedÖverföring = "Överföring"
	fixedInkomst    = "Fast Inkomst"
	fixedUtgift     = "Fast Utgift"
)

// fixedKind avgör sorten: FrånKonto "---" är en inkomst, Vad "---" en överföring och
// allt annat en utgift. Hogia Hemekonomi känner igen en överföring på att Kontrollnr
// är NULL (och sätter Vad "---"), så wHHEK sparar överföringar med Kontrollnr NULL.
func fixedKind(frånKonto string, vad string) string {
	switch {
	case vad == "---":
		return fixedÖverföring
	case frånKonto == "---":
		return fixedInkomst
	default:
		return fixedUtgift
	}
}

// Sort är sorten för visning. En utgift med Rakning J är en räkning i Hogia
// Hemekonomi, men wHHEK har ingen räkningsdel och registrerar den som en vanlig
// fast utgift.
func (t transType) Sort() string {
	k := fixedKind(t.FranKonto, t.Vad)
	if k == fixedUtgift && strings.EqualFold(strings.TrimSpace(t.Rakning), "J") {
		return "Fast Utgift (räkning)"
	}
	return k
}

// Räkning säger om transaktionen är en räkning i Hogia Hemekonomi.
func (t transType) Räkning() bool {
	return fixedKind(t.FranKonto, t.Vad) == fixedUtgift && strings.EqualFold(strings.TrimSpace(t.Rakning), "J")
}

// EditURL är sidan där transaktionen redigeras.
func (t transType) EditURL() string {
	switch fixedKind(t.FranKonto, t.Vad) {
	case fixedÖverföring:
		return "/editfastovf"
	case fixedInkomst:
		return "/editfastink"
	default:
		return "/editfastutg"
	}
}

//go:embed html/fasta1.html
var htmlfasta1 string

var fasta1Tmpl = template.Must(template.New("fasta1").Parse(htmlfasta1))

type Fasta1Data struct {
	Antal         string
	Transaktioner []transType
}

// showFastaTransaktioner visar alla fasta transaktioner med en knapp för att
// redigera var och en.
func showFastaTransaktioner(w http.ResponseWriter, db *sql.DB) {
	alla, err := läsAllaFasta(db)
	if err != nil {
		writeMessage(w, "Kunde inte läsa de fasta transaktionerna: "+err.Error())
		return
	}
	data := Fasta1Data{Antal: strconv.Itoa(len(alla)), Transaktioner: alla}
	if err := fasta1Tmpl.Execute(w, data); err != nil {
		log.Println("showFastaTransaktioner:", err)
	}
}

// nästaKontrollnr är nästa lediga Kontrollnr för en fast inkomst eller utgift.
// Hogia Hemekonomi numrerar dem i följd och använder samma nummer i Budget när
// budgeten uppdateras, så numret får inte redan finnas i Överföringar eller Budget.
func nästaKontrollnr(db *sql.DB) int64 {
	var max int64
	for _, q := range []string{
		`SELECT MAX(Kontrollnr) FROM Överföringar`,
		`SELECT MAX(Kontrollnr) FROM Budget`,
	} {
		var n sql.NullInt64
		if err := db.QueryRow(q).Scan(&n); err != nil {
			log.Println("nästaKontrollnr:", err)
			continue
		}
		if n.Valid && n.Int64 > max {
			max = n.Int64
		}
	}
	return max + 1
}

// läsFastTransaktion läser en fast transaktion ur Överföringar.
func läsFastTransaktion(db *sql.DB, transid int) (transType, error) {
	var FrånKonto, TillKonto, Belopp, Datum, HurOfta, Vad, Vem, Löpnr, Kontrollnr, TillDatum, Rakning []byte
	err := db.QueryRow("SELECT FrånKonto,TillKonto,Belopp,Datum,HurOfta,Vad,Vem,Löpnr,Kontrollnr,TillDatum,Rakning FROM Överföringar WHERE Löpnr = ?", transid).Scan(&FrånKonto, &TillKonto, &Belopp, &Datum, &HurOfta, &Vad, &Vem, &Löpnr, &Kontrollnr, &TillDatum, &Rakning)
	if err != nil {
		return transType{}, err
	}
	return transType{
		Löpnr:      toUtf8(Löpnr),
		FranKonto:  toUtf8(FrånKonto),
		TillKonto:  toUtf8(TillKonto),
		Belopp:     toUtf8(Belopp),
		Datum:      toUtf8(Datum),
		HurOfta:    toUtf8(HurOfta),
		Vad:        toUtf8(Vad),
		Vem:        toUtf8(Vem),
		Kontrollnr: toUtf8(Kontrollnr),
		TillDatum:  toUtf8(TillDatum),
		Rakning:    toUtf8(Rakning),
	}, nil
}

// registreraFastTransaktion registrerar en fast transaktion på dess datum med dess
// belopp och flyttar fram datumet. Är datum eller periodicitet ogiltiga registreras
// ingenting.
func registreraFastTransaktion(db *sql.DB, transid int) error {
	if db == nil {
		log.Println("registreraFastTransaktion: No database open")
		return fmt.Errorf("ingen databas är öppen")
	}
	ft, err := läsFastTransaktion(db, transid)
	if err != nil {
		log.Println("registreraFastTransaktion:", err)
		return err
	}
	belopp, _ := decimal.NewFromString(SanitizeAmount(ft.Belopp))
	_, err = registreraTillfälle(db, transid, ft.Datum, fastVal{belopp: belopp, text: fastText})
	return err
}

//go:embed html/fasta_footer.html
var htmlfastafooter string

//go:embed html/fasta4.html
var htmlfasta4 string

type Fasta4Data struct {
	CurrDBName string
	CurrDate   string
}

func fixedtransactionHTML(w http.ResponseWriter, req *http.Request) {
	log.Println("fixedtransactionHTML start")
	currentTime := time.Now()
	currDate := currentTime.Format("2006-01-02")

	t := template.New("Fasta4")
	t, _ = t.Parse(htmlfasta4)
	data := Fasta4Data{
		CurrDBName: currentDatabase,
		CurrDate:   currDate,
	}
	_ = t.Execute(w, data)

	hanteraRegistrering(w, req, db)

	_, _ = fmt.Fprint(w, htmlfastafooter)
	log.Println("fixedtransactionHTML slut")
}

func antalFastaTransaktioner(db *sql.DB) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var antal int

	err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM Överföringar`).Scan(&antal)
	if err != nil {
		log.Fatal(err)
	}

	return antal
}

func hämtaFastTransaktion(db *sql.DB, lopnr int) (result fixedtransaction) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var err error
	var res *sql.Rows

	res, err = db.QueryContext(ctx, `SELECT FrånKonto,TillKonto,Belopp,Datum,HurOfta,Vad,Vem,Löpnr,Kontrollnr,TillDatum,Rakning FROM Överföringar
  where Löpnr = ?`, lopnr)
	if err != nil {
		log.Fatal(err)
	}

	var FrånKonto []byte  // size 40
	var TillKonto []byte  // size 40
	var Belopp []byte     // BCD / Decimal Precision 19
	var Datum []byte      // size 10
	var HurOfta []byte    // size 15
	var Vad []byte        // size 40
	var Vem []byte        // size 40
	var Löpnr []byte      // Autoinc Primary Key, index
	var Kontrollnr []byte // Long, NULL för överföringar
	var TillDatum []byte  // size 10
	var Rakning []byte    // size 1

	for res.Next() {
		var record fixedtransaction
		_ = res.Scan(&FrånKonto, &TillKonto, &Belopp, &Datum, &HurOfta, &Vad, &Vem, &Löpnr, &Kontrollnr, &TillDatum, &Rakning)

		record.lopnr, _ = strconv.Atoi(toUtf8(Löpnr))
		record.vernum, _ = strconv.Atoi(toUtf8(Kontrollnr))
		record.fromAcc = toUtf8(FrånKonto)
		record.toAcc = toUtf8(TillKonto)
		record.what = toUtf8(Vad)
		record.date, _ = time.Parse("2006-01-02", toUtf8(Datum))
		record.who = toUtf8(Vem)
		record.amount, _ = decimal.NewFromString(toUtf8(Belopp))
		record.HurOfta = toUtf8(HurOfta)
		record.rakning, _ = strconv.ParseBool(toUtf8(Rakning))
		if toUtf8(TillDatum) == "---" {
			//record.todate = nil
		} else {
			record.todate, _ = time.Parse("2006-01-02", toUtf8(TillDatum))
		}
		result = record
	}
	return result
}

//go:embed html/fasta3.html
var htmlfasta3 string

type Fasta3Data struct {
	CurrDBName string
	CurrDate   string
}

func editfixedtransactionHTML(w http.ResponseWriter, req *http.Request) {
	log.Println("editfixedtransactionHTML start")
	currentTime := time.Now()
	currDate := currentTime.Format("2006-01-02")

	t := template.New("Fasta3")
	t, _ = t.Parse(htmlfasta3)
	data := Fasta3Data{
		CurrDBName: currentDatabase,
		CurrDate:   currDate,
	}
	_ = t.Execute(w, data)

	// Redigering sker på sidan för sorten (fasta utgifter, inkomster eller
	// överföringar), dit knapparna i listan leder.
	showFastaTransaktioner(w, db)

	_, _ = fmt.Fprint(w, htmlfastafooter)
	log.Println("fixedtransactionHTML slut")
}

// fixedForm är fälten i formuläret för att ändra en fast transaktion.
type fixedForm struct {
	fromAcc, toAcc, date, hurofta, tilldatum, what, who, amount, rakning string
}

// parseFixedForm läser och kontrollerar formuläret för en fast transaktion.
func parseFixedForm(req *http.Request) (fixedForm, error) {
	c := newFormCheck(req)
	var f fixedForm
	f.fromAcc = c.Text("fromAcc", "Från konto", maxLenKonto)
	f.toAcc = c.Text("toAcc", "Till konto", maxLenKonto)
	f.date = c.Date("date", "Datum", true)
	f.hurofta = c.RequiredText("hurofta", "Hur ofta", maxLenHurOfta)
	if f.hurofta != "" {
		if _, _, _, err := normalizePeriod(f.hurofta); err != nil {
			c.fail("%v", err)
		}
	}
	// TillDatum är ett datum eller "---" (inget slutdatum).
	f.tilldatum = strings.TrimSpace(req.FormValue("tilldatum"))
	if f.tilldatum != "" && f.tilldatum != "---" {
		f.tilldatum = c.Date("tilldatum", "Till datum", false)
	}
	f.tilldatum = normalizeTillDatum(f.tilldatum)
	f.what = c.Text("what", "Vad", maxLenVad)
	f.who = c.Text("who", "Vem", maxLenVemFast)
	amount, _ := c.Amount("amount", "Belopp", true)
	f.amount = amount.String()
	// Räkning (J/N) finns bara för fasta utgifter och kontrolleras när de sparas.
	f.rakning = c.Text("rakning", "Räkning", maxLenRakning)
	return f, c.Err()
}

// fixedTransID läser löpnumret på den fasta transaktion som ett formulär gäller.
func fixedTransID(req *http.Request, name string) (int, error) {
	c := newFormCheck(req)
	id := c.Lopnr(name)
	if err := c.Err(); err != nil {
		return -1, err
	}
	if id < 0 {
		return -1, fmt.Errorf("löpnr saknas")
	}
	return id, nil
}
