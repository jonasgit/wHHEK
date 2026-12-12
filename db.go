//-*- coding: utf-8 -*-

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

// FileExists  The below function checks if a regular file (not directory) with a
func FileExists(filepath string) bool {

	fileinfo, err := os.Stat(filepath)

	if os.IsNotExist(err) {
		return false
	}
	// Return false if the fileinfo says the file path is a directory.
	return !fileinfo.IsDir()
}

func openSqlite(filename string) *sql.DB {
	currentDatabase = "NONE"
	dbtype = 0

	db, err := sql.Open("sqlite3", filename)
	if err != nil {
		log.Println("openSqlite:", err)
		return nil
	}

	currentDatabase = filename
	dbtype = 2

	return db
}

// SkapaTomDB skapar en ny SQLite-databas och lämnar den öppen i den globala db.
// En befintlig fil med samma namn tas bort först.
func SkapaTomDB(filename string) error {
	if FileExists(filename) {
		if err := os.Remove(filename); err != nil {
			return fmt.Errorf("kunde inte ta bort %s: %w", filename, err)
		}
	}

	db = openSqlite(filename)
	if db == nil {
		return fmt.Errorf("kunde inte skapa databasen %s", filename)
	}
	if err := InitiateDB(db); err != nil {
		closeDB()
		return err
	}
	return nil
}

// InitiateDB skapar tabeller, index och startdata i en ny, tom SQLite-databas.
// Allt görs i en databastransaktion: vid fel returneras felet och databasen
// lämnas tom i stället för halvfärdig.
func InitiateDB(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("InitiateDB: ingen databas")
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("InitiateDB: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	r, err := kompletteraDB(tx, false)
	if err != nil {
		return fmt.Errorf("InitiateDB: %w", err)
	}
	if len(r.Varningar) > 0 {
		return fmt.Errorf("InitiateDB: %s", strings.Join(r.Varningar, " "))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("InitiateDB: %w", err)
	}
	return nil
}

func getdbpw(db *sql.DB) string {
	var Losenord []byte // size 8

	// En databas utan DtbVer, eller utan rad i den, har inget lösenord.
	// kompletteraDB lägger till tabellen och raden när databasen har öppnats.
	if _, finns, err := tabellensKolumner(db, "DtbVer"); err == nil && !finns {
		return " "
	}
	err := db.QueryRow("SELECT Losenord FROM DtbVer").Scan(&Losenord)
	if errors.Is(err, sql.ErrNoRows) {
		return " "
	}
	if err != nil {
		log.Panic(err)
	}
	pw := toUtf8(Losenord)
	//log.Printf("getdbpwd %s %d\n", pw, len(pw))

	return pw
}

func setdbpw(db *sql.DB, pwd string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := db.ExecContext(ctx,
		`UPDATE DtbVer SET Losenord = ?`,
		pwd)
	return err
}

// namnUpptaget ger true om någon annan rad än den med löpnr lopnr i table
// redan har värdet value i column. Ange lopnr -1 för en ny rad. table och
// column kommer alltid från koden, aldrig från användaren.
//
// I Access jämförs text utan hänsyn till versaler, i SQLite med.
func namnUpptaget(ctx context.Context, db *sql.DB, table, column, value string, lopnr int) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("ingen databas är öppen")
	}
	var antal int
	query := "SELECT COUNT(*) FROM " + table + " WHERE " + column + " = ? AND Löpnr <> ?"
	if err := db.QueryRowContext(ctx, query, value, lopnr).Scan(&antal); err != nil {
		return false, fmt.Errorf("kunde inte läsa %s: %w", table, err)
	}
	return antal > 0, nil
}
