# Konzept: Konverter fuer alte PTM-Backups

## Ziel und Rahmen

Ein eigenstaendiger Konverter im Repository ProjectTimeManager2Cli.Go wandelt ein ZIP-Backup des alten ProjectTimeManager in ein Backup um, das ProjectTimeManager2.Go wiederherstellen kann. Activities und Bookings einschliesslich ihrer Beziehungen sollen uebernommen werden. Benutzerkonten und Zugangsdaten werden nicht migriert. Der Konverter arbeitet offline und nimmt selbst keinen Restore vor.

## Ansaetze

- Ein eigenstaendiges Go-Programm im CLI-Repository nutzt die bestehenden Go-Werkzeuge und kann die vorhandene lokale Restore-Validierung verwenden. Dies ist der gewaehlte Ansatz.
- Ein Skript im CLI-Repository waere ebenfalls moeglich, benoetigt aber eine passende Laufzeit und koennte die bestehende Go-Validierung nicht direkt nutzen.
- Eine Integration in das normale CLI als Unterbefehl waere moeglich, ist fuer einen ausdruecklich separaten Konverter aber nicht notwendig.

## Bedienung

Das Programm erhaelt den Pfad zum alten Backup und den Pfad fuer das neue Backup, zum Beispiel:

```text
ptm-convert altes-backup.zip neues-backup.zip
ptm restore neues-backup.zip
```

Der erste Befehl benoetigt weder Anmeldung noch Netzwerk. Bei Erfolg meldet er die Anzahl der konvertierten Activities und Bookings und den Ausgabepfad. Fehlermeldungen nennen, soweit moeglich, den betroffenen Archiveintrag und die Ursache, aber keine Zugangsdaten. Die Dokumentation beschreibt Build, Bedienung und Grenzen.

Das Eingabearchiv bleibt unveraendert. Eine vorhandene Ausgabedatei wird nicht ueberschrieben; identische Eingabe- und Ausgabepfade sind unzulaessig. Die Ausgabe wird erst nach erfolgreicher vollstaendiger Konvertierung und Validierung bereitgestellt; bei Fehlern bleibt keine unvollstaendige Zieldatei zurueck.

## Eingabe und Benutzer

Das alte ZIP enthaelt einzelne JSON-Dateien mit den Endungen `.activity`, `.booking` und `.user`. Der Konverter liest diese Eintraege, ohne Archiveintraege auf dem Dateisystem zu entpacken. Er prueft die Benutzernamen aus allen Activity- und Booking-Datensaetzen sowie aus den User-Datensaetzen. Sobald mehr als ein unterschiedlicher Benutzername vorkommt, bricht er ab; es gibt keine Benutzerauswahl und keine Teilausgabe. Fehlende oder unlesbare Benutzerangaben in vorhandenen Datensaetzen sind Fehler. Ein leeres Backup darf als leeres Backup konvertiert werden.

User-Datensaetze dienen ausschliesslich der Benutzerpruefung. Kennwoerter, Sicherheitsfragen, Antworten und sonstige Kontodaten erscheinen weder im Ergebnis noch in Ausgaben oder Protokollen. Die neue Anwendung ordnet die Daten beim Restore dem angemeldeten Benutzer zu; der alte Benutzername muss nicht dem neuen entsprechen.

Die alte Anwendung verwendete die Standard-Zeichenkodierung ihrer Java-Umgebung. Der Konverter unterstuetzt UTF-8 und lehnt ungueltiges UTF-8 mit einer aussagekraeftigen Meldung ab, statt Zeichen stillschweigend zu ersetzen. Eine Konvertierung anderer Kodierungen liegt ausserhalb dieses Konzepts.

## Datenabbildung

Das Ziel ist ein ZIP mit genau einem regulaeren Eintrag `backup.json`, einem Dokument der Version 1 und den Arrays `activities` und `bookings`. Activities behalten Projektname, Activity-Name, Projekt-ID, Activity-ID und Sichtbarkeit. Bookings behalten Datum, Startzeit, gegebenenfalls Endzeit, Kommentar und den Verweis auf ihre Activity. Alte IDs duerfen im Archiv erhalten bleiben; beim Restore erzeugt das Backend neue interne IDs. Fehlende, doppelte oder ungueltige IDs und nicht aufloesbare Activity-Verweise fuehren zu einem Fehler.

Das Eingabeformat fuer Datum und Uhrzeit wird anhand der Jackson-Konfiguration und repräsentativer, von der alten Anwendung erzeugter Backups abgesichert. Datum wird als `YYYY-MM-DD` ausgegeben, Uhrzeiten als `HH:MM`. Sekunden und Sekundenbruchteile werden unabhaengig von ihrem Wert abgeschnitten, nicht gerundet. Eine offene Buchung bleibt offen; ihre Endzeit wird im Ziel weggelassen, nicht als `null` ausgegeben. Fuer einen gueltigen leeren Kommentar wird eine leere Zeichenkette ausgegeben.

Die Abschneidung kann Start und Ende auf dieselbe Minute abbilden. In diesem Fall werden die beiden gekuerzten Werte beibehalten; eine Buchung wird nicht stillschweigend geloescht oder kuenstlich verlaengert. Fehlerhafte Eingaben oder Daten, die das Zielformat nicht darstellen kann, fuehren zu einem nachvollziehbaren Abbruch statt zu einer Teilmigration.

## Validierung und Tests

Der Konverter validiert Struktur, Datensatzgrenzen, Referenzen, Datums- und Zeitwerte sowie das fertige Archiv. Er nutzt die bestehende CLI-Restore-Validierung, betrachtet diese aber nicht als vollstaendigen Ersatz fuer den Backend-Restore: Insbesondere muessen alle vom Backend verlangten Felder und dessen ZIP-, Groessen- und Datensatzgrenzen eingehalten werden. Unbekannte oder nicht unterstuetzte Archiveintraege, beschaedigte Archive und mehrdeutige Datensaetze duerfen nicht stillschweigend zu Datenverlust fuehren.

Tests decken realistisch von der alten Serialisierung erzeugte Beispiele mit Activities, versteckten Activities, Bookings, offenen Endzeiten, Kommentaren, Unicode und Sekunden ab. Weitere Tests pruefen mehrere Benutzer ueber alle Datensatzarten hinweg, fehlerhafte Benutzerangaben, doppelte IDs, fehlende Activity-Verweise, fehlerhafte ZIP- und JSON-Daten, ungueltiges UTF-8, leere Daten, bestehende Zieldateien und Schutz der Eingabedatei. Ein Integrationstest stellt ein konvertiertes Backup mit dem tatsaechlichen Backend-Restore wieder her und vergleicht Inhalte und Beziehungen; ein reiner CLI-Validierungstest reicht dafuer nicht aus.

## Nichtziele und Sicherheit

Kein direkter Serverzugriff, kein Zusammenfuehren mit bestehenden Daten, keine Benutzerkonten-Migration und keine Auswahl einzelner Benutzer. Ein anschliessender Restore ersetzt die bestehenden Activities und Bookings des angemeldeten Benutzers; dies muss in der Anleitung deutlich stehen. Archive werden mit begrenztem Ressourcenverbrauch verarbeitet und enthalten sensible Arbeitsdaten; temporaere Dateien und das erzeugte Backup werden entsprechend geschuetzt.