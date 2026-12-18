// Package web er et nettleserbasert grensesnitt for aksjeeierboken. Sidene
// lages på serveren med html/template og trenger ikke JavaScript. Serveren
// leser og skriver den samme JSON-filen som kommandolinjeverktøyet, slik at
// begge kan brukes om hverandre.
package web

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/kvasbo/aksjebok/bok"
)

//go:embed maler/*.html
var malFS embed.FS

//go:embed statisk
var statiskFS embed.FS

// Server betjener webgrensesnittet for én aksjebokfil.
type Server struct {
	fil      string
	passord  string
	lokal    bool
	mu       sync.Mutex
	maler    map[string]*template.Template
	Logg     *log.Logger
	idagFunc func() bok.Dato
}

// Valg for serveren.
type Valg struct {
	// Fil er aksjebokfilen. Den opprettes fra nettleseren om den ikke finnes.
	Fil string
	// Adresse serveren lytter på; brukes til å avgjøre om den bare er lokal.
	Adresse string
	// Passord for HTTP basic auth (brukernavn vilkårlig). Påkrevd når
	// serveren lytter på annet enn localhost.
	Passord string
}

// Ny lager en server.
func Ny(v Valg) (*Server, error) {
	s := &Server{fil: v.Fil, passord: v.Passord, Logg: log.Default(), idagFunc: bok.IDag}
	s.lokal = erLokal(v.Adresse)
	if !s.lokal && s.passord == "" {
		return nil, errors.New("serveren lytter på et nettverksgrensesnitt; sett passord (AKSJEBOK_PASSORD) eller lytt på 127.0.0.1")
	}
	if err := s.lastMaler(); err != nil {
		return nil, err
	}
	return s, nil
}

func erLokal(adresse string) bool {
	vert, _, err := net.SplitHostPort(adresse)
	if err != nil {
		vert = adresse
	}
	if vert == "localhost" {
		return true
	}
	ip := net.ParseIP(vert)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) lastMaler() error {
	s.maler = map[string]*template.Template{}
	sider, err := fs.Glob(malFS, "maler/*.html")
	if err != nil {
		return err
	}
	for _, side := range sider {
		navn := strings.TrimSuffix(strings.TrimPrefix(side, "maler/"), ".html")
		if navn == "layout" {
			continue
		}
		t, err := template.New("layout.html").Funcs(malfunksjoner).ParseFS(malFS, "maler/layout.html", side)
		if err != nil {
			return fmt.Errorf("mal %s: %w", side, err)
		}
		s.maler[navn] = t
	}
	return nil
}

// Handler gir HTTP-handleren med alle ruter.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	statisk, _ := fs.Sub(statiskFS, "statisk")
	m.Handle("GET /statisk/", http.StripPrefix("/statisk/", http.FileServerFS(statisk)))

	m.HandleFunc("GET /{$}", s.medBok(s.oversikt))
	m.HandleFunc("GET /historikk", s.medBok(s.historikk))
	m.HandleFunc("POST /angre", s.medBok(s.angre))
	m.HandleFunc("GET /aksjeeiere", s.medBok(s.aksjeeiere))
	m.HandleFunc("GET /aksjeeiere/ny", s.medBok(s.aksjeeierSkjema))
	m.HandleFunc("POST /aksjeeiere/ny", s.medBok(s.aksjeeierLagre))
	m.HandleFunc("GET /aksjeeiere/{id}", s.medBok(s.aksjeeierSkjema))
	m.HandleFunc("POST /aksjeeiere/{id}", s.medBok(s.aksjeeierLagre))
	m.HandleFunc("POST /aksjeeiere/{id}/slett", s.medBok(s.aksjeeierSlett))
	m.HandleFunc("GET /melding/{id}", s.medBok(s.melding))
	m.HandleFunc("GET /valider", s.medBok(s.valider))
	m.HandleFunc("GET /ny", s.medBok(s.nyMeny))
	m.HandleFunc("GET /ny/{type}", s.medBok(s.nySkjema))
	m.HandleFunc("POST /ny/{type}", s.medBok(s.nyLagre))
	m.HandleFunc("GET /tx", s.medBok(s.txSkjema))
	m.HandleFunc("POST /tx", s.medBok(s.txLagre))
	m.HandleFunc("GET /eksport", s.medBok(s.eksport))
	m.HandleFunc("GET /eksport/oversikt", s.medBok(s.eksportOversikt))
	m.HandleFunc("GET /eksport/fil", s.medBok(s.eksportFil))
	m.HandleFunc("GET /eksport/pdf", s.medBok(s.eksportPDF))
	m.HandleFunc("GET /eksport/csv", s.medBok(s.eksportCSV))
	m.HandleFunc("GET /eksport/historikk.csv", s.medBok(s.eksportHistorikkCSV))
	m.HandleFunc("GET /melding/{id}/pdf", s.medBok(s.meldingPDF))
	m.HandleFunc("GET /import", s.importSkjema)
	m.HandleFunc("POST /import", s.importLagre)
	m.HandleFunc("POST /import/orgbrain", s.importOrgbrain)
	m.HandleFunc("GET /opprett", s.opprettSkjema)
	m.HandleFunc("POST /opprett", s.opprett)
	return s.sikkerhet(m)
}

// sikkerhet avviser forespørsler fra andre nettsteder (CSRF), DNS-rebinding
// mot en lokal server, og krever passord når det er satt.
func (s *Server) sikkerhet(neste http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.lokal {
			vert := r.Host
			if h, _, err := net.SplitHostPort(vert); err == nil {
				vert = h
			}
			vert = strings.Trim(vert, "[]")
			if vert != "localhost" && !(net.ParseIP(vert) != nil && net.ParseIP(vert).IsLoopback()) {
				http.Error(w, "ugyldig vertsnavn", http.StatusForbidden)
				return
			}
		}
		if s.passord != "" {
			_, p, ok := r.BasicAuth()
			if !ok || subtle.ConstantTimeCompare([]byte(p), []byte(s.passord)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="aksjebok", charset="UTF-8"`)
				http.Error(w, "passord kreves", http.StatusUnauthorized)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				http.Error(w, "forespørsel fra annet nettsted avvist", http.StatusForbidden)
				return
			}
			if o := r.Header.Get("Origin"); o != "" {
				u, err := url.Parse(o)
				if err != nil || u.Host != r.Host {
					http.Error(w, "forespørsel fra annet nettsted avvist", http.StatusForbidden)
					return
				}
			}
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; frame-ancestors 'none'")
		neste.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------------------
// Fil og sidedata
// ---------------------------------------------------------------------------

func (s *Server) finnes() bool {
	_, err := os.Stat(s.fil)
	return err == nil
}

// medBok laster boken (under lås) før handleren kjøres. Finnes ikke filen,
// sendes brukeren til oppsettet.
func (s *Server) medBok(h func(http.ResponseWriter, *http.Request, *bok.Aksjebok)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.finnes() {
			http.Redirect(w, r, "/opprett", http.StatusSeeOther)
			return
		}
		b, err := bok.LesFil(s.fil)
		if err != nil {
			s.vis(w, "feil", &side{status: http.StatusInternalServerError, Tittel: "Kan ikke lese aksjeboken", Feil: err.Error()})
			return
		}
		h(w, r, b)
	}
}

// side er data til malene.
type side struct {
	Tittel   string
	Aktiv    string
	Bok      *bok.Aksjebok
	Feil     string
	Beskjed  string
	Funn     []bok.Funn
	V        url.Values
	Data     any
	Idag     bok.Dato
	Lokal    bool
	Filsti   string
	Selskap  string
	HarBok   bool
	Vedtekts bok.Vedtekter

	status int // HTTP-status; 0 betyr 200
}

func (s *Server) vis(w http.ResponseWriter, mal string, d *side) {
	t, ok := s.maler[mal]
	if !ok {
		http.Error(w, "ukjent mal "+mal, http.StatusInternalServerError)
		return
	}
	d.Idag = s.idagFunc()
	d.Lokal = s.lokal
	d.Filsti = s.fil
	if d.Bok != nil {
		d.Selskap = d.Bok.Selskap.Navn
		d.HarBok = true
	}
	if d.V == nil {
		d.V = url.Values{}
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout.html", d); err != nil {
		s.Logg.Printf("mal %s: %v", mal, err)
		http.Error(w, "intern feil ved visning av siden", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if d.status != 0 {
		w.WriteHeader(d.status)
	}
	w.Write(buf.Bytes())
}

// beskjedFraURL viser resultat etter en vellykket innføring (?ok=nr).
func beskjedFraURL(r *http.Request, b *bok.Aksjebok, d *side) {
	nr, err := strconv.Atoi(r.URL.Query().Get("ok"))
	if err != nil || nr < 1 || nr > len(b.Transaksjoner) {
		if m := r.URL.Query().Get("melding"); m != "" {
			d.Beskjed = m
		}
		return
	}
	t := b.Transaksjoner[nr-1]
	d.Beskjed = fmt.Sprintf("Ført transaksjon %d (%s): %s", t.Nr, t.Dato.Norsk(), b.Beskriv(t))
	if st, err := b.Tilstand(bok.Dato{}); err == nil {
		for _, f := range st.Funn {
			if f.Transaksjon == nr {
				d.Funn = append(d.Funn, f)
			}
		}
	}
}

func (s *Server) lagre(b *bok.Aksjebok) error { return b.LagreFil(s.fil) }

// eierValg er et valg i nedtrekkslister.
type eierValg struct {
	ID     string
	Navn   string
	Antall int64
}

// registerValg gir alle registrerte aksjeeiere sortert på navn.
func registerValg(b *bok.Aksjebok, st *bok.Tilstand) []eierValg {
	var ut []eierValg
	for _, a := range b.Aksjeeiere {
		v := eierValg{ID: a.ID, Navn: a.Navn}
		if st != nil {
			v.Antall = st.Beholdning(a.ID, "")
		}
		ut = append(ut, v)
	}
	sort.Slice(ut, func(i, j int) bool { return strings.ToLower(ut[i].Navn) < strings.ToLower(ut[j].Navn) })
	return ut
}

// eiereMedAksjer gir aksjeeiere som har aksjer nå, inkludert selskapet.
func eiereMedAksjer(b *bok.Aksjebok, st *bok.Tilstand) []eierValg {
	var ut []eierValg
	for _, v := range registerValg(b, st) {
		if v.Antall > 0 {
			ut = append(ut, v)
		}
	}
	if n := st.EgneAksjer(); n > 0 {
		a, _ := b.Eier(bok.SelskapetID)
		ut = append(ut, eierValg{ID: bok.SelskapetID, Navn: a.Navn, Antall: n})
	}
	return ut
}

func feilside(w http.ResponseWriter, status int, melding string) {
	http.Error(w, melding, status)
}
