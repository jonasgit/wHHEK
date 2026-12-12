//-*- coding: utf-8 -*-

package main

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

type transaction struct {
	lopnr   int
	fromAcc string
	toAcc   string
	tType   string
	what    string
	date    time.Time
	who     string
	amount  decimal.Decimal
	comment string
	fixed   bool
}

func getTransactionsInDateRange(db *sql.DB, kontonamn string, startDate string, endDate string) []transaction {
	//fmt.Println("printTransactions startDate:", startDate)
	//fmt.Println("printTransactions endDate:", endDate)
	//fmt.Println("printTransactions kontonamn:", kontonamn)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var err error
	var res *sql.Rows

	res, err = db.QueryContext(ctx,
		`SELECT FrånKonto,TillKonto,Typ,Datum,Vad,Vem,Belopp,Löpnr,Saldo,Fastöverföring,[Text] from transaktioner
  where (datum < ?) and (datum >= ?) and ((FrånKonto = ?) or (TillKonto = ?))
order by datum,löpnr`, endDate, startDate, kontonamn, kontonamn)
	if err != nil {
		log.Panic(err)
	}

	var fromAcc []byte // size 40
	var toAcc []byte   // size 40
	var tType []byte   // size 40
	var date []byte    // size 10
	var what []byte    // size 40
	var who []byte     // size 50
	var amount []byte  // BCD / Decimal Precision 19
	var nummer int     // Autoinc Primary Key, index
	var saldo []byte   // BCD / Decimal Precision 19
	var fixed bool     // Boolean
	var comment []byte // size 60

	var result []transaction

	for res.Next() {
		var record transaction
		_ = res.Scan(&fromAcc, &toAcc, &tType, &date, &what, &who, &amount, &nummer, &saldo, &fixed, &comment)

		record.lopnr = nummer
		record.fromAcc = toUtf8(fromAcc)
		record.toAcc = toUtf8(toAcc)
		record.tType = toUtf8(tType)
		record.what = toUtf8(what)
		record.date, _ = time.Parse("2006-01-02", toUtf8(date))
		record.who = toUtf8(who)
		record.amount, _ = decimal.NewFromString(toUtf8(amount))
		record.comment = toUtf8(comment)
		record.fixed = fixed

		//fmt.Println("date:", record.date)
		//fmt.Println("text:", record.comment)

		result = append(result, record)
	}
	res.Close()
	return result
}

// transTemplates innehåller mallarna för transaktionssidorna (html/transaktioner.html).
var transTemplates = template.Must(template.ParseFS(htmlTemplates, "html/transaktioner.html"))

// renderTrans kör mallen name från html/transaktioner.html och loggar eventuella fel.
func renderTrans(w io.Writer, name string, data any) {
	if err := transTemplates.ExecuteTemplate(w, name, data); err != nil {
		log.Println("While serving HTTP "+name+": ", err)
	}
}

type Trans4Data struct {
	Transaktioner []TransactionType
}

func printTransactions(w http.ResponseWriter, db *sql.DB, startDate string, endDate string, limitcomment string, fromacc string, kontoeller bool, toacc string, place string, vad string, minbelopp string, maxbelopp string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var err error
	var res *sql.Rows

	var querystring string
	var queryargs []string

	querystring1 := `SELECT FrånKonto,TillKonto,Typ,Datum,Vad,Vem,Belopp,Löpnr,Saldo,Fastöverföring,[Text] from transaktioner
`
	querystring2 := `
 where (datum < ?) and (datum >= ?)
`
	querystring3 := `
order by datum,löpnr
`
	queryargs = append(queryargs, endDate)
	queryargs = append(queryargs, startDate)

	if len(limitcomment) > 0 {
		querystring2 = querystring2 + ` and (Text like ?) `
		queryargs = append(queryargs, limitcomment)
	}
	if len(fromacc) > 0 {
		if kontoeller && (len(toacc) > 0) {
			querystring2 = querystring2 + ` and ( (FrånKonto = ?) `
		} else {
			querystring2 = querystring2 + ` and (FrånKonto = ?) `
		}
		queryargs = append(queryargs, fromacc)
	}
	if len(toacc) > 0 {
		if kontoeller && (len(fromacc) > 0) {
			querystring2 = querystring2 + ` or (TillKonto = ?)) `
		} else {
			querystring2 = querystring2 + ` and (TillKonto = ?) `
		}
		queryargs = append(queryargs, toacc)
	}
	if len(place) > 0 {
		querystring2 = querystring2 + ` and (TillKonto = ?) `
		queryargs = append(queryargs, place)
	}
	if len(vad) > 0 {
		querystring2 = querystring2 + ` and (Vad = ?) `
		queryargs = append(queryargs, vad)
	}
	if len(minbelopp) > 0 {
		querystring2 = querystring2 + ` and (Belopp >= ?) `
		queryargs = append(queryargs, minbelopp)
	}
	if len(maxbelopp) > 0 {
		querystring2 = querystring2 + ` and (Belopp <= ?) `
		queryargs = append(queryargs, maxbelopp)
	}

	querystring = querystring1 + querystring2 + querystring3
	b := make([]any, 0, len(queryargs))
	for _, i := range queryargs {
		b = append(b, i)
	}
	res, err = db.QueryContext(ctx, querystring, b...)
	if err != nil {
		log.Panic(err)
	}

	var fromAcc []byte // size 40
	var toAcc []byte   // size 40
	var tType []byte   // size 40
	var date []byte    // size 10
	var what []byte    // size 40
	var who []byte     // size 50
	var amount []byte  // BCD / Decimal Precision 19
	var nummer int     // Autoinc Primary Key, index
	var saldo []byte   // BCD / Decimal Precision 19
	var fixed bool     // Boolean
	var comment []byte // size 60

	var transactions []TransactionType

	for res.Next() {
		_ = res.Scan(&fromAcc, &toAcc, &tType, &date, &what, &who, &amount, &nummer, &saldo, &fixed, &comment)

		var transaction TransactionType
		transaction.Löpnr = strconv.Itoa(nummer)
		transaction.AccName = toUtf8(fromAcc)
		transaction.Dest = toUtf8(toAcc)
		transaction.Typ = toUtf8(tType)
		transaction.Vad = toUtf8(what)
		transaction.Datum = toUtf8(date)
		transaction.Vem = toUtf8(who)

		str := toUtf8(amount)
		dec, _ := decimal.NewFromString(str)
		transaction.Belopp = Dec2Str(dec)

		transaction.Text = toUtf8(comment)
		transaction.Fixed = strconv.FormatBool(fixed)
		transactions = append(transactions, transaction)
	}
	res.Close()

	renderTrans(w, "trans_lista", Trans4Data{Transaktioner: transactions})
}

func isobytetodate(rawdate []byte) (time.Time, error) {
	return time.Parse("2006-01-02", toUtf8(rawdate))
}

type Trans3Data struct {
	DBFirstDay   string
	DBLastDay    string
	FormStartDay string
	FormLastDay  string
	FormComment  string
	Kontonamn    []string
	Platser      []string
	Vad          []string
}

func htransactions(w http.ResponseWriter, req *http.Request) {
	currentTime := time.Now()
	startDate := currentTime.Format("2006-01-02")
	startDate = startDate[0:8] + "01"
	endDay := currentTime.AddDate(0, 1, 0)
	endDate := endDay.Format("2006-01-02")
	endDate = endDate[0:8] + "01"

	if !parseFormOrFail(w, req) {
		return
	}

	c := newFormCheck(req)
	if d := c.Date("startdate", "Startdatum", false); d != "" {
		startDate = d
	}
	if d := c.Date("enddate", "Slutdatum", false); d != "" {
		endDate = d
	}
	kontoeller := req.FormValue("kontoeller") != ""
	comment := c.Text("comment", "Text", maxLenText)
	fromacc := c.Text("fromacc", "Från konto", maxLenKonto)
	toacc := c.Text("toacc", "Till konto", maxLenKonto)
	place := c.Text("place", "Plats", maxLenPlatsNamn)
	vad := c.Text("vad", "Vad", maxLenVad)
	var minamount, maxamount string
	if a, ok := c.Amount("minamount", "Minsta belopp", false); ok {
		minamount = AmountDec2DBStr(a)
	}
	if a, ok := c.Amount("maxamount", "Största belopp", false); ok {
		maxamount = AmountDec2DBStr(a)
	}

	if db == nil {
		renderMain(w, "no_database", "Transactions")
	} else if err := c.Err(); err != nil {
		writeMessage(w, "Felaktig sökning: "+err.Error()+".")
	} else {
		printTransactions(w, db, startDate, endDate, comment, fromacc, kontoeller, toacc, place, vad, minamount, maxamount)
	}
}

func handletransactions(w http.ResponseWriter, req *http.Request) {
	currentTime := time.Now()
	startDate := currentTime.Format("2006-01-02")
	startDate = startDate[0:8] + "01"
	endDay := currentTime.AddDate(0, 1, 0)
	endDate := endDay.Format("2006-01-02")
	endDate = endDate[0:8] + "01"

	if !parseFormOrFail(w, req) {
		return
	}

	// Ogiltiga värden ger standardvärdena.
	c := newFormCheck(req)
	if d := c.Date("startdate", "Startdatum", false); d != "" {
		startDate = d
	}
	if d := c.Date("enddate", "Slutdatum", false); d != "" {
		endDate = d
	}
	comment := c.Text("comment", "Text", maxLenText)

	if db == nil {
		renderMain(w, "no_database", "Transactions")
	} else {
		var date []byte // size 10
		_ = db.QueryRow("SELECT MIN(Datum) FROM Transaktioner").Scan(&date)
		kontostartdatum, err := isobytetodate(date)
		if err != nil {
			log.Print(err)
		}

		_ = db.QueryRow("SELECT MAX(Datum) FROM Transaktioner").Scan(&date)
		kontoslutdatum, err := isobytetodate(date)
		if err != nil {
			log.Print(err)
		}

		trtypes := []string{""}
		trtypes = append(trtypes, getTypeInNames()...)
		trtypes = append(trtypes, getTypeOutNames()...)
		renderTrans(w, "trans_sok", Trans3Data{
			DBFirstDay:   kontostartdatum.Format("2006-01-02"),
			DBLastDay:    kontoslutdatum.Format("2006-01-02"),
			FormStartDay: startDate,
			FormLastDay:  endDate,
			FormComment:  comment,
			Kontonamn:    append([]string{""}, getAccNames()...),
			Platser:      append([]string{""}, getPlaceNames()...),
			Vad:          trtypes,
		})
	}
}

type Trans1Data struct {
	DBName string
}

func transactions(w http.ResponseWriter, req *http.Request) {
	renderTrans(w, "trans_huvud", Trans1Data{DBName: currentDatabase})

	if !parseFormOrFail(w, req) {
		return
	}

	c := newFormCheck(req)
	formaction := req.FormValue("action")
	lopnr := c.Lopnr("lopnr")

	switch formaction {
	case "radera":
		if err := c.Err(); err != nil || lopnr < 0 {
			writeMessage(w, "Transaktionen raderades inte: ogiltigt löpnr.")
		} else {
			raderaTransaction(w, lopnr, db)
		}
	default:
		log.Println("Okänd form action: ", formaction, getCurrentFuncName())
	}

	handletransactions(w, req)

	renderTrans(w, "trans_fot", nil)
}

func r_e_transaction(w http.ResponseWriter, req *http.Request) {
	if !parseFormOrFail(w, req) {
		return
	}

	c := newFormCheck(req)
	formaction := req.FormValue("action")
	lopnr := c.Lopnr("lopnr")
	if err := c.Err(); err != nil || (lopnr < 0 && (formaction == "editform" || formaction == "update")) {
		writeMessage(w, "Ogiltigt löpnr.")
		return
	}

	switch formaction {
	case "editform":
		editformTransaction(w, lopnr, db)
	case "update":
		updateTransactionHTML(w, lopnr, req, db)
	default:
		log.Println("Okänd form action: ", formaction, getCurrentFuncName())
	}
}

// transaktionensKonton är från- och tillkonto (eller plats) för en transaktion.
func transaktionensKonton(db *sql.DB, lopnr int) (string, string) {
	var från, till []byte
	if err := db.QueryRow(`SELECT FrånKonto, TillKonto FROM Transaktioner WHERE Löpnr = ?`, lopnr).Scan(&från, &till); err != nil {
		log.Println("transaktionensKonton:", lopnr, err)
	}
	return toUtf8(från), toUtf8(till)
}

func raderaTransaction(w http.ResponseWriter, lopnr int, db *sql.DB) {
	//fmt.Println("raderaTransaction lopnr: ", lopnr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	från, till := transaktionensKonton(db, lopnr)
	_, err := db.ExecContext(ctx,
		`DELETE FROM transaktioner WHERE (Löpnr=?)`, lopnr)

	if err != nil {
		log.Panic(err)
	}
	räknaOmSaldon(db, från, till)
	renderTrans(w, "trans_raderad", RaderaTransactionData{Lopnr: lopnr})
}

type NewTrans1Data struct {
	PageName string
}
type NewTrans2Data struct {
	Kontonamn  []string
	Platser    []string
	Personer   []string
	VadInkomst []string
	VadUtgift  []string
	Today      string
}

func newtransaction(w http.ResponseWriter, req *http.Request) {
	// Common
	kontonamn := getAccNames()

	platser := getPlaceNames()
	personer := getPersonNames()
	vadInkomst := getTypeInNames()
	vadUtgift := getTypeOutNames()

	// del 1
	renderTrans(w, "ny_huvud", NewTrans1Data{PageName: currentDatabase})

	// del 2
	currentTime := time.Now()
	currDate := currentTime.Format("2006-01-02")

	renderTrans(w, "ny_formular", NewTrans2Data{
		Kontonamn:  kontonamn,
		Platser:    platser,
		Personer:   personer,
		VadInkomst: vadInkomst,
		VadUtgift:  vadUtgift,
		Today:      currDate,
	})
}

// sqlExecer uppfylls av både *sql.DB och *sql.Tx.
type sqlExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func addTransaktionSQL(db sqlExecer, transtyp string, fromacc string, toacc string, date string, what string, who string, summa decimal.Decimal, text string) {
	var amount = "NONE"

	amount = AmountDec2DBStr(summa)
	if len(text) < 1 {
		text = " "
	}

	sqlStatement := `
	INSERT INTO Transaktioner (FrånKonto,TillKonto,Typ,Datum,Vad,Vem,Belopp,Saldo,[Fastöverföring],[Text])
	VALUES (?,?,?,?,?,?,?,?,?,?)`
	//fmt.Println("addTransaktionSQL: ", sqlStatement)
	//fmt.Println("addTransaktionSQL: ", fromacc)
	//fmt.Println("addTransaktionSQL: ", toacc)
	//fmt.Println("addTransaktionSQL: ", transtyp)
	//fmt.Println("addTransaktionSQL: ", date)
	//fmt.Println("addTransaktionSQL: ", what)
	//fmt.Println("addTransaktionSQL: ", who)
	//fmt.Println("addTransaktionSQL: ", amount)
	//fmt.Println("addTransaktionSQL: ", text)

	_, err := db.Exec(sqlStatement, fromacc, toacc, transtyp, date, what, who, amount, nil, false, text)
	if err != nil {
		log.Println("SQL err")
		log.Println("ny transaktionSQL: ", transtyp, fromacc, summa, toacc, date, what, who, amount, text)
		panic(err)
	}
}

func addTransaktionInsättning(db *sql.DB, toacc string, date string, what string, who string, summa decimal.Decimal, text string) {
	var transtyp = "Insättning"

	// TODO: Check length of "text"
	// TODO: Check date format
	// TODO: Check toacc valid
	// TODO: Check what valid
	// TODO: Check who valid

	addTransaktionSQL(db, transtyp, "---", toacc, date, what, who, summa, text)

	saldo := saldoKonto(db, toacc, "")
	updateKontoSaldo(db, toacc, saldo)
}

// addTransaktionFastInkomst registrerar en fast inkomst med Typ "Fast Inkomst",
// som Hogia Hemekonomi gör.
func addTransaktionFastInkomst(db *sql.DB, toacc string, date string, what string, who string, summa decimal.Decimal, text string) {
	addTransaktionSQL(db, "Fast Inkomst", "---", toacc, date, what, who, summa, text)

	saldo := saldoKonto(db, toacc, "")
	updateKontoSaldo(db, toacc, saldo)
}

func addTransaktionInköp(db *sql.DB, fromacc string, place string, date string, what string, who string, summa decimal.Decimal, text string, fixed bool) {
	var transtyp = "Inköp"
	if fixed {
		transtyp = "Fast Utgift"
	}
	// TODO: Check length of "text"
	// TODO: Check date format
	// TODO: Check toacc valid
	// TODO: Check what valid
	// TODO: Check who valid

	addTransaktionSQL(db, transtyp, fromacc, place, date, what, who, summa, text)

	saldo := saldoKonto(db, fromacc, "")
	updateKontoSaldo(db, fromacc, saldo)
}

func addTransaktionUttag(db *sql.DB, fromacc string, date string, who string, summa decimal.Decimal, text string) {
	var transtyp = "Uttag"

	// TODO: Check length of "text"
	// TODO: Check date format
	// TODO: Check toacc valid
	// TODO: Check what valid
	// TODO: Check who valid

	addTransaktionSQL(db, transtyp, fromacc, "Plånboken", date, "---", who, summa, text)

	saldo := saldoKonto(db, fromacc, "")
	updateKontoSaldo(db, fromacc, saldo)

	saldo = saldoKonto(db, "Plånboken", "")
	updateKontoSaldo(db, "Plånboken", saldo)
}

func addTransaktionÖverföring(db *sql.DB, fromacc string, toacc string, date string, who string, summa decimal.Decimal, text string) {
	var transtyp = "Överföring"

	// TODO: Check length of "text"
	// TODO: Check date format
	// TODO: Check toacc valid
	// TODO: Check what valid
	// TODO: Check who valid

	addTransaktionSQL(db, transtyp, fromacc, toacc, date, "---", who, summa, text)

	saldo := saldoKonto(db, fromacc, "")
	updateKontoSaldo(db, fromacc, saldo)

	saldo = saldoKonto(db, toacc, "")
	updateKontoSaldo(db, toacc, saldo)
}

func addtransaction(w http.ResponseWriter, req *http.Request) {
	//log.Println("addtransaction: start")

	if !parseFormOrFail(w, req) {
		return
	}
	if db == nil {
		writeMessage(w, "Transaktionen sparades inte: ingen databas är öppen.")
		return
	}

	c := newFormCheck(req)
	transtyp := c.OneOf("transtyp", "Transaktionstyp", "Inköp", "Insättning", "Uttag", "Överföring")
	date := c.Date("date", "Datum", true)
	who := c.RequiredText("who", "Vem", maxLenVem)
	amount, _ := c.Amount("amount", "Belopp", true)
	text := c.Text("text", "Text", maxLenText)

	var fromacc, toacc, place, what string
	switch transtyp {
	case "Inköp":
		fromacc = c.RequiredText("fromacc", "Från konto", maxLenKonto)
		place = c.RequiredText("place", "Plats", maxLenPlatsNamn)
		what = c.RequiredText("what", "Vad", maxLenVad)
	case "Insättning":
		toacc = c.RequiredText("toacc", "Till konto", maxLenKonto)
		what = c.RequiredText("what", "Vad", maxLenVad)
	case "Uttag":
		fromacc = c.RequiredText("fromacc", "Från konto", maxLenKonto)
	case "Överföring":
		fromacc = c.RequiredText("fromacc", "Från konto", maxLenKonto)
		toacc = c.RequiredText("toacc", "Till konto", maxLenKonto)
	}
	// Saldot räknas om för kontona, så de måste finnas.
	accounts := getAccNames()
	for _, acc := range []string{fromacc, toacc} {
		if acc != "" && !slices.Contains(accounts, acc) {
			c.fail("Kontot '%s' finns inte", acc)
		}
	}
	if err := c.Err(); err != nil {
		log.Println("addtransaction: ", err)
		writeMessage(w, "Transaktionen sparades inte: "+err.Error()+".")
		return
	}

	switch transtyp {
	case "Inköp":
		addTransaktionInköp(db, fromacc, place, date, what, who, amount, text, false)
	case "Insättning":
		addTransaktionInsättning(db, toacc, date, what, who, amount, text)
	case "Uttag":
		addTransaktionUttag(db, fromacc, date, who, amount, text)
	case "Överföring":
		addTransaktionÖverföring(db, fromacc, toacc, date, who, amount, text)
	}
	renderTrans(w, "trans_registrerad", AddTransData{
		FromAcc: fromacc,
		ToAcc:   toacc,
		Place:   place,
		Typ:     transtyp,
		Vad:     what,
		Datum:   date,
		Vem:     who,
		Belopp:  Dec2Str(amount),
		Text:    text,
	})
	//log.Println("addtransaction: end")
}

// Trans5Data är data till mallen "trans_redigera".
type Trans5Data struct {
	Sort      string // inköp, insättning, uttag, överföring eller tom för okänd typ
	Kontonamn []string
	Platser   []string
	Personer  []string
	VadLista  []string // Vad för inköp eller insättning
	FromAcc   string
	Dest      string
	Typ       string
	Datum     string
	Vad       string
	Vem       string
	Belopp    string
	Fixed     string
	Text      string
	Löpnr     string
}

func editformTransaction(w http.ResponseWriter, lopnr int, db *sql.DB) {
	//fmt.Println("editformTransaktion lopnr: ", lopnr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var fromAcc []byte // size 40
	var toAcc []byte   // size 40
	var tType []byte   // size 40
	var date []byte    // size 10
	var what []byte    // size 40
	var who []byte     // size 50
	var amount []byte  // BCD / Decimal Precision 19
	var saldo []byte   // BCD / Decimal Precision 19
	var fixed bool     // Boolean
	var comment []byte // size 60

	err := db.QueryRowContext(ctx,
		`SELECT FrånKonto,TillKonto,Typ,Datum,Vad,Vem,Belopp,Saldo,Fastöverföring,Text FROM transaktioner WHERE (Löpnr=?)`, lopnr).Scan(&fromAcc, &toAcc, &tType, &date, &what, &who, &amount, &saldo, &fixed, &comment)
	if err == sql.ErrNoRows {
		writeMessage(w, fmt.Sprintf("Transaktion med löpnr %d finns inte. Tryck visa för att uppdatera listan.", lopnr))
		return
	}
	if err != nil {
		log.Panic(err)
	}

	var sort string
	var vadLista []string
	switch toUtf8(tType) {
	case "Fast Inkomst", "Insättning":
		sort, vadLista = "insättning", getTypeInNames()
	case "Fast Utgift", "Inköp":
		sort, vadLista = "inköp", getTypeOutNames()
	case "Uttag":
		sort = "uttag"
	case "Överföring":
		sort = "överföring"
	}
	renderTrans(w, "trans_redigera", Trans5Data{
		Sort:      sort,
		Kontonamn: getAccNames(),
		Personer:  getPersonNames(),
		Platser:   getPlaceNames(),
		VadLista:  vadLista,
		FromAcc:   toUtf8(fromAcc),
		Dest:      toUtf8(toAcc),
		Typ:       toUtf8(tType),
		Datum:     toUtf8(date),
		Vad:       toUtf8(what),
		Vem:       toUtf8(who),
		Belopp:    toUtf8(amount),
		Fixed:     strconv.FormatBool(fixed),
		Text:      toUtf8(comment),
		Löpnr:     strconv.Itoa(lopnr),
	})
}

type Trans6Data struct {
	Lopnr int
}

// AddTransData är data till mallen "trans_registrerad".
type AddTransData struct {
	FromAcc string
	ToAcc   string
	Place   string
	Typ     string
	Vad     string
	Datum   string
	Vem     string
	Belopp  string
	Text    string
}

type RaderaTransactionData struct {
	Lopnr int
}

func updateTransactionHTML(w http.ResponseWriter, lopnr int, req *http.Request, db *sql.DB) {
	//fmt.Println("updateTransaktion lopnr: ", lopnr)

	c := newFormCheck(req)
	fromAcc := c.Text("fromAcc", "Från konto", maxLenKonto)
	toAcc := c.Text("toAcc", "Till konto/Plats", maxLenKonto)
	tType := c.RequiredText("tType", "Typ", maxLenTyp)
	date := c.Date("date", "Datum", true)
	what := c.Text("what", "Vad", maxLenVad)
	who := c.Text("who", "Vem", maxLenVem)
	amountDec, _ := c.Amount("amount", "Belopp", true)
	amount := amountDec.String()
	fixed := c.Bool("fixed", "Fast transaktion")
	comment := c.Text("comment", "Text", maxLenText)
	if err := c.Err(); err != nil {
		log.Println("updateTransactionHTML: ", err)
		writeMessage(w, "Transaktionen uppdaterades inte: "+err.Error()+".")
		return
	}

	_ = updateTransactionSQL(lopnr, db, fromAcc, toAcc, tType, date, what, who, amount, fixed, comment)

	renderTrans(w, "trans_uppdaterad", Trans6Data{Lopnr: lopnr})
}

func updateTransactionSQL(lopnr int, db *sql.DB, fromAcc string, toAcc string, tType string, date string, what string, who string, amount string, fixed bool, comment string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// empty string is not allowed in MDB
	if len(comment) < 1 {
		comment = " "
	}
	// Transaktionen kan flyttas till andra konton: räkna om både de gamla och de nya.
	gammalFrån, gammalTill := transaktionensKonton(db, lopnr)
	_, err := db.ExecContext(ctx,
		`UPDATE transaktioner SET FrånKonto = ?, TillKonto = ?, Typ = ?, Datum = ?, Vad = ?, Vem = ?, Belopp = ?, Fastöverföring = ?, "Text" = ? WHERE (Löpnr=?)`,
		fromAcc,
		toAcc,
		tType,
		date,
		what,
		who,
		AmountStr2DBStr(amount),
		fixed,
		comment,
		lopnr)

	if err != nil {
		log.Panic(err)
	}
	räknaOmSaldon(db, gammalFrån, gammalTill, fromAcc, toAcc)
	return err
}

func antalTransaktioner(db *sql.DB) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var antal int

	err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM Transaktioner`).Scan(&antal)
	if err != nil {
		log.Panic(err)
	}

	return antal
}

func hämtaTransaktion(db *sql.DB, lopnr int) (result transaction) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var err error
	var res *sql.Rows

	res, err = db.QueryContext(ctx,
		`SELECT FrånKonto,TillKonto,Typ,Datum,Vad,Vem,Belopp,Löpnr,Saldo,Fastöverföring,Text from transaktioner
  where Löpnr = ?`, lopnr)
	if err != nil {
		log.Panic(err)
	}

	var fromAcc []byte // size 40
	var toAcc []byte   // size 40
	var tType []byte   // size 40
	var date []byte    // size 10
	var what []byte    // size 40
	var who []byte     // size 50
	var amount []byte  // BCD / Decimal Precision 19
	var nummer int     // Autoinc Primary Key, index
	var saldo []byte   // BCD / Decimal Precision 19
	var fixed bool     // Boolean
	var comment []byte // size 60

	for res.Next() {
		var record transaction
		_ = res.Scan(&fromAcc, &toAcc, &tType, &date, &what, &who, &amount, &nummer, &saldo, &fixed, &comment)

		record.lopnr = nummer
		record.fromAcc = toUtf8(fromAcc)
		record.toAcc = toUtf8(toAcc)
		record.tType = toUtf8(tType)
		record.what = toUtf8(what)
		record.date, _ = isobytetodate(date)
		record.who = toUtf8(who)
		record.amount, _ = decimal.NewFromString(toUtf8(amount))
		record.comment = toUtf8(comment)
		record.fixed = fixed

		result = record
	}
	res.Close()
	return result
}
