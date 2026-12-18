package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kvasbo/aksjebok/bok"
	"github.com/kvasbo/aksjebok/orgbrain"
)

var malfunksjoner = template.FuncMap{
	"belop": func(b bok.Belop) string { return b.Visning() },
	"dato":  func(d bok.Dato) string { return d.Norsk() },
	"iso":   func(d bok.Dato) string { return d.String() },
	"tall":  tall,
	"prosent": func(p float64) string {
		return strings.Replace(fmt.Sprintf("%.2f %%", p), ".", ",", 1)
	},
	"join": strings.Join,
	"eiernavn": func(b *bok.Aksjebok, id string) string {
		if a, ok := b.Eier(id); ok {
			return a.Navn
		}
		return id
	},
	"dict": func(par ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(par); i += 2 {
			m[par[i].(string)] = par[i+1]
		}
		return m
	},
	"alvor": func(a bok.Alvor) string { return strings.ToLower(string(a)) },
	"lik":   func(a, b string) bool { return a == b },
	"har":   func(liste []string, s string) bool { return slices.Contains(liste, s) },
	"valg": func(par ...string) []opt {
		var ut []opt
		for i := 0; i+1 < len(par); i += 2 {
			ut = append(ut, opt{par[i], par[i+1]})
		}
		return ut
	},
}

// opt er et valg i en fast nedtrekksliste.
type opt struct{ Verdi, Tekst string }

func tall(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var ut []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			ut = append(ut, ' ')
		}
		ut = append(ut, c)
	}
	if neg {
		return "-" + string(ut)
	}
	return string(ut)
}

func identitet(a bok.Aksjeeier) string {
	switch {
	case a.Type == bok.TypePerson && !a.Fodselsdato.IsZero():
		return "f. " + a.Fodselsdato.Norsk()
	case a.Orgnr != "":
		return "org.nr. " + a.Orgnr
	}
	return ""
}

// ---------------------------------------------------------------------------
// Oversikt, historikk, kontroll
// ---------------------------------------------------------------------------

type oversiktData struct {
	O         *bok.Oversikt
	Per       string
	Offentlig bool
	Ident     map[string]string
}

func (s *Server) oversikt(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	q := r.URL.Query()
	d := &side{Tittel: "Aksjeeierbok", Aktiv: "oversikt", Bok: b, V: q}
	beskjedFraURL(r, b, d)
	if len(b.Transaksjoner) == 0 {
		s.vis(w, "start", d)
		return
	}
	var per bok.Dato
	if p := q.Get("per"); p != "" {
		v, err := bok.ParseDato(p)
		if err != nil {
			d.Feil = err.Error()
		} else {
			per = v
		}
	}
	offentlig := q.Get("offentlig") == "1"
	o, err := b.Oversikt(per, offentlig)
	if err != nil {
		d.Feil = err.Error()
		s.vis(w, "feil", d)
		return
	}
	data := &oversiktData{O: o, Per: q.Get("per"), Offentlig: offentlig, Ident: map[string]string{}}
	for _, l := range o.Aksjeeiere {
		data.Ident[l.Aksjeeier.ID] = identitet(l.Aksjeeier)
	}
	d.Data = data
	s.vis(w, "oversikt", d)
}

type historikkRad struct {
	T           bok.Transaksjon
	Beskrivelse string
	JSON        string
}

type historikkData struct {
	Rader    []historikkRad
	Siste    *historikkRad
	Filter   string
	Register []eierValg
}

func (s *Server) historikk(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	d := &side{Tittel: "Historikk", Aktiv: "historikk", Bok: b, V: r.URL.Query()}
	beskjedFraURL(r, b, d)
	data := &historikkData{Filter: r.URL.Query().Get("aksjeeier"), Register: registerValg(b, nil)}
	for i := len(b.Transaksjoner) - 1; i >= 0; i-- {
		t := b.Transaksjoner[i]
		if data.Filter != "" && !slices.Contains(t.Parter(), data.Filter) {
			continue
		}
		js, _ := json.MarshalIndent(t, "", "  ")
		data.Rader = append(data.Rader, historikkRad{T: t, Beskrivelse: b.Beskriv(t), JSON: string(js)})
	}
	if n := len(b.Transaksjoner); n > 0 {
		t := b.Transaksjoner[n-1]
		data.Siste = &historikkRad{T: t, Beskrivelse: b.Beskriv(t)}
	}
	d.Data = data
	s.vis(w, "historikk", d)
}

func (s *Server) angre(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	nr, _ := strconv.Atoi(r.PostFormValue("nr"))
	if r.PostFormValue("bekreft") != "ja" || nr != len(b.Transaksjoner) || nr == 0 {
		http.Redirect(w, r, "/historikk?melding="+url.QueryEscape("Ingenting er fjernet: kryss av for å bekrefte."), http.StatusSeeOther)
		return
	}
	if _, err := b.AngreSiste(); err != nil {
		feilside(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.lagre(b); err != nil {
		feilside(w, http.StatusInternalServerError, err.Error())
		return
	}
	http.Redirect(w, r, "/historikk?melding="+url.QueryEscape(fmt.Sprintf("Fjernet transaksjon %d.", nr)), http.StatusSeeOther)
}

func (s *Server) valider(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	d := &side{Tittel: "Kontroll", Aktiv: "valider", Bok: b}
	dato := s.idagFunc()
	if p := r.URL.Query().Get("dato"); p != "" {
		if v, err := bok.ParseDato(p); err == nil {
			dato = v
		}
	}
	beskjedFraURL(r, b, d)
	d.Data = map[string]any{"Funn": b.Valider(dato), "Dato": dato}
	s.vis(w, "valider", d)
}

func (s *Server) melding(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	id := r.PathValue("id")
	q := r.URL.Query()
	utstedt := s.idagFunc()
	if v, err := bok.ParseDato(q.Get("dato")); err == nil {
		utstedt = v
	}
	per := utstedt
	if v, err := bok.ParseDato(q.Get("per")); err == nil {
		per = v
	}
	d := &side{Tittel: "Melding til aksjeeier", Aktiv: "aksjeeiere", Bok: b, V: q}
	tekst, err := b.Melding(id, per, utstedt)
	if err != nil {
		d.Feil = err.Error()
	}
	d.Data = map[string]any{"Tekst": tekst, "ID": id, "Per": per, "Dato": utstedt}
	s.vis(w, "melding", d)
}

// ---------------------------------------------------------------------------
// Aksjeeiere
// ---------------------------------------------------------------------------

type eierRad struct {
	A         bok.Aksjeeier
	Ident     string
	Antall    int64
	Mangler   []string
	HarHistor bool
}

func (s *Server) aksjeeiere(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	d := &side{Tittel: "Aksjeeiere", Aktiv: "aksjeeiere", Bok: b}
	beskjedFraURL(r, b, d)
	s.visAksjeeiere(w, b, d)
}

func (s *Server) visAksjeeiere(w http.ResponseWriter, b *bok.Aksjebok, d *side) {
	st, err := b.Tilstand(bok.Dato{})
	if err != nil {
		d.Feil = err.Error()
	}
	brukt := map[string]bool{}
	for _, t := range b.Transaksjoner {
		for _, id := range t.Parter() {
			brukt[id] = true
		}
	}
	var rader []eierRad
	for _, v := range registerValg(b, st) {
		a, _ := b.Eier(v.ID)
		rad := eierRad{A: a, Ident: identitet(a), Antall: v.Antall, HarHistor: brukt[a.ID]}
		if v.Antall > 0 {
			rad.Mangler = mangler(a)
		}
		rader = append(rader, rad)
	}
	d.Data = rader
	s.vis(w, "aksjeeiere", d)
}

// mangler gir opplysninger § 4-5 annet ledd krever som ikke er fylt ut.
func mangler(a bok.Aksjeeier) []string {
	var m []string
	switch a.Type {
	case bok.TypePerson:
		if a.Fodselsdato.IsZero() {
			m = append(m, "fødselsdato")
		}
	case bok.TypeSelskap:
		if a.Orgnr == "" {
			m = append(m, "org.nr.")
		}
	case bok.TypeSameie:
		if a.Representant == "" {
			m = append(m, "representant")
		}
	}
	if a.Adresse == "" {
		m = append(m, "adresse")
	}
	if a.DigitalAdresse == "" {
		m = append(m, "digital adresse")
	}
	return m
}

func eierTilSkjema(a bok.Aksjeeier) url.Values {
	return url.Values{
		"id": {a.ID}, "type": {a.Type}, "navn": {a.Navn}, "fodselsdato": {a.Fodselsdato.String()},
		"orgnr": {a.Orgnr}, "digital_adresse": {a.DigitalAdresse}, "adresse": {a.Adresse},
		"postadresse": {a.Postadresse}, "representant": {a.Representant}, "sameiere": {strings.Join(a.Sameiere, "\n")},
	}
}

func (s *Server) aksjeeierSkjema(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	id := r.PathValue("id")
	d := &side{Tittel: "Ny aksjeeier", Aktiv: "aksjeeiere", Bok: b, V: url.Values{"type": {bok.TypePerson}}}
	data := map[string]any{"Endre": false}
	if id != "" {
		a, ok := b.Eier(id)
		if !ok || id == bok.SelskapetID {
			http.NotFound(w, r)
			return
		}
		d.Tittel = a.Navn
		d.V = eierTilSkjema(a)
		data["Endre"] = true
		data["ID"] = id
		data["Historikk"] = slices.ContainsFunc(b.Transaksjoner, func(t bok.Transaksjon) bool { return slices.Contains(t.Parter(), id) })
	}
	d.Data = data
	s.vis(w, "aksjeeier", d)
}

func (s *Server) aksjeeierLagre(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	if err := r.ParseForm(); err != nil {
		feilside(w, http.StatusBadRequest, err.Error())
		return
	}
	f := &skjema{v: r.PostForm}
	id := r.PathValue("id")
	endre := id != ""
	a := bok.Aksjeeier{
		ID: f.tekst("id"), Type: f.tekst("type"), Navn: f.tekst("navn"),
		Fodselsdato: f.dato("fodselsdato", "fødselsdato", false), Orgnr: f.tekst("orgnr"),
		DigitalAdresse: f.tekst("digital_adresse"), Adresse: f.tekst("adresse"),
		Postadresse: f.tekst("postadresse"), Representant: f.tekst("representant"),
	}
	for _, l := range strings.Split(f.tekst("sameiere"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			a.Sameiere = append(a.Sameiere, l)
		}
	}
	if endre {
		a.ID = id
	}
	err := f.feil()
	if err == nil {
		if endre {
			err = b.EndreAksjeeier(a)
		} else {
			err = b.LeggTilAksjeeier(a)
		}
	}
	if err == nil {
		err = s.lagre(b)
	}
	if err != nil {
		d := &side{Tittel: "Aksjeeier", Aktiv: "aksjeeiere", Bok: b, V: r.PostForm, Feil: err.Error(),
			Data: map[string]any{"Endre": endre, "ID": id}}
		d.status = http.StatusUnprocessableEntity
		s.vis(w, "aksjeeier", d)
		return
	}
	melding := fmt.Sprintf("La til %s.", a.Navn)
	if endre {
		melding = fmt.Sprintf("Endret %s. Husk å sende aksjeeieren melding om endringen (aksjeloven § 4-10 annet ledd).", a.Navn)
	}
	http.Redirect(w, r, "/aksjeeiere?melding="+url.QueryEscape(melding), http.StatusSeeOther)
}

func (s *Server) aksjeeierSlett(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	id := r.PathValue("id")
	a, _ := b.Eier(id)
	if err := b.SlettAksjeeier(id); err != nil {
		d := &side{Tittel: "Aksjeeiere", Aktiv: "aksjeeiere", Bok: b, Feil: err.Error()}
		d.status = http.StatusUnprocessableEntity
		s.visAksjeeiere(w, b, d)
		return
	}
	if err := s.lagre(b); err != nil {
		feilside(w, http.StatusInternalServerError, err.Error())
		return
	}
	http.Redirect(w, r, "/aksjeeiere?melding="+url.QueryEscape("Slettet "+a.Navn+"."), http.StatusSeeOther)
}

// ---------------------------------------------------------------------------
// Råe JSON-transaksjoner
// ---------------------------------------------------------------------------

const txEksempel = `[
  {
    "type": "overdragelse",
    "dato": "2026-12-18",
    "overdragelse": {
      "fra": "ola", "til": "kari", "aksjer": "1-1000", "grunnlag": "salg",
      "vederlag_per_aksje": 12.5,
      "samtykke": {"status": "gitt", "dato": "2026-12-10"},
      "forkjopsrett": {"status": "frafalt"}
    }
  }
]`

func (s *Server) txSkjema(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	s.vis(w, "tx", &side{Tittel: "Transaksjoner fra JSON", Aktiv: "ny", Bok: b, V: url.Values{}, Data: txEksempel})
}

func (s *Server) txLagre(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	tekst := r.PostFormValue("json")
	liste, err := bok.LesTransaksjoner(strings.NewReader(tekst))
	if err == nil && len(liste) == 0 {
		err = fmt.Errorf("ingen transaksjoner")
	}
	if err == nil {
		for i, t := range liste {
			if _, _, e := b.LeggTil(t); e != nil {
				err = fmt.Errorf("transaksjon %d i teksten: %w (ingenting er ført)", i+1, e)
				break
			}
		}
	}
	if err == nil {
		err = s.lagre(b)
	}
	if err != nil {
		s.vis(w, "tx", &side{status: http.StatusUnprocessableEntity, Tittel: "Transaksjoner fra JSON", Aktiv: "ny", Bok: b, V: r.PostForm, Feil: err.Error(), Data: txEksempel})
		return
	}
	http.Redirect(w, r, "/historikk?melding="+url.QueryEscape(fmt.Sprintf("Førte %d transaksjon(er).", len(liste))), http.StatusSeeOther)
}

// ---------------------------------------------------------------------------
// Import, eksport og oppsett
// ---------------------------------------------------------------------------

func filnavn(b *bok.Aksjebok, del string, dato bok.Dato) string {
	return filnavnMed(b, del, dato, "json")
}

func filnavnMed(b *bok.Aksjebok, del string, dato bok.Dato, ending string) string {
	n := b.Selskap.Orgnr
	if n == "" {
		n = slug(b.Selskap.Navn)
	}
	return fmt.Sprintf("aksjebok-%s%s-%s.%s", n, del, dato.String(), ending)
}

// slug gjør et navn om til noe som passer i et filnavn.
func slug(navn string) string {
	r := strings.NewReplacer("æ", "ae", "ø", "o", "å", "a")
	var b strings.Builder
	for _, c := range r.Replace(strings.ToLower(navn)) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	if s := strings.Trim(b.String(), "-"); s != "" {
		return s
	}
	return "selskap"
}

func (s *Server) eksport(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	if r.URL.Query().Get("offentlig") == "1" {
		for i := range b.Aksjeeiere {
			b.Aksjeeiere[i].DigitalAdresse = ""
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filnavn(b, "", s.idagFunc())))
	_ = b.Skriv(w)
}

func (s *Server) eksportOversikt(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	q := r.URL.Query()
	var per bok.Dato
	if p := q.Get("per"); p != "" {
		v, err := bok.ParseDato(p)
		if err != nil {
			feilside(w, http.StatusBadRequest, err.Error())
			return
		}
		per = v
	}
	o, err := b.Oversikt(per, q.Get("offentlig") == "1")
	if err != nil {
		feilside(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filnavn(b, "-oversikt", o.Per)))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(o)
}

func (s *Server) importSkjema(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := &side{Tittel: "Import og eksport", Aktiv: "import"}
	if s.finnes() {
		if b, err := bok.LesFil(s.fil); err == nil {
			d.Bok = b
		}
	}
	d.Data = s.finnes()
	s.vis(w, "import", d)
}

func (s *Server) importOrgbrain(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Body = http.MaxBytesReader(w, r.Body, 40<<20)
	if err := r.ParseMultipartForm(40 << 20); err != nil {
		feilside(w, http.StatusBadRequest, "for stor eller ugyldig opplasting")
		return
	}
	defer r.MultipartForm.RemoveAll()
	visFeil := func(melding string) {
		d := &side{Tittel: "Import og eksport", Aktiv: "import", Feil: melding, Data: s.finnes(), V: url.Values(r.MultipartForm.Value)}
		if b, err := bok.LesFil(s.fil); err == nil {
			d.Bok = b
		}
		d.status = http.StatusUnprocessableEntity
		s.vis(w, "import", d)
	}
	f := &skjema{v: url.Values(r.MultipartForm.Value)}
	hv := orgbrain.Valg{
		Navn: f.tekst("navn"), Orgnr: strings.ReplaceAll(f.tekst("orgnr"), " ", ""),
		Palydende: f.belop("palydende", "pålydende", false),
		Vedtekter: bok.Vedtekter{
			SamtykkeKreves: bok.Bool(!f.avkrysset("uten_samtykke")), Forkjopsrett: bok.Bool(!f.avkrysset("uten_forkjopsrett")),
			PantTillatt: bok.Bool(!f.avkrysset("uten_pant")),
		},
		Samtykke: f.tekst("samtykke"), Forkjopsrett: f.tekst("forkjopsrett"),
	}
	if hv.Navn == "" {
		f.feil_("selskapets navn mangler")
	}
	if hv.Orgnr != "" && !bok.GyldigOrgnr(hv.Orgnr) {
		f.feil_("organisasjonsnummeret har ugyldig kontrollsiffer")
	}
	if err := f.feil(); err != nil {
		visFeil(err.Error())
		return
	}
	var filer []orgbrain.Fil
	for _, fh := range r.MultipartForm.File["filer"] {
		fil, err := fh.Open()
		if err != nil {
			visFeil(err.Error())
			return
		}
		defer fil.Close()
		filer = append(filer, orgbrain.Fil{Navn: fh.Filename, R: fil, Storrelse: fh.Size})
	}
	if len(filer) == 0 {
		visFeil("Velg filene fra Orgbrain (.xlsx).")
		return
	}
	res, err := orgbrain.LesFiler(filer, hv)
	if err != nil {
		visFeil("Importen fra Orgbrain er avvist: " + err.Error())
		return
	}
	if s.finnes() && f.tekst("erstatt") != "ja" {
		visFeil("Det finnes allerede en aksjebok. Kryss av for å erstatte den.")
		return
	}
	if err := s.lagre(res.Bok); err != nil {
		visFeil(err.Error())
		return
	}
	melding := fmt.Sprintf("Importerte %s fra Orgbrain: %d aksjeeiere, %d transaksjoner.", res.Bok.Selskap.Navn, len(res.Bok.Aksjeeiere), len(res.Bok.Transaksjoner))
	for _, m := range res.Merknader {
		melding += "\n• " + m
	}
	http.Redirect(w, r, "/valider?melding="+url.QueryEscape(melding), http.StatusSeeOther)
}

func (s *Server) importLagre(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	visFeil := func(melding string) {
		d := &side{Tittel: "Import og eksport", Aktiv: "import", Feil: melding, Data: s.finnes()}
		if b, err := bok.LesFil(s.fil); err == nil {
			d.Bok = b
		}
		d.status = http.StatusUnprocessableEntity
		s.vis(w, "import", d)
	}
	fil, _, err := r.FormFile("fil")
	if err != nil {
		visFeil("Velg en JSON-fil å importere.")
		return
	}
	defer fil.Close()
	b, err := bok.Les(fil)
	if err != nil {
		visFeil("Importen er avvist: " + err.Error())
		return
	}
	if s.finnes() && r.FormValue("erstatt") != "ja" {
		visFeil("Det finnes allerede en aksjebok. Kryss av for å erstatte den.")
		return
	}
	if err := s.lagre(b); err != nil {
		visFeil(err.Error())
		return
	}
	melding := fmt.Sprintf("Importerte %s: %d aksjeeiere, %d transaksjoner.", b.Selskap.Navn, len(b.Aksjeeiere), len(b.Transaksjoner))
	http.Redirect(w, r, "/valider?melding="+url.QueryEscape(melding), http.StatusSeeOther)
}

func (s *Server) opprettSkjema(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finnes() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.vis(w, "opprett", &side{Tittel: "Ny aksjebok"})
}

func (s *Server) opprett(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finnes() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	navn := strings.TrimSpace(r.PostFormValue("navn"))
	orgnr := strings.ReplaceAll(strings.TrimSpace(r.PostFormValue("orgnr")), " ", "")
	if navn == "" {
		s.vis(w, "opprett", &side{status: http.StatusUnprocessableEntity, Tittel: "Ny aksjebok", Feil: "Foretaksnavn mangler.", V: r.PostForm})
		return
	}
	if orgnr != "" && !bok.GyldigOrgnr(orgnr) {
		s.vis(w, "opprett", &side{status: http.StatusUnprocessableEntity, Tittel: "Ny aksjebok", Feil: "Organisasjonsnummeret har ugyldig kontrollsiffer.", V: r.PostForm})
		return
	}
	if err := s.lagre(bok.Ny(navn, orgnr)); err != nil {
		feilside(w, http.StatusInternalServerError, err.Error())
		return
	}
	http.Redirect(w, r, "/aksjeeiere?melding="+url.QueryEscape("Aksjeboken er opprettet. Legg inn aksjeeierne, og før så stiftelsen."), http.StatusSeeOther)
}
