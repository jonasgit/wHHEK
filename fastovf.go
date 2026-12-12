//-*- coding: utf-8 -*-

package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"

	"github.com/shopspring/decimal" // MIT License
)

func editfastovfHTML(w http.ResponseWriter, req *http.Request) {
	fastSidor[fixedÖverföring].sida(w, req)
}

func skapaFastOverforing(db *sql.DB, franKonto string, tillKonto string, vem string, summa decimal.Decimal, datum string, hurofta string) error {
	if db == nil {
		log.Fatal("skapaFastOverforing anropad med db=nil")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := db.ExecContext(ctx,
		`INSERT INTO Överföringar (FrånKonto,TillKonto,Belopp,Datum,HurOfta, Vad, Vem, Kontrollnr, TillDatum, Rakning) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		franKonto, tillKonto, summa, datum, hurofta, "---", vem, nil, "---", "N")

	if err != nil {
		log.Fatal(err)
	}

	return err
}

func updateFastOvfHTML(lopnr int, req *http.Request, db *sql.DB) error {
	log.Println("updateFastOvfHTML lopnr: ", lopnr)

	f, err := parseFixedForm(req)
	if err != nil {
		return err
	}

	err = updateFastOvfSQL(lopnr, db, f.fromAcc, f.toAcc, f.date, f.hurofta, f.who, f.amount)
	if err != nil {
		log.Println("Error updating fixed transfer: ", err)
		return err
	}
	return nil
}

func updateFastOvfSQL(lopnr int, db *sql.DB, fromAcc string, toAcc string, date string, hurofta string, who string, amount string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Only save what can be registered later (date ÅÅÅÅ-MM-DD and a known period).
	var err error
	date, hurofta, err = normalizeFixed(date, hurofta)
	if err != nil {
		return err
	}

	_, err = db.ExecContext(ctx,
		`UPDATE Överföringar SET FrånKonto = ?, TillKonto = ?, Datum = ?, HurOfta = ?, Vad = ?, Vem = ?, Belopp = ?, Rakning = ?, Kontrollnr = NULL WHERE (Löpnr=?)`,
		fromAcc,
		toAcc,
		date,
		hurofta,
		"---",
		who,
		AmountStr2DBStr(amount),
		// Hogia Hemekonomi registrerar bara rader med Rakning N (eller J för räkningar).
		// TillDatum (slutdatum) finns bara för fasta utgifter och lämnas orört.
		// Kontrollnr NULL är det som gör raden till en överföring i Hogia Hemekonomi.
		"N",
		lopnr)

	if err != nil {
		log.Println("Kunde inte spara den fasta transaktionen:", err)
	}
	return err
}
