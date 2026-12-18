package utskrift

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"

	"github.com/kvasbo/aksjebok/bok"
)

func eksempel(t *testing.T) *bok.Aksjebok {
	t.Helper()
	b, err := bok.LesFil("../eksempel/aksjebok.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func lesCSV(t *testing.T, b []byte) [][]string {
	t.Helper()
	if !bytes.HasPrefix(b, []byte("\ufeff")) {
		t.Fatal("mangler BOM")
	}
	r := csv.NewReader(bytes.NewReader(b[3:]))
	r.Comma = ';'
	rader, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rader
}

func TestAksjeeierbokCSV(t *testing.T) {
	b := eksempel(t)
	o, err := b.Oversikt(bok.Dato{}, true)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := AksjeeierbokCSV(&buf, o); err != nil {
		t.Fatal(err)
	}
	rader := lesCSV(t, buf.Bytes())
	if len(rader) != len(o.Aksjeeiere)+1 || rader[0][0] != "Aksjeeier" {
		t.Fatalf("%d rader", len(rader))
	}
	for _, r := range rader[1:] {
		if r[6] != "" {
			t.Error("offentlig utskrift har e-post")
		}
		if !strings.Contains(r[8], ",") {
			t.Errorf("andel uten desimalkomma: %q", r[8])
		}
	}
}

func TestHistorikkCSV(t *testing.T) {
	b := eksempel(t)
	var buf bytes.Buffer
	if err := HistorikkCSV(&buf, b); err != nil {
		t.Fatal(err)
	}
	rader := lesCSV(t, buf.Bytes())
	if len(rader) != len(b.Transaksjoner)+1 {
		t.Fatalf("%d rader", len(rader))
	}
	for i, tx := range b.Transaksjoner {
		if tx.Merknad != "" && strings.Contains(rader[i+1][3], tx.Merknad) {
			t.Errorf("merknaden står også i beskrivelsen: %q", rader[i+1][3])
		}
	}
}

func TestAksjeeierbokPDF(t *testing.T) {
	b := eksempel(t)
	o, err := b.Oversikt(bok.Dato{}, false)
	if err != nil {
		t.Fatal(err)
	}
	// Mange linjer gir flere sider.
	for i := 0; i < 60; i++ {
		l := o.Aksjeeiere[0]
		l.Aksjeeier.Navn = fmt.Sprintf("Ekstra %d", i)
		o.Aksjeeiere = append(o.Aksjeeiere, l)
	}
	var buf bytes.Buffer
	if err := AksjeeierbokPDF(&buf, o, bok.NyDato(2026, 12, 18)); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if !strings.HasPrefix(s, "%PDF-") || strings.Contains(s, "/Count 1 ") {
		t.Fatalf("ventet en PDF med flere sider")
	}
	buf.Reset()
	m, err := b.Melding("ola", bok.Dato{}, bok.NyDato(2026, 12, 18))
	if err != nil {
		t.Fatal(err)
	}
	if err := MeldingPDF(&buf, "Melding", m); err != nil || !strings.HasPrefix(buf.String(), "%PDF-") {
		t.Fatalf("melding: %v", err)
	}
}
