//-*- coding: utf-8 -*-

package main

import (
	"html/template"
	"log"
	"net/http"
)

// passordTemplates innehåller mallarna för lösenordshanteringen (html/passord.html).
var passordTemplates = template.Must(template.ParseFS(htmlTemplates, "html/passord.html"))

func renderPassord(w http.ResponseWriter, name string, data any) {
	if err := passordTemplates.ExecuteTemplate(w, name, data); err != nil {
		log.Println("While serving HTTP "+name+": ", err)
	}
}

// PwdData är data till mallen "passord_svar". Finns, Fel och Olika är fel i den
// ordningen; OK visar Klart.
type PwdData struct {
	Finns bool // det finns redan ett lösenord (sätt)
	Fel   bool // angett lösenord stämmer inte (byt, ta bort)
	Olika bool // de nya lösenorden är olika inskrivna
	OK    bool
	Klart string
}

func setPasswd(w http.ResponseWriter, pwd2 string, pwd3 string) {
	oldpwd := getdbpw(db)

	pwdexists := oldpwd != " "
	pwddiff := pwd2 != pwd3
	pwdok := !(pwdexists || pwddiff)

	if pwdok {
		_ = setdbpw(db, pwd2)
	}

	renderPassord(w, "passord_svar", PwdData{Finns: pwdexists, Olika: pwddiff, OK: pwdok, Klart: "Lösenord satt."})
}

func changePasswd(w http.ResponseWriter, pwd1 string, pwd2 string, pwd3 string) {
	oldpwd := getdbpw(db)

	pwdmiss := pwd1 != oldpwd
	pwddiff := pwd2 != pwd3
	pwdok := !(pwdmiss || pwddiff)

	if pwdok {
		_ = setdbpw(db, pwd2)
	}

	renderPassord(w, "passord_svar", PwdData{Fel: pwdmiss, Olika: pwddiff, OK: pwdok, Klart: "Lösenord bytt."})
}

func delPasswd(w http.ResponseWriter, pwd1 string) {
	oldpwd := getdbpw(db)

	pwdmiss := pwd1 != oldpwd
	pwdok := !pwdmiss

	if pwdok {
		_ = setdbpw(db, " ")
	}

	renderPassord(w, "passord_svar", PwdData{Fel: pwdmiss, OK: pwdok, Klart: "Lösenord borttaget."})
}

func passwordmgmt(w http.ResponseWriter, req *http.Request) {
	//log.Println("passwordmgmt")

	if !parseFormOrFail(w, req) {
		return
	}
	if db == nil {
		writeMessage(w, "Ingen databas är öppen.")
		return
	}

	//typ := req.FormValue("submit")
	//log.Println("typ: ", typ)
	action := req.FormValue("action")
	//log.Println("action: ", action)

	pwd1 := req.FormValue("pwd1")
	//log.Println("pwd1: ", pwd1)
	pwd2 := req.FormValue("pwd2")
	//log.Println("pwd2: ", pwd2)
	pwd3 := req.FormValue("pwd3")
	//log.Println("pwd3: ", pwd3)

	// Lösenordet sparas i DtbVer.Losenord som rymmer 8 tecken.
	if action == "set" || action == "change" {
		if pwd2 == "" || pwd2 == " " {
			writeMessage(w, "Lösenordet ändrades inte: nytt lösenord saknas.")
			return
		}
		if err := checkText(pwd2, maxLenLosenord); err != nil {
			writeMessage(w, "Lösenordet ändrades inte: lösenordet "+err.Error()+".")
			return
		}
	}

	switch action {
	case "set":
		setPasswd(w, pwd2, pwd3)
	case "change":
		changePasswd(w, pwd1, pwd2, pwd3)
	case "delete":
		delPasswd(w, pwd1)
	default:
		renderPassord(w, "passord", nil)
	}
}
