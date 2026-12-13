//-*- coding: utf-8 -*-

package main

import (
	"bufio"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/extrame/xls"        // Apache-2.0 License
	"github.com/shopspring/decimal" // MIT License
	"github.com/xuri/excelize/v2"   // BSD-3-Clause License
	"golang.org/x/text/encoding/charmap"
)

type matchning struct {
	dblopnr   int
	utdragid  int
	klassning int // 0 = ingen match, 1=perfekt match, 2=ungefärlig match
}

func readXlsFile(f multipart.File) (res [][]string) {
	w, err := xls.OpenReader(f, "iso-8859-1")
	if err != nil {
		log.Println(err, getCurrentFuncName())
		return
	}
	res = w.ReadAllCells(100000)

	/*	for radnr, rad := range res {
			log.Print("XLS Radnr:", radnr)

			for colnr, data := range rad {
				log.Print("XLS Colnr:", colnr, " data: ", data)
			}
			log.Println("")
		}
	*/
	return res
}

func readXlsxFile(filen multipart.File) (res [][]string) {
	f, err := excelize.OpenReader(filen)
	if err != nil {
		log.Println(err)
		return
	}
	// Get all Sheets
	var sheetname string
	for index, name := range f.GetSheetMap() {
		log.Println("Found sheetname: ", index, name)
		sheetname = name
	}
	// Get all the rows in the Sheet1.
	rows, err := f.GetRows(sheetname)
	if err != nil {
		log.Println(err, getCurrentFuncName())
		return
	}
	res = append(res, rows...)
	return res
}

func readCsvFile(f multipart.File, filtyp string) [][]string {
	var res [][]string
	var r io.Reader

	// Select char encoding, UTF-8 or ISO8859
	switch filtyp {
	case "okq8csv":
		r = f
	case "lunarcsv":
		r = f
	case "morrowcsv":
		r = f
	default:
		r = charmap.ISO8859_1.NewDecoder().Reader(f)
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		textline := scanner.Text()
		rcsv := csv.NewReader(strings.NewReader(textline))
		if filtyp == "okq8csv" {
			rcsv.Comma = ';'
			rcsv.LazyQuotes = true
		}
		for {
			record, err := rcsv.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				log.Println(err, getCurrentFuncName())
				return res
			}
			res = append(res, record)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Println(err, getCurrentFuncName())
	}

	return res
}

// utdragRad är en rad i bankens fil som gick att tolka.
type utdragRad struct {
	radnr  int // index i records
	amount decimal.Decimal
	date   time.Time
}

// Största antal rader som läses ur bankens fil.
const maxUtdragRader = 100000

// läsUtdragRader tolkar belopp och datum på raderna efter rubrikraderna. Rader
// som inte går att tolka (t.ex. tomma rader eller summarader) hoppas över och
// deras radnummer (från 1) returneras i felrader.
func läsUtdragRader(records [][]string, filtyp string) (rader []utdragRad, felrader []int) {
	headlines := bankheadlines(filtyp)
	if headlines < 0 {
		return nil, nil
	}
	for radnr, rad := range records {
		if radnr < headlines {
			continue
		}
		// Som tidigare: första ordet i kolumnen, med andra tecken än siffror,
		// decimaltecken och minustecken borttagna. Utan siffror är raden ogiltig.
		amountcol := strings.TrimSpace(findAmount(rad, filtyp))
		if f := strings.Fields(amountcol); len(f) > 0 {
			amountcol = f[0]
		}
		var amount decimal.Decimal
		errA := fmt.Errorf("belopp saknas: %q", amountcol)
		if strings.ContainsAny(amountcol, "0123456789") {
			amount, errA = decimal.NewFromString(SanitizeAmount(amountcol))
		}
		date, errD := time.Parse("2006-01-02", findDateCol(rad, filtyp))
		if errA != nil || errD != nil {
			log.Println("Avstämning: hoppar över rad", radnr+1, errA, errD, getCurrentFuncName())
			felrader = append(felrader, radnr+1)
			continue
		}
		rader = append(rader, utdragRad{radnr: radnr, amount: amount, date: date})
	}
	return rader, felrader
}

// utdragDatumIntervall är första och sista datumet bland raderna.
func utdragDatumIntervall(rader []utdragRad) (first, last time.Time) {
	for i, r := range rader {
		if i == 0 || r.date.Before(first) {
			first = r.date
		}
		if i == 0 || r.date.After(last) {
			last = r.date
		}
	}
	return first, last
}

func radnrInAvst(radnr int, avst []matchning) (lopnr int, radnrInAvst bool, klassning int) {
	for _, rad := range avst {
		if rad.utdragid == radnr {
			return rad.dblopnr, true, rad.klassning
		}
	}
	return -1, false, 0
}

func lopnrInAvst(lopnr int, avst []matchning) (radnr int, lopnrInAvst bool, klassning int) {
	for _, rad := range avst {
		if rad.dblopnr == lopnr {
			return rad.utdragid, true, rad.klassning
		}
	}
	return -1, false, 0
}

func ExcelDay(serialNumber int) string {
	date, err := time.Parse("2006-01-02", "1900-01-01")
	if err != nil {
		log.Println(err, getCurrentFuncName())
		return ""
	}
	date = date.AddDate(0, 0, serialNumber-2)
	return date.Format("2006-01-02")
}

func DateWithinRange(date time.Time, dateRangeBase time.Time, rangeval int) (bool, error) {
	lowDate := dateRangeBase.AddDate(0, 0, -rangeval) // minus range days
	hiDate := dateRangeBase.AddDate(0, 0, rangeval)   // plus range days

	if date.Before(hiDate) && date.After(lowDate) {
		return true, nil
	}

	// default
	return false, nil
}

// Check if transaction is already matched, true if previously not found
func transNotMatched(radnr int, lopnr int, result []matchning) bool {
	for _, rad := range result {
		if (rad.dblopnr == lopnr) || (rad.utdragid == radnr) {
			return false
		}
	}
	return true
}

func amountEquals(dbrad transaction, amount decimal.Decimal, kontonamn string, filtyp string) bool {
	//if DEBUG_ON {
	//	log.Println("amountEquals", dbrad.lopnr, dbrad.amount, amount, kontonamn, filtyp, getCurrentFuncName())
	//}
	if dbrad.tType == "Inköp" {
		switch filtyp {
		case "eurocardxls":
			return dbrad.amount.Equal(amount)
		case "morrowcsv":
			return dbrad.amount.Equal(amount)
		default:
			return dbrad.amount.Equal(amount.Neg())
		}
	}
	if dbrad.tType == "Fast Utgift" {
		return dbrad.amount.Equal(amount.Neg())
	}
	if dbrad.tType == "Insättning" || dbrad.tType == "Fast Inkomst" {
		return dbrad.amount.Equal(amount)
	}
	if (dbrad.tType == "Överföring") && (dbrad.fromAcc == kontonamn) {
		switch filtyp {
		case "eurocardxls":
			return dbrad.amount.Equal(amount)
		case "morrowcsv":
			return dbrad.amount.Equal(amount)
		default:
			return dbrad.amount.Equal(amount.Neg())
		}
	}
	if (dbrad.tType == "Överföring") && (dbrad.toAcc == kontonamn) {
		return dbrad.amount.Equal(amount)
	}
	if DEBUG_ON {
		log.Println("jämför", amount, dbrad.amount, getCurrentFuncName())
	}
	return dbrad.amount.Equal(amount)
}

// col är kolumn i på raden, eller "" om raden är för kort.
func col(rad []string, i int) string {
	if i < 0 || i >= len(rad) {
		return ""
	}
	return rad[i]
}

func findAmount(rad []string, filtyp string) string {
	// Index för vilken kolumn som innehåller summan för transaktionen
	// första/vänstra kolumnen = 0
	switch filtyp {
	case "morrowcsv":
		return col(rad, 6)
	case "swedbcsv":
		return col(rad, 10)
	case "resursxlsx":
		return col(rad, 4)
	case "revolutcsv":
		return col(rad, 5)
	case "eurocardxls":
		return col(rad, 6)
	case "okq8csv":
		return col(rad, 3)
	case "lunarcsv":
		return col(rad, 8)
	default:
		log.Println("Okänd filtyp:", filtyp, getCurrentFuncName())
		return ""
	}
}

// parse from string "29 feb 2006" to type time.Time
func parsedateSwe(datum string) time.Time {
	var date time.Time
	strs := strings.Fields(datum)
	if len(strs) != 3 {
		log.Println("Ogiltigt datum:", datum, getCurrentFuncName())
		return time.Unix(0, 0)
	}
	day, err := strconv.Atoi(strs[0])
	if err != nil {
		log.Println("Fatal day", err, getCurrentFuncName())
		return time.Unix(0, 0)
	}
	year, err := strconv.Atoi(strs[2])
	if err != nil {
		log.Println("Fatal year", err, getCurrentFuncName())
		return time.Unix(0, 0)
	}
	var month time.Month = 0
	switch strings.ToLower(strs[1]) {
	case "jan":
		month = 1
	case "feb":
		month = 2
	case "mar":
		month = 3
	case "apr":
		month = 4
	case "maj":
		month = 5
	case "jun":
		month = 6
	case "jul":
		month = 7
	case "aug":
		month = 8
	case "sep":
		month = 9
	case "okt":
		month = 10
	case "nov":
		month = 11
	case "dec":
		month = 12
	default:
		log.Println("Okänd månad:", strs[1], getCurrentFuncName())
		return time.Unix(0, 0)
	}

	if day < 1 || day > 31 {
		log.Println("Ogiltig dag:", datum, getCurrentFuncName())
		return time.Unix(0, 0)
	}
	location := time.FixedZone("CET", 0)
	date = time.Date(year, month, day, 12, 0, 0, 0, location)
	return date
}

func findDateCol(rad []string, filtyp string) string {
	// Index för vilken kolumn som innehåller datum för transaktionen
	// första/vänstra kolumnen = 0
	switch filtyp {
	case "morrowcsv":
		dateraw := col(rad, 0)
		date, err := time.Parse("02.01.2006", dateraw)
		if err != nil {
			log.Println(err, getCurrentFuncName())
			return ""
		}
		return date.Format("2006-01-02")
	case "swedbcsv":
		return col(rad, 6)
	case "resursxlsx":
		return col(rad, 0)
	case "revolutcsv":
		strs := strings.Split(col(rad, 2), " ")
		return strs[0]
	case "eurocardxls":
		days, err := strconv.Atoi(strings.TrimSpace(col(rad, 0)))
		if err != nil {
			log.Println(err, getCurrentFuncName())
			return ""
		}
		return ExcelDay(days)
	case "okq8csv":
		dateraw := col(rad, 0)
		date := parsedateSwe(dateraw)
		return date.Format("2006-01-02")
	case "lunarcsv":
		return col(rad, 0)
	default:
		log.Println("Okänd filtyp:", filtyp, getCurrentFuncName())
		return ""
	}
}

func bankheadlines(filtyp string) int {
	// Antal rubrikrader att hoppa över
	var headlines = 0
	switch filtyp {
	case "morrowcsv":
		fallthrough
	case "swedbcsv":
		headlines = 2
	case "resursxlsx":
		headlines = 1
	case "revolutcsv":
		headlines = 1
	case "eurocardxls":
		headlines = 5
	case "okq8csv":
		headlines = 1
	case "lunarcsv":
		headlines = 1
	default:
		log.Println("Okänd filtyp:", filtyp, getCurrentFuncName())
		return -1
	}
	return headlines
}

// matchaUtdrag paras ihop raderna i bankens fil med transaktionerna i databasen:
// först de med samma belopp och datum, sedan de med samma belopp och datum
// inom tio dagar.
func matchaUtdrag(rader []utdragRad, dbtrans []transaction, kontonamn string, filtyp string) (result []matchning) {
	// Pass 1: Exakt matchning
	for _, rad := range rader {
		for _, dbrad := range dbtrans {
			if amountEquals(dbrad, rad.amount, kontonamn, filtyp) && rad.date.Equal(dbrad.date) &&
				transNotMatched(rad.radnr, dbrad.lopnr, result) {
				result = append(result, matchning{dblopnr: dbrad.lopnr, utdragid: rad.radnr, klassning: 1})
			}
		}
	}

	// Pass 2: Fuzzy matchning
	for _, rad := range rader {
		for _, dbrad := range dbtrans {
			if !amountEquals(dbrad, rad.amount, kontonamn, filtyp) {
				continue
			}
			inRange, _ := DateWithinRange(rad.date, dbrad.date, 10)
			if inRange && transNotMatched(rad.radnr, dbrad.lopnr, result) {
				result = append(result, matchning{dblopnr: dbrad.lopnr, utdragid: rad.radnr, klassning: 2})
			}
		}
	}

	return result
}

// avstamningTemplates innehåller mallarna för avstämningen (html/avstamning.html).
var avstamningTemplates = template.Must(template.ParseFS(htmlTemplates, "html/avstamning.html"))

type ItemData struct {
	Data         string
	Matches      bool
	FuzzyMatches bool
}
type ItemDataArr []ItemData

type Acccomp2Data struct {
	DBName     string
	StartDate  string
	EndDate    string
	Varning    string
	BankHeader []string
	BankRader  []ItemDataArr
	DBHeader   []string
	DBRader    []ItemDataArr
}

// printAvstämning visar bankens fil bredvid kontots transaktioner. Ett fel
// returneras om filen inte gick att läsa; då har ingenting skrivits till w.
func printAvstämning(w http.ResponseWriter, db *sql.DB, kontonamn string, filtyp string, filen multipart.File) error {
	log.Println("printavstämning kontonamn:", kontonamn, getCurrentFuncName())
	log.Println("printavstämning filtyp:", filtyp, getCurrentFuncName())

	var records [][]string
	switch filtyp {
	case "morrowcsv":
		records = readCsvFile(filen, filtyp)
	case "swedbcsv":
		records = readCsvFile(filen, filtyp)
	case "resursxlsx":
		records = readXlsxFile(filen)
	case "revolutcsv":
		records = readCsvFile(filen, filtyp)
	case "eurocardxls":
		records = readXlsFile(filen)
		// last line is summary, remove it for now
		if len(records) > 0 {
			records = records[:len(records)-1]
		}
	case "okq8csv":
		records = readCsvFile(filen, filtyp)
	case "lunarcsv":
		records = readCsvFile(filen, filtyp)
	default:
		return fmt.Errorf("okänd filtyp %q", filtyp)
	}
	log.Println("Read file. Antal rader:", len(records), getCurrentFuncName())
	if len(records) > maxUtdragRader {
		return fmt.Errorf("filen har för många rader (%d, högst %d)", len(records), maxUtdragRader)
	}

	rader, felrader := läsUtdragRader(records, filtyp)
	if len(rader) == 0 {
		return errors.New("inga transaktioner kunde läsas ur filen; kontrollera att rätt filtyp är vald")
	}
	firstdate, lastdate := utdragDatumIntervall(rader)
	var varning string
	if len(felrader) > 0 {
		visa := felrader
		if len(visa) > 10 {
			visa = visa[:10]
		}
		varning = fmt.Sprintf("%d rader i filen kunde inte tolkas och jämfördes inte (rad %s",
			len(felrader), strings.Trim(fmt.Sprint(visa), "[]"))
		if len(felrader) > len(visa) {
			varning += " …"
		}
		varning += ")."
	}

	bankfirstdate := firstdate
	banklastdate := lastdate
	// expand date range for use in database
	firstdate = firstdate.AddDate(0, 0, -10)
	lastdate = lastdate.AddDate(0, 0, +10)

	headlines := bankheadlines(filtyp)

	dbtrans := getTransactionsInDateRange(db, kontonamn, firstdate.Format("2006-01-02"), lastdate.Format("2006-01-02"))

	avst := matchaUtdrag(rader, dbtrans, kontonamn, filtyp)

	var bankheader []string
	var bankrader []ItemDataArr

	for radnr, rad := range records {
		if radnr < headlines {
			bankheader = append(bankheader, rad...)
		} else {
			var bankrad []ItemData

			_, radnrInAvst, klassning := radnrInAvst(radnr, avst)
			for colnr, data := range rad {
				var item ItemData
				if filtyp == "eurocardxls" && colnr < 2 {
					// Excel-datum som dagnummer; annat visas som det är.
					if days, err := strconv.Atoi(strings.TrimSpace(data)); err == nil {
						data = ExcelDay(days)
					}
				}
				if radnrInAvst {
					switch klassning {
					case 1:
						item.Matches = true
					case 2:
						item.FuzzyMatches = true
					}
				}
				item.Data = data
				bankrad = append(bankrad, item)
			}
			bankrader = append(bankrader, bankrad)
		}
	}

	dbheader := []string{"Löpnr", "Radnr", "Från konto", "Till konto", "Typ", "Vad", "Datum", "Vem", "Belopp", "Text", "Fast"}
	var dbrader []ItemDataArr
	for _, rad := range dbtrans {
		var dbrad []ItemData
		var item ItemData

		radnr, lopnrInAvst, klassning := lopnrInAvst(rad.lopnr, avst)
		if lopnrInAvst {
			switch klassning {
			case 1:
				item.Matches = true
			case 2:
				item.FuzzyMatches = true
			}
		}
		item.Data = strconv.Itoa(rad.lopnr)
		dbrad = append(dbrad, item)

		item.Data = strconv.Itoa(radnr)
		dbrad = append(dbrad, item)

		item.Data = rad.fromAcc
		dbrad = append(dbrad, item)

		item.Data = rad.toAcc
		dbrad = append(dbrad, item)

		item.Data = rad.tType
		dbrad = append(dbrad, item)

		item.Data = rad.what
		dbrad = append(dbrad, item)

		item.Data = rad.date.Format("2006-01-02")
		dbrad = append(dbrad, item)

		item.Data = rad.who
		dbrad = append(dbrad, item)

		item.Data = Dec2Str(rad.amount)
		dbrad = append(dbrad, item)

		item.Data = rad.comment
		dbrad = append(dbrad, item)

		item.Data = strconv.FormatBool(rad.fixed)
		dbrad = append(dbrad, item)

		dbrader = append(dbrader, dbrad)
	}

	data := Acccomp2Data{
		DBName:     currentDatabase,
		StartDate:  bankfirstdate.Format("2006-01-02"),
		EndDate:    banklastdate.Format("2006-01-02"),
		Varning:    varning,
		BankHeader: bankheader,
		BankRader:  bankrader,
		DBHeader:   dbheader,
		DBRader:    dbrader,
	}
	if err := avstamningTemplates.ExecuteTemplate(w, "avstamning", data); err != nil {
		log.Println("While serving HTTP acccomp2: ", err, getCurrentFuncName())
	}
	return nil
}

type OptionData struct {
	Label       string
	DisplayName string
}
type Acccomp1Data struct {
	DBName string
	Konton []OptionData
	Filtyp []OptionData
}

// acccompFileTypes är filtyperna som printAvstämning kan läsa.
var acccompFileTypes = []string{"morrowcsv", "swedbcsv", "resursxlsx", "revolutcsv", "eurocardxls", "okq8csv", "lunarcsv"}

func compareaccount(w http.ResponseWriter, req *http.Request) {
	if db == nil {
		writeMessage(w, "Ingen databas är öppen.")
		return
	}

	var kontonamn = ""
	var filtyp = ""
	var file multipart.File

	// Formuläret för att välja konto och fil skickas som multipart; sidan
	// öppnas med en vanlig förfrågan utan formulär.
	err := req.ParseMultipartForm(8 << 20) // större filer buffras på disk
	if err != nil && !errors.Is(err, http.ErrNotMultipart) {
		log.Println("compareacc parseerr:", err, getCurrentFuncName())
		writeMessage(w, "Kan inte stämma av: "+formErrorText(err))
		return
	}
	if req.MultipartForm != nil {
		defer func() { _ = req.MultipartForm.RemoveAll() }()
	}
	if req.FormValue("kontonamn") != "" {
		c := newFormCheck(req)
		kontonamn = c.RequiredText("kontonamn", "Konto", maxLenKonto)
		filtyp = c.OneOf("filtyp", "Filtyp", acccompFileTypes...)
		if kontonamn != "" && !slices.Contains(getAccNames(), kontonamn) {
			c.fail("Kontot '%s' finns inte", kontonamn)
		}
		f, fileMetaData, ferr := req.FormFile("uploadfile")
		switch {
		case ferr != nil:
			c.fail("Ingen fil vald")
		case fileMetaData.Size == 0:
			_ = f.Close()
			c.fail("Filen är tom")
		default:
			file = f
			defer func() { _ = file.Close() }()
			log.Println("Uploaded filename:", fileMetaData.Filename, "size:", fileMetaData.Size)
		}
		if err := c.Err(); err != nil {
			writeMessage(w, "Kan inte stämma av: "+err.Error()+".")
			return
		}
	}

	if len(kontonamn) > 0 {
		log.Println("Valt kontonamn: ", kontonamn, " filtyp: ", filtyp)

		if err := printAvstämning(w, db, kontonamn, filtyp, file); err != nil {
			log.Println("compareacc:", err, getCurrentFuncName())
			writeMessage(w, "Kan inte stämma av: "+err.Error()+".")
		}
	} else {
		kontonamnlista := getAccNames()
		var konton []OptionData
		for _, s := range kontonamnlista {
			var konto OptionData
			konto.Label = s
			konto.DisplayName = s
			konton = append(konton, konto)
		}

		var filtyper []OptionData
		var filtyp OptionData

		filtyp = OptionData{Label: "morrowcsv", DisplayName: "MorrowBank CSV"}
		filtyper = append(filtyper, filtyp)

		filtyp = OptionData{Label: "swedbcsv", DisplayName: "Swedbank/Sparbankerna CSV"}
		filtyper = append(filtyper, filtyp)
		filtyp = OptionData{Label: "resursxlsx", DisplayName: "Resursbank/Fordkortet Xlsx"}
		filtyper = append(filtyper, filtyp)
		filtyp = OptionData{Label: "revolutcsv", DisplayName: "Revolut CSV(Excel)"}
		filtyper = append(filtyper, filtyp)
		filtyp = OptionData{Label: "eurocardxls", DisplayName: "Eurocard Xls"}
		filtyper = append(filtyper, filtyp)
		filtyp = OptionData{Label: "okq8csv", DisplayName: "OKQ8 CSV"}
		filtyper = append(filtyper, filtyp)
		filtyp = OptionData{Label: "lunarcsv", DisplayName: "Lunar CSV"}
		filtyper = append(filtyper, filtyp)

		data := Acccomp1Data{
			DBName: currentDatabase,
			Konton: konton,
			Filtyp: filtyper,
		}
		err = avstamningTemplates.ExecuteTemplate(w, "avstamning_val", data)
		if err != nil {
			log.Println("While serving HTTP acccomp1: ", err, getCurrentFuncName())
		}
	}
}
