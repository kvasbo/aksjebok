package hendelser

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// lesXLSX leser første regneark i en xlsx-fil som tekstceller. Det er en
// minimal leser for eksportfiler: tall gis slik de er lagret, uten
// tallformat, og formler gis med sist beregnede verdi.
func lesXLSX(r io.ReaderAt, storrelse int64) ([][]string, error) {
	z, err := zip.NewReader(r, storrelse)
	if err != nil {
		return nil, fmt.Errorf("ikke en xlsx-fil: %w", err)
	}
	filer := map[string]*zip.File{}
	for _, f := range z.File {
		filer[f.Name] = f
	}
	les := func(navn string, v any) error {
		f, ok := filer[navn]
		if !ok {
			return fmt.Errorf("%s mangler i xlsx-filen", navn)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		// Vern mot urimelig store (eller ondsinnede) filer.
		return xml.NewDecoder(io.LimitReader(rc, 64<<20)).Decode(v)
	}

	ark, err := forsteArk(les)
	if err != nil {
		return nil, err
	}

	var delte []string
	if _, ok := filer["xl/sharedStrings.xml"]; ok {
		var sst struct {
			SI []struct {
				Inner []byte `xml:",innerxml"`
			} `xml:"si"`
		}
		if err := les("xl/sharedStrings.xml", &sst); err != nil {
			return nil, fmt.Errorf("sharedStrings: %w", err)
		}
		for _, si := range sst.SI {
			delte = append(delte, tekstnoder(si.Inner))
		}
	}

	var arket struct {
		Rader []struct {
			R      int `xml:"r,attr"`
			Celler []struct {
				Ref    string `xml:"r,attr"`
				Type   string `xml:"t,attr"`
				Verdi  string `xml:"v"`
				Inline struct {
					Inner []byte `xml:",innerxml"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := les(ark, &arket); err != nil {
		return nil, fmt.Errorf("regnearket: %w", err)
	}
	var ut [][]string
	for i, rad := range arket.Rader {
		nr := rad.R
		if nr == 0 {
			nr = i + 1
		}
		for len(ut) < nr {
			ut = append(ut, nil)
		}
		var celler []string
		for j, c := range rad.Celler {
			kol := j
			if c.Ref != "" {
				k, err := kolonne(c.Ref)
				if err != nil {
					return nil, err
				}
				kol = k
			}
			if kol > 1000 {
				return nil, fmt.Errorf("celle %s er utenfor det som støttes", c.Ref)
			}
			for len(celler) <= kol {
				celler = append(celler, "")
			}
			v := c.Verdi
			switch c.Type {
			case "s":
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil || n < 0 || n >= len(delte) {
					return nil, fmt.Errorf("celle %s viser til ukjent tekst", c.Ref)
				}
				v = delte[n]
			case "inlineStr":
				v = tekstnoder(c.Inline.Inner)
			case "b":
				if v == "1" {
					v = "TRUE"
				} else {
					v = "FALSE"
				}
			}
			celler[kol] = v
		}
		ut[nr-1] = celler
	}
	return ut, nil
}

// forsteArk finner stien til første regneark via workbook.xml og relasjonene.
func forsteArk(les func(string, any) error) (string, error) {
	var wb struct {
		Ark []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := les("xl/workbook.xml", &wb); err != nil || len(wb.Ark) == 0 {
		return "xl/worksheets/sheet1.xml", nil
	}
	var rels struct {
		R []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := les("xl/_rels/workbook.xml.rels", &rels); err != nil {
		return "xl/worksheets/sheet1.xml", nil
	}
	for _, r := range rels.R {
		if r.ID == wb.Ark[0].ID {
			t := r.Target
			if strings.HasPrefix(t, "/") {
				return strings.TrimPrefix(t, "/"), nil
			}
			return path.Clean(path.Join("xl", t)), nil
		}
	}
	return "", errors.New("fant ikke første regneark")
}

// tekstnoder samler teksten i alle <t>-elementer (rik tekst har flere).
func tekstnoder(inner []byte) string {
	d := xml.NewDecoder(strings.NewReader("<x>" + string(inner) + "</x>"))
	var b strings.Builder
	iT := false
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			iT = t.Name.Local == "t"
		case xml.EndElement:
			iT = false
		case xml.CharData:
			if iT {
				b.Write(t)
			}
		}
	}
	return b.String()
}

// kolonne gjør "AB12" om til kolonneindeks 27.
func kolonne(ref string) (int, error) {
	n := 0
	i := 0
	for ; i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z'; i++ {
		n = n*26 + int(ref[i]-'A'+1)
	}
	if i == 0 {
		return 0, fmt.Errorf("ugyldig cellereferanse %q", ref)
	}
	return n - 1, nil
}
