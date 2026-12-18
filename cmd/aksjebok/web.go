package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/kvasbo/aksjebok/web"
)

func (k *kontekst) web(args []string) error {
	fs := nyeFlagg("web", false)
	adresse := fs.String("adresse", "127.0.0.1:8080", "adresse og port serveren lytter på")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s, err := web.Ny(web.Valg{Fil: k.fil, Adresse: *adresse, Passord: os.Getenv("AKSJEBOK_PASSORD")})
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", *adresse)
	if err != nil {
		return err
	}
	fmt.Fprintf(k.ut, "Aksjebok kjører på http://%s/ med filen %s. Avslutt med Ctrl+C.\n", l.Addr(), k.fil)
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
