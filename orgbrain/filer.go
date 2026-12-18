package orgbrain

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/kvasbo/aksjebok/bok"
)

// Fil er én eksportfil.
type Fil struct {
	Navn      string
	R         io.ReaderAt
	Storrelse int64
}

type filtype int

const (
	ukjent filtype = iota
	hendelseslogg
	oyeblikksbilde // aksjeeierbok per dato, med aksjenumre
	eierfil        // eierne med kontaktdata
	captable       // antall aksjer per eier
)

func (t filtype) String() string {
	return [...]string{"ukjent", "hendelseslogg", "øyeblikksbilde", "eierliste", "cap table"}[t]
}

// LesFiler bygger boken fra en hendelseslogg og bruker eventuelle andre
// eksportfiler fra samme system slik:
//
//   - Eierlisten og øyeblikksbildet fyller inn opplysninger om aksjeeierne
//     som hendelsesloggen mangler (e-post, adresse, fødselsdato).
//   - Øyeblikksbildet og cap table er fasit for sluttresultatet: avviker
//     beholdningen eller aksjenumrene, avvises innlesingen.
func LesFiler(filer []Fil, v Valg) (*Resultat, error) {
	type lest struct {
		navn  string
		typ   filtype
		rader [][]string
		hode  int
	}
	var alle []lest
	logg := -1
	for _, f := range filer {
		rader, err := lesXLSX(f.R, f.Storrelse)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Navn, err)
		}
		typ, hode := gjenkjenn(rader)
		if typ == ukjent {
			return nil, fmt.Errorf("%s: kjenner ikke igjen formatet (ventet hendelseslogg, øyeblikksbilde, eierliste eller cap table)", f.Navn)
		}
		if typ == hendelseslogg {
			if logg >= 0 {
				return nil, fmt.Errorf("%s og %s er begge hendelseslogger; gi bare én", alle[logg].navn, f.Navn)
			}
			logg = len(alle)
		}
		alle = append(alle, lest{f.Navn, typ, rader, hode})
	}
	if logg < 0 {
		return nil, fmt.Errorf("ingen av filene er en hendelseslogg; den trengs for å bygge historikken")
	}
	res, err := fraRader(alle[logg].rader, v)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", alle[logg].navn, err)
	}

	// Utfyllende opplysninger om aksjeeierne.
	for _, l := range alle {
		if l.typ != eierfil && l.typ != oyeblikksbilde {
			continue
		}
		for _, p := range eierposter(l.rader, l.hode) {
			id, ok := finnEier(res.Bok, p)
			if !ok {
				if l.typ == eierfil {
					res.Merknader = append(res.Merknader, fmt.Sprintf("%s: %s står i eierlisten, men har ingen hendelser; ikke ført inn.", l.navn, p.navn))
				}
				continue
			}
			if err := fyllInn(res.Bok, id, p); err != nil {
				return nil, fmt.Errorf("%s: %w", l.navn, err)
			}
		}
	}

	// Kontroll mot øyeblikksbilde og cap table.
	st, err := res.Bok.Tilstand(bok.Dato{})
	if err != nil {
		return nil, err
	}
	numre := map[string]bok.Aksjenumre{}
	for _, p := range st.Poster() {
		numre[p.Eier] = append(numre[p.Eier], bok.Intervall{Fra: p.Fra, Til: p.Til})
	}
	for _, l := range alle {
		var avvik []string
		sett := map[string]bool{}
		switch l.typ {
		case oyeblikksbilde:
			for _, p := range eierposter(l.rader, l.hode) {
				id, ok := finnEier(res.Bok, p)
				if !ok {
					avvik = append(avvik, fmt.Sprintf("%s finnes ikke i boken", p.navn))
					continue
				}
				sett[id] = true
				if har := st.Beholdning(id, ""); har != p.antall {
					avvik = append(avvik, fmt.Sprintf("%s: %d aksjer i filen, %d i boken", p.navn, p.antall, har))
				} else if p.aksjer != "" && normalisert(p.aksjer) != normalisert(numre[id].String()) {
					avvik = append(avvik, fmt.Sprintf("%s: aksjenumre %s i filen, %s i boken", p.navn, p.aksjer, numre[id]))
				}
			}
		case captable:
			for _, r := range l.rader[l.hode+1:] {
				navn, antall := celle(r, 0), celle(r, 1)
				if navn == "" {
					continue
				}
				n, err := strconv.ParseInt(heltall(antall), 10, 64)
				if err != nil {
					return nil, fmt.Errorf("%s: ugyldig antall %q for %s", l.navn, antall, navn)
				}
				if strings.EqualFold(navn, "Totalt") {
					if n != st.AntallAksjer() {
						avvik = append(avvik, fmt.Sprintf("totalt %d aksjer i filen, %d i boken", n, st.AntallAksjer()))
					}
					continue
				}
				id, ok := finnEier(res.Bok, eierpost{navn: navn})
				if !ok {
					avvik = append(avvik, fmt.Sprintf("%s finnes ikke i boken", navn))
					continue
				}
				sett[id] = true
				if har := st.Beholdning(id, ""); har != n {
					avvik = append(avvik, fmt.Sprintf("%s: %d aksjer i filen, %d i boken", navn, n, har))
				}
			}
		default:
			continue
		}
		for id := range numre {
			if !sett[id] && id != bok.SelskapetID {
				a, _ := res.Bok.Eier(id)
				avvik = append(avvik, fmt.Sprintf("%s har aksjer i boken, men står ikke i filen", a.Navn))
			}
		}
		if len(avvik) > 0 {
			return nil, fmt.Errorf("%s (%s) stemmer ikke med hendelsesloggen:\n  %s", l.navn, l.typ, strings.Join(avvik, "\n  "))
		}
		res.Merknader = append(res.Merknader, fmt.Sprintf("Kontrollert mot %s (%s): beholdningene stemmer%s.",
			l.navn, l.typ, map[bool]string{true: ", også aksjenumrene", false: ""}[l.typ == oyeblikksbilde]))
	}
	return res, nil
}

// gjenkjenn finner filtypen og overskriftsraden.
func gjenkjenn(rader [][]string) (filtype, int) {
	for i, r := range rader {
		if i > 5 {
			break
		}
		har := map[string]bool{}
		for _, c := range r {
			har[strings.ToLower(strings.TrimSpace(c))] = true
		}
		switch {
		case len(r) > 0 && strings.EqualFold(strings.TrimSpace(r[0]), "Type") && har["dato"]:
			return hendelseslogg, i
		case har["antall aksjer"] && har["aksjenummer"]:
			return oyeblikksbilde, i
		case har["navn personlig eier"] || (har["organisasjonsnavn"] && har["e-post"]):
			return eierfil, i
		case len(r) > 0 && strings.EqualFold(strings.TrimSpace(r[0]), "Eier") && har["aksjer"]:
			return captable, i
		}
	}
	return ukjent, -1
}

type eierpost struct {
	navn, orgnr, fnr, epost, adresse string
	antall                           int64
	aksjer                           string
}

func eierposter(rader [][]string, hode int) []eierpost {
	kol := map[string]int{}
	for i, n := range rader[hode] {
		n = strings.ToLower(strings.TrimSpace(n))
		if _, finnes := kol[n]; !finnes {
			kol[n] = i
		}
	}
	c := func(r []string, n string) string {
		i, ok := kol[n]
		if !ok {
			return ""
		}
		return celle(r, i)
	}
	var ut []eierpost
	for _, r := range rader[hode+1:] {
		p := eierpost{
			navn: c(r, "navn personlig eier"), orgnr: strings.ReplaceAll(c(r, "organisasjonsnummer"), " ", ""),
			fnr: strings.ReplaceAll(c(r, "fødselsnummer"), " ", ""), epost: c(r, "e-post"), aksjer: c(r, "aksjenummer"),
		}
		if p.navn == "" {
			p.navn = c(r, "organisasjonsnavn")
		}
		if p.navn == "" {
			continue
		}
		p.antall, _ = strconv.ParseInt(heltall(c(r, "antall aksjer")), 10, 64)
		p.adresse = adresse(part{adresse: c(r, "adresse"), postnr: c(r, "postnr"), poststed: c(r, "by"), land: c(r, "land")})
		ut = append(ut, p)
	}
	return ut
}

// finnEier finner aksjeeieren på organisasjonsnummer, ellers på navn.
func finnEier(b *bok.Aksjebok, p eierpost) (string, bool) {
	if p.orgnr != "" {
		for _, a := range b.Aksjeeiere {
			if a.Orgnr == p.orgnr {
				return a.ID, true
			}
		}
	}
	for _, a := range b.Aksjeeiere {
		if strings.EqualFold(strings.TrimSpace(a.Navn), strings.TrimSpace(p.navn)) {
			return a.ID, true
		}
	}
	return "", false
}

// fyllInn supplerer det som mangler, og avviser motstridende fødselsdato.
func fyllInn(b *bok.Aksjebok, id string, p eierpost) error {
	a, _ := b.Eier(id)
	endret := false
	if a.DigitalAdresse == "" && p.epost != "" {
		a.DigitalAdresse, endret = p.epost, true
	}
	if a.Adresse == "" && p.adresse != "" {
		a.Adresse, endret = p.adresse, true
	}
	if a.Type == bok.TypePerson && p.fnr != "" {
		var d bok.Dato
		var ok bool
		switch len(p.fnr) {
		case 11:
			d, ok = fraFodselsnummer(p.fnr)
		case 6:
			d, ok = fraDDMMAA(p.fnr)
		}
		if ok {
			if a.Fodselsdato.IsZero() {
				a.Fodselsdato, endret = d, true
			} else if !a.Fodselsdato.Equal(d.Time) {
				return fmt.Errorf("%s har fødselsdato %s i hendelsesloggen og %s her", a.Navn, a.Fodselsdato.Norsk(), d.Norsk())
			}
		}
	}
	if !endret {
		return nil
	}
	return b.EndreAksjeeier(a)
}

func celle(r []string, i int) string {
	if i >= len(r) {
		return ""
	}
	return strings.TrimSpace(r[i])
}

func heltall(s string) string {
	s = strings.NewReplacer(" ", "", "\u00a0", "").Replace(s)
	// Tall lagret som flyttall i regnearket, f.eks. "107339.0".
	if h, d, ok := strings.Cut(s, "."); ok && strings.Trim(d, "0") == "" {
		return h
	}
	return s
}

func normalisert(s string) string {
	a, err := bok.ParseAksjenumre(s)
	if err != nil {
		return s
	}
	return a.String()
}
