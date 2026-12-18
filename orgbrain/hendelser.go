// Package orgbrain leser eksportfiler (xlsx) fra Orgbrain og bygger en
// aksjebok av hendelsesloggen. Hver hendelse føres som
// en transaksjon og kontrolleres på vanlig måte; bryter én en regel,
// avvises hele innlesingen.
//
// Formatet har én overskriftsrad som begynner med «Type», og kolonner som
// Dato, Hendelsesreferanse, Aksjeklasse, Antall, Pris, Aksjenummer og
// kjøper- og selgerfelt (navn, investorid, e-post, adresse, postnr,
// poststed, land). Støttede hendelsestyper er Stiftelse og Kjøp/salg.
package orgbrain

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Oslo også der systemet mangler tidssonedata

	"github.com/kvasbo/aksjebok/bok"
)

// Valg styrer det kildefilen ikke sier noe om.
type Valg struct {
	// Selskapets navn og organisasjonsnummer.
	Navn, Orgnr string
	// Pålydende per aksje. Null betyr prisen i stiftelsen.
	Palydende bok.Belop
	// Vedtektene ved stiftelsen.
	Vedtekter bok.Vedtekter
	// Status som føres på hver overdragelse der vedtektene krever samtykke
	// (normalt "gitt"; datoen settes da til overdragelsesdatoen) eller
	// aksjeeierne har forkjøpsrett. Tom gir feil når det trengs.
	Samtykke     string
	Forkjopsrett string
}

// Resultat er den innleste boken og merknader om det som ble antatt eller
// utelatt.
type Resultat struct {
	Bok       *bok.Aksjebok
	Merknader []string
}

type part struct {
	navn, id, epost, adresse, postnr, poststed, land string
}

type hendelse struct {
	rad                    int
	typ, ref, klasse       string
	dato                   bok.Dato
	antall                 int64
	pris                   bok.Belop
	harPris                bool
	aksjer                 bok.Aksjenumre
	kjoper, selger         part
	kjoperEier, selgerEier string
}

// Les leser en xlsx-fil.
func Les(r io.ReaderAt, storrelse int64, v Valg) (*Resultat, error) {
	rader, err := lesXLSX(r, storrelse)
	if err != nil {
		return nil, err
	}
	return fraRader(rader, v)
}

var oslo = func() *time.Location {
	l, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		return time.UTC
	}
	return l
}()

func fraRader(rader [][]string, v Valg) (*Resultat, error) {
	hode := -1
	for i, r := range rader {
		if len(r) > 0 && strings.EqualFold(strings.TrimSpace(r[0]), "Type") {
			hode = i
			break
		}
	}
	if hode < 0 {
		return nil, fmt.Errorf("fant ingen overskriftsrad som begynner med «Type»")
	}
	kol := map[string]int{}
	for i, n := range rader[hode] {
		n = strings.ToLower(strings.TrimSpace(n))
		if _, finnes := kol[n]; !finnes && n != "" {
			kol[n] = i
		}
	}
	for _, p := range []string{"dato", "antall", "kjøper", "investorid kjøper"} {
		if _, ok := kol[p]; !ok {
			return nil, fmt.Errorf("kolonnen «%s» mangler", p)
		}
	}
	celle := func(r []string, navn string) string {
		i, ok := kol[navn]
		if !ok || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i])
	}
	lesPart := func(r []string, rolle string) part {
		return part{
			navn: celle(r, rolle), id: celle(r, "investorid "+rolle), epost: celle(r, "e-post "+rolle),
			adresse: celle(r, "adresse "+rolle), postnr: celle(r, "postnr "+rolle),
			poststed: celle(r, "poststed "+rolle), land: celle(r, "land "+rolle),
		}
	}

	var err error
	res := &Resultat{Bok: bok.Ny(v.Navn, v.Orgnr)}
	var hendelser []hendelse
	for i := hode + 1; i < len(rader); i++ {
		r := rader[i]
		if strings.TrimSpace(strings.Join(r, "")) == "" {
			continue
		}
		h := hendelse{rad: i + 1, typ: celle(r, "type"), ref: celle(r, "hendelsesreferanse"), klasse: celle(r, "aksjeklasse")}
		feil := func(format string, a ...any) error {
			return fmt.Errorf("rad %d (%s): %s", h.rad, h.typ, fmt.Sprintf(format, a...))
		}
		if h.dato, err = tolkDato(celle(r, "dato")); err != nil {
			return nil, feil("%v", err)
		}
		if h.antall, err = strconv.ParseInt(strings.ReplaceAll(celle(r, "antall"), " ", ""), 10, 64); err != nil || h.antall <= 0 {
			return nil, feil("ugyldig antall %q", celle(r, "antall"))
		}
		if p := celle(r, "pris"); p != "" {
			if h.pris, err = bok.ParseBelop(p); err != nil {
				return nil, feil("pris: %v", err)
			}
			h.harPris = true
		}
		if a := celle(r, "aksjenummer"); a != "" {
			if h.aksjer, err = bok.ParseAksjenumre(a); err != nil {
				return nil, feil("aksjenummer: %v", err)
			}
		}
		h.kjoper, h.selger = lesPart(r, "kjøper"), lesPart(r, "selger")
		hendelser = append(hendelser, h)
	}
	if len(hendelser) == 0 {
		return nil, fmt.Errorf("fant ingen hendelser")
	}

	// Aksjeklasser: én klasse (eller ingen) føres uten klasser.
	klasser := map[string]bool{}
	for _, h := range hendelser {
		if h.klasse != "" {
			klasser[h.klasse] = true
		}
	}
	if len(klasser) > 1 {
		return nil, fmt.Errorf("filen har flere aksjeklasser; det støtter ikke innlesingen ennå")
	}

	// Aksjeeiere i den rekkefølgen de dukker opp.
	eiere := &eierliste{ider: map[string]bool{}, nokkel: map[string]int{}}
	for i := range hendelser {
		h := &hendelser[i]
		if h.kjoper.navn == "" {
			return nil, fmt.Errorf("rad %d: kjøper/mottaker mangler", h.rad)
		}
		h.kjoperEier = eiere.finn(h.kjoper, &res.Merknader)
		if h.selger.navn != "" {
			h.selgerEier = eiere.finn(h.selger, &res.Merknader)
		}
	}
	for _, a := range eiere.liste {
		if err := res.Bok.LeggTilAksjeeier(*a); err != nil {
			return nil, fmt.Errorf("aksjeeier %s: %w", a.Navn, err)
		}
	}

	// Stiftelsen er de første radene av typen Stiftelse med samme dato.
	if !erType(hendelser[0].typ, "stiftelse") {
		return nil, fmt.Errorf("rad %d: første hendelse må være en stiftelse, ikke %q", hendelser[0].rad, hendelser[0].typ)
	}
	n := 0
	for n < len(hendelser) && erType(hendelser[n].typ, "stiftelse") && hendelser[n].dato.Equal(hendelser[0].dato.Time) {
		n++
	}
	st, err := stiftelse(hendelser[:n], v, res)
	if err != nil {
		return nil, err
	}
	if _, _, err := res.Bok.LeggTil(st); err != nil {
		return nil, fmt.Errorf("rad %d (stiftelse): %w", hendelser[0].rad, err)
	}
	antattStatus := false
	for _, h := range hendelser[n:] {
		var t bok.Transaksjon
		switch {
		case erType(h.typ, "kjøp/salg"), erType(h.typ, "kjøp"), erType(h.typ, "salg"):
			var antatt bool
			t, antatt, err = overdragelse(res.Bok, h, v)
			antattStatus = antattStatus || antatt
		case erType(h.typ, "stiftelse"):
			err = fmt.Errorf("stiftelse etter første innføring")
		default:
			err = fmt.Errorf("hendelsestypen støttes ikke ennå")
		}
		if err == nil {
			_, _, err = res.Bok.LeggTil(t)
		}
		if err != nil {
			return nil, fmt.Errorf("rad %d (%s %s, ref. %s): %w", h.rad, h.typ, h.dato.Norsk(), h.ref, err)
		}
	}
	if antattStatus {
		res.Merknader = append(res.Merknader, fmt.Sprintf(
			"Orgbrain-eksporten sier ikke noe om samtykke og forkjøpsrett. Overdragelsene er ført med samtykke %q og forkjøpsrett %q etter valgene ved importen, og har en merknad om det.",
			v.Samtykke, v.Forkjopsrett))
	}
	res.Merknader = append(res.Merknader,
		"Kontaktperson, telefonnummer, VPS-/kontonummer og LEI er ikke tatt med; aksjeeierboken skal ikke ha dem (§ 4-5).")
	return res, nil
}

func stiftelse(hs []hendelse, v Valg, res *Resultat) (bok.Transaksjon, error) {
	pal := v.Palydende
	if pal == 0 {
		if !hs[0].harPris || hs[0].pris <= 0 {
			return bok.Transaksjon{}, fmt.Errorf("rad %d: stiftelsen har ingen pris; oppgi pålydende", hs[0].rad)
		}
		pal = hs[0].pris
		res.Merknader = append(res.Merknader, fmt.Sprintf(
			"Pålydende er satt til prisen i stiftelsen, %s kr. Orgbrain-eksporten oppgir ikke pålydende; kontroller mot vedtektene.", pal.Visning()))
	}
	var tg []bok.Tegning
	var neste int64 = 1
	for _, h := range hs {
		if h.aksjer != nil {
			forventet := bok.Aksjenumre{{Fra: neste, Til: neste + h.antall - 1}}
			if h.aksjer.String() != forventet.String() {
				return bok.Transaksjon{}, fmt.Errorf("rad %d: aksjenumrene %s stemmer ikke med fortløpende nummerering (%s)", h.rad, h.aksjer, forventet)
			}
		}
		neste += h.antall
		t := bok.Tegning{Aksjeeier: h.kjoperEier, Antall: h.antall}
		if h.harPris && h.pris != pal {
			t.Kurs = h.pris
		}
		tg = append(tg, t)
	}
	return bok.Transaksjon{
		Type: bok.TStiftelse, Dato: hs[0].dato, Merknad: merknad(hs[0], ""),
		Stiftelse: &bok.Stiftelse{Palydende: pal, Vedtekter: v.Vedtekter, Tegninger: tg},
	}, nil
}

func overdragelse(b *bok.Aksjebok, h hendelse, v Valg) (bok.Transaksjon, bool, error) {
	if h.selgerEier == "" {
		return bok.Transaksjon{}, false, fmt.Errorf("selger/avgiver mangler")
	}
	st, err := b.Tilstand(bok.Dato{})
	if err != nil {
		return bok.Transaksjon{}, false, err
	}
	aksjer := h.aksjer
	if aksjer == nil {
		if aksjer, err = st.LavesteAksjer(h.selgerEier, h.antall, ""); err != nil {
			return bok.Transaksjon{}, false, err
		}
	} else if aksjer.Antall() != h.antall {
		return bok.Transaksjon{}, false, fmt.Errorf("aksjenumrene %s er %d aksjer, ikke %d", aksjer, aksjer.Antall(), h.antall)
	}
	o := &bok.Overdragelse{
		Fra: h.selgerEier, Til: h.kjoperEier, Aksjer: aksjer, Grunnlag: bok.GrunnlagSalg,
		Avtaledato: h.dato, Meldt: h.dato,
	}
	if h.harPris {
		o.VederlagPerAksje = h.pris
	}
	var antatt []string
	if st.Vedtekter.KreverSamtykke() && h.kjoperEier != bok.SelskapetID {
		if v.Samtykke == "" {
			return bok.Transaksjon{}, false, fmt.Errorf("vedtektene krever samtykke (§ 4-15), og Orgbrain-eksporten sier ikke noe om det; oppgi status for samtykke, eller at vedtektene ikke krever det")
		}
		o.Samtykke = &bok.Samtykke{Status: v.Samtykke}
		if v.Samtykke == bok.SamtykkeGitt {
			o.Samtykke.Dato = h.dato
		}
		antatt = append(antatt, "samtykke")
	}
	if st.Vedtekter.HarForkjopsrett() && st.AndreAksjeeiere(h.selgerEier) {
		if v.Forkjopsrett == "" {
			return bok.Transaksjon{}, false, fmt.Errorf("aksjeeierne har forkjøpsrett (§ 4-19), og Orgbrain-eksporten sier ikke noe om den; oppgi hvordan den er avklart, eller at vedtektene ikke har forkjøpsrett")
		}
		o.Forkjopsrett = &bok.Forkjopsrett{Status: v.Forkjopsrett}
		antatt = append(antatt, "forkjøpsrett")
	}
	tillegg := ""
	if len(antatt) > 0 {
		tillegg = "Status for " + strings.Join(antatt, " og ") + " er satt ved importen, ikke hentet fra Orgbrain."
	}
	return bok.Transaksjon{Type: bok.TOverdragelse, Dato: h.dato, Merknad: merknad(h, tillegg), Overdragelse: o}, len(antatt) > 0, nil
}

func merknad(h hendelse, tillegg string) string {
	m := "Importert fra Orgbrain"
	if h.ref != "" {
		m += ", hendelse " + h.ref
	}
	m += "."
	if tillegg != "" {
		m += " " + tillegg
	}
	return m
}

func erType(typ, navn string) bool { return strings.EqualFold(strings.TrimSpace(typ), navn) }

// tolkDato tar ISO-tidsstempler (omregnet til norsk tid), rene datoer og
// Excel-serienumre.
func tolkDato(s string) (bok.Dato, error) {
	if s == "" {
		return bok.Dato{}, fmt.Errorf("dato mangler")
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(f, s); err == nil {
			if f != time.RFC3339Nano {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, oslo)
			}
			t = t.In(oslo)
			return bok.NyDato(t.Year(), t.Month(), t.Day()), nil
		}
	}
	if d, err := bok.ParseDato(s); err == nil {
		return d, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 1 && f < 100000 {
		t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Add(time.Duration(f * 24 * float64(time.Hour)))
		return bok.NyDato(t.Year(), t.Month(), t.Day()), nil
	}
	return bok.Dato{}, fmt.Errorf("ugyldig dato %q", s)
}
