//-*- coding: utf-8 -*-

package main

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

type konto struct {
	KontoNummer    string          // size 20
	Benämning      string          // size 40, index
	Saldo          decimal.Decimal // BCD / Decimal Precision 19
	StartSaldo     decimal.Decimal // BCD / Decimal Precision 19
	StartManad     string          // size 10
	SaldoArsskifte string          // BCD / Decimal Precision 19
	ArsskifteManad string          // size 10
	Löpnr          int             // autoinc Primary Key
}

// AccountListData holds the data for the konton page template
type AccountListData struct {
	Accounts     []konto
	CurrDBName   string
	Message      string        // status message shown under the heading
	ShowAddForm  bool          // show the "Lägg till konto" form
	ShowEditForm bool          // show the "Redigera konto" form
	EditKonto    editKontoData // account being edited
	Months       []int         // choices for Startmånad in the add form
	CurrentMonth int           // preselected Startmånad in the add form
}

// editKontoData holds the fields of the "Redigera konto" form
type editKontoData struct {
	Benamning      string
	Saldo          string
	StartSaldo     string
	StartManad     string
	SaldoArsskifte string
	ArsskifteManad string
	Lopnr          int
}

// printKonton renders the konton page. data holds the page state (message, forms);
// the account list and database name are filled in here.
func printKonton(w http.ResponseWriter, db *sql.DB, data AccountListData) {
	res, err := db.Query("SELECT KontoNummer,Benämning,Saldo,StartSaldo,StartManad,Löpnr,SaldoArsskifte,ArsskifteManad FROM Konton")

	if err != nil {
		log.Panic(err)
	}

	var accounts []konto

	var KontoNummer []byte    // size 20
	var Benämning []byte      // size 40, index
	var Saldo []byte          // BCD / Decimal Precision 19
	var StartSaldo []byte     // BCD / Decimal Precision 19
	var StartManad []byte     // size 10
	var Löpnr int             // autoinc Primary Key
	var SaldoArsskifte []byte // BCD / Decimal Precision 19
	var ArsskifteManad []byte // size 10

	fmt.Println("Hittar konton2")
	for res.Next() {
		_ = res.Scan(&KontoNummer, &Benämning, &Saldo, &StartSaldo, &StartManad, &Löpnr, &SaldoArsskifte, &ArsskifteManad)

		account := konto{
			KontoNummer: toUtf8(KontoNummer),
			Benämning:   toUtf8(Benämning),
			Saldo: func() decimal.Decimal {
				d, _ := decimal.NewFromString(SanitizeAmountb(Saldo))
				return d
			}(),
			StartSaldo: func() decimal.Decimal {
				d, _ := decimal.NewFromString(SanitizeAmountb(StartSaldo))
				return d
			}(),
			StartManad:     toUtf8(StartManad),
			SaldoArsskifte: toUtf8(SaldoArsskifte),
			ArsskifteManad: toUtf8(ArsskifteManad),
			Löpnr:          Löpnr,
		}

		accounts = append(accounts, account)
		fmt.Println("appended konto: ", account.Benämning)
	}

	res.Close()

	// Use template for rendering
	tmpl, err := template.New("konton").ParseFS(htmlTemplates, "html/konton.html")
	if err != nil {
		log.Panic(err)
	}

	data.Accounts = accounts
	data.CurrDBName = currentDatabase

	err = tmpl.Execute(w, data)
	if err != nil {
		log.Panic(err)
	}
}

func raderaKonto(lopnr int, db *sql.DB) string {
	fmt.Println("raderaKonto lopnr: ", lopnr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := db.ExecContext(ctx,
		`DELETE FROM Konton WHERE (Löpnr=?)`, lopnr)

	if err != nil {
		log.Panic(err)
	}
	return fmt.Sprintf("Konto med löpnr %d raderat.", lopnr)
}

// hämtaEditKonto fetches the account to show in the "Redigera konto" form.
func hämtaEditKonto(lopnr int, db *sql.DB) (editKontoData, error) {
	fmt.Println("hämtaEditKonto lopnr: ", lopnr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Fetch account details from the database
	var KontoNummer []byte    // size 20
	var Benämning []byte      // size 40, index
	var Saldo []byte          // BCD / Decimal Precision 19
	var StartSaldo []byte     // BCD / Decimal Precision 19
	var StartManad []byte     // size 10
	var SaldoArsskifte []byte // BCD / Decimal Precision 19
	var ArsskifteManad []byte // size 10

	err := db.QueryRowContext(ctx,
		`SELECT KontoNummer,Benämning,Saldo,StartSaldo,StartManad,SaldoArsskifte,ArsskifteManad FROM Konton WHERE (Löpnr=?)`, lopnr).Scan(&KontoNummer, &Benämning, &Saldo, &StartSaldo, &StartManad, &SaldoArsskifte, &ArsskifteManad)
	if err != nil {
		log.Printf("Error fetching account for editing: %v", err)
		return editKontoData{}, err
	}

	// 2. Prepare data for the template
	return editKontoData{
		Benamning:      toUtf8(Benämning),
		Saldo:          toUtf8(Saldo),
		StartSaldo:     toUtf8(StartSaldo),
		StartManad:     toUtf8(StartManad),
		SaldoArsskifte: toUtf8(SaldoArsskifte),
		ArsskifteManad: toUtf8(ArsskifteManad),
		Lopnr:          lopnr,
	}, nil
}

func month2Int(month time.Month) int {
	switch month {
	case time.January:
		return 1
	case time.February:
		return 2
	case time.March:
		return 3
	case time.April:
		return 4
	case time.May:
		return 5
	case time.June:
		return 6
	case time.July:
		return 7
	case time.August:
		return 8
	case time.September:
		return 9
	case time.October:
		return 10
	case time.November:
		return 11
	case time.December:
		return 12
	}
	return -1
}

// addformData sets up the "Lägg till konto" form, with the current month preselected.
func addformData(data *AccountListData) {
	data.ShowAddForm = true
	data.Months = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	data.CurrentMonth = month2Int(time.Now().Month())
}

func int2man(month int) (string, error) {
	switch month {
	case 1:
		return "Jan", nil
	case 2:
		return "Feb", nil
	case 3:
		return "Mar", nil
	case 4:
		return "Apr", nil
	case 5:
		return "Maj", nil
	case 6:
		return "Jun", nil
	case 7:
		return "Jul", nil
	case 8:
		return "Aug", nil
	case 9:
		return "Sep", nil
	case 10:
		return "Okt", nil
	case 11:
		return "Nov", nil
	case 12:
		return "Dec", nil
	}
	return "", fmt.Errorf("okänd månad %d (ska vara 1-12)", month)
}

// normalizeStartManad gör om ett månadsnummer från formuläret till månadens namn.
// Annan text sparas som den är.
func normalizeStartManad(StartManad string) (string, error) {
	if month, err := strconv.Atoi(strings.TrimSpace(StartManad)); err == nil {
		return int2man(month)
	}
	return StartManad, nil
}

func addKonto(Benamning string, StartSaldo decimal.Decimal, StartManad string, db *sql.DB) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Decimal comma only for mdb files that need it (see AmountStr2DBStr)
	startSaldo := AmountDec2DBStr(StartSaldo)

	StartManad, err := normalizeStartManad(StartManad)
	if err != nil {
		return err
	}

	finns, err := namnUpptaget(ctx, db, "Konton", "Benämning", Benamning, -1)
	if err != nil {
		return err
	}
	if finns {
		return fmt.Errorf("det finns redan ett konto %s", Benamning)
	}

	_, err = db.ExecContext(ctx,
		`INSERT INTO Konton(KontoNummer,Benämning,Saldo,StartSaldo,SaldoArsskifte,StartManad,ArsskifteManad) VALUES (?, ?, ?, ?, ?, ?, ?)`, 0, Benamning, startSaldo, startSaldo, startSaldo, StartManad, StartManad)
	if err != nil {
		return fmt.Errorf("kunde inte lägga till konto: %w", err)
	}
	return nil
}

func addKontow(Benamning string, StartSaldo string, StartManad string, db *sql.DB) string {
	fmt.Println("addKontow namn: ", Benamning)

	startSaldo, err := decimal.NewFromString(SanitizeAmount(StartSaldo))
	if err != nil {
		log.Print(err)
		startSaldo = decimal.NewFromInt(0)
	}
	if err := addKonto(Benamning, startSaldo, StartManad, db); err != nil {
		return fmt.Sprintf("Konto %s lades inte till: %v.", Benamning, err)
	}

	return fmt.Sprintf("Konto %s tillagd.", Benamning)
}

func updateKonto(lopnr int, Benamning string, StartSaldo string, StartManad string, db *sql.DB) string {
	fmt.Println("updateKonto lopnr: ", lopnr)

	StartManad, err := normalizeStartManad(StartManad)
	if err != nil {
		return fmt.Sprintf("Konto %s uppdaterades inte: %v.", Benamning, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	finns, err := namnUpptaget(ctx, db, "Konton", "Benämning", Benamning, lopnr)
	if err != nil {
		return fmt.Sprintf("Konto %s uppdaterades inte: %v.", Benamning, err)
	}
	if finns {
		return fmt.Sprintf("Konto %s uppdaterades inte: det finns redan ett konto %s.", Benamning, Benamning)
	}

	_, err = db.ExecContext(ctx,
		`UPDATE Konton SET Benämning = ?, StartSaldo = ?, StartManad = ? WHERE (Löpnr=?)`, Benamning, AmountStr2DBStr(SanitizeAmount(StartSaldo)), StartManad, lopnr)
	if err != nil {
		log.Printf("updateKonto: %v", err)
		return fmt.Sprintf("Konto %s uppdaterades inte: %v.", Benamning, err)
	}
	// Startsaldot kan ha ändrats.
	räknaOmSaldon(db, Benamning)
	return fmt.Sprintf("Konto %s uppdaterad.", Benamning)
}

func updateKontoSaldo(db *sql.DB, Benamning string, Saldo decimal.Decimal) {
	lopnr := hämtakontoID(db, Benamning)
	//fmt.Println("updateKontoSaldo lopnr: ", lopnr)
	var amount string = AmountDec2DBStr(Saldo)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := db.ExecContext(ctx,
		`UPDATE Konton SET Saldo = ? WHERE (Löpnr=?)`, amount, lopnr)

	if err != nil {
		log.Panic(err)
	}
	//fmt.Println("Konto uppdaterad, nytt saldo.", Benamning, amount)
}

// räknaOmSaldon räknar om och sparar saldot (Konton.Saldo) från startsaldot och
// alla transaktioner, för de namn som är konton. Andra namn (platser, "---")
// hoppas över. Saldot måste räknas om när en transaktion läggs till, ändras
// eller tas bort, eftersom Hogia Hemekonomi och översikten läser det sparade saldot.
func räknaOmSaldon(db *sql.DB, namn ...string) {
	klara := map[string]bool{}
	for _, n := range namn {
		if n == "" || klara[n] {
			continue
		}
		klara[n] = true
		var antal int
		if err := db.QueryRow(`SELECT COUNT(*) FROM Konton WHERE Benämning = ?`, n).Scan(&antal); err != nil {
			log.Println("räknaOmSaldon:", err)
			continue
		}
		if antal > 0 {
			updateKontoSaldo(db, n, saldoKonto(db, n, ""))
		}
	}
}

// räknaOmAllaSaldon räknar om saldot för alla konton (knappen Räkna om saldon)
// och returnerar ett meddelande om vilka saldon som ändrades.
func räknaOmAllaSaldon(db *sql.DB) string {
	res, err := db.Query(`SELECT Benämning, Saldo FROM Konton ORDER BY Benämning`)
	if err != nil {
		return fmt.Sprintf("Saldona räknades inte om: %v.", err)
	}
	type sparat struct {
		namn  string
		saldo decimal.Decimal
	}
	var konton []sparat
	for res.Next() {
		var namn, saldo []byte
		if err := res.Scan(&namn, &saldo); err != nil {
			res.Close()
			return fmt.Sprintf("Saldona räknades inte om: %v.", err)
		}
		s, _ := decimal.NewFromString(SanitizeAmountb(saldo))
		konton = append(konton, sparat{toUtf8(namn), s})
	}
	res.Close()

	var ändrade []string
	for _, k := range konton {
		nytt := saldoKonto(db, k.namn, "")
		if !nytt.Equal(k.saldo) {
			updateKontoSaldo(db, k.namn, nytt)
			ändrade = append(ändrade, fmt.Sprintf("%s (%s blev %s)", k.namn, Dec2Str(k.saldo), Dec2Str(nytt)))
		}
	}
	if len(ändrade) == 0 {
		return fmt.Sprintf("Saldot räknades om för %d konton. Alla saldon stämde redan.", len(konton))
	}
	return fmt.Sprintf("Saldot räknades om för %d konton. Ändrade saldon: %s.", len(konton), strings.Join(ändrade, ", "))
}

func hanterakonton(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if !parseFormOrFail(w, req) {
		return
	}

	c := newFormCheck(req)
	formaction := req.FormValue("action")
	lopnr := c.Lopnr("lopnr")

	// Nothing is written to w until the whole page is rendered by printKonton,
	// so messages and forms end up in the right place inside the page.
	var data AccountListData

	// kontoForm läser och kontrollerar fälten för ett nytt eller ändrat konto.
	kontoForm := func() (string, string, string, error) {
		benamning := c.RequiredText("Benamning", "Benämning", maxLenKonto)
		startSaldo, _ := c.Amount("StartSaldo", "Startsaldo", false)
		startManad := c.Month("StartManad", "Startmånad")
		return benamning, startSaldo.String(), startManad, c.Err()
	}

	switch formaction {
	case "radera":
		if err := c.Err(); err != nil || lopnr < 0 {
			data.Message = "Kontot raderades inte: ogiltigt löpnr."
		} else {
			data.Message = raderaKonto(lopnr, db)
		}
	case "addform":
		addformData(&data)
	case "raknaom":
		data.Message = räknaOmAllaSaldon(db)
	case "add":
		Benamning, StartSaldo, StartManad, err := kontoForm()
		if err != nil {
			data.Message = fmt.Sprintf("Kontot lades inte till: %v.", err)
		} else {
			data.Message = addKontow(Benamning, StartSaldo, StartManad, db)
		}
	case "editform":
		editKonto, err := hämtaEditKonto(lopnr, db)
		if err != nil {
			data.Message = "Konto hittades inte."
		} else {
			data.ShowEditForm = true
			data.EditKonto = editKonto
		}
	case "update":
		Benamning, StartSaldo, StartManad, err := kontoForm()
		if err == nil && lopnr < 0 {
			err = fmt.Errorf("löpnr saknas")
		}
		if err != nil {
			data.Message = fmt.Sprintf("Kontot uppdaterades inte: %v.", err)
		} else {
			data.Message = updateKonto(lopnr, Benamning, StartSaldo, StartManad, db)
		}
	default:
		fmt.Println("Okänd action: ", formaction)
	}

	// Render the main konton page with message and forms
	printKonton(w, db, data)
}

func getAccNames() []string {
	names := make([]string, 0)

	res, err := db.Query("SELECT Benämning FROM Konton ORDER BY Benämning")

	if err != nil {
		log.Panic(err)
	}

	var Benämning []byte // size 40, index
	for res.Next() {
		_ = res.Scan(&Benämning)
		names = append(names, toUtf8(Benämning))
	}
	res.Close()
	return names
}

func antalKonton(db *sql.DB) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var antal int

	err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM Konton`).Scan(&antal)
	if err != nil {
		log.Panic(err)
	}

	return antal
}

func hämtakontoID(db *sql.DB, accName string) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var Löpnr int // autoinc Primary Key
	err := db.QueryRowContext(ctx,
		`select Löpnr
  from konton
  where benämning = ?`, accName).Scan(&Löpnr)
	if err != nil {
		log.Panic(err)
	}

	return Löpnr
}

func hämtaKonto(db *sql.DB, lopnr int) konto {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var KontoNummer []byte    // size 20
	var Benämning []byte      // size 40, index
	var Saldo []byte          // BCD / Decimal Precision 19
	var StartSaldo []byte     // BCD / Decimal Precision 19
	var StartManad []byte     // size 10
	var SaldoArsskifte []byte // BCD / Decimal Precision 19
	var ArsskifteManad []byte // size 10

	err := db.QueryRowContext(ctx,
		`SELECT KontoNummer,Benämning,Saldo,StartSaldo,StartManad,SaldoArsskifte,ArsskifteManad FROM Konton WHERE (Löpnr=?)`, lopnr).Scan(&KontoNummer, &Benämning, &Saldo, &StartSaldo, &StartManad, &SaldoArsskifte, &ArsskifteManad)
	if err != nil {
		log.Panic(err)
	}

	var retkonto konto

	retkonto.KontoNummer = toUtf8(KontoNummer)
	retkonto.Benämning = toUtf8(Benämning)
	retkonto.Saldo, _ = decimal.NewFromString(SanitizeAmountb(Saldo))
	retkonto.StartSaldo, _ = decimal.NewFromString(SanitizeAmountb(StartSaldo))
	retkonto.StartManad = toUtf8(StartManad)
	retkonto.SaldoArsskifte = toUtf8(SaldoArsskifte)
	retkonto.ArsskifteManad = toUtf8(ArsskifteManad)

	return retkonto
}

func saldoKonto(db *sql.DB, accName string, endDate string) decimal.Decimal {
	//	fmt.Println("saldoKonto: accName ", accName)
	if endDate == "" {
		endDate = "2999-12-31"
	}
	//fmt.Println("saldoKonto: endDate ", endDate)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var err error
	var res *sql.Rows

	var rawStart []byte // size 16

	_ = db.QueryRowContext(ctx,
		`select startsaldo
  from konton
  where benämning = ?`, accName).Scan(&rawStart)
	startSaldo, _ := decimal.NewFromString(SanitizeAmountb(rawStart))
	currSaldo := startSaldo
	//fmt.Println("saldoKonto: startsaldo ", currSaldo)

	res, err = db.QueryContext(ctx,
		`SELECT FrånKonto,TillKonto,Typ,Datum,Vad,Vem,Belopp,Löpnr,Saldo,Fastöverföring,Text from transaktioner
  where (datum <= ?)
    and ((tillkonto = ?)
         or (frånkonto = ?))
order by datum,löpnr`, endDate, accName, accName)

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
		_ = res.Scan(&fromAcc, &toAcc, &tType, &date, &what, &who, &amount, &nummer, &saldo, &fixed, &comment)
		decAmount, _ := decimal.NewFromString(toUtf8(amount))
		//fmt.Println("saldoKonto: decAmount ", decAmount)
		//fmt.Println("saldoKonto: toAcc ", toUtf8(toAcc))
		//fmt.Println("saldoKonto: fromAcc ", toUtf8(fromAcc))
		//fmt.Println("saldoKonto: tType ", toUtf8(tType))

		if (accName == toUtf8(toAcc)) &&
			((toUtf8(tType) == "Uttag") ||
				(toUtf8(tType) == "Fast Inkomst") ||
				(toUtf8(tType) == "Insättning") ||
				(toUtf8(tType) == "Överföring")) {
			currSaldo = currSaldo.Add(decAmount)
			//fmt.Println("saldoKonto: add")
		}
		if (accName == toUtf8(fromAcc)) &&
			((toUtf8(tType) == "Uttag") ||
				(toUtf8(tType) == "Inköp") ||
				(toUtf8(tType) == "Fast Utgift") ||
				(toUtf8(tType) == "Överföring")) {
			currSaldo = currSaldo.Sub(decAmount)
			//fmt.Println("saldoKonto: sub")
		}
		//fmt.Println("saldoKonto: new saldo ", currSaldo)
	}
	res.Close()
	return currSaldo
}

func saldonKonto(db *sql.DB, accName string, endDate string) (decimal.Decimal, decimal.Decimal) {
	//fmt.Println("saldoKonto: accName ", accName)
	//fmt.Println("saldoKonto: endDate ", endDate)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var err error
	var res *sql.Rows

	var rawStart []byte // size 16
	_ = db.QueryRowContext(ctx,
		`select startsaldo
  from konton
  where benämning = ?`, accName).Scan(&rawStart)
	startSaldo, _ := decimal.NewFromString(SanitizeAmountb(rawStart))
	currSaldo := startSaldo
	totSaldo := currSaldo
	//fmt.Println("saldoKonto: startsaldo ", currSaldo)

	res, err = db.QueryContext(ctx,
		`SELECT FrånKonto,TillKonto,Typ,Datum,Vad,Vem,Belopp,Löpnr,Saldo,Fastöverföring,Text from transaktioner
  where 
         ((tillkonto = ?)
         or (frånkonto = ?))
order by datum,löpnr`, accName, accName)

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
		_ = res.Scan(&fromAcc, &toAcc, &tType, &date, &what, &who, &amount, &nummer, &saldo, &fixed, &comment)
		decAmount, _ := decimal.NewFromString(toUtf8(amount))
		//fmt.Println("saldoKonto: decAmount ", decAmount)
		//fmt.Println("saldoKonto: toAcc ", toUtf8(toAcc))
		//fmt.Println("saldoKonto: fromAcc ", toUtf8(fromAcc))
		//fmt.Println("saldoKonto: tType ", toUtf8(tType))

		if (accName == toUtf8(toAcc)) &&
			((toUtf8(tType) == "Uttag") ||
				(toUtf8(tType) == "Fast Inkomst") ||
				(toUtf8(tType) == "Insättning") ||
				(toUtf8(tType) == "Överföring")) {
			if toUtf8(date) <= endDate {
				currSaldo = currSaldo.Add(decAmount)
			}
			totSaldo = totSaldo.Add(decAmount)
			//fmt.Println("saldoKonto: add")
		}
		if (accName == toUtf8(fromAcc)) &&
			((toUtf8(tType) == "Uttag") ||
				(toUtf8(tType) == "Inköp") ||
				(toUtf8(tType) == "Fast Utgift") ||
				(toUtf8(tType) == "Överföring")) {
			if toUtf8(date) <= endDate {
				currSaldo = currSaldo.Sub(decAmount)
			}
			totSaldo = totSaldo.Sub(decAmount)
			//fmt.Println("saldoKonto: sub")
		}
		//fmt.Println("saldoKonto: new saldo ", currSaldo, " totSaldo ", totSaldo)
	}
	res.Close()
	return currSaldo, totSaldo
}
