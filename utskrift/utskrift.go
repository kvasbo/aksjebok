// Package utskrift lager aksjeeierboken, historikken og meldinger til
// aksjeeierne som PDF og CSV.
package utskrift

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/kvasbo/aksjebok/bok"
	"github.com/kvasbo/aksjebok/pdf"
)

// ---------------------------------------------------------------------------
// CSV
// ---------------------------------------------------------------------------

// csvSkriver lager CSV som norsk Excel og Numbers åpner riktig: UTF-8 med
// BOM, semikolon som skilletegn og desimalkomma.
func csvSkriver(w io.Writer) (*csv.Writer, error) {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return nil, err
	}
	c := csv.NewWriter(w)
	c.Comma = ';'
	c.UseCRLF = true
	return c, nil
}

func desimal(f float64) string {
	return strings.Replace(strconv.FormatFloat(f, 'f', 4, 64), ".", ",", 1)
}

func belop(b bok.Belop) string { return strings.Replace(b.String(), ".", ",", 1) }

// AksjeeierbokCSV skriver én linje per aksjeeier.
func AksjeeierbokCSV(w io.Writer, o *bok.Oversikt) error {
	c, err := csvSkriver(w)
	if err != nil {
		return err
	}
	c.Write([]string{"Aksjeeier", "Type", "Fødselsdato", "Organisasjonsnummer", "Adresse", "Postadresse", "E-post",
		"Antall aksjer", "Andel %", "Stemmeandel %", "Aksjenumre", "Aksjeklasse", "Innført", "Pant"})
	for _, l := range o.Aksjeeiere {
		a := l.Aksjeeier
		var numre, klasser, innfort, pant []string
		for _, p := range l.Poster {
			numre = append(numre, p.Aksjer.String())
			if p.Klasse != "" && !inneholder(klasser, p.Klasse) {
				klasser = append(klasser, p.Klasse)
			}
			if d := p.Innfort.String(); d != "" && !inneholder(innfort, d) {
				innfort = append(innfort, d)
			}
			for _, id := range p.Pant {
				if !inneholder(pant, id) {
					pant = append(pant, id)
				}
			}
		}
		typ := a.Type
		if a.ID == bok.SelskapetID {
			typ = "egne aksjer"
		}
		c.Write([]string{a.Navn, typ, a.Fodselsdato.String(), a.Orgnr, a.Adresse, a.Postadresse, a.DigitalAdresse,
			strconv.FormatInt(l.Antall, 10), desimal(l.Andel), desimal(l.Stemmer),
			strings.Join(numre, ", "), strings.Join(klasser, ", "), strings.Join(innfort, ", "), strings.Join(pant, ", ")})
	}
	c.Flush()
	return c.Error()
}

// HistorikkCSV skriver transaksjonsloggen.
func HistorikkCSV(w io.Writer, b *bok.Aksjebok) error {
	c, err := csvSkriver(w)
	if err != nil {
		return err
	}
	c.Write([]string{"Nr", "Dato", "Type", "Beskrivelse", "Merknad"})
	for _, t := range b.Transaksjoner {
		beskrivelse := strings.TrimSuffix(b.Beskriv(t), " ["+t.Merknad+"]")
		c.Write([]string{strconv.Itoa(t.Nr), t.Dato.String(), string(t.Type), beskrivelse, t.Merknad})
	}
	c.Flush()
	return c.Error()
}

func inneholder(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// PDF
// ---------------------------------------------------------------------------

const (
	marg     = 36.0
	tekst    = 8.5
	linjeavs = 11.0
)

type kolonne struct {
	tittel string
	bredde float64
	hoyre  bool
}

// tabell tegner rader med linjebryting og sideskift, og gjentar
// overskriften på hver side.
type tabell struct {
	d      *pdf.Dokument
	y      *float64
	kol    []kolonne
	nySide func()
}

func (t *tabell) hode() {
	x := marg
	t.d.Flate(marg, *t.y, t.d.Bredde-2*marg, linjeavs+6, 0.92)
	for _, k := range t.kol {
		tx := x + 3
		if k.hoyre {
			tx = x + k.bredde - 3 - pdf.Bredde(k.tittel, tekst, true)
		}
		t.d.Tekst(tx, *t.y+linjeavs, tekst, true, 0, k.tittel)
		x += k.bredde
	}
	*t.y += linjeavs + 6
}

func (t *tabell) rad(celler ...string) {
	var linjer [][]string
	hoyest := 1
	for i, c := range celler {
		l := pdf.Bryt(c, t.kol[i].bredde-6, tekst, false)
		linjer = append(linjer, l)
		if len(l) > hoyest {
			hoyest = len(l)
		}
	}
	h := float64(hoyest)*linjeavs + 5
	if *t.y+h > t.d.Hoyde-marg-14 {
		t.nySide()
		t.hode()
	}
	x := marg
	for i, l := range linjer {
		for j, s := range l {
			tx := x + 3
			if t.kol[i].hoyre {
				tx = x + t.kol[i].bredde - 3 - pdf.Bredde(s, tekst, false)
			}
			t.d.Tekst(tx, *t.y+float64(j+1)*linjeavs, tekst, false, 0, s)
		}
		x += t.kol[i].bredde
	}
	*t.y += h
	t.d.Linje(marg, *t.y, t.d.Bredde-marg, *t.y, 0.4, 0.8)
}

// AksjeeierbokPDF lager aksjeeierboken som PDF (A4 liggende).
func AksjeeierbokPDF(w io.Writer, o *bok.Oversikt, utskrevet bok.Dato) error {
	tittel := "Aksjeeierbok – " + o.Selskap.Navn
	d := pdf.Ny(tittel, true)
	y := marg
	nySide := func() {
		d.NySide()
		y = marg
		d.Tekst(marg, y+10, 9, true, 0, tittel)
		d.Tekst(d.Bredde-marg-pdf.Bredde("per "+o.Per.Norsk(), 9, false), y+10, 9, false, 0.35, "per "+o.Per.Norsk())
		y += 22
	}
	d.NySide()

	d.Tekst(marg, y+16, 16, true, 0, "Aksjeeierbok")
	y += 34
	d.Tekst(marg, y, 11, true, 0, o.Selskap.Navn)
	under := "per " + o.Per.Norsk()
	if o.Selskap.Orgnr != "" {
		under = "org.nr. " + o.Selskap.Orgnr + "   ·   " + under
	}
	d.Tekst(marg+pdf.Bredde(o.Selskap.Navn, 11, true)+10, y, 10, false, 0.35, under)
	y += 18

	nokkel := []string{
		"Aksjekapital: " + o.Aksjekapital.Visning() + " kr",
		"Pålydende: " + o.Palydende.Visning() + " kr",
		"Antall aksjer: " + bok.Tusenskille(o.AntallAksjer),
		"Aksjeeiere: " + strconv.Itoa(len(o.Aksjeeiere)),
	}
	if o.EgneAksjer > 0 {
		nokkel = append(nokkel, "Egne aksjer: "+bok.Tusenskille(o.EgneAksjer))
	}
	d.Tekst(marg, y, 9.5, false, 0, strings.Join(nokkel, "    "))
	y += 13
	v := o.Vedtekter
	ved := fmt.Sprintf("Vedtekter: %s · %s · %s",
		map[bool]string{true: "erverv krever samtykke", false: "ikke samtykkekrav"}[v.KreverSamtykke()],
		map[bool]string{true: "forkjøpsrett", false: "ingen forkjøpsrett"}[v.HarForkjopsrett()],
		map[bool]string{true: "pant tillatt", false: "pant forbudt"}[v.TillaterPant()])
	for _, k := range o.Aksjeklasser {
		ved += " · klasse " + k.Kode
		if k.Beskrivelse != "" {
			ved += " (" + k.Beskrivelse + ")"
		}
		if k.UtenStemmerett {
			ved += ", uten stemmerett"
		}
	}
	d.Tekst(marg, y, 9, false, 0.35, ved)
	y += 14

	medKlasse := len(o.Aksjeklasser) > 0
	t := &tabell{d: d, y: &y, nySide: nySide, kol: []kolonne{
		{"Aksjeeier", 135, false}, {"Identitet", 80, false}, {"Adresse", 175, false},
		{"Antall", 55, true}, {"Andel", 45, true}, {"Stemmer", 45, true}, {"Aksjenumre", 0, false},
	}}
	rest := d.Bredde - 2*marg
	for _, k := range t.kol {
		rest -= k.bredde
	}
	t.kol[len(t.kol)-1].bredde = rest
	t.hode()
	for _, l := range o.Aksjeeiere {
		var poster []string
		for _, p := range l.Poster {
			s := p.Aksjer.String() + " (" + bok.Tusenskille(p.Antall) + ")"
			if medKlasse && p.Klasse != "" {
				s += " kl. " + p.Klasse
			}
			if !p.Innfort.IsZero() {
				s += ", innført " + p.Innfort.Norsk()
			}
			if len(p.Pant) > 0 {
				s += ", pant " + strings.Join(p.Pant, ", ")
			}
			poster = append(poster, s)
		}
		adr := ""
		if l.Aksjeeier.ID != bok.SelskapetID {
			adr = bok.Adresse(l.Aksjeeier)
		}
		t.rad(l.Aksjeeier.Navn, bok.Identitet(l.Aksjeeier), adr, bok.Tusenskille(l.Antall),
			bok.Prosent(l.Andel), bok.Prosent(l.Stemmer), strings.Join(poster, "\n"))
	}

	seksjon := func(navn string) {
		if y+60 > d.Hoyde-marg {
			nySide()
		}
		y += 14
		d.Tekst(marg, y+10, 11, true, 0, navn)
		y += 16
	}
	if len(o.Pant) > 0 {
		seksjon("Pant (§ 4-8)")
		pt := &tabell{d: d, y: &y, nySide: nySide, kol: []kolonne{
			{"ID", 80, false}, {"Pantsetter", 160, false}, {"Aksjenumre", 150, false}, {"Panthaver", 260, false}, {"Innført", 0, false}}}
		pt.kol[4].bredde = d.Bredde - 2*marg - 650
		pt.hode()
		navn := map[string]string{}
		for _, l := range o.Aksjeeiere {
			navn[l.Aksjeeier.ID] = l.Aksjeeier.Navn
		}
		for _, p := range o.Pant {
			ph := p.Panthaver.Navn
			if p.Panthaver.Orgnr != "" {
				ph += ", org.nr. " + p.Panthaver.Orgnr
			}
			if p.Panthaver.Adresse != "" {
				ph += ", " + p.Panthaver.Adresse
			}
			pt.rad(p.ID, navn[p.Eier], p.Aksjer.String(), ph, p.Innfort.Norsk())
		}
	}
	if len(o.Fullmakter) > 0 {
		seksjon("Fullmakter")
		ft := &tabell{d: d, y: &y, nySide: nySide, kol: []kolonne{
			{"ID", 120, false}, {"Type", 160, false}, {"Registrert", 90, false}, {"Utløper", 90, false}, {"Brukt", 110, true}, {"Ramme", 0, true}}}
		ft.kol[5].bredde = d.Bredde - 2*marg - 570
		ft.hode()
		for _, f := range o.Fullmakter {
			typ := map[string]string{bok.FullmaktKapitalforhoyelse: "Kapitalforhøyelse", bok.FullmaktEgneAksjer: "Erverv av egne aksjer"}[f.Type]
			ft.rad(f.ID, typ, f.Registrert.Norsk(), f.Utloper.Norsk(), f.Brukt.Visning()+" kr", f.Maks.Visning()+" kr")
		}
	}
	if len(o.Anmerkninger) > 0 {
		seksjon("Anmerkninger (§ 4-7 annet ledd)")
		at := &tabell{d: d, y: &y, nySide: nySide, kol: []kolonne{{"Dato", 80, false}, {"Anmerkning", 0, false}}}
		at.kol[1].bredde = d.Bredde - 2*marg - 80
		at.hode()
		for _, a := range o.Anmerkninger {
			s := a.Tekst
			if len(a.Aksjer) > 0 {
				s += " (aksje " + a.Aksjer.String() + ")"
			}
			if a.Erverver != "" {
				s += " – erverver: " + a.Erverver
			}
			at.rad(a.Dato.Norsk(), s)
		}
	}

	bunntekst(d, "Aksjeeierbok etter aksjeloven § 4-5. Utskrevet "+utskrevet.Norsk()+".")
	return d.Skriv(w)
}

// MeldingPDF lager meldingen til en aksjeeier (§ 4-10) som et brev.
func MeldingPDF(w io.Writer, tittel, tekstinnhold string) error {
	d := pdf.Ny(tittel, false)
	d.NySide()
	y := 60.0
	bredde := d.Bredde - 2*60
	for _, avsnitt := range strings.Split(tekstinnhold, "\n") {
		for _, l := range pdf.Bryt(avsnitt, bredde, 10.5, false) {
			if y > d.Hoyde-70 {
				d.NySide()
				y = 60
			}
			d.Tekst(60, y, 10.5, false, 0, l)
			y += 14
		}
	}
	bunntekst(d, tittel)
	return d.Skriv(w)
}

func bunntekst(d *pdf.Dokument, venstre string) {
	n := d.AntallSider()
	for i := 1; i <= n; i++ {
		s := d.PaSide(i)
		y := d.Hoyde - marg + 12
		s.Tekst(marg, y, 7.5, false, 0.4, venstre)
		side := fmt.Sprintf("Side %d av %d", i, n)
		s.Tekst(d.Bredde-marg-pdf.Bredde(side, 7.5, false), y, 7.5, false, 0.4, side)
	}
}
