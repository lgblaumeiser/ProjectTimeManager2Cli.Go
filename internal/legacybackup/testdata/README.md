# Legacy-Backup-Fixture

`legacy-single-user.zip` wurde mit `FileStore` und `ZipBackupRestore` aus
<https://github.com/lgblaumeiser/ProjectTimeManager> erzeugt, Revision
`a14d8ac05e7a6f7c84587284032f0f77f866c8a8`. Das historische Maven-Modul
`codebase/datamanager` verwendet Jackson 2.13.2 und Commons IO 2.11.0.
Erzeugt wurde mit OpenJDK 27.0.1.1, Maven 3.10.2 und UTF-8. Alle Werte sind
synthetisch. SHA-256 des enthaltenen ZIP:
`8d712820d8ddd6bd22e31e23649ea30947fc37604ea503c61d56085c44a65f5e`.

Die Activity- und Booking-Eintraege sind die unveraenderte Ausgabe des alten
`FileStore` und wurden mit dem alten `ZipBackupRestore` archiviert. Der User
wurde ebenfalls zuerst durch `FileStore` geschrieben; **vor dem Backup** wurde
seine Datei jedoch auf ID und Benutzername reduziert. Das ist absichtlich kein
vollstaendig von `FileStore` serialisierter User-Datensatz: Weder Passwoerter,
Sicherheitsantworten noch andere Kontofelder stehen in der Fixture. Der alte
Builder verlangt nichtleere Platzhalter, die nur im privaten temporaeren Store
existieren. Die vollstaendige alte User-Serialisierung und ihre Deserialisierung
sind deshalb nicht durch die ZIP-Fixture abgedeckt, sondern durch den unten
beschriebenen manuellen Lauf mit ausschliesslich synthetischen Dummywerten.

## Beobachtetes Format

- Ein regulaerer ZIP-Eintrag pro Datensatz: `1.activity`, `2.activity`,
  `1.booking`, `2.booking` und `1.user`; die Reihenfolge ist nicht festgelegt.
- Activities enthalten `id`, `user`, `projectName`, `activityName`,
  `projectId`, `activityId` und `hidden`. Beide gehoeren `alice` und zum Projekt
  `Apollo` (`P-100`): `Design` (`A-1`, sichtbar) und `Archive` (`A-2`, versteckt).
- Bookings enthalten `id`, `user`, `bookingday`, `starttime`, `endtime`,
  `activity` und `comment`. Jackson serialisiert `LocalDate` als Array aus
  Jahr, Monat und Tag und `LocalTime` als Array aus Stunde und Minute, gefolgt
  von Sekunden und Nanosekunden, wenn erforderlich. `hasEndtime()` erzeugt
  kein zusaetzliches Feld; weitere abgeleitete Felder treten bei diesen
  Activity- und Booking-Objekten nicht auf.
- Booking 1 verweist auf Activity 1: 2024-02-29, Start 09:15:12.123456789,
  Ende 09:15:58.987654321, leerer Kommentar. Nach Abschneiden der Sekunden
  liegen beide Zeiten in derselben Minute.
- Booking 2 verweist auf Activity 2: 2024-03-01, Start 14:30, `endtime` ist
  explizit `null`, Kommentar `\u00dcberpr\u00fcfung \u2013 \u6771\u4eac`
  (Unicode). Die Zeichen im ZIP sind UTF-8-kodiert.
- Der absichtlich reduzierte User-Eintrag enthaelt nur die numerische `id` 1
  und den `username` `alice`. Er ist nicht repraesentativ fuer die uebrigen
  Felder eines echten alten User-Datensatzes.
- Ein separat mit dem originalen `FileStore<User>` serialisierter und wieder
    gelesener synthetischer User hatte genau diese JSON-Felder und -Typen:
    `id` (Ganzzahl), `admin` (Boolean), `username`, `password`, `email`,
    `question` und `answer` (jeweils String). Weitere Felder traten nicht auf.
    Die vollstaendige Datei wurde unmittelbar nach der Pruefung geloescht.
- Eine separat mit dem originalen `FileStore<Booking>` serialisierte Uhrzeit
    mit von null verschiedenen Sekunden und null Nanosekunden hat genau drei
    Arrayelemente: Stunde, Minute und Sekunde. Der entsprechende synthetische
    Go-Test heisst `TestSyntheticLegacyBookingWithSeconds`; dieses Beispiel ist
    nicht Bestandteil der archivierten Fixture.

`TestLegacyFixtureSerialization` prueft die Eintragsnamen, alle tatsaechlich
erwarteten Schluessel und Werte einschliesslich Array-Formen und `null`.

## Reproduktion

Die folgenden Befehle benoetigen Git, Java/Javac, Maven und Zugriff auf GitHub
und Maven Central. Sie schreiben nur das angegebene Ausgabe-ZIP und einen
anschliessend geloeschten privaten temporaeren Arbeitsbereich. `OUTPUT` muss
vorher auf den gewuenschten absoluten ZIP-Pfad gesetzt werden. Der direkte
Modul-Build umgeht ein doppeltes Dependency im historischen Backend-POM, das
Maven 3.10.2 beim Reactor-Build ablehnt.

Fuer einen reinen Verifikationslauf `OUTPUT="$work/verify.zip"` nach `mktemp`
setzen. Der Go-Test startet Java nicht, da GitHub, Maven Central und ein JDK
keine Voraussetzungen fuer regulaere Go-Tests sind. Der Java-Lauf prueft
Felder und Typen sowie den User-Roundtrip, loescht die vollstaendige `.user`
sofort und prueft anschliessend die dreiteilige Zeitform. Er gibt keine
vollstaendigen User-Inhalte aus. Bei Fehlern loeschen `finally` und der Shell-
Trap die temporaeren Dateien; bei gewaltsamem Prozessabbruch ist das temporaere
Verzeichnis gegebenenfalls manuell zu entfernen.

```sh
umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git clone https://github.com/lgblaumeiser/ProjectTimeManager.git "$work/source"
git -C "$work/source" checkout --detach a14d8ac05e7a6f7c84587284032f0f77f866c8a8
cd "$work/source"
mvn -B -f codebase/datamanager/pom.xml -DskipTests -Djacoco.skip=true \
  package dependency:build-classpath -Dmdep.outputFile="$work/classpath"
```

Im temporaeren Verzeichnis `$work/source` die folgende Datei
`LegacyFixture.java` anlegen:

```java
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import de.lgblaumeiser.ptm.datamanager.model.Activity;
import de.lgblaumeiser.ptm.datamanager.model.Booking;
import de.lgblaumeiser.ptm.datamanager.model.User;
import de.lgblaumeiser.ptm.store.ZipBackupRestore;
import de.lgblaumeiser.ptm.store.filesystem.FileStore;
import de.lgblaumeiser.ptm.store.filesystem.FilesystemAbstractionImpl;
import java.io.OutputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.LocalDate;
import java.time.LocalTime;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;

public class LegacyFixture {
    public static void main(String[] args) throws Exception {
        Path store = Path.of(args[0]);
        System.setProperty("ptm.filestore", store.toAbsolutePath().toString());
        FilesystemAbstractionImpl fs = new FilesystemAbstractionImpl();
        FileStore<Activity> activities = new FileStore<>(fs, () -> Activity.class);
        FileStore<Booking> bookings = new FileStore<>(fs, () -> Booking.class);
        FileStore<User> users = new FileStore<>(fs, () -> User.class);

        Activity first = activities.store(Activity.newActivity().setUser("alice")
            .setProjectName("Apollo").setActivityName("Design")
            .setProjectId("P-100").setActivityId("A-1").build());
        Activity second = activities.store(Activity.newActivity().setUser("alice")
            .setProjectName("Apollo").setActivityName("Archive")
            .setProjectId("P-100").setActivityId("A-2").setHidden(true).build());
        bookings.store(Booking.newBooking().setUser("alice").setActivity(first.getId())
            .setBookingday(LocalDate.of(2024, 2, 29))
            .setStarttime(LocalTime.of(9, 15, 12, 123456789))
            .setEndtime(LocalTime.of(9, 15, 58, 987654321)).setComment("").build());
        bookings.store(Booking.newBooking().setUser("alice").setActivity(second.getId())
            .setBookingday(LocalDate.of(2024, 3, 1))
            .setStarttime(LocalTime.of(14, 30))
            .setComment("\u00dcberpr\u00fcfung \u2013 \u6771\u4eac").build());
        User user = users.store(User.newUser().setUsername("alice")
            .setPassword("synthetic-placeholder").setEmail("alice@example.invalid")
            .setQuestion("synthetic-placeholder").setAnswer("synthetic-placeholder")
            .setAdmin(true).build());

        ObjectMapper mapper = new ObjectMapper();
        Path userFile = store.resolve(user.getId() + ".user");
        try {
            JsonNode serialized = mapper.readTree(Files.readString(userFile));
            Set<String> fields = new TreeSet<>();
            serialized.fieldNames().forEachRemaining(fields::add);
            if (!fields.equals(Set.of("id", "username", "password", "email",
                    "question", "answer", "admin"))) throw new IllegalStateException("user fields");
            if (!serialized.get("id").isIntegralNumber() || !serialized.get("admin").isBoolean())
                throw new IllegalStateException("user primitive types");
            for (String field : List.of("username", "password", "email", "question", "answer"))
                if (!serialized.get(field).isTextual()) throw new IllegalStateException("user string type");
            User restored = users.retrieveById(user.getId()).orElseThrow();
            if (!restored.getId().equals(user.getId()) || !restored.getUsername().equals(user.getUsername())
                    || !restored.getPassword().equals(user.getPassword()) || !restored.getEmail().equals(user.getEmail())
                    || !restored.getQuestion().equals(user.getQuestion()) || !restored.getAnswer().equals(user.getAnswer())
                    || restored.isAdmin() != user.isAdmin()) throw new IllegalStateException("user round trip");
        } finally {
            Files.deleteIfExists(userFile);
        }

        Booking seconds = bookings.store(Booking.newBooking().setUser("alice").setActivity(first.getId())
            .setBookingday(LocalDate.of(2024, 2, 29)).setStarttime(LocalTime.of(9, 15, 12))
            .setEndtime(LocalTime.of(9, 16, 30)).setComment("").build());
        try {
            JsonNode serialized = mapper.readTree(Files.readString(store.resolve(seconds.getId() + ".booking")));
            for (String field : List.of("starttime", "endtime")) {
                JsonNode time = serialized.get(field);
                int[] expected = field.equals("starttime") ? new int[] {9, 15, 12} : new int[] {9, 16, 30};
                if (!time.isArray() || time.size() != expected.length) throw new IllegalStateException("time shape");
                for (int index = 0; index < expected.length; index++)
                    if (!time.get(index).isIntegralNumber() || time.get(index).intValue() != expected[index])
                        throw new IllegalStateException("time element");
            }
        } finally {
            bookings.deleteById(seconds.getId());
        }
        System.out.println("Legacy-Serialisierung erfolgreich geprueft");

        ObjectNode identity = mapper.createObjectNode();
        identity.put("id", user.getId());
        identity.put("username", user.getUsername());
        Files.writeString(userFile, mapper.writeValueAsString(identity));

        try (OutputStream output = Files.newOutputStream(Path.of(args[1]))) {
            new ZipBackupRestore(activities, bookings, users).backup(output);
        }
    }
}
```

Danach im selben Shell-Prozess ausfuehren:

```sh
mkdir "$work/store"
classpath=".:codebase/datamanager/target/classes:$(< "$work/classpath")"
javac -encoding UTF-8 -cp "$classpath" LegacyFixture.java
java -Dfile.encoding=UTF-8 -cp "$classpath" LegacyFixture "$work/store" "$OUTPUT"
```

Der Inhalt ist reproduzierbar; ZIP-Zeitstempel und Eintragsreihenfolge koennen
jedoch abweichen, daher muss die ZIP-Pruefsumme nicht identisch sein. Das
angegebene Ausgabe-ZIP wird vom Java-Aufruf gegebenenfalls ueberschrieben.