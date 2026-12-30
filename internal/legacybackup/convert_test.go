package legacybackup

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
)

func TestConvertLegacyFixture(t *testing.T) {
	input, err := os.ReadFile("testdata/legacy-single-user.zip")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Convert(input)
	if err != nil {
		t.Fatalf("convert fixture: %v", err)
	}
	if result.Activities != 2 || result.Bookings != 2 {
		t.Fatalf("unexpected counts: %d activities, %d bookings", result.Activities, result.Bookings)
	}
	if err := api.ValidateRestoreArchive(result.Archive); err != nil {
		t.Fatalf("validate converted archive: %v", err)
	}
	archive, err := zip.NewReader(bytes.NewReader(result.Archive), int64(len(result.Archive)))
	if err != nil || len(archive.File) != 1 || archive.File[0].Name != "backup.json" || !archive.File[0].Mode().IsRegular() {
		t.Fatalf("unexpected converted archive: %v", err)
	}
	reader, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var got any
	if err := json.NewDecoder(reader).Decode(&got); err != nil {
		t.Fatal(err)
	}
	const expected = `{"version":1,"activities":[{"id":1,"projectName":"Apollo","activityName":"Design","projectId":"P-100","activityId":"A-1","hidden":false},{"id":2,"projectName":"Apollo","activityName":"Archive","projectId":"P-100","activityId":"A-2","hidden":true}],"bookings":[{"id":1,"bookingday":"2024-02-29","starttime":"09:15","endtime":"09:15","activity":1,"comment":""},{"id":2,"bookingday":"2024-03-01","starttime":"14:30","activity":2,"comment":"\u00dcberpr\u00fcfung \u2013 \u6771\u4eac"}]}`
	var want any
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("converted backup = %#v, want %#v", got, want)
	}
}

type testEntry struct {
	name    string
	content string
}

func testArchive(t *testing.T, entries []testEntry) []byte {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, entry := range entries {
		file, err := writer.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, entry.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestConvertEmptyAndFullUser(t *testing.T) {
	for _, entries := range [][]testEntry{
		nil,
		{{"1.user", `{"id":1,"admin":true,"username":"alice","password":"secret-password","email":"user@example.invalid","question":"secret-question","answer":"secret-answer"}`}},
	} {
		result, err := Convert(testArchive(t, entries))
		if err != nil {
			t.Fatalf("convert: %v", err)
		}
		if result.Activities != 0 || result.Bookings != 0 || api.ValidateRestoreArchive(result.Archive) != nil {
			t.Fatalf("invalid empty result: %#v", result)
		}
		archive, err := zip.NewReader(bytes.NewReader(result.Archive), int64(len(result.Archive)))
		if err != nil {
			t.Fatal(err)
		}
		reader, err := archive.File[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(reader)
		reader.Close()
		if err != nil || string(content) != "{\"version\":1,\"activities\":[],\"bookings\":[]}\n" {
			t.Fatalf("unexpected empty backup: %s (%v)", content, err)
		}
	}
}

func TestConvertRejectsInvalidInput(t *testing.T) {
	const validActivity = `{"id":1,"user":"alice","projectName":"Apollo","activityName":"Design","projectId":"P-100","activityId":"A-1","hidden":false}`
	const validBooking = `{"id":1,"user":"alice","bookingday":[2024,2,29],"starttime":[9,15,12],"endtime":[9,16,30],"activity":1,"comment":""}`
	const user = `{"id":1,"admin":true,"username":"alice","password":"secret-password","email":"user@example.invalid","question":"secret-question","answer":"secret-answer"}`
	tests := []struct {
		name    string
		entries []testEntry
		entry   string
	}{
		{"activity and booking users", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, "alice", "bob", 1)}}, "1.booking"},
		{"activity and user users", []testEntry{{"1.activity", validActivity}, {"1.user", strings.Replace(user, "alice", "bob", 1)}}, "1.user"},
		{"booking and user users", []testEntry{{"1.booking", validBooking}, {"1.user", strings.Replace(user, "alice", "bob", 1)}}, "1.user"},
		{"second user record", []testEntry{{"1.user", user}, {"2.user", strings.Replace(strings.Replace(user, `"id":1`, `"id":2`, 1), "alice", "bob", 1)}}, "2.user"},
		{"missing user", []testEntry{{"1.activity", strings.Replace(validActivity, `"user":"alice",`, "", 1)}}, "1.activity"},
		{"empty user", []testEntry{{"1.user", strings.Replace(user, "alice", " ", 1)}}, "1.user"},
		{"duplicate key", []testEntry{{"1.user", strings.Replace(user, `"username":"alice"`, `"username":"alice","username":"alice"`, 1)}}, "1.user"},
		{"unknown field", []testEntry{{"1.user", strings.Replace(user, `"admin":true`, `"admin":true,"extra":"secret-password"`, 1)}}, "1.user"},
		{"user invalid secret type", []testEntry{{"1.user", strings.Replace(user, `"secret-password"`, `null`, 1)}}, "1.user"},
		{"derived booking field", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, `"comment":""`, `"comment":"","hasEndtime":true`, 1)}}, "1.booking"},
		{"invalid utf8", []testEntry{{"1.user", strings.Replace(user, "alice", string([]byte{0xff}), 1)}}, "1.user"},
		{"unpaired high surrogate", []testEntry{{"1.user", strings.Replace(user, "alice", `\ud800`, 1)}}, "1.user"},
		{"unpaired low surrogate", []testEntry{{"1.user", strings.Replace(user, "alice", `\udc00`, 1)}}, "1.user"},
		{"trailing json", []testEntry{{"1.user", user + ` {}`}}, "1.user"},
		{"invalid json", []testEntry{{"1.user", user[:len(user)-1]}}, "1.user"},
		{"duplicate entry", []testEntry{{"1.user", user}, {"1.user", user}}, "1.user"},
		{"nonpositive id", []testEntry{{"0.user", strings.Replace(user, `"id":1`, `"id":0`, 1)}}, ""},
		{"id mismatch", []testEntry{{"2.user", user}}, "2.user"},
		{"missing id", []testEntry{{"1.user", strings.Replace(user, `"id":1,`, "", 1)}}, "1.user"},
		{"missing activity", []testEntry{{"1.booking", validBooking}}, "1.booking"},
		{"path", []testEntry{{"dir/1.user", user}}, ""},
		{"directory", []testEntry{{"folder/", ""}}, ""},
		{"unknown extension", []testEntry{{"1.unknown", user}}, ""},
		{"invalid date", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, "2024,2,29", "2023,2,29", 1)}}, "1.booking"},
		{"invalid time", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, "9,15,12", "9,15,60", 1)}}, "1.booking"},
		{"null time component", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, "9,15,12", "null,15,12", 1)}}, "1.booking"},
		{"null endtime component", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, "9,16,30", "9,null,30", 1)}}, "1.booking"},
		{"invalid nanoseconds", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, "9,15,12", "9,15,12,1000000000", 1)}}, "1.booking"},
		{"missing comment", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, `,"comment":""`, "", 1)}}, "1.booking"},
		{"null comment", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, `"comment":""`, `"comment":null`, 1)}}, "1.booking"},
		{"missing endtime", []testEntry{{"1.activity", validActivity}, {"1.booking", strings.Replace(validBooking, `,"endtime":[9,16,30]`, "", 1)}}, "1.booking"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Convert(testArchive(t, test.entries))
			if err == nil || !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("expected error and empty result, got %#v, %v", result, err)
			}
			if test.entry != "" && !strings.Contains(err.Error(), test.entry) {
				t.Errorf("error does not name entry %s: %v", test.entry, err)
			}
			for _, secret := range []string{"secret-password", "secret-question", "secret-answer", "user@example.invalid"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error contains confidential data")
				}
			}
		})
	}
}

func TestConvertReportsInvalidUTF8(t *testing.T) {
	input := testArchive(t, []testEntry{{"1.user", "{\"id\":1,\"username\":\"\xff\"}"}})
	_, err := Convert(input)
	if err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("expected UTF-8 error, got %v", err)
	}
}

func TestConvertPreservesValidSurrogatePairAndThreeElementTimes(t *testing.T) {
	entries := []testEntry{
		{"1.activity", `{"id":1,"user":"alice","projectName":"\ud83d\ude00","activityName":"","projectId":"","activityId":"","hidden":false}`},
		{"1.booking", `{"id":1,"user":"alice","bookingday":[2024,2,29],"starttime":[9,15,12],"endtime":[9,16,30],"activity":1,"comment":""}`},
	}
	result, err := Convert(testArchive(t, entries))
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	archive, err := zip.NewReader(bytes.NewReader(result.Archive), int64(len(result.Archive)))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var got struct {
		Activities []struct{ ProjectName string }        `json:"activities"`
		Bookings   []struct{ Starttime, Endtime string } `json:"bookings"`
	}
	if err := json.NewDecoder(reader).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Activities) != 1 || got.Activities[0].ProjectName != "\U0001f600" || len(got.Bookings) != 1 || got.Bookings[0].Starttime != "09:15" || got.Bookings[0].Endtime != "09:16" {
		t.Fatalf("incorrect decoded values: %#v", got)
	}
}

func TestConvertBookingTimeOrderBeforeTruncation(t *testing.T) {
	const activity = `{"id":1,"user":"alice","projectName":"","activityName":"","projectId":"","activityId":"","hidden":false}`
	tests := []struct {
		name, start, end string
		valid            bool
	}{
		{"earlier minute", `[9,16]`, `[9,15,59,999999999]`, false},
		{"earlier second", `[9,15,30]`, `[9,15,29,999999999]`, false},
		{"earlier nanosecond", `[9,15,30,2]`, `[9,15,30,1]`, false},
		{"exactly equal", `[9,15,30,1]`, `[9,15,30,1]`, false},
		{"equal with omitted components", `[9,15]`, `[9,15,0,0]`, false},
		{"later second within minute", `[9,15,12]`, `[9,15,13]`, true},
		{"later nanosecond within minute", `[9,15,30,1]`, `[9,15,30,2]`, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			booking := `{"id":1,"user":"alice","bookingday":[2024,2,29],"starttime":` + test.start + `,"endtime":` + test.end + `,"activity":1,"comment":""}`
			result, err := Convert(testArchive(t, []testEntry{{"1.activity", activity}, {"1.booking", booking}}))
			if !test.valid {
				if err == nil || !reflect.DeepEqual(result, Result{}) || !strings.Contains(err.Error(), "1.booking") {
					t.Fatalf("invalid time order accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("valid time order rejected: %v", err)
			}
			archive, err := zip.NewReader(bytes.NewReader(result.Archive), int64(len(result.Archive)))
			if err != nil {
				t.Fatal(err)
			}
			reader, err := archive.File[0].Open()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			var converted document
			if err := json.NewDecoder(reader).Decode(&converted); err != nil {
				t.Fatal(err)
			}
			if len(converted.Bookings) != 1 || converted.Bookings[0].Starttime != "09:15" || converted.Bookings[0].Endtime == nil || *converted.Bookings[0].Endtime != "09:15" {
				t.Fatalf("unexpected truncated booking: %#v", converted.Bookings)
			}
		})
	}
}

func TestConvertZIPExtraFieldStructure(t *testing.T) {
	const content = `{"id":1,"username":"alice"}`
	for _, descriptor := range []bool{false, true} {
		for _, location := range []string{"local", "central"} {
			for _, test := range []struct {
				name   string
				length uint16
				valid  bool
			}{
				{"valid", 0, true},
				{"trailing three bytes", 1, false},
				{"trailing two bytes", 2, false},
				{"trailing one byte", 3, false},
				{"length exceeds remaining bytes", 5, false},
			} {
				t.Run(fmt.Sprintf("descriptor=%t/%s/%s", descriptor, location, test.name), func(t *testing.T) {
					var output bytes.Buffer
					writer := zip.NewWriter(&output)
					header := &zip.FileHeader{Name: "1.user", Method: zip.Store, Extra: []byte{0xfe, 0xca, 0, 0, 0x34, 0x12, 0, 0}}
					var entry io.Writer
					var err error
					if descriptor {
						entry, err = writer.CreateHeader(header)
					} else {
						header.CRC32 = crc32.ChecksumIEEE([]byte(content))
						header.CompressedSize64 = uint64(len(content))
						header.UncompressedSize64 = uint64(len(content))
						entry, err = writer.CreateRaw(header)
					}
					if err != nil {
						t.Fatal(err)
					}
					if _, err := io.WriteString(entry, content); err != nil {
						t.Fatal(err)
					}
					if err := writer.Close(); err != nil {
						t.Fatal(err)
					}
					input := output.Bytes()
					extraOffset := 30 + len(header.Name)
					if location == "central" {
						central := bytes.Index(input, []byte{'P', 'K', 1, 2})
						if central < 0 {
							t.Fatal("missing central directory")
						}
						extraOffset = central + 46 + len(header.Name)
					}
					binary.LittleEndian.PutUint16(input[extraOffset+2:], test.length)
					result, err := Convert(input)
					if test.valid && err != nil {
						t.Fatalf("valid extra fields rejected: %v", err)
					}
					if !test.valid && (err == nil || !reflect.DeepEqual(result, Result{})) {
						t.Fatalf("malformed extra fields accepted: %v", err)
					}
				})
			}
		}
	}
}

func TestConvertZIP64AndJavaExtraFields(t *testing.T) {
	const content = `{"id":1,"username":"alice"}`
	for _, location := range []string{"valid", "local", "central"} {
		t.Run(location, func(t *testing.T) {
			extra := []byte{0xfe, 0xca, 0, 0, 1, 0, 16, 0}
			extra = append(extra, make([]byte, 16)...)
			binary.LittleEndian.PutUint64(extra[8:], uint64(len(content)))
			binary.LittleEndian.PutUint64(extra[16:], uint64(len(content)))
			extra = append(extra, 0x34, 0x12, 0, 0)
			var output bytes.Buffer
			writer := zip.NewWriter(&output)
			entry, err := writer.CreateRaw(&zip.FileHeader{
				Name: "1.user", Method: zip.Store, Extra: extra,
				CRC32:            crc32.ChecksumIEEE([]byte(content)),
				CompressedSize64: uint64(len(content)), UncompressedSize64: uint64(len(content)),
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(entry, content); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			input := output.Bytes()
			central := bytes.Index(input, []byte{'P', 'K', 1, 2})
			if central < 0 {
				t.Fatal("missing central directory")
			}
			binary.LittleEndian.PutUint32(input[18:], ^uint32(0))
			binary.LittleEndian.PutUint32(input[22:], ^uint32(0))
			binary.LittleEndian.PutUint32(input[central+20:], ^uint32(0))
			binary.LittleEndian.PutUint32(input[central+24:], ^uint32(0))
			if location == "local" {
				binary.LittleEndian.PutUint16(input[30+len("1.user")+26:], 1)
			} else if location == "central" {
				binary.LittleEndian.PutUint16(input[central+46+len("1.user")+26:], 1)
			}
			result, err := Convert(input)
			if location == "valid" {
				if err != nil {
					t.Fatalf("valid ZIP64 and Java extra fields rejected: %v", err)
				}
			} else if err == nil || !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("malformed field after ZIP64 accepted: %v", err)
			}
		})
	}
}

func TestConvertRejectsArchiveLimitsAndCorruption(t *testing.T) {
	t.Run("output JSON size", func(t *testing.T) {
		activity := `{"id":1,"user":"alice","projectName":"` + strings.Repeat("<", 3*1024*1024) + `","activityName":"","projectId":"","activityId":"","hidden":false}`
		result, err := Convert(testArchive(t, []testEntry{{"1.activity", activity}}))
		if err == nil || !reflect.DeepEqual(result, Result{}) {
			t.Fatalf("oversized output accepted: %v", err)
		}
	})
	t.Run("archive size", func(t *testing.T) {
		result, err := Convert(make([]byte, api.MaxRestoreBytes+1))
		if err == nil || !reflect.DeepEqual(result, Result{}) {
			t.Fatal("oversized archive accepted")
		}
	})
	t.Run("uncompressed size", func(t *testing.T) {
		input := testArchive(t, []testEntry{{"1.user", strings.Repeat("a", int(api.MaxRestoreBytes)+1)}})
		result, err := Convert(input)
		if err == nil || !strings.Contains(err.Error(), "1.user") || !reflect.DeepEqual(result, Result{}) {
			t.Fatalf("oversized entry accepted: %v", err)
		}
	})
	t.Run("total uncompressed size", func(t *testing.T) {
		padding := strings.Repeat(" ", int(api.MaxRestoreBytes)/2)
		input := testArchive(t, []testEntry{{"1.user", `{"id":1,"username":"alice"}` + padding}, {"2.user", `{"id":2,"username":"alice"}` + padding}})
		result, err := Convert(input)
		if err == nil || !strings.Contains(err.Error(), "2.user") || !reflect.DeepEqual(result, Result{}) {
			t.Fatalf("oversized total accepted: %v", err)
		}
	})
	t.Run("record count", func(t *testing.T) {
		entries := make([]testEntry, 100001)
		for index := range entries {
			id := strconv.Itoa(index + 1)
			entries[index] = testEntry{id + ".user", `{"id":` + id + `,"username":"alice"}`}
		}
		result, err := Convert(testArchive(t, entries))
		if err == nil || !strings.Contains(err.Error(), "100001.user") || !reflect.DeepEqual(result, Result{}) {
			t.Fatalf("too many records accepted: %v", err)
		}
	})
	t.Run("invalid zip", func(t *testing.T) {
		result, err := Convert([]byte("not a zip"))
		if err == nil || !reflect.DeepEqual(result, Result{}) {
			t.Fatal("invalid archive accepted")
		}
	})
	t.Run("bad crc", func(t *testing.T) {
		input := testArchive(t, []testEntry{{"1.user", `{"id":1,"username":"alice"}`}})
		index := bytes.Index(input, []byte{'P', 'K', 1, 2})
		if index < 0 {
			t.Fatal("missing central directory")
		}
		input[index+16] ^= 0xff
		result, err := Convert(input)
		if err == nil || !strings.Contains(err.Error(), "1.user") || !reflect.DeepEqual(result, Result{}) {
			t.Fatalf("bad CRC accepted: %v", err)
		}
	})
}

func TestConvertRejectsHiddenLocalUser(t *testing.T) {
	input := testArchive(t, []testEntry{
		{"1.user", `{"id":1,"username":"alice"}`},
		{"2.user", `{"id":2,"username":"bob"}`},
	})
	central := bytes.Index(input, []byte{'P', 'K', 1, 2})
	end := bytes.LastIndex(input, []byte{'P', 'K', 5, 6})
	if central < 0 || end < 0 {
		t.Fatal("missing central directory")
	}
	firstLength := 46 + int(binary.LittleEndian.Uint16(input[central+28:])) + int(binary.LittleEndian.Uint16(input[central+30:])) + int(binary.LittleEndian.Uint16(input[central+32:]))
	second := central + firstLength
	input = append(input[:second], input[end:]...)
	end = second
	binary.LittleEndian.PutUint16(input[end+8:], 1)
	binary.LittleEndian.PutUint16(input[end+10:], 1)
	binary.LittleEndian.PutUint32(input[end+12:], uint32(firstLength))
	result, err := Convert(input)
	if err == nil || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("hidden second user accepted: %#v, %v", result, err)
	}
	if !strings.Contains(err.Error(), "2.user") || strings.Contains(err.Error(), "bob") {
		t.Fatalf("hidden entry not safely identified: %v", err)
	}
}

func TestConvertRejectsHiddenLocalUserInDirectory(t *testing.T) {
	input := testArchive(t, []testEntry{{"1.user", `{"id":1,"username":"alice"}`}})
	hidden := testArchive(t, []testEntry{{"2.user", `{"id":2,"username":"bob"}`}})
	hiddenEnd := bytes.Index(hidden, []byte{'P', 'K', 1, 2})
	end := bytes.LastIndex(input, []byte{'P', 'K', 5, 6})
	if hiddenEnd < 0 || end < 0 {
		t.Fatal("missing central directory")
	}
	modified := append([]byte{}, input[:end]...)
	modified = append(modified, hidden[:hiddenEnd]...)
	modified = append(modified, input[end:]...)
	end += hiddenEnd
	binary.LittleEndian.PutUint32(modified[end+12:], binary.LittleEndian.Uint32(modified[end+12:])+uint32(hiddenEnd))
	result, err := Convert(modified)
	if err == nil || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("hidden entry in directory accepted: %v", err)
	}
}

func TestConvertRejectsMultiDiskZIPHeaders(t *testing.T) {
	original := testArchive(t, []testEntry{{"1.user", `{"id":1,"username":"alice"}`}})
	central := bytes.Index(original, []byte{'P', 'K', 1, 2})
	end := bytes.LastIndex(original, []byte{'P', 'K', 5, 6})
	if central < 0 || end < 0 {
		t.Fatal("missing central directory")
	}
	for _, test := range []struct {
		name   string
		offset int
	}{
		{"end disk", end + 4}, {"directory disk", end + 6},
		{"entries on disk", end + 8}, {"entry disk", central + 34},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := bytes.Clone(original)
			input[test.offset] ^= 1
			if result, err := Convert(input); err == nil || !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("inconsistent disk header accepted: %v", err)
			}
		})
	}
}

func TestConvertRejectsZeroStoredCRC(t *testing.T) {
	content := `{"id":1,"username":"alice"}`
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	entry, err := writer.CreateRaw(&zip.FileHeader{
		Name: "1.user", Method: zip.Store,
		CompressedSize64: uint64(len(content)), UncompressedSize64: uint64(len(content)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := Convert(output.Bytes())
	if err == nil || !strings.Contains(err.Error(), "1.user") || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("zero CRC accepted: %#v, %v", result, err)
	}
}

func TestConvertRejectsInconsistentLocalZIP(t *testing.T) {
	original := testArchive(t, []testEntry{{"1.user", `{"id":1,"username":"alice"}`}})
	for _, test := range []struct {
		name   string
		offset int
	}{
		{"version", 4}, {"flags", 6}, {"method", 8}, {"time", 10},
		{"date", 12}, {"crc", 14}, {"compressed size", 18},
		{"uncompressed size", 22}, {"name", 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := bytes.Clone(original)
			input[test.offset] ^= 1
			result, err := Convert(input)
			if err == nil || !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("inconsistent local header accepted: %v", err)
			}
			if !strings.Contains(err.Error(), "1.user") {
				t.Fatalf("error missing safe entry name: %v", err)
			}
		})
	}
	t.Run("descriptor", func(t *testing.T) {
		input := bytes.Clone(original)
		descriptor := bytes.Index(input, []byte{'P', 'K', 7, 8})
		if descriptor < 0 {
			t.Fatal("missing data descriptor")
		}
		input[descriptor+8] ^= 1
		if _, err := Convert(input); err == nil || !strings.Contains(err.Error(), "1.user") {
			t.Fatalf("invalid descriptor accepted: %v", err)
		}
	})
	t.Run("sensitive name", func(t *testing.T) {
		input := testArchive(t, []testEntry{{"secret-password", `{}`}})
		input[8] ^= 1
		if _, err := Convert(input); err == nil || strings.Contains(err.Error(), "secret-password") {
			t.Fatalf("unsafe entry name leaked or accepted: %v", err)
		}
	})
}

func TestConvertJSONExpansionDoesNotAllocateExpandedOutput(t *testing.T) {
	activity := `{"id":1,"user":"alice","projectName":"` + strings.Repeat("<", 3*1024*1024) + `","activityName":"","projectId":"","activityId":"","hidden":false}`
	input := testArchive(t, []testEntry{{"1.activity", activity}})
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	result, err := Convert(input)
	runtime.ReadMemStats(&after)
	if err == nil || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("oversized encoded JSON accepted: %v", err)
	}
	allocated := after.TotalAlloc - before.TotalAlloc
	if allocated > 60*1024*1024 {
		t.Fatalf("oversized JSON allocated %d bytes", allocated)
	}
}

func TestEncodedDocumentSizeMatchesJSON(t *testing.T) {
	end := "10:05"
	allBytes := make([]byte, 128)
	for index := range allBytes {
		allBytes[index] = byte(index)
	}
	values := []document{
		{Version: 1, Activities: []activity{}, Bookings: []booking{}},
		{Version: 1, Activities: []activity{{ID: 1, ProjectName: string(allBytes), ActivityName: "\u2028\u2029\U0001f600", Hidden: true}, {ID: 9223372036854775807}}, Bookings: []booking{{ID: 1, Bookingday: "2024-01-01", Starttime: "10:00", Endtime: &end, Activity: 1, Comment: "<&>\n"}, {ID: 2, Activity: 1}}},
	}
	for _, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := encodedDocumentSize(value), int64(len(encoded)+1); got != want {
			t.Errorf("encoded size = %d, want %d", got, want)
		}
	}
}

func TestConvertJSONEncodedSizeBoundary(t *testing.T) {
	const outputPrefix = `{"version":1,"activities":[{"id":1,"projectName":"`
	const outputSuffix = "\",\"activityName\":\"\",\"projectId\":\"\",\"activityId\":\"\",\"hidden\":false}],\"bookings\":[]}\n"
	available := int(api.MaxRestoreBytes) - len(outputPrefix) - len(outputSuffix)
	project := strings.Repeat("<", available/6) + strings.Repeat("a", available%6)
	for _, test := range []struct {
		name, extra string
		accepted    bool
	}{
		{"exact limit", "", true}, {"one byte over", "a", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			content := `{"id":1,"user":"alice","projectName":"` + project + test.extra + `","activityName":"","projectId":"","activityId":"","hidden":false}`
			result, err := Convert(testArchive(t, []testEntry{{"1.activity", content}}))
			if test.accepted {
				if err != nil || result.Activities != 1 {
					t.Fatalf("boundary rejected: %v", err)
				}
			} else if err == nil || !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("oversized JSON accepted: %v", err)
			}
		})
	}
}

func TestConvertRejectsTrailingCompressedBytes(t *testing.T) {
	input := testArchive(t, []testEntry{{"1.user", `{"id":1,"username":"alice"}`}})
	descriptor := bytes.Index(input, []byte{'P', 'K', 7, 8})
	central := bytes.Index(input, []byte{'P', 'K', 1, 2})
	end := bytes.LastIndex(input, []byte{'P', 'K', 5, 6})
	if descriptor < 0 || central < 0 || end < 0 {
		t.Fatal("missing ZIP structure")
	}
	input = append(input, 0)
	copy(input[descriptor+1:], input[descriptor:])
	input[descriptor] = 0x42
	descriptor++
	central++
	end++
	binary.LittleEndian.PutUint32(input[descriptor+8:], binary.LittleEndian.Uint32(input[descriptor+8:])+1)
	binary.LittleEndian.PutUint32(input[central+20:], binary.LittleEndian.Uint32(input[central+20:])+1)
	binary.LittleEndian.PutUint32(input[end+16:], uint32(central))
	result, err := Convert(input)
	if err == nil || !strings.Contains(err.Error(), "1.user") || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("trailing compressed byte accepted: %v", err)
	}
}

func TestConvertAcceptsZIPVariants(t *testing.T) {
	const content = `{"id":1,"username":"alice"}`
	t.Run("stored without descriptor", func(t *testing.T) {
		var output bytes.Buffer
		writer := zip.NewWriter(&output)
		entry, err := writer.CreateRaw(&zip.FileHeader{Name: "1.user", Method: zip.Store, CRC32: crc32.ChecksumIEEE([]byte(content)), CompressedSize64: uint64(len(content)), UncompressedSize64: uint64(len(content))})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, content); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := Convert(output.Bytes()); err != nil {
			t.Fatalf("stored entry: %v", err)
		}
	})
	for _, variant := range []struct {
		name             string
		signature, zip64 bool
	}{
		{"without signature", false, false},
		{"zip64 with signature", true, true},
		{"zip64 without signature", false, true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			input := testArchive(t, []testEntry{{"1.user", content}})
			descriptor := bytes.Index(input, []byte{'P', 'K', 7, 8})
			central := bytes.Index(input, []byte{'P', 'K', 1, 2})
			end := bytes.LastIndex(input, []byte{'P', 'K', 5, 6})
			if descriptor < 0 || central < 0 || end < 0 {
				t.Fatal("missing ZIP structure")
			}
			crc := binary.LittleEndian.Uint32(input[descriptor+4:])
			compressed := binary.LittleEndian.Uint32(input[descriptor+8:])
			uncompressed := binary.LittleEndian.Uint32(input[descriptor+12:])
			length := 12
			if variant.signature {
				length += 4
			}
			if variant.zip64 {
				length += 8
			}
			replacement := make([]byte, length)
			position := 0
			if variant.signature {
				binary.LittleEndian.PutUint32(replacement, 0x08074b50)
				position += 4
			}
			binary.LittleEndian.PutUint32(replacement[position:], crc)
			position += 4
			if variant.zip64 {
				binary.LittleEndian.PutUint64(replacement[position:], uint64(compressed))
				binary.LittleEndian.PutUint64(replacement[position+8:], uint64(uncompressed))
			} else {
				binary.LittleEndian.PutUint32(replacement[position:], compressed)
				binary.LittleEndian.PutUint32(replacement[position+4:], uncompressed)
			}
			modified := append([]byte{}, input[:descriptor]...)
			modified = append(modified, replacement...)
			modified = append(modified, input[descriptor+16:]...)
			newEnd := end + length - 16
			binary.LittleEndian.PutUint32(modified[newEnd+16:], uint32(central+length-16))
			if _, err := Convert(modified); err != nil {
				t.Fatalf("descriptor variant: %v", err)
			}
		})
	}
}

func TestLegacyFixtureSerialization(t *testing.T) {
	expected := map[string]string{
		"1.activity": `{"id":1,"user":"alice","projectName":"Apollo","activityName":"Design","projectId":"P-100","activityId":"A-1","hidden":false}`,
		"2.activity": `{"id":2,"user":"alice","projectName":"Apollo","activityName":"Archive","projectId":"P-100","activityId":"A-2","hidden":true}`,
		"1.booking":  `{"id":1,"user":"alice","bookingday":[2024,2,29],"starttime":[9,15,12,123456789],"endtime":[9,15,58,987654321],"activity":1,"comment":""}`,
		"2.booking":  `{"id":2,"user":"alice","bookingday":[2024,3,1],"starttime":[14,30],"endtime":null,"activity":2,"comment":"\u00dcberpr\u00fcfung \u2013 \u6771\u4eac"}`,
		"1.user":     `{"id":1,"username":"alice"}`,
	}

	archive, err := zip.OpenReader("testdata/legacy-single-user.zip")
	if err != nil {
		t.Fatalf("open legacy fixture: %v", err)
	}
	defer archive.Close()

	seen := make(map[string]bool)
	for _, entry := range archive.File {
		wantJSON, ok := expected[entry.Name]
		if !ok || seen[entry.Name] {
			t.Errorf("unexpected or duplicate archive entry %q", entry.Name)
			continue
		}
		seen[entry.Name] = true
		if !entry.Mode().IsRegular() {
			t.Errorf("%s is not a regular file", entry.Name)
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatalf("open %s: %v", entry.Name, err)
		}
		content, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil || closeErr != nil {
			t.Fatalf("read %s: %v, close: %v", entry.Name, readErr, closeErr)
		}
		if !utf8.Valid(content) {
			t.Errorf("%s is not UTF-8", entry.Name)
			continue
		}

		var got, want map[string]any
		if err := json.Unmarshal(content, &got); err != nil {
			t.Errorf("invalid JSON in %s: %v", entry.Name, err)
			continue
		}
		if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
			t.Fatalf("invalid test expectation for %s: %v", entry.Name, err)
		}
		for key, value := range want {
			actual, exists := got[key]
			if !exists || !reflect.DeepEqual(actual, value) {
				t.Errorf("%s: missing or incorrect field %q", entry.Name, key)
			}
		}
		for key := range got {
			if _, exists := want[key]; !exists {
				t.Errorf("%s: unexpected field %q", entry.Name, key)
			}
		}
	}
	for name := range expected {
		if !seen[name] {
			t.Errorf("missing archive entry %q", name)
		}
	}
}

func TestSyntheticLegacyBookingWithSeconds(t *testing.T) {
	const input = `{"id":1,"user":"dummy","bookingday":[2024,2,29],"starttime":[9,15,12],"endtime":[9,16,30],"activity":1,"comment":""}`
	var booking struct {
		ID         int    `json:"id"`
		User       string `json:"user"`
		BookingDay []int  `json:"bookingday"`
		StartTime  []int  `json:"starttime"`
		EndTime    []int  `json:"endtime"`
		Activity   int    `json:"activity"`
		Comment    string `json:"comment"`
	}
	if err := json.Unmarshal([]byte(input), &booking); err != nil {
		t.Fatalf("decode synthetic legacy booking: %v", err)
	}
	if !reflect.DeepEqual(booking.StartTime, []int{9, 15, 12}) ||
		!reflect.DeepEqual(booking.EndTime, []int{9, 16, 30}) {
		t.Errorf("unexpected time arrays: start=%v end=%v", booking.StartTime, booking.EndTime)
	}
}
