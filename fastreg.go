//-*- coding: utf-8 -*-

package main

// Registrera fasta transaktioner som i Hogia Hemekonomis Registrera-fönster: alla
// tillfällen som ska registreras visas i ett formulär där datum, belopp och text
// kan ändras innan de registreras. Ett tillfälle kan också hoppas över (datumet
// flyttas fram utan att något registreras) eller vänta till senare.

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/shopspring/decimal" // MIT License
)

// fastText är Text för transaktioner som registreras från fasta transaktioner.
const fastText = "Fast transaktion wHHEK"

// maxTillfällen är det högsta antalet tillfällen som visas för en fast transaktion
// åt gången, så att en gammal veckovis överföring inte ger en oändlig lista.
const maxTillfällen = 60

// Vad som görs med ett tillfälle.
const (
	valRegistrera = "registrera"
	valHoppa      = "hoppa"
	valVänta      = "vänta"
)

// fastVal är hur ett tillfälle registreras.
type fastVal struct {
	hoppaÖver bool
	regDatum  string // tomt: tillfällets datum
	belopp    decimal.Decimal
	text      string
}

// registreraTillfälle registrerar tillfället schemalagt för den fasta transaktionen
// transid, eller hoppar över det, och flyttar fram den fasta transaktionens datum
// en period. schemalagt måste vara den fasta transaktionens datum just nu; annars
// har tillfället redan hanterats (t.ex. om formuläret skickades två gånger) och
// ingenting görs. Den fasta transaktionen ändras inte i övrigt: ett ändrat belopp
// gäller bara den här gången. Typ i Transaktioner returneras.
func registreraTillfälle(db *sql.DB, transid int, schemalagt string, val fastVal) (string, error) {
	ft, err := läsFastTransaktion(db, transid)
	if err != nil {
		return "", fmt.Errorf("den fasta transaktionen finns inte")
	}
	d, err := parseFixedDate(ft.Datum)
	if err != nil {
		return "", err
	}
	s, err := parseFixedDate(schemalagt)
	if err != nil || !s.Equal(d) {
		return "", fmt.Errorf("tillfället %s är redan hanterat (nästa datum är %s)", schemalagt, ft.Datum)
	}
	// Next date first: if the period is invalid nothing is registered.
	newDatum, err := nextFixedDate(ft.Datum, ft.HurOfta)
	if err != nil {
		return "", err
	}
	if fixedEnded(ft.Datum, ft.TillDatum) {
		return "", fmt.Errorf("datumet %s är efter slutdatumet %s", ft.Datum, ft.TillDatum)
	}

	// Register with the date in standard form (ÅÅÅÅ-MM-DD), also for old rows
	// saved as e.g. 2021-1-31, so the transactions sort correctly.
	regDatum := d.Format("2006-01-02")
	if val.regDatum != "" {
		rd, err := parseFixedDate(val.regDatum)
		if err != nil {
			return "", err
		}
		regDatum = rd.Format("2006-01-02")
	}

	typ := fixedKind(ft.FranKonto, ft.Vad)
	if !val.hoppaÖver {
		log.Println("registreraTillfälle: registrerar", typ, "#", transid, regDatum, val.belopp)
		switch typ {
		case fixedÖverföring:
			addTransaktionÖverföring(db, ft.FranKonto, ft.TillKonto, regDatum, ft.Vem, val.belopp, val.text)
		case fixedInkomst:
			addTransaktionFastInkomst(db, ft.TillKonto, regDatum, ft.Vad, ft.Vem, val.belopp, val.text)
		default:
			// Även räkningar (Rakning J): wHHEK har ingen räkningsdel.
			addTransaktionInköp(db, ft.FranKonto, ft.TillKonto, regDatum, ft.Vad, ft.Vem, val.belopp, val.text, true)
		}
	}

	_, err = db.Exec(`UPDATE Överföringar SET Datum = ? WHERE Löpnr = ?`, newDatum, transid)
	return typ, err
}

// FastTillfälle är ett tillfälle då en fast transaktion ska registreras.
type FastTillfälle struct {
	Nr         int
	T          transType
	Lopnr      int
	Schemalagt string // ÅÅÅÅ-MM-DD, eller den fasta transaktionens datum om det är ogiltigt
	Fel        string // varför tillfället inte kan registreras
	Val        string // valRegistrera, valHoppa eller valVänta
	RegDatum   string
	Belopp     string
	Text       string
	Resultat   string
}

func (f FastTillfälle) nyckel() string { return strconv.Itoa(f.Lopnr) + "|" + f.Schemalagt }

// läsAllaFasta läser alla fasta transaktioner.
func läsAllaFasta(db *sql.DB) ([]transType, error) {
	return läsFasta(db, " ORDER BY Löpnr")
}

// läsFasta läser de fasta transaktioner som villkor (WHERE/ORDER BY) väljer.
func läsFasta(db *sql.DB, villkor string) ([]transType, error) {
	res, err := db.Query("SELECT Löpnr FROM Överföringar" + villkor)
	if err != nil {
		return nil, err
	}
	var löpnr []int
	for res.Next() {
		var l int
		if err := res.Scan(&l); err == nil {
			löpnr = append(löpnr, l)
		}
	}
	res.Close()
	var alla []transType
	for _, l := range löpnr {
		t, err := läsFastTransaktion(db, l)
		if err != nil {
			return nil, err
		}
		alla = append(alla, t)
	}
	return alla, nil
}

// väntandeTillfällen är alla tillfällen till och med till (ÅÅÅÅ-MM-DD) då fasta
// transaktioner ska registreras, i datumordning. En fast transaktion som ska
// registreras flera gånger (t.ex. varje vecka) ger ett tillfälle för varje gång, som
// i Hogia Hemekonomi. En fast transaktion med ogiltigt datum eller periodicitet
// ger ett tillfälle med Fel, så att den syns och kan rättas.
func väntandeTillfällen(db *sql.DB, till string) ([]FastTillfälle, error) {
	alla, err := läsAllaFasta(db)
	if err != nil {
		return nil, err
	}
	slut, err := parseFixedDate(till)
	if err != nil {
		return nil, err
	}
	var lista []FastTillfälle
	for _, t := range alla {
		lopnr, _ := strconv.Atoi(t.Löpnr)
		belopp, _ := decimal.NewFromString(SanitizeAmount(t.Belopp))
		ny := func(datum string) FastTillfälle {
			return FastTillfälle{T: t, Lopnr: lopnr, Schemalagt: datum, Val: valRegistrera,
				RegDatum: datum, Belopp: belopp.String(), Text: fastText}
		}
		d, err := parseFixedDate(t.Datum)
		if err != nil {
			f := ny(t.Datum)
			f.Fel = err.Error()
			f.Val = valVänta
			lista = append(lista, f)
			continue
		}
		if _, _, _, err := normalizePeriod(t.HurOfta); err != nil {
			if !d.After(slut) {
				f := ny(d.Format("2006-01-02"))
				f.Fel = err.Error()
				f.Val = valVänta
				lista = append(lista, f)
			}
			continue
		}
		datum := d.Format("2006-01-02")
		for n := 0; n < maxTillfällen; n++ {
			d, _ := parseFixedDate(datum)
			if d.After(slut) || fixedEnded(datum, t.TillDatum) {
				break
			}
			lista = append(lista, ny(datum))
			if datum, err = nextFixedDate(datum, t.HurOfta); err != nil {
				break
			}
		}
	}
	sort.SliceStable(lista, func(i, j int) bool {
		if lista[i].Schemalagt != lista[j].Schemalagt {
			return lista[i].Schemalagt < lista[j].Schemalagt
		}
		return lista[i].Lopnr < lista[j].Lopnr
	})
	for i := range lista {
		lista[i].Nr = i
	}
	return lista, nil
}

// registreringsTill är sista dagen som tillfällen visas för: slutet av månaden.
func registreringsTill() string {
	now := time.Now()
	return time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
}

type FastaRegData struct {
	Till       string
	Tillfällen []FastTillfälle
	Resultat   []FastTillfälle
	Fel        string
}

// hanteraRegistrering registrerar det som skickats med formuläret (action
// registrera) och visar sedan de tillfällen som fortfarande väntar.
func hanteraRegistrering(w http.ResponseWriter, req *http.Request, db *sql.DB) {
	if db == nil {
		writeMessage(w, "Ingen databas är öppen.")
		return
	}
	if !parseFormOrFail(w, req) {
		return
	}
	data := FastaRegData{Till: registreringsTill()}
	var inskickat map[string]FastTillfälle
	if req.FormValue("action") == "registrera" {
		resultat, skickat, err := registreraFormulär(req, db)
		if err != nil {
			data.Fel = "Ingenting registrerades: " + err.Error()
			inskickat = skickat
		}
		data.Resultat = resultat
	}
	lista, err := väntandeTillfällen(db, data.Till)
	if err != nil {
		writeMessage(w, "Kunde inte läsa de fasta transaktionerna: "+err.Error())
		return
	}
	// Efter fel: visa det som skrevs.
	for i, f := range lista {
		if s, ok := inskickat[f.nyckel()]; ok {
			lista[i].Val, lista[i].RegDatum, lista[i].Belopp, lista[i].Text = s.Val, s.RegDatum, s.Belopp, s.Text
		}
	}
	data.Tillfällen = lista
	visaFasta(w, "registrera", data)
}

// registreraFormulär kontrollerar hela formuläret och registrerar sedan
// tillfällena, för varje fast transaktion i datumordning. Är något fält fel
// registreras ingenting, och det inskickade returneras så att det kan visas igen.
// Ett tillfälle som ska vänta gör att senare tillfällen för samma fasta
// transaktion också väntar.
func registreraFormulär(req *http.Request, db *sql.DB) ([]FastTillfälle, map[string]FastTillfälle, error) {
	c := newFormCheck(req)
	n := c.Int("n", "Antal", 0, 10000, true, 0)
	if err := c.Err(); err != nil {
		return nil, nil, err
	}
	var skickat []FastTillfälle
	vals := map[int]fastVal{}
	efter := map[string]FastTillfälle{}
	for i := 0; i < n; i++ {
		rad := strconv.Itoa(i)
		f := FastTillfälle{Nr: i}
		etikett := "Rad " + strconv.Itoa(i+1) + ": "
		f.Lopnr = c.Int("l"+rad, etikett+"Löpnr", 0, 1<<31-1, true, -1)
		// Schemalagt är datumet som visades. Det kan vara ett trasigt datum från
		// databasen (raden visas då med Fel) och tolkas när tillfället registreras.
		f.Schemalagt = c.RequiredText("s"+rad, etikett+"Schemalagt datum", maxLenDatum)
		f.Val = c.OneOf("v"+rad, etikett+"Åtgärd", valRegistrera, valHoppa, valVänta)
		f.RegDatum, f.Belopp, f.Text = req.FormValue("d"+rad), req.FormValue("b"+rad), req.FormValue("t"+rad)
		efter[f.nyckel()] = f
		if f.Val == valRegistrera {
			datum := c.Date("d"+rad, etikett+"Datum", true)
			belopp, _ := c.Amount("b"+rad, etikett+"Belopp", true)
			text := c.Text("t"+rad, etikett+"Text", maxLenText)
			vals[i] = fastVal{regDatum: datum, belopp: belopp, text: text}
		}
		skickat = append(skickat, f)
	}
	if err := c.Err(); err != nil {
		return nil, efter, err
	}

	// Per fast transaktion, i datumordning.
	sort.SliceStable(skickat, func(i, j int) bool {
		if skickat[i].Lopnr != skickat[j].Lopnr {
			return skickat[i].Lopnr < skickat[j].Lopnr
		}
		return skickat[i].Schemalagt < skickat[j].Schemalagt
	})
	väntar := map[int]bool{}
	for k, f := range skickat {
		ft, err := läsFastTransaktion(db, f.Lopnr)
		if err == nil {
			f.T = ft
		}
		switch {
		case väntar[f.Lopnr]:
			f.Resultat = "Väntar (ett tidigare tillfälle väntar)"
		case f.Val == valVänta:
			f.Resultat = "Väntar"
			väntar[f.Lopnr] = true
		default:
			val := vals[f.Nr]
			val.hoppaÖver = f.Val == valHoppa
			typ, err := registreraTillfälle(db, f.Lopnr, f.Schemalagt, val)
			switch {
			case err != nil:
				f.Resultat = "Inte registrerad: " + err.Error()
				väntar[f.Lopnr] = true
			case val.hoppaÖver:
				f.Resultat = "Hoppades över"
			default:
				f.RegDatum = val.regDatum
				f.Belopp = val.belopp.String()
				f.Resultat = "Registrerad som " + typ
			}
		}
		skickat[k] = f
	}
	sort.SliceStable(skickat, func(i, j int) bool {
		if skickat[i].Schemalagt != skickat[j].Schemalagt {
			return skickat[i].Schemalagt < skickat[j].Schemalagt
		}
		return skickat[i].Lopnr < skickat[j].Lopnr
	})
	return skickat, nil, nil
}
