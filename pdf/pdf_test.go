package pdf

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestDokument(t *testing.T) {
	d := Ny("Prøve – æøå", true)
	d.NySide()
	d.Tekst(36, 50, 12, true, 0, "Blåbærsyltetøy (ÆØÅ) \\ test")
	d.Linje(36, 60, 200, 60, 0.5, 0.8)
	d.NySide()
	d.Flate(36, 36, 100, 20, 0.9)
	var buf bytes.Buffer
	if err := d.Skriv(&buf); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if !bytes.HasPrefix(b, []byte("%PDF-1.4")) || !bytes.HasSuffix(b, []byte("%%EOF\n")) {
		t.Fatal("mangler PDF-hode eller -slutt")
	}
	// Hver oppføring i xref skal peke på starten av sitt objekt.
	start := bytes.LastIndex(b, []byte("startxref\n"))
	xref, _ := strconv.Atoi(strings.Fields(string(b[start+10:]))[0])
	linjer := strings.Split(string(b[xref:]), "\n")
	n := 0
	for _, l := range linjer[3:] {
		if !strings.HasSuffix(l, " n ") {
			break
		}
		n++
		off, _ := strconv.Atoi(l[:10])
		if want := strconv.Itoa(n) + " 0 obj"; !bytes.HasPrefix(b[off:], []byte(want)) {
			t.Fatalf("xref for objekt %d peker feil: %q", n, b[off:off+10])
		}
	}
	if n != 9 { // 5 faste + 2 sider × 2
		t.Fatalf("%d objekter", n)
	}
	if !strings.Contains(string(b), "/Count 2") {
		t.Error("feil antall sider")
	}
	// Teksten på første side, med WinAnsi-koding og escaping.
	m := regexp.MustCompile(`(?s)stream\n(.*?)\nendstream`).FindSubmatch(b)
	r, err := zlib.NewReader(bytes.NewReader(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	innhold, _ := io.ReadAll(r)
	if !bytes.Contains(innhold, []byte("(Bl\xe5b\xe6rsyltet\xf8y \\(\xc6\xd8\xc5\\) \\\\ test) Tj")) {
		t.Errorf("feil tekst: %q", innhold)
	}
}

func TestBredde(t *testing.T) {
	if w := Bredde("AA", 10, false); w != 2*6.67 {
		t.Errorf("bredde %v", w)
	}
	if Bredde("Øl", 10, true) <= Bredde("Øl", 10, false) {
		t.Error("fet skal være bredere")
	}
}

func TestBryt(t *testing.T) {
	l := Bryt("Aksjeeierboken føres kronologisk og kontrolleres mot loven", 80, 10, false)
	if len(l) < 3 {
		t.Fatalf("for få linjer: %q", l)
	}
	for _, s := range l {
		if Bredde(s, 10, false) > 80 {
			t.Errorf("for bred linje %q", s)
		}
	}
	l = Bryt("1-100, 200-300, 400-500000000000000000000", 50, 10, false)
	for _, s := range l {
		if Bredde(s, 10, false) > 50 {
			t.Errorf("for bred linje %q", s)
		}
	}
	if strings.Join(Bryt("a\n\nb", 100, 10, false), "|") != "a||b" {
		t.Error("tomme linjer forsvant")
	}
}
