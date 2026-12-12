//-*- coding: utf-8 -*-

package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"

	"github.com/shopspring/decimal" // MIT License
)

func editfastinkHTML(w http.ResponseWriter, req *http.Request) {
	fastSidor[fixedInkomst].sida(w, req)
}

func skapaFastInkomst(db *sql.DB, vad string, konto string, vem string, plats string, summa decimal.Decimal, datum string, hurofta string) error {
	if db == nil {
		log.Panic("skapaFastInkomst anropad med db=nil")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := db.ExecContext(ctx,
		`INSERT INTO Överföringar (FrånKonto,TillKonto,Belopp,Datum,HurOfta, Vad, Vem, Kontrollnr, TillDatum, Rakning) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, plats, konto, summa, datum, hurofta, vad, vem, nästaKontrollnr(db), "---", "N")

	if err != nil {
		log.Panic(err)
	}

	return err
}

func updateFastInkHTML(lopnr int, req *http.Request, db *sql.DB) error {
	log.Println("updateFastInkHTML lopnr: ", lopnr)

	f, err := parseFixedForm(req)
	if err != nil {
		return err
	}

	err = updateFastInkSQL(lopnr, db, f.toAcc, f.date, f.hurofta, f.what, f.who, f.amount)
	if err != nil {
		log.Println("Error updating fixed income: ", err)
		return err
	}
	return nil
}

func updateFastInkSQL(lopnr int, db *sql.DB, toAcc string, date string, hurofta string, what string, who string, amount string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Only save what can be registered later (date ÅÅÅÅ-MM-DD and a known period).
	var err error
	date, hurofta, err = normalizeFixed(date, hurofta)
	if err != nil {
		return err
	}

	_, err = db.ExecContext(ctx,
		`UPDATE Överföringar SET FrånKonto = ?, TillKonto = ?, Datum = ?, HurOfta = ?, Vad = ?, Vem = ?, Belopp = ?, Rakning = ? WHERE (Löpnr=?)`,
		"---",
		toAcc,
		date,
		hurofta,
		what,
		who,
		AmountStr2DBStr(amount),
		// Hogia Hemekonomi registrerar bara rader med Rakning N (eller J för räkningar).
		// TillDatum (slutdatum) finns bara för fasta utgifter och lämnas orört.
		"N",
		lopnr)

	if err != nil {
		log.Println("Kunde inte spara den fasta transaktionen:", err)
	}
	return err
}
