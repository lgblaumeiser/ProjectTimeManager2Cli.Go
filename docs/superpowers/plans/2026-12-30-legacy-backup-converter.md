# Legacy Backup Converter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ein eigenstaendiges Offline-Programm im CLI-Repository konvertiert ein altes Einbenutzer-Backup in ein durch ProjectTimeManager2.Go wiederherstellbares Backup.

**Architecture:** Ein Konvertierungspaket liest das alte ZIP begrenzt und ohne Entpacken auf Platte, prueft alle Benutzer und transformiert validierte Datensaetze in das neue ZIP-Format. Ein separates Go-Kommando veroeffentlicht das Ergebnis sicher; ein Test im isolierten Backend-Kontext prueft den echten Restore und die Datenbeziehungen.

**Tech Stack:** Go 1.23, Standardbibliothek, bestehende `internal/api`-Validierung, SQLite-Backend und dessen Restore-Service.

**Spec:** `docs/superpowers/specs/2026-12-30-legacy-backup-converter-design.md`

## Global Constraints

- Alle Pfade und Befehle gelten relativ zu `ProjectTimeManager2Cli.Go`, soweit nicht anders angegeben.
- Keine Benutzerkonten, Zugangsdaten, Netzverbindungen oder Serververaenderungen durch den Konverter.
- Benutzer aus `.activity`, `.booking` und `.user` zusammen pruefen; bei mehr als einem unterschiedlichen Benutzer abbrechen, ohne Auswahl oder Teilergebnis.
- Nur UTF-8; Sekunden und Sekundenbruchteile abschneiden, nicht runden; offene Endzeit im Ziel weglassen.
- Quelldatei und vorhandene Zieldatei unveraendert lassen; sensible temporaere Dateien und Ausgabe mit `0600` anlegen.
- Keine Commits erstellen, sofern nicht gesondert beauftragt.
- Das CLI akzeptiert fuer ZIP und entpacktes JSON jeweils maximal 16 MiB; Backend-Grenzen sind 16 MiB ZIP, 32 MiB JSON, 100000 Activities und 100000 Bookings. Fuer das Ergebnis gelten die jeweils strengeren Grenzen und die tatsaechliche CLI-Validierung.
- Keine Benutzer-Passwoerter, Sicherheitsantworten oder vollstaendigen `.user`-Inhalte in Fehlern, Ausgaben, Fixtures oder Logs ausgeben.

## Review Focus

1. Jackson serialisiert Datum/Uhrzeit moeglicherweise als Arrays und fuegt abgeleitete Felder hinzu: Task 1 verifiziert echte Serialisierung und prueft Fixtures gegen sie.
2. Zweiter Benutzer steht nur in einer `.user`-Datei oder nur in einer Booking: Task 2 prueft beide Faelle ohne Teilausgabe.
3. JSON mit doppelten Schluesseln oder kaputtem UTF-8 darf nicht scheinbar erfolgreich migriert werden: Task 2 lehnt beides ab.
4. Sekundenabschneiden erzeugt identische Start- und Endminute: Tasks 2 und 4 beweisen, dass beide Werte erhalten und vom echten Restore gespeichert werden.
5. Zieldatei wird waehrend der Konvertierung angelegt oder ist ein Link auf die Quelle: Task 3 prueft atomare Veroeffentlichung ohne Ueberschreiben.

## Dateistruktur

- `internal/legacybackup/convert.go`: begrenztes ZIP-Lesen, Decodierung, Benutzer- und Referenzpruefung, Zielserialisierung.
- `internal/legacybackup/convert_test.go`: Konvertierungs- und Negativtests.
- `internal/legacybackup/testdata/`: synthetisches, mit alter Java-Serialisierung erstelltes Backup samt dokumentierter Herkunft, ohne echte Nutzerdaten.
- `cmd/ptm-convert/main.go`, `cmd/ptm-convert/main_test.go`: Kommando, sichere Ausgabe und CLI-Tests.
- `scripts/test-legacy-backend-restore.sh`, `internal/legacybackup/testdata/backend_restore_test.go.txt`: Integration im temporaeren Backend-Arbeitsverzeichnis, ohne Aenderung des Backend-Repositories.
- `README.md`, `docs/CLI.md`, `docs/Release.md`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `scripts/check-workflows.py`: Dokumentation, Build und Distribution.

### Task 1: Altes Format anhand echter Serialisierung absichern

**Files:**
- Create: `internal/legacybackup/testdata/legacy-single-user.zip`
- Create: `internal/legacybackup/testdata/README.md`
- Create: `internal/legacybackup/convert_test.go`

**Interfaces:**
- Consumes: alter `FileStore` mit `ObjectMapper` und `JavaTimeModule`, `ZipBackupRestore` des alten Repositories.
- Produces: versioniertes, synthetisches ZIP mit bekannten erwarteten Werten fuer Tasks 2 und 4.

- [ ] **Step 1:** Mit der alten Anwendung oder deren Originalklassen ein ZIP mit einem User `alice`, zwei Activities (eine versteckt), einer geschlossenen Booking mit Sekunden/Nanosekunden und einer offenen Booking erzeugen. Einen leeren Kommentar und einen Unicode-Kommentar verwenden. In `testdata/README.md` alte Repository-Revision, Erzeugungsbefehl und erwartete Inhalte festhalten; nur synthetische Zugangsdaten verwenden.
- [ ] **Step 2:** `TestLegacyFixtureSerialization` schreiben: ZIP-Eintragsnamen, JSON-Schluessel einschliesslich abgeleiteter Jackson-Felder, Datums-/Zeittypen, `null`-Endzeit und erwartete Werte gegen die echten Serialisierungsergebnisse pruefen. Bestehende JSON-Felder nicht auf Basis von REST-Beispielen raten.
- [ ] **Step 3:** `go test ./internal/legacybackup -run '^TestLegacyFixtureSerialization$' -count=1` ausfuehren; vor Aufnahme der Fixture muss der Test fehlschlagen, danach bestehen. Festgestellte Array-/Stringformen und zusaetzliche Felder in `testdata/README.md` festhalten.

### Task 2: ZIP einlesen und Daten konvertieren

**Files:**
- Create: `internal/legacybackup/convert.go`
- Modify: `internal/legacybackup/convert_test.go`
- Test: `internal/legacybackup/convert_test.go`

**Interfaces:**
- Consumes: Fixture aus Task 1 und `api.ValidateRestoreArchive([]byte) error`.
- Produces: `type Result struct { Archive []byte; Activities int; Bookings int }` und `func Convert(input []byte) (Result, error)` im Paket `legacybackup`. Bei Fehler ist `Result` leer.

- [ ] **Step 1:** `TestConvertLegacyFixture` schreiben: Fixture ergibt ein ZIP mit ausschliesslich `backup.json`, Version 1, zwei Activities und zwei Bookings; Feldwerte, versteckte Activity, Unicode, leerer Kommentar und Activity-Verweise stimmen. Eingabezeiten mit Sekunden/Nanosekunden werden zu `HH:MM`; eine offene Endzeit fehlt, eine innerhalb derselben Minute beginnende und endende Booking behaelt beide identischen Minutenwerte. `api.ValidateRestoreArchive` akzeptiert das Ergebnis.
- [ ] **Step 2:** `go test ./internal/legacybackup -run '^TestConvertLegacyFixture$' -count=1` ausfuehren; FAIL wegen fehlendem `Convert` erwarten.
- [ ] **Step 3:** `Convert` implementieren: ZIP und zugehoerige JSON-Objekte begrenzt lesen; nur regulaere, eindeutige `ID.activity`, `ID.booking`, `ID.user` akzeptieren; keine Archiveintraege auf Platte schreiben. UTF-8, vollstaendiges JSON und doppelte Schluessel pruefen. Tatsaechliche Jackson-Formen und harmlose abgeleitete Felder aus Task 1 explizit verarbeiten, nicht einfach unbekannte Inhalte verwerfen. Benutzeridentitaeten exakt vergleichen und alle relevanten Felder und IDs validieren. Ziel-IDs beibehalten, Referenzen nach vollstaendigem Lesen pruefen, JSON mit erforderlichem `comment` und ohne `endtime: null` erzeugen und fertiges ZIP durch `api.ValidateRestoreArchive` pruefen. Grenzen vor und waehrend des Lesens anwenden; pro Eintrag sowie insgesamt beschraenken.
- [ ] **Step 4:** `TestConvertRejectsInvalidInput` tabellengesteuert ergaenzen: zwei Benutzer in Activity/Booking/User-Kombinationen einschliesslich zweiter `.user`; leerer oder fehlender Benutzer; doppelte und nichtpositive IDs, widerspruechlicher Dateiname/ID, fehlende Activity, doppelter ZIP-Eintrag, Pfad-/Verzeichniseintrag, unbekannte Endung, kaputtes ZIP/CRC, doppelte JSON-Schluessel, ungueltiges UTF-8, ungueltiges Datum/Uhrzeit, fehlender Kommentar, zu viele Datensaetze und Ueberschreiten der Groessengrenzen. Jeder Fehler liefert leeres `Result`, nennt den betroffenen Eintrag, wenn bekannt, und gibt keine User-Geheimnisse aus. Ein leeres ZIP muss erfolgreich leere Arrays erzeugen.
- [ ] **Step 5:** `go test ./internal/legacybackup -count=1` ausfuehren; alle Tests muessen bestehen. Fehler in derselben Funktion beheben und den Test erneut ausfuehren.

### Task 3: Eigenstaendiges Kommando und sichere Ausgabe

**Files:**
- Create: `cmd/ptm-convert/main.go`
- Create: `cmd/ptm-convert/main_test.go`
- Modify: `README.md`
- Modify: `docs/CLI.md`

**Interfaces:**
- Consumes: `legacybackup.Convert([]byte) (legacybackup.Result, error)`.
- Produces: `func run(args []string, stdout, stderr io.Writer) int` und Programm `ptm-convert` mit zwei Positionsargumenten `input.zip output.zip`; Rueckgabewerte `0` Erfolg, `1` Betriebs-/Konvertierungsfehler, `2` falsche Bedienung.

- [ ] **Step 1:** `TestRunConversion` und `TestRunPreservesFiles` schreiben: erfolgreicher Aufruf meldet Activity-/Booking-Anzahlen und Pfad; bestehende Zieldatei, identischer Pfad, symbolischer oder harter Link zur Quelle, zweiter Benutzer und Schreibfehler lassen Quelldatei und bestehende Zielinhalte unveraendert. Kein unvollstaendiges Ziel oder Temporaerfile bleibt. Pruefe Dateimodus `0600` auf Unix.
- [ ] **Step 2:** `go test ./cmd/ptm-convert -count=1` ausfuehren; FAIL wegen fehlendem Kommando erwarten.
- [ ] **Step 3:** `run` und `main` implementieren. Eingabe vor vollstaendigem Laden begrenzen. Ausgabedatei im Zielverzeichnis als private Temporaerdatei schreiben und schliessen; mittels atomarem No-Replace-Mechanismus veroeffentlichen, bei bereits existierendem Ziel oder Link ohne Ueberschreiben abbrechen und Temporaerdatei entfernen. Keine Vorabpruefung allein als Konkurrenzschutz verwenden. `--help` erklaert Aufruf und Restore-Warnung.
- [ ] **Step 4:** `go test ./cmd/ptm-convert -count=1` und `go build -o /tmp/ptm-convert ./cmd/ptm-convert` ausfuehren; Tests und Build muessen erfolgreich sein.
- [ ] **Step 5:** In README und CLI-Dokumentation Build, Offline-Aufruf, Beschraenkung auf einen Benutzer, UTF-8, Sekundenabschneiden, Fehlermeldungen, Schutz der Eingabe und `ptm restore` mit dessen Ersetzungswirkung dokumentieren.

### Task 4: Echten Backend-Restore nachweisen und Distribution absichern

**Files:**
- Create: `scripts/test-legacy-backend-restore.sh`
- Create: `internal/legacybackup/testdata/backend_restore_test.go.txt`
- Modify: `.github/workflows/ci.yml`
- Modify: `.github/workflows/release.yml`
- Modify: `scripts/check-workflows.py`
- Modify: `docs/Release.md`

**Interfaces:**
- Consumes: `go run ./cmd/ptm-convert <input> <output>`, Fixture aus Task 1, Backend-Pfad `PTM_BACKEND_DIR`.
- Produces: `scripts/test-legacy-backend-restore.sh`, welches bei fehlendem Backend oder fehlgeschlagenem Restore mit Fehler endet; CI stellt einen explizit auf eine veroeffentlichte Backend-Revision gepinnten Checkout bereit.

- [ ] **Step 1:** Integrationstest-Vorlage `TestConvertedLegacyRestore` schreiben: konvertiertes Fixture mit `backup.New(store).Restore(ctx, "target", archive)` in eine temporaere SQLite-Datenbank laden; ueber `domain.Repository` alle Activities und Bookings lesen. Anzahl, jedes Feld, offene und geschlossene Zeit inklusive identischer Minuten, versteckte Activity und Verweise unabhaengig von neu vergebenen IDs vergleichen; Daten eines zweiten Zielbenutzers muessen unveraendert bleiben.
- [ ] **Step 2:** Skript schreiben: `PTM_BACKEND_DIR` pruefen, Backend in ein temporaeres Verzeichnis kopieren, dort die Testvorlage als `internal/backup/legacy_converter_integration_test.go` ablegen, Fixture mit dem Konverter in ein temporaeres ZIP umwandeln, dessen absoluten Pfad ueber `PTM_CONVERTED_BACKUP` an `go test ./internal/backup -run '^TestConvertedLegacyRestore$' -count=1` uebergeben; bei jedem Ausgang temporaere Dateien entfernen. Kein Import von Backend-`internal`-Paketen aus dem CLI-Modul, kein Edit des echten Backend-Checkouts. Skript ohne Backend ausfuehren und einen expliziten Fehler erwarten.
- [ ] **Step 3:** `PTM_BACKEND_DIR=../ProjectTimeManager2.Go scripts/test-legacy-backend-restore.sh` ausfuehren; echter Restore und alle Datenvergleiche muessen bestehen. Bei Abweichung Konverter reparieren und denselben Test wiederholen.
- [ ] **Step 4:** Workflow-Pruefung so erweitern, dass fehlender Konverter-Build, fehlender Backend-Restore-Gate oder ein Release-Archiv ohne `ptm-convert` fehlschlaegt. CI checkt fuer den Integrationstest einen explizit auf eine erreichbare Backend-Commit-ID gepinnten Stand aus. Release-Testgate fuehrt denselben Integrationstest aus. Release-Archive enthalten sowohl `ptm` als auch `ptm-convert` fuer linux/amd64, linux/arm64 und darwin/arm64; Release-Dokumentation entsprechend aktualisieren.
- [ ] **Step 5:** `python3 scripts/check-workflows.py`, `go test ./...`, `go vet ./...`, `test -z "$(gofmt -l .)"` und fuer jede der drei Plattformen `GOOS=<os> GOARCH=<arch> CGO_ENABLED=0 go build ./cmd/ptm-convert` ausfuehren; alle muessen erfolgreich sein. Den echten Integrationstest aus Step 3 erneut ausfuehren und sein Ergebnis separat berichten.

## Abschlusspruefung

- Gesamtes Konzept gegen Tasks und Tests pruefen, insbesondere Sicherung der Quelle, Mehrbenutzerabbruch, keine Konto-Migration und Restore-Ersetzungswarnung.
- CI-/Release-Aenderungen und Test-Fixture auf vertrauliche Daten pruefen.
- Keine Aenderungen in fremden Arbeitsbaeumen zuruecksetzen; keine Commits ohne ausdruecklichen Auftrag.