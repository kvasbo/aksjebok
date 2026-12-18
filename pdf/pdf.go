// Package pdf er en liten PDF-skriver for tekst, linjer og flater. Den
// bruker standardskriftene Helvetica og Helvetica-Bold med WinAnsi-koding,
// som dekker norske tegn, så det trengs ingen innebygde skrifter.
//
// Koordinatene er i punkter (1/72 tomme) med origo øverst til venstre.
package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf16"
)

// Sidestørrelser i punkter.
const (
	A4Bredde = 595.28
	A4Hoyde  = 841.89
)

// Dokument bygges side for side og skrives til slutt med Skriv.
type Dokument struct {
	Bredde, Hoyde float64
	tittel        string
	sider         []*bytes.Buffer
}

// Ny lager et tomt dokument i A4, liggende eller stående.
func Ny(tittel string, liggende bool) *Dokument {
	d := &Dokument{Bredde: A4Bredde, Hoyde: A4Hoyde, tittel: tittel}
	if liggende {
		d.Bredde, d.Hoyde = d.Hoyde, d.Bredde
	}
	return d
}

// NySide legger til en side; alt som tegnes etterpå havner på den.
func (d *Dokument) NySide() { d.sider = append(d.sider, &bytes.Buffer{}) }

// AntallSider er antall sider så langt.
func (d *Dokument) AntallSider() int { return len(d.sider) }

// PaSide gjør side n (fra 1) til den det tegnes på, f.eks. for bunntekst.
func (d *Dokument) PaSide(n int) *Side { return &Side{d: d, b: d.sider[n-1]} }

// Side tegner på én bestemt side.
type Side struct {
	d *Dokument
	b *bytes.Buffer
}

func (d *Dokument) gjeldende() *Side {
	if len(d.sider) == 0 {
		d.NySide()
	}
	return &Side{d: d, b: d.sider[len(d.sider)-1]}
}

// Tekst skriver s med venstre grunnlinje i (x, y). Grå er 0 (svart) til 1.
func (d *Dokument) Tekst(x, y, storrelse float64, fet bool, gra float64, s string) {
	d.gjeldende().Tekst(x, y, storrelse, fet, gra, s)
}

// Linje tegner en strek.
func (d *Dokument) Linje(x1, y1, x2, y2, tykkelse, gra float64) {
	d.gjeldende().Linje(x1, y1, x2, y2, tykkelse, gra)
}

// Flate fyller et rektangel med øvre venstre hjørne i (x, y).
func (d *Dokument) Flate(x, y, b, h, gra float64) { d.gjeldende().Flate(x, y, b, h, gra) }

func (s *Side) Tekst(x, y, storrelse float64, fet bool, gra float64, t string) {
	font := "F1"
	if fet {
		font = "F2"
	}
	fmt.Fprintf(s.b, "BT %s g /%s %s Tf %s %s Td (%s) Tj ET\n", tall(gra), font, tall(storrelse), tall(x), tall(s.d.Hoyde-y), escape(winAnsi(t)))
}

func (s *Side) Linje(x1, y1, x2, y2, tykkelse, gra float64) {
	fmt.Fprintf(s.b, "%s G %s w %s %s m %s %s l S\n", tall(gra), tall(tykkelse),
		tall(x1), tall(s.d.Hoyde-y1), tall(x2), tall(s.d.Hoyde-y2))
}

func (s *Side) Flate(x, y, b, h, gra float64) {
	fmt.Fprintf(s.b, "%s g %s %s %s %s re f\n", tall(gra), tall(x), tall(s.d.Hoyde-y-h), tall(b), tall(h))
}

// Skriv skriver dokumentet som PDF.
func (d *Dokument) Skriv(w io.Writer) error {
	if len(d.sider) == 0 {
		d.NySide()
	}
	var ut bytes.Buffer
	var pos []int
	obj := func(innhold string) {
		pos = append(pos, ut.Len())
		fmt.Fprintf(&ut, "%d 0 obj\n%s\nendobj\n", len(pos), innhold)
	}
	ut.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	n := len(d.sider)
	// 1 katalog, 2 sidetre, 3–4 skrifter, 5 info, deretter side og innhold parvis.
	var barn []string
	for i := 0; i < n; i++ {
		barn = append(barn, fmt.Sprintf("%d 0 R", 6+2*i))
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(barn, " "), n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj(fmt.Sprintf("<< /Title %s /Producer (aksjebok) /CreationDate (D:%s) >>",
		utf16hex(d.tittel), time.Now().UTC().Format("20060102150405Z")))
	for i, s := range d.sider {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			tall(d.Bredde), tall(d.Hoyde), 7+2*i))
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		zw.Write(s.Bytes())
		zw.Close()
		pos = append(pos, ut.Len())
		fmt.Fprintf(&ut, "%d 0 obj\n<< /Length %d /Filter /FlateDecode >>\nstream\n", len(pos), z.Len())
		ut.Write(z.Bytes())
		ut.WriteString("\nendstream\nendobj\n")
	}
	xref := ut.Len()
	fmt.Fprintf(&ut, "xref\n0 %d\n0000000000 65535 f \n", len(pos)+1)
	for _, p := range pos {
		fmt.Fprintf(&ut, "%010d 00000 n \n", p)
	}
	fmt.Fprintf(&ut, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(pos)+1, xref)
	_, err := w.Write(ut.Bytes())
	return err
}

// utf16hex koder tekst for informasjonsordboken (UTF-16BE med BOM).
func utf16hex(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, v := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", v)
	}
	b.WriteString(">")
	return b.String()
}

func tall(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

func escape(b []byte) string {
	var s strings.Builder
	for _, c := range b {
		switch c {
		case '\\', '(', ')':
			s.WriteByte('\\')
			s.WriteByte(c)
		case '\n', '\r', '\t':
			s.WriteByte(' ')
		default:
			s.WriteByte(c)
		}
	}
	return s.String()
}

// winAnsi gjør om til WinAnsiEncoding (cp1252). Tegn utenfor blir «?».
func winAnsi(s string) []byte {
	ut := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x80 || (r >= 0xA0 && r <= 0xFF):
			ut = append(ut, byte(r))
		default:
			if b, ok := cp1252[r]; ok {
				ut = append(ut, b)
			} else {
				ut = append(ut, '?')
			}
		}
	}
	return ut
}

var cp1252 = map[rune]byte{
	'€': 0x80, '‚': 0x82, '„': 0x84, '…': 0x85, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94,
	'•': 0x95, '–': 0x96, '—': 0x97, '™': 0x99, '\u202f': 0xA0, '\u2009': ' ',
}

// Bredde gir tekstens bredde i punkter.
func Bredde(s string, storrelse float64, fet bool) float64 {
	var sum float64
	for _, c := range winAnsi(s) {
		var w int
		if fet {
			w = fetBredde[c]
		} else {
			w = vanligBredde[c]
		}
		if w == 0 {
			w = 556
		}
		sum += float64(w)
	}
	return sum * storrelse / 1000
}

var vanligBredde, fetBredde [256]int

func init() {
	// Helvetica og Helvetica-Bold, tegn 32–126 (Adobes AFM-metrikk).
	vanlig := []int{278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
		556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015,
		667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,
		278, 278, 278, 469, 556, 333,
		556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500,
		334, 260, 334, 584}
	fet := []int{278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
		556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611, 975,
		722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,
		333, 278, 333, 584, 556, 333,
		556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500,
		389, 280, 389, 584}
	for i := range vanlig {
		vanligBredde[32+i] = vanlig[i]
		fetBredde[32+i] = fet[i]
	}
	// Latin-1 og cp1252 (Helvetica). Den fete varianten er litt bredere.
	hoy := map[byte]int{
		0x80: 556, 0x82: 222, 0x84: 333, 0x85: 1000, 0x91: 222, 0x92: 222, 0x93: 333, 0x94: 333, 0x95: 350, 0x96: 556, 0x97: 1000, 0x99: 1000,
		0xA0: 278, 0xA1: 333, 0xA2: 556, 0xA3: 556, 0xA4: 556, 0xA5: 556, 0xA6: 260, 0xA7: 556, 0xA8: 333, 0xA9: 737, 0xAA: 370, 0xAB: 556,
		0xAC: 584, 0xAD: 333, 0xAE: 737, 0xAF: 333, 0xB0: 400, 0xB1: 584, 0xB2: 333, 0xB3: 333, 0xB4: 333, 0xB5: 556, 0xB6: 537, 0xB7: 278,
		0xB8: 333, 0xB9: 333, 0xBA: 365, 0xBB: 556, 0xBC: 834, 0xBD: 834, 0xBE: 834, 0xBF: 611,
		0xC6: 1000, 0xC7: 722, 0xD0: 722, 0xD1: 722, 0xD7: 584, 0xD8: 778, 0xDD: 667, 0xDE: 667, 0xDF: 611,
		0xE6: 889, 0xE7: 500, 0xF0: 556, 0xF1: 556, 0xF7: 584, 0xF8: 611, 0xFD: 500, 0xFE: 556, 0xFF: 500,
	}
	for c := 0xC0; c <= 0xC5; c++ {
		hoy[byte(c)] = 667
	}
	for c := 0xC8; c <= 0xCB; c++ {
		hoy[byte(c)] = 667
	}
	for c := 0xCC; c <= 0xCF; c++ {
		hoy[byte(c)] = 278
	}
	for c := 0xD2; c <= 0xD6; c++ {
		hoy[byte(c)] = 778
	}
	for c := 0xD9; c <= 0xDC; c++ {
		hoy[byte(c)] = 722
	}
	for c := 0xE0; c <= 0xE5; c++ {
		hoy[byte(c)] = 556
	}
	for c := 0xE8; c <= 0xEB; c++ {
		hoy[byte(c)] = 556
	}
	for c := 0xEC; c <= 0xEF; c++ {
		hoy[byte(c)] = 278
	}
	for c := 0xF2; c <= 0xF6; c++ {
		hoy[byte(c)] = 556
	}
	for c := 0xF9; c <= 0xFC; c++ {
		hoy[byte(c)] = 556
	}
	for c, w := range hoy {
		vanligBredde[c] = w
		fetBredde[c] = w * 108 / 100
	}
}

// Bryt deler teksten i linjer som ikke er bredere enn maks. Ord som er for
// lange, deles der det trengs.
func Bryt(s string, maks, storrelse float64, fet bool) []string {
	var linjer []string
	for _, avsnitt := range strings.Split(s, "\n") {
		ord := strings.Fields(avsnitt)
		if len(ord) == 0 {
			linjer = append(linjer, "")
			continue
		}
		linje := ""
		for _, o := range ord {
			kandidat := o
			if linje != "" {
				kandidat = linje + " " + o
			}
			if Bredde(kandidat, storrelse, fet) <= maks {
				linje = kandidat
				continue
			}
			if linje != "" {
				linjer = append(linjer, linje)
			}
			// Ordet alene kan også være for langt.
			for Bredde(o, storrelse, fet) > maks {
				r := []rune(o)
				i := len(r) - 1
				for i > 1 && Bredde(string(r[:i]), storrelse, fet) > maks {
					i--
				}
				linjer = append(linjer, string(r[:i]))
				o = string(r[i:])
			}
			linje = o
		}
		linjer = append(linjer, linje)
	}
	return linjer
}
