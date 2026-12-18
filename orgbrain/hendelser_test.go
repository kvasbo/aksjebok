package orgbrain

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/kvasbo/aksjebok/bok"
)

var hode = []string{"Type", "Dato", "Hendelsesreferanse", "Aksjeklasse", "Antall", "Pris", "Aksjenummer",
	"Kjøper", "Investorid kjøper", "E-post kjøper", "Kontaktperson for virksomhet", "Adresse kjøper", "Postnr kjøper",
	"Poststed kjøper", "Telefonnummer kjøper", "Land kjøper", "VPS-nummer kjøper", "LEI-nummer kjøper",
	"Selger", "Investorid selger", "E-post selger", "Kontaktperson selger", "Adresse selger", "Postnr selger", "Poststed selger"}

// lagXLSX bygger en minimal xlsx med innebygde tekstceller, som eksporten gjør.
func lagXLSX(t *testing.T, rader [][]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	skriv := func(navn, innhold string) {
		w, err := z.Create(navn)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(innhold))
	}
	skriv("xl/workbook.xml", `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="hendelser" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	skriv("xl/_rels/workbook.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
	var s strings.Builder
	s.WriteString(`<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for i, r := range rader {
		fmt.Fprintf(&s, `<row r="%d">`, i+1)
		for j, c := range r {
			ref := string(rune('A' + j%26))
			if j >= 26 {
				ref = string(rune('A'+j/26-1)) + ref
			}
			fmt.Fprintf(&s, `<c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, i+1, c)
		}
		s.WriteString(`</row>`)
	}
	s.WriteString(`</sheetData></worksheet>`)
	skriv("xl/worksheets/sheet1.xml", s.String())
	z.Close()
	return buf.Bytes()
}

func rad(felt map[string]string) []string {
	r := make([]string, len(hode))
	for i, h := range hode {
		r[i] = felt[h]
	}
	return r
}

func eksempel() [][]string {
	gruppe := make([]string, len(hode))
	gruppe[0] = "Hendelse og beholdning"
	return [][]string{
		gruppe, hode,
		rad(map[string]string{"Type": "Stiftelse", "Dato": "2026-01-09T23:30:00.000Z", "Hendelsesreferanse": "1",
			"Aksjeklasse": "Ordinære aksjer", "Antall": "300000", "Pris": "0.10", "Aksjenummer": "1-300000",
			"Kjøper": "Eier Holding AS", "Investorid kjøper": "988777668", "E-post kjøper": "post@eier.example",
			"Adresse kjøper": "Gate 1", "Postnr kjøper": "0150", "Poststed kjøper": "Oslo"}),
		rad(map[string]string{"Type": "Kjøp/salg", "Dato": "2026-02-01T10:00:00.000Z", "Hendelsesreferanse": "2",
			"Aksjeklasse": "Ordinære aksjer", "Antall": "1000", "Pris": "0.10",
			"Kjøper": "Kari Testesen", "Investorid kjøper": "01017012345", "E-post kjøper": "kari@example.no", "Adresse kjøper": "Vei 2", "Postnr kjøper": "5003",
			"Poststed kjøper": "Bergen", "Land kjøper": "Norge", "Telefonnummer kjøper": "99999999",
			"Selger": "Eier Holding AS", "Investorid selger": "988777668"}),
		rad(map[string]string{"Type": "Kjøp/salg", "Dato": "2026-02-02T10:00:00.000Z", "Hendelsesreferanse": "3",
			"Antall": "500", "Pris": "0.20",
			"Kjøper": "Sven Svensson", "Investorid kjøper": "150575", "E-post kjøper": "sven@example.se", "Adresse kjøper": "Gatan 1", "Postnr kjøper": "411 28",
			"Poststed kjøper": "Göteborg", "Land kjøper": "Sverige",
			"Selger": "Eier Holding AS", "Investorid selger": "988777668"}),
	}
}

func les(t *testing.T, rader [][]string, v Valg) (*Resultat, error) {
	t.Helper()
	data := lagXLSX(t, rader)
	return Les(bytes.NewReader(data), int64(len(data)), v)
}

func TestInnlesing(t *testing.T) {
	v := Valg{Navn: "Test AS", Orgnr: "999999999", Samtykke: bok.SamtykkeGitt, Forkjopsrett: bok.ForkjopFrafalt}
	res, err := les(t, eksempel(), v)
	if err != nil {
		t.Fatal(err)
	}
	b := res.Bok
	if len(b.Transaksjoner) != 3 || len(b.Aksjeeiere) != 3 {
		t.Fatalf("%d transaksjoner, %d aksjeeiere", len(b.Transaksjoner), len(b.Aksjeeiere))
	}
	// 23:30 UTC 9. januar er 10. januar i Norge.
	if d := b.Transaksjoner[0].Dato.String(); d != "2026-01-10" {
		t.Errorf("stiftelsesdato %s", d)
	}
	st, err := b.Tilstand(bok.Dato{})
	if err != nil {
		t.Fatal(err)
	}
	if st.Palydende.String() != "0.1" || st.AntallAksjer() != 300000 {
		t.Errorf("pålydende %s, antall %d", st.Palydende, st.AntallAksjer())
	}
	kari, _ := b.Eier("kari-testesen")
	if kari.Type != bok.TypePerson || kari.Fodselsdato.String() != "1970-01-01" || kari.Adresse != "Vei 2, 5003 Bergen" {
		t.Errorf("kari: %+v", kari)
	}
	sven, _ := b.Eier("sven-svensson")
	if sven.Fodselsdato.String() != "1975-05-15" || !strings.HasSuffix(sven.Adresse, "Sverige") {
		t.Errorf("sven: %+v", sven)
	}
	eier, _ := b.Eier("eier-holding-as")
	if eier.Type != bok.TypeSelskap || eier.Orgnr != "988777668" {
		t.Errorf("eier: %+v", eier)
	}
	// Første salg: avhenderen eier alt, så ingen forkjøpsrett å avklare.
	o1, o2 := b.Transaksjoner[1].Overdragelse, b.Transaksjoner[2].Overdragelse
	if o1.Forkjopsrett != nil || o1.Samtykke == nil || o1.Samtykke.Dato != b.Transaksjoner[1].Dato {
		t.Errorf("første overdragelse: %+v", o1)
	}
	if o2.Forkjopsrett == nil || o2.Aksjer.String() != "1001-1500" || o2.VederlagPerAksje.String() != "0.2" {
		t.Errorf("andre overdragelse: %+v", o2)
	}
	if funn := b.Valider(bok.NyDato(2026, 3, 1)); bok.HarFeil(funn) {
		t.Errorf("kontrollen fant feil: %v", funn)
	}
}

func TestInnlesingKreverStatus(t *testing.T) {
	_, err := les(t, eksempel(), Valg{Navn: "Test AS"})
	if err == nil || !strings.Contains(err.Error(), "§ 4-15") || !strings.Contains(err.Error(), "rad 4") {
		t.Fatalf("ventet krav om samtykke på rad 4, fikk %v", err)
	}
	// Med vedtekter uten samtykke og forkjøpsrett trengs ingen status.
	falsk := false
	res, err := les(t, eksempel(), Valg{Navn: "Test AS", Vedtekter: bok.Vedtekter{SamtykkeKreves: &falsk, Forkjopsrett: &falsk}})
	if err != nil {
		t.Fatal(err)
	}
	if o := res.Bok.Transaksjoner[2].Overdragelse; o.Samtykke != nil || o.Forkjopsrett != nil {
		t.Errorf("status ført uten grunnlag: %+v", o)
	}
}

func TestInnlesingAvviser(t *testing.T) {
	v := Valg{Navn: "Test AS", Samtykke: "gitt", Forkjopsrett: "frafalt"}
	for navn, endre := range map[string]func([][]string){
		"for mange aksjer": func(r [][]string) { r[3][4] = "400000" },
		"ukjent type":      func(r [][]string) { r[4][0] = "Utbytte" },
		"feil aksjenumre":  func(r [][]string) { r[2][6] = "2-300001" },
		"ikke stiftelse først": func(r [][]string) {
			r[2], r[3] = r[3], r[2]
		},
		"ugyldig dato": func(r [][]string) { r[3][1] = "i går" },
	} {
		r := eksempel()
		endre(r)
		if _, err := les(t, r, v); err == nil {
			t.Errorf("%s: ble ikke avvist", navn)
		}
	}
	if _, err := Les(bytes.NewReader([]byte("ikke zip")), 8, v); err == nil {
		t.Error("ugyldig fil ble ikke avvist")
	}
}

func TestFodselsnummer(t *testing.T) {
	for fnr, ventet := range map[string]string{
		"01017012345": "1970-01-01",
		"41017012345": "1970-01-01", // D-nummer
		"01010550012": "2005-01-01",
		"01019990012": "1999-01-01",
		"01018570012": "1885-01-01",
	} {
		d, ok := fraFodselsnummer(fnr)
		if !ok || d.String() != ventet {
			t.Errorf("%s: %s, ville ha %s", fnr, d, ventet)
		}
	}
	if _, ok := fraFodselsnummer("32137012345"); ok {
		t.Error("ugyldig dato godtatt")
	}
}

func fil(t *testing.T, navn string, rader [][]string) Fil {
	data := lagXLSX(t, rader)
	return Fil{Navn: navn, R: bytes.NewReader(data), Storrelse: int64(len(data))}
}

func oyeblikk(kariNumre string) [][]string {
	return [][]string{
		{"Privatperson", "Organisasjon"},
		{"Navn Personlig Eier", "Organisasjonsnavn", "Organisasjonsnummer", "E-post", "Antall aksjer", "Aksjeklasse", "Aksjenummer", "Fødselsnummer", "Adresse", "Postnr", "By", "Land"},
		{"", "Eier Holding AS", "988777668", "post@eier.example", "298500", "Ordinære aksjer", "1501-300000"},
		{"Kari Testesen", "", "", "kari@example.no", "1000", "Ordinære aksjer", kariNumre, "01017012345"},
		{"Sven Svensson", "", "", "sven@example.se", "500", "Ordinære aksjer", "1001-1500", "150575", "Gatan 1", "411 28", "Göteborg", "Sverige"},
	}
}

func TestOrgbrainFlereFiler(t *testing.T) {
	v := Valg{Navn: "Test AS", Samtykke: "gitt", Forkjopsrett: "frafalt"}
	logg := eksempel()
	logg[4][9] = "" // Svens e-post mangler i hendelsesloggen
	cap := [][]string{
		{"Eier", "Aksjer", "Eierandel"},
		{"Eier Holding AS", "298500"}, {"Kari Testesen", "1000"}, {"Sven Svensson", "500"}, {"Totalt", "300000"},
	}
	eiere := [][]string{
		{"Privatperson", "Organisasjon"},
		{"Navn Personlig Eier", "Organisasjonsnavn", "Organisasjonsnummer", "Representantens navn", "E-post", "Fødselsnummer"},
		{"Sven Svensson", "", "", "", "sven@example.se", "150575"},
	}
	res, err := LesFiler([]Fil{fil(t, "cap.xlsx", cap), fil(t, "logg.xlsx", logg), fil(t, "eiere.xlsx", eiere), fil(t, "bilde.xlsx", oyeblikk("1-1000"))}, v)
	if err != nil {
		t.Fatal(err)
	}
	sven, _ := res.Bok.Eier("sven-svensson")
	if sven.DigitalAdresse != "sven@example.se" {
		t.Errorf("e-post ble ikke fylt inn fra eierlisten: %+v", sven)
	}
	if !strings.Contains(strings.Join(res.Merknader, "\n"), "også aksjenumrene") {
		t.Errorf("mangler kontrollmerknad: %v", res.Merknader)
	}

	// Avvik i aksjenumre mot øyeblikksbildet avviser importen.
	_, err = LesFiler([]Fil{fil(t, "logg.xlsx", eksempel()), fil(t, "bilde.xlsx", oyeblikk("2-1001"))}, v)
	if err == nil || !strings.Contains(err.Error(), "aksjenumre") {
		t.Fatalf("avvik ble ikke oppdaget: %v", err)
	}
	// Feil antall i cap table.
	cap[1][1] = "298000"
	if _, err = LesFiler([]Fil{fil(t, "logg.xlsx", eksempel()), fil(t, "cap.xlsx", cap)}, v); err == nil {
		t.Fatal("feil i cap table ble ikke oppdaget")
	}
	// Uten hendelseslogg, og med ukjent fil.
	if _, err = LesFiler([]Fil{fil(t, "cap.xlsx", cap)}, v); err == nil {
		t.Fatal("godtok import uten hendelseslogg")
	}
	if _, err = LesFiler([]Fil{fil(t, "logg.xlsx", eksempel()), fil(t, "x.xlsx", [][]string{{"Hei"}})}, v); err == nil {
		t.Fatal("godtok ukjent fil")
	}
}
