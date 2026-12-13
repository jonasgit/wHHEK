//-*- coding: utf-8 -*-

package main

// Årsskiftesrutin, motsvarar Arkiv → Årsskiftesrutin i Hogias HemEkonomi.
//
// 1. Konton: SaldoArsskifte = Saldo och ArsskifteManad = "Jan" för alla konton.
// 2. Budget, ett av tre val:
//    - "noll":   Jan … Dec sätts till 0 för alla rader.
//    - "budget": föregående års budget behålls, inget ändras.
//    - "utfall": Jan … Dec nollställs och blir sedan summan av valt års
//                transaktioner vars Vad är lika med budgetradens Typ, per månad.
//                Transaktionens Typ och budgetradens Inkomst bryr vi oss inte om,
//                precis som i originalet.
// Transaktioner läses bara. Till skillnad från originalet görs allt i en
// databastransaktion, så ett avbrott lämnar inte databasen halvändrad.

import (
	"database/sql"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

const (
	arsskifteBudgetNoll   = "noll"
	arsskifteBudgetBudget = "budget"
	arsskifteBudgetUtfall = "utfall"
)

// ArsskiftePageView skickas till mallen "arsskifte_page".
type ArsskiftePageView struct {
	Database     string
	HasDB        bool
	Year         string // förslag på år för "Föregående års utfall"
	Budgetval    string
	Message      string
	ErrorMessage string
}

// ArsskifteResult beskriver vad årsskiftesrutinen ändrade.
type ArsskifteResult struct {
	Konton        int64
	BudgetNollade int64
	BudgetUtfall  int64 // antal budgetrader som fick belopp från utfallet
	Year          int
}

// arsskifteDefaultYear ger året som föreslås för "Föregående års utfall":
// i december innevarande år, annars föregående år (som originalet).
func arsskifteDefaultYear(now time.Time) int {
	if now.Month() == time.December {
		return now.Year()
	}
	return now.Year() - 1
}

// parseArsskifteYear tolkar året som i originalets "Ange år": två siffror
// blir 19xx, annars krävs fyra siffror, och året får inte vara senare än
// innevarande år.
func parseArsskifteYear(s string, now time.Time) (int, error) {
	s = strings.TrimSpace(s)
	ogiltigt := fmt.Errorf("ogiltigt årtal: %q", s)
	if len(s) != 2 && len(s) != 4 {
		return 0, ogiltigt
	}
	year, err := strconv.Atoi(s)
	if err != nil || year < 0 {
		return 0, ogiltigt
	}
	if len(s) == 2 {
		year += 1900
	}
	if year > now.Year() {
		return 0, ogiltigt
	}
	return year, nil
}

// budgetMonthsSQL är "Jan = ?, Feb = ?, …, Dec = ?".
func budgetMonthsSQL() string {
	parts := make([]string, len(monthNames))
	for i, m := range monthNames {
		parts[i] = m + " = ?"
	}
	return strings.Join(parts, ", ")
}

// utforArsskifte kör årsskiftesrutinen. budgetval är arsskifteBudgetNoll,
// arsskifteBudgetBudget eller arsskifteBudgetUtfall; year används bara för
// det sistnämnda.
func utforArsskifte(db *sql.DB, budgetval string, year int) (ArsskifteResult, error) {
	res := ArsskifteResult{Year: year}
	if db == nil {
		return res, fmt.Errorf("ingen databas är öppen")
	}
	switch budgetval {
	case arsskifteBudgetNoll, arsskifteBudgetBudget, arsskifteBudgetUtfall:
	default:
		return res, fmt.Errorf("okänt budgetval: %q", budgetval)
	}

	tx, err := db.Begin()
	if err != nil {
		return res, fmt.Errorf("kunde inte starta databastransaktion: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Konton
	r, err := tx.Exec(`UPDATE Konton SET SaldoArsskifte = Saldo, ArsskifteManad = ?`, "Jan")
	if err != nil {
		return res, fmt.Errorf("kunde inte uppdatera konton: %w", err)
	}
	res.Konton, _ = r.RowsAffected()

	// 2. Budget
	if budgetval == arsskifteBudgetNoll || budgetval == arsskifteBudgetUtfall {
		zero := AmountDec2DBStr(decimal.Zero)
		args := make([]any, len(monthNames))
		for i := range args {
			args[i] = zero
		}
		r, err = tx.Exec(`UPDATE Budget SET `+budgetMonthsSQL(), args...)
		if err != nil {
			return res, fmt.Errorf("kunde inte nollställa budget: %w", err)
		}
		res.BudgetNollade, _ = r.RowsAffected()
	}

	if budgetval == arsskifteBudgetUtfall {
		n, err := budgetFranUtfall(tx, year)
		if err != nil {
			return res, err
		}
		res.BudgetUtfall = n
	}

	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("kunde inte spara ändringarna: %w", err)
	}
	return res, nil
}

// budgetFranUtfall sätter varje budgetrads månader till summan av årets
// transaktioner med Vad = budgetradens Typ. Budgeten ska redan vara nollställd.
func budgetFranUtfall(tx *sql.Tx, year int) (int64, error) {
	y := strconv.Itoa(year)
	rows, err := tx.Query(`SELECT Vad, Belopp, Datum FROM Transaktioner WHERE Datum >= ? AND Datum <= ?`,
		y+"-01-01", y+"-12-31")
	if err != nil {
		return 0, fmt.Errorf("kunde inte läsa transaktioner: %w", err)
	}

	sums := map[string]*[12]decimal.Decimal{}
	var order []string
	for rows.Next() {
		var vadBuf, beloppBuf, datumBuf []byte
		if err := rows.Scan(&vadBuf, &beloppBuf, &datumBuf); err != nil {
			rows.Close()
			return 0, fmt.Errorf("kunde inte läsa transaktion: %w", err)
		}
		datum := toUtf8(datumBuf)
		if len(datum) < 7 || datum[0:4] != y {
			log.Println("budgetFranUtfall: hoppar över datum", datum)
			continue
		}
		month, err := strconv.Atoi(datum[5:7])
		if err != nil || month < 1 || month > 12 {
			log.Println("budgetFranUtfall: trasigt datum", datum)
			continue
		}
		belopp, err := decimal.NewFromString(SanitizeAmount(toUtf8(beloppBuf)))
		if err != nil {
			log.Println("budgetFranUtfall: trasigt belopp", toUtf8(beloppBuf))
			continue
		}
		vad := toUtf8(vadBuf)
		s, ok := sums[vad]
		if !ok {
			s = &[12]decimal.Decimal{}
			sums[vad] = s
			order = append(order, vad)
		}
		s[month-1] = s[month-1].Add(belopp)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, fmt.Errorf("kunde inte läsa transaktioner: %w", err)
	}

	// Typ i Budget är unik i praktiken; finns dubletter får alla samma summa,
	// som i originalet.
	var updated int64
	stmt := `UPDATE Budget SET ` + budgetMonthsSQL() + ` WHERE Typ = ?`
	for _, vad := range order {
		s := sums[vad]
		args := make([]any, 0, 13)
		for _, v := range s {
			args = append(args, AmountDec2DBStr(v))
		}
		args = append(args, vad)
		r, err := tx.Exec(stmt, args...)
		if err != nil {
			return 0, fmt.Errorf("kunde inte uppdatera budget för %s: %w", vad, err)
		}
		n, _ := r.RowsAffected()
		updated += n
	}
	return updated, nil
}

// sakerhetskopiera kopierar databasfilen till <namn>_ÅÅÅÅMMDD_TTMMSS<ändelse>
// i samma katalog och returnerar det nya filnamnet. Kopian kan öppnas från
// startsidan.
func sakerhetskopiera(filename string, now time.Time) (string, error) {
	if filename == "" || filename == "NONE" {
		return "", fmt.Errorf("ingen databas är öppen")
	}
	ext := filepath.Ext(filename)
	backup := strings.TrimSuffix(filename, ext) + "_" + now.Format("20060102_150405") + ext

	in, err := os.Open(filename)
	if err != nil {
		return "", fmt.Errorf("kunde inte öppna databasfilen: %w", err)
	}
	defer in.Close()

	out, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", fmt.Errorf("kunde inte skapa säkerhetskopia: %w", err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(backup)
		return "", fmt.Errorf("kunde inte skriva säkerhetskopia: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(backup)
		return "", fmt.Errorf("kunde inte skriva säkerhetskopia: %w", err)
	}
	return backup, nil
}

var arsskifteTemplates = template.Must(template.ParseFS(htmlTemplates, "html/arsskifte.html"))

func renderArsskifte(w http.ResponseWriter, name string, page ArsskiftePageView) {
	if err := arsskifteTemplates.ExecuteTemplate(w, name, page); err != nil {
		log.Printf("arsskifte: render %s: %v", name, err)
	}
}

func hanteraArsskifte(w http.ResponseWriter, req *http.Request) {
	now := time.Now()

	page := ArsskiftePageView{
		Database:  currentDatabase,
		HasDB:     db != nil,
		Year:      strconv.Itoa(arsskifteDefaultYear(now)),
		Budgetval: arsskifteBudgetBudget,
	}

	if err := req.ParseForm(); err != nil {
		log.Printf("arsskifte: %v", err)
		page.ErrorMessage = formErrorText(err)
	} else if req.Method == http.MethodPost && page.HasDB {
		switch req.FormValue("action") {
		case "backup":
			backup, err := sakerhetskopiera(currentDatabase, now)
			if err != nil {
				page.ErrorMessage = err.Error()
			} else {
				page.Message = "Säkerhetskopia sparad som " + backup + "."
			}
		case "utfor":
			c := newFormCheck(req)
			// Vid fel visas standardvalet igen; inget utförs eftersom c.Err() != nil.
			if v := c.OneOf("budget", "Budget", arsskifteBudgetNoll, arsskifteBudgetBudget, arsskifteBudgetUtfall); v != "" {
				page.Budgetval = v
			}
			page.Year = req.FormValue("year")
			year := 0
			err := c.Err()
			if err == nil && page.Budgetval == arsskifteBudgetUtfall {
				// parseArsskifteYear godtar bara två eller fyra siffror.
				year, err = parseArsskifteYear(page.Year, now)
			}
			var res ArsskifteResult
			if err == nil {
				res, err = utforArsskifte(db, page.Budgetval, year)
			}
			if err != nil {
				log.Printf("arsskifte: %v", err)
				page.ErrorMessage = "Årsskiftesrutinen utfördes inte: " + err.Error()
			} else {
				page.Message = arsskifteMessage(res, page.Budgetval)
			}
		default:
			page.ErrorMessage = "Okänd åtgärd."
		}
	}

	log.Printf("arsskifte: %s action=%q", req.Method, req.FormValue("action"))

	// Med htmx byts bara resultatrutan ut.
	if req.Header.Get("HX-Request") == "true" {
		renderArsskifte(w, "arsskifte_result", page)
		return
	}
	renderArsskifte(w, "arsskifte_page", page)
}

func arsskifteMessage(res ArsskifteResult, budgetval string) string {
	msg := fmt.Sprintf("Årsskiftesrutinen är klar. Utgående saldo sparat som startsaldo för %d konton.", res.Konton)
	switch budgetval {
	case arsskifteBudgetNoll:
		msg += fmt.Sprintf(" Budgeten nollställd (%d rader).", res.BudgetNollade)
	case arsskifteBudgetBudget:
		msg += " Föregående års budget behålls."
	case arsskifteBudgetUtfall:
		msg += fmt.Sprintf(" Budgeten (%d rader) satt till utfallet för %d; %d rader hade transaktioner.",
			res.BudgetNollade, res.Year, res.BudgetUtfall)
	}
	return msg
}
