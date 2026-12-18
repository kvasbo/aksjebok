# aksjebok

Aksjeeierbok for norske aksjeselskaper (AS). Et lite program i Go, uten eksterne avhengigheter,
som fører aksjeeierlisten og alle transaksjoner og kontrollerer hver innføring mot aksjeloven.
Det brukes fra kommandolinjen eller i nettleseren, og hele boken lagres i én JSON-fil.

*In English: a share register (aksjeeierbok) for Norwegian private limited companies, as
required by the Norwegian Companies Act (aksjeloven). Command line and local web interface,
JSON storage, PDF/CSV output. The program and its documentation are in Norwegian.*

> **Ikke juridisk rådgivning.** Programmet er et hjelpemiddel. Reglene er tolket fra aksjeloven
> (lov 13. juni 1997 nr. 44) slik den sto i Lovdata 17. desember 2026. Det er ditt ansvar at
> aksjeeierboken er riktig og at vedtak, frister og meldinger er i orden. Se
> [Det programmet ikke kontrollerer](#det-programmet-ikke-kontrollerer).

## Hva det gjør

* Fører aksjeeierregisteret: personer, selskaper og sameier med de opplysningene § 4-5 krever.
* Fører stiftelse, overdragelser, emisjoner, fondsemisjoner, splitt og spleis,
  kapitalnedsetting, pant, styrefullmakter, egne aksjer, klassebytte og vedtektsendringer.
* Kontrollerer hver transaksjon mot aksjeloven og avviser den, med henvisning til paragrafen,
  om en regel brytes.
* Viser aksjeeierboken per en hvilken som helst dato, med historikk tilbake til stiftelsen.
* Lager meldingen til aksjeeieren etter § 4-10.
* Eksporterer til JSON, PDF og CSV, og importerer fra JSON og fra Orgbrain (.xlsx).
* Har et webgrensesnitt som kjører lokalt, uten JavaScript og uten skytjenester.

## Installere

Krever Go 1.24 eller nyere.

```sh
go install github.com/kvasbo/aksjebok/cmd/aksjebok@latest
```

Eller fra en klone av repoet:

```sh
./bygg.sh             # gofmt, vet, tester og bygg til ./aksjebok
./bygg.sh installer   # det samme, og installer i $(go env GOPATH)/bin
./web.sh              # bygg og start webgrensesnittet, og åpne nettleseren
```

Porten er 8080, eller `PORT=9000 ./web.sh`. Hvilken fil som brukes, står under
[Hvilken fil brukes](#hvilken-fil-brukes).

## Kom i gang

```sh
aksjebok init --navn "Eksempel AS" --orgnr 999999999

aksjebok aksjeeier legg-til --id ola --navn "Ola Nordmann" --fodselsdato 1980-05-17 \
  --adresse "Storgata 1, 0155 Oslo" --digital-adresse ola@example.no
aksjebok aksjeeier legg-til --id kari --navn "Kari Nordmann" --fodselsdato 1982-03-01 \
  --adresse "Storgata 1, 0155 Oslo" --digital-adresse kari@example.no
aksjebok aksjeeier legg-til --id holding --type selskap --navn "Åsen Holding AS" \
  --orgnr 988777668 --adresse "Kaia 2, 5003 Bergen" --digital-adresse post@holding.example

aksjebok stiftelse --dato 2025-01-10 --palydende 1 --tegning ola:20000 --tegning kari:10000

aksjebok overdragelse --dato 2025-11-20 --fra ola --til holding --antall 5000 --vederlag 3,50 \
  --avtaledato 2025-09-01 --meldt 2025-09-02 --samtykke gitt:2025-09-10 --forkjopsrett frafalt

aksjebok vis                 # aksjeeierboken nå
aksjebok vis --per 2025-12-31 --offentlig
aksjebok historikk
aksjebok melding ola         # melding til aksjeeieren etter § 4-10
aksjebok valider
```

`aksjebok hjelp` lister alle kommandoer, og `aksjebok <kommando> -h` viser flaggene.

### Hvilken fil brukes

Programmet og `web.sh` har ulik standard:

| | Standard uten noe oppgitt | Overstyres med |
|---|---|---|
| `aksjebok` | `aksjebok.json` i mappen du står i | `-f fil.json` (før kommandoen) eller `AKSJEBOK_FIL` |
| `./web.sh` | `data/aksjebok.json` i repoet, uansett hvor du står | argument (`./web.sh fil.json`) eller `AKSJEBOK_FIL` |

Relative stier regnes alltid fra mappen du står i. Mappen `data/` er utelatt fra git, så en
ekte aksjeeierbok med personopplysninger ikke havner i repoet ved et uhell.

`eksempel/aksjebok.json` er en komplett bok med stiftelse, fondsemisjon, splitt, pant,
overdragelse, emisjon og erverv av egne aksjer. Alle navn og numre i eksemplene er oppdiktet.

## Webgrensesnitt

```sh
aksjebok web                         # http://127.0.0.1:8080
aksjebok -f selskap.json web --adresse 127.0.0.1:9000
```

Åpne adressen i nettleseren. Finnes ikke filen, får du opprette boken der. Alt kommandolinjen
kan, kan gjøres i nettleseren: aksjeeiere, alle transaksjonstypene som skjema (med forslag til
forholdsmessig fordeling ved emisjon), JSON-transaksjoner, historikk med angre, melding etter
§ 4-10, kontroll, import og eksport. Hver innføring går gjennom de samme kontrollene som på
kommandolinjen; avvises den, står feilen og hjemmelen over skjemaet, og ingenting er lagret.

Siden er ren HTML og CSS uten JavaScript, og alle filene er bygget inn i programmet.
Oversikten og meldingene kan skrives ut direkte fra nettleseren.

Sikkerhet:

- Standard er å lytte bare på 127.0.0.1. Da godtas bare forespørsler til `localhost` eller
  en loopback-adresse (vern mot DNS-rebinding).
- Skal den lytte på et nettverksgrensesnitt, må miljøvariabelen `AKSJEBOK_PASSORD` være satt.
  Da kreves passordet (HTTP basic auth, vilkårlig brukernavn). Basic auth sender passordet
  i klartekst, så legg den bak HTTPS, for eksempel en omvendt proxy, om den skal nås
  utenfra maskinen.
- Endringer fra andre nettsteder (CSRF) avvises via `Sec-Fetch-Site`- og `Origin`-hodene.
- Én forespørsel om gangen skriver til filen, og lagring skjer atomisk.

## Føre transaksjoner

Transaksjoner føres enten med kommandoene under eller fra JSON med `aksjebok tx fil.json`.
Begge veier kontrollerer transaksjonen mot reglene; brytes en regel, blir ingenting lagret, og
feilmeldingen viser paragrafen.

Med lovens standardløsning (vedtektene sier ikke noe annet) må hver overdragelse dokumentere:

* samtykke fra styret: `--samtykke gitt:DATO`, eller `--samtykke ansett_gitt` når styret ikke har
  nektet innen to måneder etter meldingen (§ 4-16 fjerde ledd)
* forkjøpsretten: `--forkjopsrett frafalt` (alle har gitt avkall), `utlopt` (to måneder er gått uten
  at noen brukte den), `unntatt` (erververen er personlig nærstående eller slektning i rett linje)
  eller `utovd` (erververen er en aksjeeier som bruker forkjøpsretten)

Fritar vedtektene fra samtykke eller forkjøpsrett, angi det ved stiftelsen
(`--samtykke=false --forkjopsrett=false`) eller senere med `aksjebok vedtekter`.

Erververen må stå i aksjeeierregisteret før overdragelsen føres (`aksjeeier legg-til`).
`aksjebok angre --ja` fjerner siste transaksjon om noe er ført feil.

## PDF og CSV

Aksjeeierboken kan lastes ned som PDF (A4 liggende, med pant, fullmakter og anmerkninger) og som
CSV, per en hvilken som helst dato og eventuelt uten e-postadresser (§ 4-6). Historikken kan tas
ut som CSV, og meldingen til en aksjeeier (§ 4-10) som PDF. CSV-filene har semikolon som
skilletegn, desimalkomma og UTF-8 med BOM, så de åpnes riktig i norsk Excel og Numbers.

```sh
aksjebok eksport --format pdf                        # aksjebok-<orgnr>-<dato>.pdf
aksjebok eksport --format pdf --per 2025-12-31 --offentlig -o aksjeeierbok-2025.pdf
aksjebok eksport --format csv > aksjeeierbok.csv
aksjebok historikk --csv > historikk.csv
aksjebok melding ola --pdf melding-ola.pdf
```

I webgrensesnittet ligger knappene nederst på oversikten (de følger valgt dato og «offentlig»),
under «Import og eksport», på historikksiden og på meldingssiden.

## Import fra Orgbrain

Har du aksjeeierboken i [Orgbrain](https://orgbrain.no), kan du flytte den hit. Eksporter
hendelsene som `.xlsx`, gjerne sammen med eierlisten, øyeblikksbildet og cap table fra samme
eksport, og les dem inn med `import-orgbrain`. Webgrensesnittet har det samme under
«Import og eksport». Aksjebok har ingen tilknytning til Orgbrain; importen bygger på
filformatet slik det så ut i desember 2026.

```sh
aksjebok -f selskap.json import-orgbrain hendelser.xlsx eiere.xlsx øyeblikksbilde.xlsx cap-table.xlsx \
  --navn "Selskap AS" --orgnr 999999999 --samtykke gitt --forkjopsrett frafalt
```

* Filtypen gjenkjennes på kolonnene. Hendelsesloggen er påkrevd og bygger historikken.
  Eierlisten og øyeblikksbildet fyller inn det hendelsesloggen mangler om aksjeeierne.
  Øyeblikksbildet og cap table er fasit: avviker beholdningen eller aksjenumrene, avvises importen.
* Første hendelse må være stiftelsen. Foreløpig støttes Stiftelse og Kjøp/salg; andre
  hendelsestyper avvises med radnummer.
* Hver hendelse føres som en transaksjon og kontrolleres som vanlig. Bryter én en regel,
  lagres ingenting.
* Tidsstemplene regnes om til norsk dato. Mangler aksjenumre, overdras selgerens laveste numre.
* Investorid på ni sifre med gyldig kontrollsiffer blir organisasjonsnummer. Et fødselsnummer
  blir til fødselsdato; selve fødselsnummeret lagres ikke. Seks sifre tolkes som fødselsdato
  (DDMMÅÅ). Kontaktperson, telefon, konto-/VPS-nummer og LEI tas ikke med.
* Filene sier ikke noe om vedtektene, pålydende, samtykke eller forkjøpsrett:
  * Vedtektene får lovens standard (samtykke og forkjøpsrett). Bruk `--uten-samtykke`,
    `--uten-forkjopsrett` og `--uten-pant` om vedtektene sier noe annet.
  * Pålydende settes lik prisen i stiftelsen med mindre du gir `--palydende`.
  * Krever vedtektene samtykke eller har forkjøpsrett, må du oppgi hvilken status som skal føres
    på overdragelsene (`--samtykke gitt`, `--forkjopsrett frafalt`). Ellers avvises
    importen. Overdragelser der statusen er satt slik, får en merknad om det.
    Forkjøpsrett føres ikke når selgeren eier alle aksjene, for da har ingen andre den.

## Kommandoer

| Kommando | Hva | Viktigste flagg |
|---|---|---|
| `init` | Ny bok | `--navn --orgnr` |
| `aksjeeier legg-til/endre/slett/liste` | Aksjeeierregisteret | `--id --type person\|selskap\|sameie --navn --fodselsdato --orgnr --adresse --postadresse --digital-adresse --representant --sameier` |
| `stiftelse` | Første innføring | `--palydende --tegning id:antall[:klasse] --kurs --samtykke --forkjopsrett --pant --vedtekter fil.json` |
| `overdragelse` | Eierskifte | `--fra --til --aksjer "1-100" \| --antall N --grunnlag --avtaledato --meldt --vederlag --samtykke gitt:DATO\|ansett_gitt --forkjopsrett frafalt\|utlopt\|unntatt\|utovd --fullmakt` |
| `emisjon` | Nytegning | `--beslutning --tegningsfrist --meldt --kurs --tegning id:antall --innskudd penger\|tingsinnskudd\|motregning --fraveket --fullmakt --klasse` |
| `fondsemisjon` | Fondsemisjon | `--beslutning` og enten `--forhold 1:4` eller `--ny-palydende` |
| `splitt` / `spleis` | Endring av pålydende | `--beslutning --faktor N` |
| `nedsetting` | Kapitalnedsetting | `--beslutning --formal dekning_tap\|utdeling\|sletting_egne_aksjer\|fond` og enten `--ny-palydende` eller `--aksjer`; `--utdeling --uten-kreditorvarsel` |
| `pant` / `pant-slett` | Pant i aksjer | `--id --eier --aksjer --panthaver --panthaver-orgnr --panthaver-adresse --meldt` |
| `fullmakt` | Styrefullmakt | `--id --type kapitalforhoyelse\|egne_aksjer --beslutning --utloper --maks --min-pris --maks-pris --kan-fravike --tingsinnskudd` |
| `klassebytte` | Bytte klasse | `--aksjer --til-klasse` |
| `vedtekter` | Vedtektsendring | `--beslutning` og `--fil` eller `--samtykke --forkjopsrett --pant`; `--klasse-for-eksisterende` |
| `renummerer` | Fortløpende numre fra 1 | |
| `anmerkning` | § 4-7 annet ledd | `--tekst --aksjer --erverver` |
| `tx FIL` | Før transaksjoner fra JSON (alle eller ingen) | |
| `angre --ja` | Fjern siste transaksjon | |
| `vis` | Aksjeeierboken | `--per --offentlig --json` |
| `historikk` | Transaksjonslogg | `--aksjeeier --csv` |
| `melding ID` | Melding etter § 4-10 | `--per --dato --pdf fil.pdf` |
| `valider` | Kontroll mot loven (avslutter med feilkode ved feil) | `--dato --json` |
| `eksport` | Hele boken som JSON, eller aksjeeierboken som PDF/CSV | `-o fil --format json\|pdf\|csv --oversikt --per --offentlig` |
| `import FIL` | Les, kontroller og ta i bruk en bok (JSON) | `--erstatt` |
| `import-orgbrain FILER` | Import fra Orgbrain (.xlsx) | `--navn --orgnr --palydende --samtykke --forkjopsrett --uten-samtykke --uten-forkjopsrett --uten-pant --erstatt` |
| `web` | Webgrensesnitt | `--adresse` (standard 127.0.0.1:8080), miljøvariabel `AKSJEBOK_PASSORD` |

Alle transaksjonskommandoer tar `--dato` (dagen for innføringen, standard i dag) og `--merknad`.
Beløp kan skrives med komma eller punktum og mellomrom som tusenskille. Datoer skrives
`ÅÅÅÅ-MM-DD` eller `DD.MM.ÅÅÅÅ`.

## Slik er boken bygget opp

Boken er en kronologisk transaksjonslogg. Beholdningene lagres ikke, men regnes ut ved å spille
av transaksjonene. Det gir tre ting:

* Historikken over tidligere aksjeeiere bevares alltid (§ 4-7 tredje ledd krever minst ti år).
  En aksjeeier som har vært part i en transaksjon kan derfor ikke slettes.
* Boken kan vises per en hvilken som helst dato (`vis --per`), f.eks. per 31.12 for
  aksjonærregisteroppgaven.
* Hver ny transaksjon og hver import kontrolleres ved at hele boken spilles av på nytt. En
  transaksjon som bryter en regel, blir ikke ført.

Aksjene er nummerert (§ 4-5 tredje ledd) og lagres som intervaller, så millioner av aksjer etter
en splitt er uproblematisk. Nye aksjer får numre etter det høyeste nummeret som er brukt.
Innløste aksjer etterlater hull i nummerrekken; `renummerer` fjerner hullene. Pant følger
aksjene gjennom overdragelser, splitt og renummerering.

Selskapets egne aksjer føres på den reserverte aksjeeieren `selskapet`.

Beløp lagres eksakt med inntil seks desimaler (pålydende 0,000001 kr). En splitt som ville gitt
flere desimaler, avvises.

## JSON-formatet

```json
{
  "format": "aksjebok/v1",
  "selskap": { "navn": "Eksempel AS", "orgnr": "999999999" },
  "aksjeeiere": [
    { "id": "ola", "type": "person", "navn": "Ola Nordmann", "fodselsdato": "1980-05-17",
      "digital_adresse": "ola@example.no", "adresse": "Storgata 1, 0155 Oslo" },
    { "id": "kari", "type": "person", "navn": "Kari Nordmann", "fodselsdato": "1982-03-01",
      "digital_adresse": "kari@example.no", "adresse": "Storgata 1, 0155 Oslo" }
  ],
  "transaksjoner": [
    { "nr": 1, "type": "stiftelse", "dato": "2025-01-10",
      "stiftelse": { "palydende": 1, "vedtekter": { "samtykke_kreves": true, "forkjopsrett": true },
                     "tegninger": [ { "aksjeeier": "ola", "antall": 30000 } ] } },
    { "nr": 2, "type": "overdragelse", "dato": "2025-03-01",
      "overdragelse": { "fra": "ola", "til": "kari", "aksjer": "1-1000", "grunnlag": "gave",
                        "samtykke": { "status": "gitt", "dato": "2025-02-20" },
                        "forkjopsrett": { "status": "unntatt" } } }
  ]
}
```

* Aksjenumre skrives som streng: `"1-100, 151, 200-250"`.
* Beløp skrives som tall (`1.5`) eller streng (`"1,50"`). Eksponentnotasjon godtas ikke.
* Hver transaksjon har nøyaktig ett detaljfelt med samme navn som typen (`splitt` og `spleis`
  bruker begge feltet `splitt`; `pant_slettet` bruker `pant_slettet`).
* Felter som `aksjer` i tegninger, `tildelinger` og `innloste` regnes ut av programmet og
  overskrives ved avspilling. De står i filen for lesbarhetens skyld.
* Ukjente felter er feil, slik at skrivefeil i importfiler oppdages.

`aksjebok tx fil.json` tar én transaksjon eller en liste (se `eksempel/egne-aksjer.json`).
`nr` kan utelates; transaksjonene får neste ledige nummer. `eksport --oversikt` gir den utregnede
aksjeeierboken (beholdninger, andeler, stemmeandeler, pant) som JSON i stedet for loggen.

## Regler som håndheves

Brudd på disse gjør at transaksjonen avvises:

| Regel | Hjemmel |
|---|---|
| Aksjekapitalen skal være minst 30 000 kr, også etter nedsetting | § 3-1 første ledd |
| Alle aksjer har samme pålydende; emisjon må bruke gjeldende pålydende | § 3-1 annet ledd |
| Aksjeinnskudd kan ikke være lavere enn pålydende | § 2-12 første ledd, § 10-12 fjerde ledd |
| Aksjeklasser må være definert i vedtektene, og aksjer må tilhøre en definert klasse | § 4-1 første ledd |
| Klassebytte bare når vedtektene åpner for det | § 4-1 annet ledd |
| Erverv krever samtykke med mindre vedtektene fritar; samtykke anses gitt først to måneder etter melding; nektet samtykke hindrer innføring | §§ 4-15 annet ledd, 4-16, 4-7 første ledd |
| Forkjøpsrett må være avklart før innføring (frafalt, utløpt etter to måneder, unntatt for nærstående, eller utøvd) | §§ 4-19, 4-21, 4-23 |
| Ervervet kan ikke innføres før det er meldt selskapet | § 4-7 første ledd |
| Bare eierens egne aksjer kan overdras eller pantsettes | |
| Pant bare når vedtektene tillater det; panthavers navn påkrevd | § 4-8 |
| Selskapet kan ikke tegne egne aksjer | § 9-1 |
| Erverv av egne aksjer krever registrert fullmakt (maks to år, maks pålydende, pris innenfor min/maks) eller et unntak i § 9-6 | §§ 9-4, 9-6 |
| Aksjekapital fratrukket egne aksjer kan ikke bli under 30 000 kr ved erverv etter fullmakt | § 9-2 annet ledd |
| Kontantemisjon: bare eksisterende aksjeeiere kan tegne med mindre fortrinnsretten er fraveket; egne aksjer gir ikke fortrinnsrett; eventuelt innen klasse | §§ 10-4, 10-5 |
| Tegningsfrist høyst tre måneder etter generalforsamlingens beslutning | § 10-1 annet ledd nr. 5 |
| Melding til Foretaksregisteret innen tre måneder etter tegningsfristen | § 10-9 første ledd |
| Styrefullmakt: høyst halvparten av aksjekapitalen, høyst to år, innenfor rammen for fortrinnsrett og tingsinnskudd | § 10-14 |
| Fondsemisjon med nye aksjer skal gi alle (innen klasse) et helt antall i samme forhold | § 10-23 |
| Kapitalnedsetting med utdeling, sletting av egne aksjer eller avsetning til fond trer tidligst i kraft etter seks ukers kreditorfrist | § 12-6 |
| Nedsetting til dekning av tap kan ikke gi utdeling; sletting gjelder bare egne aksjer | § 12-1 |
| Innføringene føres kronologisk | |

Advarsler (transaksjonen føres, men må følges opp): skjev fordeling i emisjon (§ 10-4 tredje ledd),
egne aksjer ervervet etter § 9-6 som må avhendes innen to år, nedsetting senere enn ett år etter
beslutningen (§ 12-6 nr. 5), innløsning av pantsatte aksjer, overgang til eller fra
verdipapirsentral (§§ 4-4, 4-11).

`valider` kontrollerer i tillegg at nåværende aksjeeiere har de opplysningene § 4-5 annet ledd
krever (fødselsdato/organisasjonsnummer, bosteds-/forretningsadresse, digital adresse), at sameier
har representant (§ 4-3), kontrollsiffer i organisasjonsnumre, og fristen i § 9-6 annet ledd.

Utskrifter: `vis` lister aksjeeierne alfabetisk (norsk rekkefølge, æ ø å til slutt) med antall,
aksjenumre, klasse, innføringsdato og pant (§ 4-5). `--offentlig` utelater digital adresse, som
ikke er offentlig (§ 4-6). Stemmeandel regnes uten egne aksjer (§ 5-3 tredje ledd) og uten
klasser uten stemmerett. `melding` lager meldingen selskapet skal sende aksjeeieren ved
innføring eller endring (§ 4-10).

## Det programmet ikke kontrollerer

* Fri egenkapital og utbyttegrunnlag (§ 8-1), som avgjør om erverv av egne aksjer, fondsemisjon
  og nedsetting med utdeling er lovlig (§§ 9-3, 10-20, 12-2). Det kommer en påminnelse om § 9-3.
* Flertallskrav og saksbehandling i generalforsamling og styre (§ 5-18 m.fl.), innkalling,
  kunngjøring og registrering i Foretaksregisteret. Datoene du oppgir, legges til grunn.
* Om erververen faktisk er personlig nærstående (§ 1-5) når forkjøpsrett er «unntatt», og om
  samtykke er nektet med saklig grunn (§ 4-16 annet ledd).
* Fordelingen ved utøvd forkjøpsrett mellom flere aksjeeiere (§ 4-22). Før hver erverver som egen
  overdragelse.
* Aksjonærregisteroppgaven til Skatteetaten lages ikke, men `vis --per 31.12.ÅÅÅÅ --json` gir
  grunnlaget.
* Allmennaksjeselskaper og aksjer registrert i verdipapirsentral, som har aksjeeierregister i
  Euronext VPS i stedet for aksjeeierbok.

## Personvern

Aksjeeierboken inneholder personopplysninger. Programmet sender ingenting noe sted: filen ligger
der du lagrer den, og webgrensesnittet lytter bare lokalt med mindre du ber om noe annet. Fødsels-
nummer lagres aldri, bare fødselsdato, som er det § 4-5 krever. Legg ikke en ekte aksjeeierbok i
et offentlig repo; `data/` er utelatt fra git for dette formålet.

## Utvikling

```sh
go test ./...
./bygg.sh
```

Koden er delt i pakker:

| Pakke | Innhold |
|---|---|
| `bok` | Datamodellen, avspilling av transaksjoner, reglene og tekstutskriftene |
| `orgbrain` | Lesing av .xlsx og import fra Orgbrain |
| `pdf` | En liten PDF-skriver (Helvetica, A4) |
| `utskrift` | Aksjeeierbok og melding som PDF, aksjeeierbok og historikk som CSV |
| `web` | Webgrensesnittet (net/http og html/template) |
| `cmd/aksjebok` | Kommandolinjen |

Feil, mangler og feiltolkninger av loven tas gjerne imot som issues. Pull requests er velkomne;
legg ved tester, og hold programmet fritt for eksterne avhengigheter.

## Lisens

MIT. Se [LICENSE](LICENSE).
