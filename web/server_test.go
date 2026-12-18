package web

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kvasbo/aksjebok/bok"
)

type klient struct {
	t *testing.T
	h http.Handler
}

func nyKlient(t *testing.T) (*klient, *Server) {
	t.Helper()
	s, err := Ny(Valg{Fil: filepath.Join(t.TempDir(), "bok.json"), Adresse: "127.0.0.1:8080"})
	if err != nil {
		t.Fatal(err)
	}
	s.idagFunc = func() bok.Dato { d, _ := bok.ParseDato("2026-12-18"); return d }
	return &klient{t: t, h: s.Handler()}, s
}

func (k *klient) gjor(r *http.Request) *httptest.ResponseRecorder {
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	k.h.ServeHTTP(w, r)
	return w
}

func (k *klient) get(sti string) *httptest.ResponseRecorder {
	return k.gjor(httptest.NewRequest("GET", sti, nil))
}

func (k *klient) post(sti string, v url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", sti, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://127.0.0.1:8080")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	return k.gjor(r)
}

func forvent(t *testing.T, w *httptest.ResponseRecorder, status int, inneholder ...string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, ville ha %d\n%s", w.Code, status, w.Body.String())
	}
	for _, s := range inneholder {
		if !strings.Contains(w.Body.String(), s) {
			t.Errorf("svaret mangler %q\n%s", s, w.Body.String())
		}
	}
}

// oppsett lager et selskap med to aksjeeiere og en stiftelse.
func oppsett(t *testing.T) (*klient, *Server) {
	k, s := nyKlient(t)
	w := k.get("/")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/opprett" {
		t.Fatalf("uten fil skal / sende til /opprett, fikk %d %s", w.Code, w.Header().Get("Location"))
	}
	forvent(t, k.post("/opprett", url.Values{"navn": {"Test AS"}, "orgnr": {"999999998"}}), http.StatusUnprocessableEntity, "kontrollsiffer")
	forvent(t, k.post("/opprett", url.Values{"navn": {"Test AS"}, "orgnr": {"999 999 999"}}), http.StatusSeeOther)
	for _, a := range []url.Values{
		{"id": {"ola"}, "type": {"person"}, "navn": {"Ola Nordmann"}, "fodselsdato": {"1970-01-01"}, "adresse": {"Storgata 1, 0155 Oslo"}},
		{"id": {"kari"}, "type": {"person"}, "navn": {"Kari Nordmann"}, "fodselsdato": {"01.02.1975"}, "adresse": {"Lillegata 2, 5003 Bergen"}},
	} {
		forvent(t, k.post("/aksjeeiere/ny", a), http.StatusSeeOther)
	}
	forvent(t, k.get("/ny"), http.StatusSeeOther)
	forvent(t, k.get("/ny/stiftelse"), http.StatusOK, `name="palydende"`, `name="eier_0"`, `name="v_samtykke"`)
	w = k.post("/ny/stiftelse", url.Values{
		"dato": {"2026-01-10"}, "palydende": {"1"}, "rader": {"3"},
		"eier_0": {"ola"}, "antall_0": {"20000"},
		"eier_1": {"kari"}, "antall_1": {"10 000"},
		"v_samtykke": {"1"}, "v_forkjopsrett": {"1"}, "v_pant": {"1"},
	})
	forvent(t, w, http.StatusSeeOther)
	if w.Header().Get("Location") != "/?ok=1" {
		t.Fatalf("stiftelse sendte til %q", w.Header().Get("Location"))
	}
	return k, s
}

func TestFlyt(t *testing.T) {
	k, s := oppsett(t)
	forvent(t, k.get("/?ok=1"), http.StatusOK, "Ola Nordmann", "1-20000", "30 000,00")

	// Stiftelsen kan ikke føres to ganger.
	forvent(t, k.get("/ny/stiftelse"), http.StatusSeeOther)

	// Overdragelse uten samtykke avvises etter § 4-15, og skjemaet beholder verdiene.
	ov := url.Values{"dato": {"2026-03-01"}, "fra": {"ola"}, "til": {"kari"}, "antall": {"500"}, "grunnlag": {"salg"}, "vederlag": {"10"}}
	forvent(t, k.post("/ny/overdragelse", ov), http.StatusUnprocessableEntity, "4-15", `value="500"`)

	ov.Set("samtykke", "gitt")
	ov.Set("samtykke_dato", "2026-02-15")
	ov.Set("forkjopsrett", "frafalt")
	w := k.post("/ny/overdragelse", ov)
	forvent(t, w, http.StatusSeeOther)
	forvent(t, k.get(w.Header().Get("Location")), http.StatusOK, "Ført transaksjon 2", "1-500")

	// Emisjon: forslag til fordeling og deretter innføring.
	em := url.Values{"dato": {"2026-06-01"}, "beslutning": {"2026-05-01"}, "kurs": {"1"}, "innskudd": {"penger"},
		"rader": {"2"}, "totalt": {"3000"}, "handling": {"forslag"}}
	w = k.post("/ny/emisjon", em)
	forvent(t, w, http.StatusOK, "Forholdsmessig fordeling", `value="1950"`, `value="1050"`)

	// Alle sider vises.
	for _, sti := range []string{"/", "/?offentlig=1", "/?per=2026-02-01", "/historikk", "/aksjeeiere", "/aksjeeiere/ola",
		"/aksjeeiere/ny", "/melding/kari", "/melding/kari?dato=2026-03-01", "/valider", "/ny", "/tx", "/import",
		"/statisk/stil.css"} {
		w := k.get(sti)
		if w.Code != http.StatusOK {
			t.Errorf("%s: status %d", sti, w.Code)
		}
	}
	for _, typ := range typer {
		forvent(t, k.get("/ny/"+typ.Type), http.StatusOK, typ.Navn, `action="/ny/`+typ.Type+`"`)
	}
	forvent(t, k.get("/ny/finnesikke"), http.StatusNotFound)

	// PDF og CSV.
	for sti, ventet := range map[string]string{
		"/eksport/pdf": "application/pdf",
		"/eksport/pdf?per=2026-02-01&offentlig=1": "application/pdf",
		"/eksport/csv":                           "text/csv; charset=utf-8",
		"/eksport/fil?format=csv&per=2026-02-01": "text/csv; charset=utf-8",
		"/eksport/historikk.csv":                 "text/csv; charset=utf-8",
		"/melding/kari/pdf":                      "application/pdf",
	} {
		w := k.get(sti)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != ventet {
			t.Errorf("%s: %d %s", sti, w.Code, w.Header().Get("Content-Type"))
		}
		if !strings.Contains(w.Header().Get("Content-Disposition"), "aksjebok-999999999") {
			t.Errorf("%s: filnavn %s", sti, w.Header().Get("Content-Disposition"))
		}
	}
	forvent(t, k.get("/eksport/pdf?per=i-går"), http.StatusBadRequest)
	forvent(t, k.get("/melding/finnesikke/pdf"), http.StatusNotFound)

	// Eksport gir en gyldig bok som kan leses inn igjen.
	w = k.get("/eksport")
	forvent(t, w, http.StatusOK)
	if !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Error("eksport mangler Content-Disposition")
	}
	b, err := bok.Les(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Transaksjoner) != 2 {
		t.Fatalf("eksporten har %d transaksjoner", len(b.Transaksjoner))
	}

	// Angre krever bekreftelse.
	forvent(t, k.post("/angre", url.Values{"nr": {"2"}}), http.StatusSeeOther)
	if b, _ := bok.LesFil(s.fil); len(b.Transaksjoner) != 2 {
		t.Fatal("angre uten bekreftelse fjernet en transaksjon")
	}
	forvent(t, k.post("/angre", url.Values{"nr": {"2"}, "bekreft": {"ja"}}), http.StatusSeeOther)
	if b, _ := bok.LesFil(s.fil); len(b.Transaksjoner) != 1 {
		t.Fatal("angre fjernet ikke transaksjonen")
	}

	// En aksjeeier med transaksjoner kan ikke slettes.
	forvent(t, k.post("/aksjeeiere/ola/slett", url.Values{"bekreft": {"ja"}}), http.StatusUnprocessableEntity, "4-7")
}

func TestTxOgImport(t *testing.T) {
	k, s := oppsett(t)
	tx := `{"type":"overdragelse","dato":"2026-02-01","overdragelse":{"fra":"ola","til":"kari","aksjer":"1-10",
	  "grunnlag":"gave","samtykke":{"status":"gitt","dato":"2026-01-20"},"forkjopsrett":{"status":"unntatt"}}}`
	forvent(t, k.post("/tx", url.Values{"json": {tx}}), http.StatusSeeOther)
	forvent(t, k.post("/tx", url.Values{"json": {`{"type":"splitt","dato":"2026-01-01","splitt":{"faktor":2}}`}}), http.StatusUnprocessableEntity)

	// Import erstatter bare med bekreftelse, og ugyldige bøker avvises.
	eksempel, err := os.ReadFile("../eksempel/aksjebok.json")
	if err != nil {
		t.Fatal(err)
	}
	last := func(innhold []byte, erstatt bool) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("fil", "bok.json")
		fw.Write(innhold)
		if erstatt {
			mw.WriteField("erstatt", "ja")
		}
		mw.Close()
		r := httptest.NewRequest("POST", "/import", &buf)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		return k.gjor(r)
	}
	forvent(t, last(eksempel, false), http.StatusUnprocessableEntity)
	// Overdragelse av aksjer avhenderen ikke eier: hele boken avvises.
	ugyldig := []byte(`{"selskap":{"navn":"X AS"},"aksjeeiere":[{"id":"a","type":"person","navn":"A","fodselsdato":"1970-01-01"},
	  {"id":"b","type":"person","navn":"B","fodselsdato":"1970-01-01"}],
	  "transaksjoner":[{"nr":1,"type":"stiftelse","dato":"2026-01-01","stiftelse":{"palydende":1,"vedtekter":{},"tegninger":[{"aksjeeier":"a","antall":30000}]}},
	  {"nr":2,"type":"overdragelse","dato":"2026-02-01","overdragelse":{"fra":"b","til":"a","aksjer":"1-10","samtykke":{"status":"gitt","dato":"2026-01-15"},"forkjopsrett":{"status":"frafalt"}}}]}`)
	forvent(t, last(ugyldig, true), http.StatusUnprocessableEntity, "avvist")
	forvent(t, last(eksempel, true), http.StatusSeeOther)
	b, err := bok.LesFil(s.fil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Selskap.Navn == "Test AS" {
		t.Fatal("importen erstattet ikke boken")
	}
}

func TestSikkerhet(t *testing.T) {
	k, s := oppsett(t)

	// Forespørsel fra et annet nettsted (CSRF) avvises.
	for _, h := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site"},
		{"Origin": "https://ond.example"},
	} {
		r := httptest.NewRequest("POST", "/angre", strings.NewReader("nr=1&bekreft=ja"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for n, v := range h {
			r.Header.Set(n, v)
		}
		forvent(t, k.gjor(r), http.StatusForbidden)
	}
	if b, _ := bok.LesFil(s.fil); len(b.Transaksjoner) != 1 {
		t.Fatal("en avvist forespørsel endret boken")
	}

	// DNS-rebinding: et fremmed vertsnavn avvises når serveren er lokal.
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "ond.example:8080"
	w := httptest.NewRecorder()
	k.h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("fremmed vert ga %d", w.Code)
	}

	w = k.get("/")
	if w.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Error("sikkerhetshoder mangler")
	}

	// Nettverksgrensesnitt krever passord.
	if _, err := Ny(Valg{Fil: s.fil, Adresse: "0.0.0.0:8080"}); err == nil {
		t.Fatal("serveren startet på 0.0.0.0 uten passord")
	}
	ps, err := Ny(Valg{Fil: s.fil, Adresse: ":8080", Passord: "hemmelig"})
	if err != nil {
		t.Fatal(err)
	}
	h := ps.Handler()
	r = httptest.NewRequest("GET", "/", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("uten passord: %d", w.Code)
	}
	r = httptest.NewRequest("GET", "/", nil)
	r.SetBasicAuth("x", "hemmelig")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("med passord: %d", w.Code)
	}
}

func TestMalerEscaper(t *testing.T) {
	k, _ := oppsett(t)
	forvent(t, k.post("/aksjeeiere/ny", url.Values{"id": {"x"}, "type": {"person"}, "navn": {`<script>alert(1)</script>`}, "fodselsdato": {"1980-01-01"}}), http.StatusSeeOther)
	w := k.get("/aksjeeiere")
	if strings.Contains(w.Body.String(), "<script>alert") {
		t.Fatal("navn er ikke escapet")
	}
}

// orgbrainLogg er en minimal hendelseslogg fra Orgbrain.
func orgbrainLogg(t *testing.T) []byte {
	rader := [][]string{
		{"Type", "Dato", "Hendelsesreferanse", "Aksjeklasse", "Antall", "Pris", "Aksjenummer", "Kjøper", "Investorid kjøper", "E-post kjøper", "Adresse kjøper", "Selger", "Investorid selger"},
		{"Stiftelse", "2026-01-10T09:00:00.000Z", "1", "Ordinære aksjer", "30000", "1", "", "Eier Holding AS", "988777668", "post@eier.example", "Gate 1"},
		{"Kjøp/salg", "2026-02-01T09:00:00.000Z", "2", "Ordinære aksjer", "100", "2", "", "Kari Testesen", "01017012345", "kari@example.no", "Vei 2", "Eier Holding AS", "988777668"},
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("xl/worksheets/sheet1.xml")
	io.WriteString(w, `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for i, r := range rader {
		fmt.Fprintf(w, `<row r="%d">`, i+1)
		for j, c := range r {
			fmt.Fprintf(w, `<c r="%c%d" t="inlineStr"><is><t>%s</t></is></c>`, 'A'+j, i+1, c)
		}
		io.WriteString(w, `</row>`)
	}
	io.WriteString(w, `</sheetData></worksheet>`)
	z.Close()
	return buf.Bytes()
}

func TestImportOrgbrain(t *testing.T) {
	k, s := nyKlient(t)
	if w := k.get("/import"); strings.Contains(w.Body.String(), "nil") {
		t.Fatal("importskjemaet uten bok viser nil i et felt")
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("filer", "hendelser.xlsx")
	fw.Write(orgbrainLogg(t))
	mw.WriteField("navn", "Test AS")
	mw.WriteField("samtykke", "gitt")
	mw.WriteField("forkjopsrett", "frafalt")
	mw.Close()
	r := httptest.NewRequest("POST", "/import/orgbrain", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := k.gjor(r)
	forvent(t, w, http.StatusSeeOther)
	forvent(t, k.get(w.Header().Get("Location")), http.StatusOK, "fra Orgbrain")
	b, err := bok.LesFil(s.fil)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Transaksjoner) != 2 || b.Selskap.Navn != "Test AS" {
		t.Fatalf("feil bok: %d transaksjoner, %q", len(b.Transaksjoner), b.Selskap.Navn)
	}
	forvent(t, k.get("/import"), http.StatusOK, "Import fra Orgbrain")
}
