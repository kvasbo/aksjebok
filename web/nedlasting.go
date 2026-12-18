package web

import (
	"bytes"
	"fmt"
	"io"
	"net/http"

	"github.com/kvasbo/aksjebok/bok"
	"github.com/kvasbo/aksjebok/utskrift"
)

// oversiktFraURL leser ?per=DATO og ?offentlig=1.
func oversiktFraURL(r *http.Request, b *bok.Aksjebok) (*bok.Oversikt, error) {
	q := r.URL.Query()
	var per bok.Dato
	if p := q.Get("per"); p != "" {
		v, err := bok.ParseDato(p)
		if err != nil {
			return nil, err
		}
		per = v
	}
	return b.Oversikt(per, q.Get("offentlig") == "1")
}

// lastNed lager filen i minnet først, så en feil gir en feilside og ikke en
// halv fil.
func lastNed(w http.ResponseWriter, type_, navn string, lag func(io.Writer) error) {
	var buf bytes.Buffer
	if err := lag(&buf); err != nil {
		feilside(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", type_)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, navn))
	w.Write(buf.Bytes())
}

func (s *Server) eksportPDF(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	o, err := oversiktFraURL(r, b)
	if err != nil {
		feilside(w, http.StatusBadRequest, err.Error())
		return
	}
	lastNed(w, "application/pdf", filnavnMed(b, "", o.Per, "pdf"), func(w io.Writer) error {
		return utskrift.AksjeeierbokPDF(w, o, s.idagFunc())
	})
}

func (s *Server) eksportCSV(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	o, err := oversiktFraURL(r, b)
	if err != nil {
		feilside(w, http.StatusBadRequest, err.Error())
		return
	}
	lastNed(w, "text/csv; charset=utf-8", filnavnMed(b, "", o.Per, "csv"), func(w io.Writer) error {
		return utskrift.AksjeeierbokCSV(w, o)
	})
}

func (s *Server) eksportHistorikkCSV(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	lastNed(w, "text/csv; charset=utf-8", filnavnMed(b, "-historikk", s.idagFunc(), "csv"), func(w io.Writer) error {
		return utskrift.HistorikkCSV(w, b)
	})
}

func (s *Server) meldingPDF(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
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
	tekst, err := b.Melding(id, per, utstedt)
	if err != nil {
		feilside(w, http.StatusNotFound, err.Error())
		return
	}
	a, _ := b.Eier(id)
	lastNed(w, "application/pdf", filnavnMed(b, "-melding-"+id, utstedt, "pdf"), func(w io.Writer) error {
		return utskrift.MeldingPDF(w, "Melding til "+a.Navn+" om innføring i aksjeeierboken", tekst)
	})
}

// eksportFil velger format med ?format=pdf|csv|json.
func (s *Server) eksportFil(w http.ResponseWriter, r *http.Request, b *bok.Aksjebok) {
	switch r.URL.Query().Get("format") {
	case "csv":
		s.eksportCSV(w, r, b)
	case "json":
		s.eksportOversikt(w, r, b)
	default:
		s.eksportPDF(w, r, b)
	}
}
