package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/kvasbo/aksjebok/bok"
)

// skjema leser og tolker skjemaverdier og samler feil.
type skjema struct {
	v     url.Values
	feilm []string
}

func (f *skjema) tekst(n string) string { return strings.TrimSpace(f.v.Get(n)) }

func (f *skjema) avkrysset(n string) bool {
	v := f.v.Get(n)
	return v == "1" || v == "on" || v == "ja"
}

func (f *skjema) feil_(format string, args ...any) {
	f.feilm = append(f.feilm, fmt.Sprintf(format, args...))
}

func (f *skjema) dato(n, navn string, paakrevd bool) bok.Dato {
	s := f.tekst(n)
	if s == "" {
		if paakrevd {
			f.feil_("%s mangler", navn)
		}
		return bok.Dato{}
	}
	d, err := bok.ParseDato(s)
	if err != nil {
		f.feil_("%s: %v", navn, err)
	}
	return d
}

func (f *skjema) belop(n, navn string, paakrevd bool) bok.Belop {
	s := f.tekst(n)
	if s == "" {
		if paakrevd {
			f.feil_("%s mangler", navn)
		}
		return 0
	}
	b, err := bok.ParseBelop(s)
	if err != nil {
		f.feil_("%s: %v", navn, err)
	}
	return b
}

func (f *skjema) aksjer(n, navn string, paakrevd bool) bok.Aksjenumre {
	s := f.tekst(n)
	if s == "" {
		if paakrevd {
			f.feil_("%s mangler", navn)
		}
		return nil
	}
	a, err := bok.ParseAksjenumre(s)
	if err != nil {
		f.feil_("%s: %v", navn, err)
	}
	return a
}

func (f *skjema) heltall(n, navn string, paakrevd bool) int64 {
	s := strings.ReplaceAll(f.tekst(n), " ", "")
	if s == "" {
		if paakrevd {
			f.feil_("%s mangler", navn)
		}
		return 0
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		f.feil_("%s: ugyldig tall %q", navn, s)
	}
	return v
}

func (f *skjema) feil() error {
	if len(f.feilm) == 0 {
		return nil
	}
	return errors.New(strings.Join(f.feilm, "; "))
}

// ---------------------------------------------------------------------------
// Transaksjonstyper
// ---------------------------------------------------------------------------

type typeInfo struct {
	Type    string
	Navn    string
	Hjelp   string
	Hjemmel string
}

var typer = []typeInfo{
	{"overdragelse", "Overdragelse", "Salg, gave, arv eller annet eierskifte", "§§ 4-7, 4-12 til 4-23"},
	{"emisjon", "Emisjon", "Kapitalforhøyelse ved nytegning", "kap. 10 I og II"},
	{"fondsemisjon", "Fondsemisjon", "Overføring fra fri egenkapital til aksjekapital", "§§ 10-20 til 10-23"},
	{"splitt", "Splitt", "Hver aksje deles i flere", "§ 2-2, § 5-18"},
	{"spleis", "Spleis", "Flere aksjer slås sammen til én", "§ 2-2, § 5-18"},
	{"nedsetting", "Kapitalnedsetting", "Nedsetting av pålydende eller innløsning/sletting av aksjer", "kap. 12"},
	{"pant", "Pant", "Innføring av pant i aksjer", "§ 4-8"},
	{"pant_slettet", "Slett pant", "Sletting av innført pant", "§ 4-8"},
	{"fullmakt", "Fullmakt", "Registrert styrefullmakt til kapitalforhøyelse eller erverv av egne aksjer", "§ 10-14, § 9-4"},
	{"klassebytte", "Klassebytte", "Bytte aksjer til en annen aksjeklasse", "§ 4-1 annet ledd"},
	{"vedtektsendring", "Vedtektsendring", "Samtykke, forkjøpsrett, pant og aksjeklasser", "§ 5-18"},
	{"renummerering", "Renummerering", "Gi aksjene fortløpende numre fra 1", "§ 4-5 tredje ledd"},
	{"anmerkning", "Anmerkning", "Når selskapet på annen måte får vite om en overdragelse, eller annen merknad", "§ 4-7 annet ledd"},
}

var stiftelseInfo = typeInfo{"stiftelse", "Stiftelse", "Første innføring: pålydende, vedtekter og tegnere", "§ 4-5, kap. 2"}

func finnType(t string) (typeInfo, bool) {
	if t == "stiftelse" {
		return stiftelseInfo, true
	}
	for _, i := range typer {
		if i.Type == t {
			return i, true
		}
	}
	return typeInfo{}, false
}

func (s *Server) nyMeny(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	if len(b.Transaksjoner) == 0 {
		http.Redirect(w, r, "/ny/stiftelse", http.StatusSeeOther)
		return
	}
	s.vis(w, "nymeny", &side{Tittel: "Ny transaksjon", Aktiv: "ny", Bok: b, Data: typer})
}

// rad er en tegningslinje i stiftelse og emisjon.
type rad struct {
	I             int
	Eier, Antall  string
	Klasse, Merkn string
}

type skjemaData struct {
	Info       typeInfo
	Tilstand   *bok.Tilstand
	Oversikt   *bok.Oversikt
	Register   []eierValg
	Holdere    []eierValg
	TilValg    []eierValg
	Rader      []rad
	Vedtekter  bok.Vedtekter
	Fullmakter []*bok.FullmaktStatus
	Pant       []bok.PantLinje
	Forslag    string
}

func (s *Server) skjemaData(b *bok.Aksjebok, typ typeInfo, v url.Values) (*skjemaData, error) {
	d := &skjemaData{Info: typ}
	st, err := b.Tilstand(bok.Dato{})
	if err != nil {
		return nil, err
	}
	d.Tilstand = st
	d.Vedtekter = st.Vedtekter
	d.Register = registerValg(b, st)
	if st.Stiftet {
		d.Holdere = eiereMedAksjer(b, st)
		o, err := b.Oversikt(bok.Dato{}, false)
		if err != nil {
			return nil, err
		}
		d.Oversikt = o
		d.Pant = o.Pant
	}
	a, _ := b.Eier(bok.SelskapetID)
	d.TilValg = append(append([]eierValg{}, d.Register...), eierValg{ID: bok.SelskapetID, Navn: a.Navn})
	for _, f := range st.Fullmakter {
		d.Fullmakter = append(d.Fullmakter, f)
	}
	sort.Slice(d.Fullmakter, func(i, j int) bool { return d.Fullmakter[i].ID < d.Fullmakter[j].ID })
	n, _ := strconv.Atoi(v.Get("rader"))
	for i := 0; i < n; i++ {
		k := strconv.Itoa(i)
		d.Rader = append(d.Rader, rad{I: i, Eier: v.Get("eier_" + k), Antall: v.Get("antall_" + k), Klasse: v.Get("klasse_" + k)})
	}
	return d, nil
}

func klasserTilTekst(k []bok.Aksjeklasse) string {
	var l []string
	for _, x := range k {
		s := x.Kode + "; " + x.Beskrivelse
		if x.UtenStemmerett {
			s += "; uten stemmerett"
		}
		l = append(l, s)
	}
	return strings.Join(l, "\n")
}

func vedtekterTilSkjema(v url.Values, ved bok.Vedtekter) {
	set := func(n string, b bool) {
		if b {
			v.Set(n, "1")
		} else {
			v.Del(n)
		}
	}
	set("v_samtykke", ved.KreverSamtykke())
	set("v_forkjopsrett", ved.HarForkjopsrett())
	set("v_pant", ved.TillaterPant())
	set("v_klassebytte", ved.Klassebytte)
	set("v_fortrinn_klasse", ved.FortrinnsrettInnenKlasse)
	v.Set("v_vps", ved.Verdipapirsentral)
	v.Set("v_klasser", klasserTilTekst(ved.Aksjeklasser))
}

func (f *skjema) vedtekter() bok.Vedtekter {
	v := bok.Vedtekter{
		SamtykkeKreves:           bok.Bool(f.avkrysset("v_samtykke")),
		Forkjopsrett:             bok.Bool(f.avkrysset("v_forkjopsrett")),
		PantTillatt:              bok.Bool(f.avkrysset("v_pant")),
		Klassebytte:              f.avkrysset("v_klassebytte"),
		FortrinnsrettInnenKlasse: f.avkrysset("v_fortrinn_klasse"),
		Verdipapirsentral:        f.tekst("v_vps"),
	}
	for _, l := range strings.Split(f.tekst("v_klasser"), "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		deler := strings.Split(l, ";")
		k := bok.Aksjeklasse{Kode: strings.TrimSpace(deler[0])}
		if len(deler) > 1 {
			k.Beskrivelse = strings.TrimSpace(deler[1])
		}
		if len(deler) > 2 && strings.Contains(strings.ToLower(deler[2]), "uten") {
			k.UtenStemmerett = true
		}
		v.Aksjeklasser = append(v.Aksjeklasser, k)
	}
	return v
}

// standardverdier fyller et nytt skjema.
func (s *Server) standardverdier(b *bok.Aksjebok, typ string, st *bok.Tilstand) url.Values {
	v := url.Values{"dato": {s.idagFunc().String()}}
	leggRader := func(ider []string, tomme int) {
		for i, id := range ider {
			v.Set(fmt.Sprintf("eier_%d", i), id)
		}
		v.Set("rader", strconv.Itoa(len(ider)+tomme))
	}
	switch typ {
	case "stiftelse":
		vedtekterTilSkjema(v, bok.Vedtekter{})
		var ider []string
		for _, a := range registerValg(b, nil) {
			ider = append(ider, a.ID)
		}
		leggRader(ider, 2)
	case "emisjon":
		var ider []string
		for _, h := range eiereMedAksjer(b, st) {
			if h.ID != bok.SelskapetID {
				ider = append(ider, h.ID)
			}
		}
		leggRader(ider, 3)
		v.Set("kurs", st.Palydende.String())
		v.Set("innskudd", bok.InnskuddPenger)
	case "vedtektsendring":
		vedtekterTilSkjema(v, st.Vedtekter)
	case "overdragelse":
		v.Set("grunnlag", bok.GrunnlagSalg)
	case "fondsemisjon":
		v.Set("metode", "nye")
	case "nedsetting":
		v.Set("metode", "aksjer")
	case "fullmakt":
		v.Set("ftype", bok.FullmaktKapitalforhoyelse)
	}
	return v
}

func (s *Server) nySkjema(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	info, ok := finnType(r.PathValue("type"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if (info.Type == "stiftelse") != (len(b.Transaksjoner) == 0) {
		http.Redirect(w, r, "/ny", http.StatusSeeOther)
		return
	}
	st, err := b.Tilstand(bok.Dato{})
	if err != nil {
		s.vis(w, "feil", &side{Tittel: "Feil", Bok: b, Feil: err.Error()})
		return
	}
	v := s.standardverdier(b, info.Type, st)
	s.visSkjema(w, b, info, v, "", http.StatusOK)
}

func (s *Server) visSkjema(w http.ResponseWriter, b *bok.Aksjebok, info typeInfo, v url.Values, feil string, status int) {
	data, err := s.skjemaData(b, info, v)
	if err != nil {
		feil = err.Error()
		data = &skjemaData{Info: info}
	}
	if fs := v.Get("_forslag"); fs != "" {
		data.Forslag = fs
	}
	s.vis(w, "ny", &side{status: status, Tittel: info.Navn, Aktiv: "ny", Bok: b, V: v, Feil: feil, Data: data})
}

func (s *Server) nyLagre(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	info, ok := finnType(r.PathValue("type"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		feilside(w, http.StatusBadRequest, err.Error())
		return
	}
	v := r.PostForm
	if v.Get("handling") == "flere_rader" {
		n, _ := strconv.Atoi(v.Get("rader"))
		v.Set("rader", strconv.Itoa(n+3))
		s.visSkjema(w, b, info, v, "", http.StatusOK)
		return
	}
	if info.Type == "emisjon" && v.Get("handling") == "forslag" {
		feil := s.forholdsmessig(b, v)
		s.visSkjema(w, b, info, v, feil, http.StatusOK)
		return
	}
	t, err := s.bygg(b, info.Type, &skjema{v: v})
	if err == nil {
		var ny *bok.Transaksjon
		ny, _, err = b.LeggTil(t)
		if err == nil {
			if err = s.lagre(b); err == nil {
				http.Redirect(w, r, fmt.Sprintf("/?ok=%d", ny.Nr), http.StatusSeeOther)
				return
			}
		}
	}
	s.visSkjema(w, b, info, v, err.Error(), http.StatusUnprocessableEntity)
}

// forholdsmessig fyller tegningsradene med en fordeling etter § 10-4 første
// ledd (største brøkdel får restaksjene).
func (s *Server) forholdsmessig(b *bok.Aksjebok, v url.Values) string {
	f := &skjema{v: v}
	totalt := f.heltall("totalt", "antall nye aksjer", true)
	if err := f.feil(); err != nil || totalt <= 0 {
		return "Oppgi antall nye aksjer for å få et forslag."
	}
	st, err := b.Tilstand(bok.Dato{})
	if err != nil {
		return err.Error()
	}
	type del struct {
		id    string
		antal int64
		rest  int64
	}
	var deler []del
	var grunnlag int64
	for _, h := range eiereMedAksjer(b, st) {
		if h.ID == bok.SelskapetID {
			continue
		}
		deler = append(deler, del{id: h.ID, antal: h.Antall})
		grunnlag += h.Antall
	}
	if grunnlag == 0 {
		return "Ingen aksjeeiere å fordele på."
	}
	var fordelt int64
	for i := range deler {
		p := deler[i].antal
		deler[i].antal = totalt * p / grunnlag
		deler[i].rest = totalt * p % grunnlag
		fordelt += deler[i].antal
	}
	sort.SliceStable(deler, func(i, j int) bool { return deler[i].rest > deler[j].rest })
	for i := 0; fordelt < totalt; i++ {
		deler[i%len(deler)].antal++
		fordelt++
	}
	for k := range v {
		if strings.HasPrefix(k, "eier_") || strings.HasPrefix(k, "antall_") || strings.HasPrefix(k, "klasse_") {
			v.Del(k)
		}
	}
	sort.SliceStable(deler, func(i, j int) bool { return deler[i].antal > deler[j].antal })
	for i, d := range deler {
		v.Set(fmt.Sprintf("eier_%d", i), d.id)
		v.Set(fmt.Sprintf("antall_%d", i), strconv.FormatInt(d.antal, 10))
	}
	v.Set("rader", strconv.Itoa(len(deler)+2))
	v.Set("_forslag", fmt.Sprintf("Forholdsmessig fordeling av %s nye aksjer etter dagens beholdning (egne aksjer gir ikke fortrinnsrett). Restaksjer er gitt til dem med størst brøkdel.", tall(totalt)))
	return ""
}

func (f *skjema) tegninger(medKlasse bool) []bok.Tegning {
	n, _ := strconv.Atoi(f.v.Get("rader"))
	var ut []bok.Tegning
	for i := 0; i < n; i++ {
		k := strconv.Itoa(i)
		eier := f.tekst("eier_" + k)
		antall := f.tekst("antall_" + k)
		if eier == "" && antall == "" {
			continue
		}
		if eier == "" {
			f.feil_("rad %d: velg aksjeeier", i+1)
			continue
		}
		a := f.heltall("antall_"+k, fmt.Sprintf("antall på rad %d", i+1), true)
		if a == 0 {
			continue
		}
		t := bok.Tegning{Aksjeeier: eier, Antall: a}
		if medKlasse {
			t.Klasse = f.tekst("klasse_" + k)
		}
		ut = append(ut, t)
	}
	if len(ut) == 0 {
		f.feil_("minst én tegning med antall aksjer er påkrevd")
	}
	return ut
}

// bygg lager transaksjonen fra skjemaet.
func (s *Server) bygg(b *bok.Aksjebok, typ string, f *skjema) (bok.Transaksjon, error) {
	t := bok.Transaksjon{Type: bok.Type(typ), Merknad: f.tekst("merknad")}
	t.Dato = f.dato("dato", "innføringsdato", true)
	switch typ {
	case "stiftelse":
		v := f.vedtekter()
		tg := f.tegninger(len(v.Aksjeklasser) > 0)
		kurs := f.belop("kurs", "tegningskurs", false)
		for i := range tg {
			tg[i].Kurs = kurs
		}
		t.Stiftelse = &bok.Stiftelse{Palydende: f.belop("palydende", "pålydende", true), Vedtekter: v, Tegninger: tg}
	case "overdragelse":
		o := &bok.Overdragelse{
			Fra: f.tekst("fra"), Til: f.tekst("til"), Grunnlag: f.tekst("grunnlag"),
			Avtaledato: f.dato("avtaledato", "avtaledato", false), Meldt: f.dato("meldt", "meldt", false),
			VederlagPerAksje: f.belop("vederlag", "vederlag", false), Fullmakt: f.tekst("fullmakt"),
			Aksjer: f.aksjer("aksjer", "aksjenumre", false),
		}
		antall := f.heltall("antall", "antall", false)
		if o.Fra == "" || o.Til == "" {
			f.feil_("velg avhender og erverver")
		}
		if len(o.Aksjer) > 0 && antall > 0 {
			f.feil_("oppgi enten aksjenumre eller antall, ikke begge")
		} else if len(o.Aksjer) == 0 && antall == 0 {
			f.feil_("oppgi aksjenumre eller antall")
		} else if antall > 0 && o.Fra != "" {
			st, err := b.Tilstand(bok.Dato{})
			if err == nil {
				o.Aksjer, err = st.LavesteAksjer(o.Fra, antall, f.tekst("klasse"))
			}
			if err != nil {
				f.feil_("%v", err)
			}
		}
		if st := f.tekst("samtykke"); st != "" {
			o.Samtykke = &bok.Samtykke{Status: st, Dato: f.dato("samtykke_dato", "samtykkedato", false)}
		}
		if st := f.tekst("forkjopsrett"); st != "" {
			o.Forkjopsrett = &bok.Forkjopsrett{Status: st, Merknad: f.tekst("forkjop_merknad")}
		}
		t.Overdragelse = o
	case "emisjon":
		st, _ := b.Tilstand(bok.Dato{})
		medKlasse := st != nil && len(st.Vedtekter.Aksjeklasser) > 0
		t.Emisjon = &bok.Emisjon{
			Beslutningsdato: f.dato("beslutning", "beslutningsdato", true), Fullmakt: f.tekst("fullmakt"),
			Tegningsfrist:           f.dato("tegningsfrist", "tegningsfrist", false),
			MeldtForetaksregisteret: f.dato("meldt", "meldt Foretaksregisteret", false),
			Kurs:                    f.belop("kurs", "tegningskurs", true), Innskudd: f.tekst("innskudd"),
			FortrinnsrettFraveket: f.avkrysset("fraveket"), Klasse: f.tekst("klasse"),
			Tegninger: f.tegninger(medKlasse),
		}
	case "fondsemisjon":
		fe := &bok.Fondsemisjon{Beslutningsdato: f.dato("beslutning", "beslutningsdato", true)}
		if f.tekst("metode") == "palydende" {
			fe.NyPalydende = f.belop("ny_palydende", "ny pålydende", true)
		} else {
			fe.NyeAksjer = &bok.Forhold{Nye: f.heltall("nye", "nye aksjer", true), Per: f.heltall("per", "per eksisterende", true)}
		}
		t.Fondsemisjon = fe
	case "splitt", "spleis":
		t.Splitt = &bok.Splitt{Beslutningsdato: f.dato("beslutning", "beslutningsdato", true), Faktor: f.heltall("faktor", "faktor", true)}
	case "nedsetting":
		n := &bok.Nedsetting{
			Beslutningsdato: f.dato("beslutning", "beslutningsdato", true), Formal: f.tekst("formal"),
			UtdelingPerAksje: f.belop("utdeling", "utdeling per aksje", false), UtenKreditorvarsel: f.avkrysset("uten_kreditorvarsel"),
		}
		if f.tekst("metode") == "palydende" {
			n.NyPalydende = f.belop("ny_palydende", "ny pålydende", true)
		} else {
			n.Aksjer = f.aksjer("aksjer", "aksjenumre", true)
		}
		t.Nedsetting = n
	case "pant":
		t.Pant = &bok.Pantsettelse{
			ID: f.tekst("id"), Eier: f.tekst("eier"), Aksjer: f.aksjer("aksjer", "aksjenumre", true),
			Meldt:     f.dato("meldt", "meldt", false),
			Panthaver: bok.Panthaver{Navn: f.tekst("panthaver"), Orgnr: strings.ReplaceAll(f.tekst("panthaver_orgnr"), " ", ""), Adresse: f.tekst("panthaver_adresse")},
		}
	case "pant_slettet":
		t.PantSlettet = &bok.PantSletting{ID: f.tekst("id")}
	case "fullmakt":
		t.Fullmakt = &bok.Fullmakt{
			ID: f.tekst("id"), Type: f.tekst("ftype"), Beslutningsdato: f.dato("beslutning", "beslutningsdato", true),
			Utloper: f.dato("utloper", "utløpsdato", true), MaksPalydende: f.belop("maks", "høyeste samlede pålydende", true),
			MinPris: f.belop("min_pris", "minstepris", false), MaksPris: f.belop("maks_pris", "høyeste pris", false),
			FortrinnsrettKanFravikes: f.avkrysset("kan_fravike"), Tingsinnskudd: f.avkrysset("tingsinnskudd"),
		}
	case "klassebytte":
		t.Klassebytte = &bok.Klassebytte{Aksjer: f.aksjer("aksjer", "aksjenumre", true), TilKlasse: f.tekst("til_klasse")}
	case "vedtektsendring":
		t.Vedtektsendring = &bok.Vedtektsendring{
			Beslutningsdato: f.dato("beslutning", "beslutningsdato", true), Vedtekter: f.vedtekter(),
			KlasseForEksisterende: f.tekst("klasse_for_eksisterende"),
		}
	case "renummerering":
		t.Renummerering = &bok.Renummerering{}
	case "anmerkning":
		t.Anmerkning = &bok.Anmerkning{Tekst: f.tekst("tekst"), Aksjer: f.aksjer("aksjer", "aksjenumre", false), Erverver: f.tekst("erverver")}
	default:
		return t, fmt.Errorf("ukjent type %q", typ)
	}
	return t, f.feil()
}
