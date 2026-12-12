//-*- coding: utf-8 -*-

package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"

	"github.com/shopspring/decimal" // MIT License
)

func editfastutgHTML(w http.ResponseWriter, req *http.Request) {
	fastSidor[fixedUtgift].sida(w, req)
}

func skapaFastUtgift(db *sql.DB, vad string, konto string, vem string, plats string, summa decimal.Decimal, datum string, hurofta string) error {
	if db == nil {
		log.Panic("skapaFastUtgift anropad med db=nil")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := db.ExecContext(ctx,
		`INSERT INTO Överföringar (FrånKonto,TillKonto,Belopp,Datum,HurOfta, Vad, Vem, Kontrollnr, TillDatum, Rakning) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, konto, plats, summa, datum, hurofta, vad, vem, nästaKontrollnr(db), "---", "N")

	if err != nil {
		log.Panic(err)
	}

	return err
}

func updateFastUtgHTML(lopnr int, req *http.Request, db *sql.DB) error {
	log.Println("updateFastUtgHTML lopnr: ", lopnr)

	f, err := parseFixedForm(req)
	if err != nil {
		return err
	}

	err = updateFastUtgSQL(lopnr, db, f.fromAcc, f.toAcc, f.date, f.hurofta, f.tilldatum, f.what, f.who, f.amount, f.rakning)
	if err != nil {
		log.Println("Error updating fixed expense: ", err)
		return err
	}
	return nil
}

func updateFastUtgSQL(lopnr int, db *sql.DB, fromAcc string, toAcc string, date string, hurofta string, tilldatum string, what string, who string, amount string, rakning string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Only save what can be registered later (date ÅÅÅÅ-MM-DD and a known period).
	var err error
	date, hurofta, err = normalizeFixed(date, hurofta)
	if err != nil {
		return err
	}
	// Hogia Hemekonomi registrerar bara rader med Rakning J (räkning) eller N.
	rakning, err = normalizeRakning(rakning)
	if err != nil {
		return err
	}
	// empty string is not allowed in MDB
	tilldatum = normalizeTillDatum(tilldatum)
	_, err = db.ExecContext(ctx,
		`UPDATE Överföringar SET FrånKonto = ?, TillKonto = ?, Datum = ?, HurOfta = ?, TillDatum = ?, Vad = ?, Vem = ?, Belopp = ?, Rakning = ? WHERE (Löpnr=?)`,
		fromAcc,
		toAcc,
		date,
		hurofta,
		tilldatum,
		what,
		who,
		AmountStr2DBStr(amount),
		rakning,
		lopnr)

	if err != nil {
		log.Println("Kunde inte spara den fasta transaktionen:", err)
	}
	return err
}
