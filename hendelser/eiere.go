package hendelser

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/kvasbo/aksjebok/bok"
)

type eierliste struct {
	liste  []*bok.Aksjeeier
	nokkel map[string]int
	ider   map[string]bool
}

// finn gir aksjeeierens ID, og registrerer den første gang. Samme
// investorid (eller samme navn uten id) er samme aksjeeier.
func (e *eierliste) finn(p part, merknader *[]string) string {
	id := strings.ReplaceAll(p.id, " ", "")
	k := "id:" + id
	if id == "" {
		k = "navn:" + strings.ToLower(p.navn)
	}
	if i, ok := e.nokkel[k]; ok {
		a := e.liste[i]
		// Fyll inn det som manglet første gang.
		if a.DigitalAdresse == "" {
			a.DigitalAdresse = p.epost
		}
		if a.Adresse == "" {
			a.Adresse = adresse(p)
		}
		return a.ID
	}
	a := &bok.Aksjeeier{Navn: p.navn, DigitalAdresse: p.epost, Adresse: adresse(p)}
	switch {
	case len(id) == 9 && bok.GyldigOrgnr(id):
		a.Type, a.Orgnr = bok.TypeSelskap, id
	case len(id) == 11 && alleSifre(id):
		a.Type = bok.TypePerson
		if d, ok := fraFodselsnummer(id); ok {
			a.Fodselsdato = d
		} else {
			*merknader = append(*merknader, fmt.Sprintf("%s: fant ikke fødselsdato i investorid; fyll den inn.", p.navn))
		}
	case len(id) == 6 && alleSifre(id):
		// Bare fødselsdato (DDMMÅÅ), typisk for utenlandske aksjeeiere.
		a.Type = bok.TypePerson
		if d, ok := fraDDMMAA(id); ok {
			a.Fodselsdato = d
			*merknader = append(*merknader, fmt.Sprintf("%s: investorid %s er tolket som fødselsdato %s; kontroller århundret.", p.navn, id, d.Norsk()))
		}
	default:
		a.Type = bok.TypePerson
		if selskapsnavn(p.navn) {
			a.Type = bok.TypeSelskap
			a.Orgnr = id
		}
		*merknader = append(*merknader, fmt.Sprintf("%s: investorid %q er verken gyldig organisasjonsnummer eller fødselsnummer; kontroller aksjeeieren.", p.navn, p.id))
	}
	a.ID = e.nyID(p.navn)
	e.nokkel[k] = len(e.liste)
	e.liste = append(e.liste, a)
	return a.ID
}

func (e *eierliste) nyID(navn string) string {
	r := strings.NewReplacer("æ", "ae", "ø", "o", "å", "a", "ä", "a", "ö", "o", "ü", "u", "é", "e")
	s := r.Replace(strings.ToLower(navn))
	var b strings.Builder
	for _, c := range s {
		switch {
		case c < unicode.MaxASCII && (unicode.IsLetter(c) || unicode.IsDigit(c)):
			b.WriteRune(c)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" || id == bok.SelskapetID {
		id = "eier"
	}
	ut := id
	for i := 2; e.ider[ut]; i++ {
		ut = fmt.Sprintf("%s-%d", id, i)
	}
	e.ider[ut] = true
	return ut
}

func adresse(p part) string {
	var deler []string
	if p.adresse != "" {
		deler = append(deler, p.adresse)
	}
	if s := strings.TrimSpace(p.postnr + " " + p.poststed); s != "" {
		deler = append(deler, s)
	}
	switch strings.ToLower(p.land) {
	case "", "norge", "norway", "no", "nor":
	default:
		deler = append(deler, p.land)
	}
	return strings.Join(deler, ", ")
}

func alleSifre(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func selskapsnavn(navn string) bool {
	n := strings.ToUpper(" " + navn + " ")
	for _, s := range []string{" AS ", " ASA ", " SA ", " ANS ", " DA ", " STIFTELSE", " PK ", " AB ", " LTD", " GMBH", " INC"} {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// fraFodselsnummer henter fødselsdatoen fra et norsk fødsels- eller
// D-nummer. Århundret følger av individnummeret.
func fraFodselsnummer(f string) (bok.Dato, bool) {
	dag, _ := strconv.Atoi(f[0:2])
	mnd, _ := strconv.Atoi(f[2:4])
	aa, _ := strconv.Atoi(f[4:6])
	ind, _ := strconv.Atoi(f[6:9])
	if dag > 40 { // D-nummer
		dag -= 40
	}
	if mnd > 40 { // H-nummer
		mnd -= 40
	}
	var aar int
	switch {
	case ind <= 499:
		aar = 1900 + aa
	case ind <= 749 && aa >= 54:
		aar = 1800 + aa
	case aa <= 39:
		aar = 2000 + aa
	case ind >= 900:
		aar = 1900 + aa
	default:
		return bok.Dato{}, false
	}
	return lagDato(aar, mnd, dag)
}

func fraDDMMAA(s string) (bok.Dato, bool) {
	dag, _ := strconv.Atoi(s[0:2])
	mnd, _ := strconv.Atoi(s[2:4])
	aa, _ := strconv.Atoi(s[4:6])
	aar := 1900 + aa
	if aar+100 <= time.Now().Year() {
		aar += 100
	}
	return lagDato(aar, mnd, dag)
}

func lagDato(aar, mnd, dag int) (bok.Dato, bool) {
	d := bok.NyDato(aar, time.Month(mnd), dag)
	if d.Day() != dag || int(d.Month()) != mnd {
		return bok.Dato{}, false
	}
	return d, true
}
