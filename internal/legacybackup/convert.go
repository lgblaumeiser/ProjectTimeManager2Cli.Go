package legacybackup

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
)

const maxRecords = 100000

type Result struct {
	Archive    []byte
	Activities int
	Bookings   int
}

type activity struct {
	ID           int64  `json:"id"`
	ProjectName  string `json:"projectName"`
	ActivityName string `json:"activityName"`
	ProjectID    string `json:"projectId"`
	ActivityID   string `json:"activityId"`
	Hidden       bool   `json:"hidden"`
}

type booking struct {
	ID         int64   `json:"id"`
	Bookingday string  `json:"bookingday"`
	Starttime  string  `json:"starttime"`
	Endtime    *string `json:"endtime,omitempty"`
	Activity   int64   `json:"activity"`
	Comment    string  `json:"comment"`
}

type document struct {
	Version    int        `json:"version"`
	Activities []activity `json:"activities"`
	Bookings   []booking  `json:"bookings"`
}

type limitedWriter struct {
	writer io.Writer
	left   int64
}

func (limit *limitedWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > limit.left {
		return 0, errors.New("size limit exceeded")
	}
	written, err := limit.writer.Write(data)
	limit.left -= int64(written)
	return written, err
}

func Convert(input []byte) (Result, error) {
	if int64(len(input)) > api.MaxRestoreBytes {
		return Result{}, errors.New("input archive exceeds size limit")
	}
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		return Result{}, errors.New("invalid input archive")
	}
	if len(archive.File) > 3*maxRecords {
		return Result{}, errors.New("too many archive entries")
	}
	if err := validateLocalZIP(input, archive); err != nil {
		return Result{}, err
	}
	result := document{Version: 1, Activities: []activity{}, Bookings: []booking{}}
	seen := make(map[string]bool)
	counts := make(map[string]int)
	var username string
	var total int64
	for _, entry := range archive.File {
		parts := strings.Split(entry.Name, ".")
		if len(parts) != 2 || (parts[1] != "activity" && parts[1] != "booking" && parts[1] != "user") || !entry.Mode().IsRegular() {
			return Result{}, errors.New("invalid archive entry")
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != parts[0] {
			return Result{}, errors.New("invalid archive entry name")
		}
		if seen[entry.Name] {
			return Result{}, fmt.Errorf("%s: duplicate entry", entry.Name)
		}
		seen[entry.Name] = true
		counts[parts[1]]++
		if counts[parts[1]] > maxRecords {
			return Result{}, fmt.Errorf("%s: too many records", entry.Name)
		}
		if entry.UncompressedSize64 > uint64(api.MaxRestoreBytes) || entry.UncompressedSize64 > uint64(api.MaxRestoreBytes-total) {
			return Result{}, fmt.Errorf("%s: uncompressed size limit exceeded", entry.Name)
		}
		offset, err := entry.DataOffset()
		if err != nil || entry.Flags&0x41 != 0 {
			return Result{}, fmt.Errorf("%s: cannot open entry", entry.Name)
		}
		source := bytes.NewReader(input[int(offset) : int(offset)+int(entry.CompressedSize64)])
		var reader io.ReadCloser
		switch entry.Method {
		case zip.Store:
			reader = io.NopCloser(source)
		case zip.Deflate:
			reader = flate.NewReader(source)
		default:
			return Result{}, fmt.Errorf("%s: unsupported compression", entry.Name)
		}
		content, readErr := io.ReadAll(io.LimitReader(reader, api.MaxRestoreBytes-total+1))
		closeErr := reader.Close()
		if readErr != nil || closeErr != nil || source.Len() != 0 || uint64(len(content)) != entry.UncompressedSize64 {
			return Result{}, fmt.Errorf("%s: cannot read entry", entry.Name)
		}
		if crc32.ChecksumIEEE(content) != entry.CRC32 {
			return Result{}, fmt.Errorf("%s: invalid CRC", entry.Name)
		}
		total += int64(len(content))
		if total > api.MaxRestoreBytes {
			return Result{}, fmt.Errorf("%s: uncompressed size limit exceeded", entry.Name)
		}
		if !utf8.Valid(content) {
			return Result{}, fmt.Errorf("%s: invalid UTF-8", entry.Name)
		}
		fields, err := objectFields(content)
		if err != nil {
			return Result{}, fmt.Errorf("%s: invalid JSON", entry.Name)
		}
		var recordID int64
		var user string
		userField := "user"
		if parts[1] == "user" {
			userField = "username"
		}
		if get(fields, "id", &recordID) != nil || recordID != id || get(fields, userField, &user) != nil || strings.TrimSpace(user) == "" {
			return Result{}, fmt.Errorf("%s: invalid id or user", entry.Name)
		}
		if username != "" && username != user {
			return Result{}, fmt.Errorf("%s: multiple users", entry.Name)
		}
		username = user
		switch parts[1] {
		case "activity":
			value := activity{ID: id}
			if get(fields, "projectName", &value.ProjectName) != nil || get(fields, "activityName", &value.ActivityName) != nil || get(fields, "projectId", &value.ProjectID) != nil || get(fields, "activityId", &value.ActivityID) != nil || get(fields, "hidden", &value.Hidden) != nil {
				return Result{}, fmt.Errorf("%s: invalid activity fields", entry.Name)
			}
			result.Activities = append(result.Activities, value)
		case "booking":
			value := booking{ID: id}
			var day, start legacyNumbers
			if get(fields, "bookingday", &day) != nil || get(fields, "starttime", &start) != nil || get(fields, "activity", &value.Activity) != nil || value.Activity <= 0 || get(fields, "comment", &value.Comment) != nil {
				return Result{}, fmt.Errorf("%s: invalid booking fields", entry.Name)
			}
			value.Bookingday, err = parseDate(day)
			if err == nil {
				value.Starttime, err = parseTime(start)
			}
			end, exists := fields["endtime"]
			delete(fields, "endtime")
			if !exists {
				err = errors.New("missing endtime")
			} else if !bytes.Equal(end, []byte("null")) {
				var values legacyNumbers
				if json.Unmarshal(end, &values) != nil {
					err = errors.New("invalid endtime")
				} else if parsed, parseErr := parseTime(values); parseErr != nil {
					err = parseErr
				} else if err == nil && !timeBefore(start, values) {
					err = errors.New("endtime must be after starttime")
				} else {
					value.Endtime = &parsed
				}
			}
			if err != nil {
				return Result{}, fmt.Errorf("%s: invalid date or time", entry.Name)
			}
			result.Bookings = append(result.Bookings, value)
		case "user":
			for _, field := range []string{"password", "email", "question", "answer"} {
				if _, ok := fields[field]; ok {
					var value string
					if get(fields, field, &value) != nil {
						return Result{}, fmt.Errorf("%s: invalid user fields", entry.Name)
					}
				}
			}
			if _, ok := fields["admin"]; ok {
				var value bool
				if get(fields, "admin", &value) != nil {
					return Result{}, fmt.Errorf("%s: invalid user fields", entry.Name)
				}
			}
		}
		if len(fields) != 0 {
			return Result{}, fmt.Errorf("%s: unknown fields", entry.Name)
		}
	}
	sort.Slice(result.Activities, func(left, right int) bool { return result.Activities[left].ID < result.Activities[right].ID })
	sort.Slice(result.Bookings, func(left, right int) bool { return result.Bookings[left].ID < result.Bookings[right].ID })
	activityIDs := make(map[int64]bool, len(result.Activities))
	for _, value := range result.Activities {
		activityIDs[value.ID] = true
	}
	for _, value := range result.Bookings {
		if !activityIDs[value.Activity] {
			return Result{}, fmt.Errorf("%d.booking: activity reference not found", value.ID)
		}
	}
	if encodedDocumentSize(result) > api.MaxRestoreBytes {
		return Result{}, errors.New("converted archive exceeds size limit or cannot be encoded")
	}
	var output bytes.Buffer
	archiveWriter := zip.NewWriter(&limitedWriter{writer: &output, left: api.MaxRestoreBytes})
	file, err := archiveWriter.Create("backup.json")
	if err == nil {
		err = json.NewEncoder(&limitedWriter{writer: file, left: api.MaxRestoreBytes}).Encode(result)
	}
	if err == nil {
		err = archiveWriter.Close()
	}
	if err != nil {
		return Result{}, errors.New("converted archive exceeds size limit or cannot be encoded")
	}
	if err := api.ValidateRestoreArchive(output.Bytes()); err != nil {
		return Result{}, errors.New("converted archive failed restore validation")
	}
	return Result{Archive: output.Bytes(), Activities: len(result.Activities), Bookings: len(result.Bookings)}, nil
}

func encodedDocumentSize(value document) int64 {
	size := int64(len(`{"version":1,"activities":[`) + len(`],"bookings":[`) + len("]}\n"))
	integerSize := func(number int64) int64 {
		var buffer [20]byte
		return int64(len(strconv.AppendInt(buffer[:0], number, 10)))
	}
	for index, item := range value.Activities {
		if index > 0 {
			size++
		}
		size += int64(len(`{"id":`) + len(`,"projectName":`) + len(`,"activityName":`) + len(`,"projectId":`) + len(`,"activityId":`) + len(`,"hidden":`) + len(`}`))
		size += integerSize(item.ID) + encodedStringSize(item.ProjectName) + encodedStringSize(item.ActivityName) + encodedStringSize(item.ProjectID) + encodedStringSize(item.ActivityID)
		if item.Hidden {
			size += 4
		} else {
			size += 5
		}
	}
	for index, item := range value.Bookings {
		if index > 0 {
			size++
		}
		size += int64(len(`{"id":`) + len(`,"bookingday":`) + len(`,"starttime":`) + len(`,"activity":`) + len(`,"comment":`) + len(`}`))
		size += integerSize(item.ID) + integerSize(item.Activity) + encodedStringSize(item.Bookingday) + encodedStringSize(item.Starttime) + encodedStringSize(item.Comment)
		if item.Endtime != nil {
			size += int64(len(`,"endtime":`)) + encodedStringSize(*item.Endtime)
		}
	}
	return size
}

func encodedStringSize(value string) int64 {
	size := int64(2)
	for index := 0; index < len(value); {
		character := value[index]
		if character < utf8.RuneSelf {
			switch character {
			case '\\', '"', '\b', '\f', '\n', '\r', '\t':
				size += 2
			case '<', '>', '&':
				size += 6
			default:
				if character < 0x20 {
					size += 6
				} else {
					size++
				}
			}
			index++
			continue
		}
		characterRune, width := utf8.DecodeRuneInString(value[index:])
		if characterRune == utf8.RuneError && width == 1 || characterRune == '\u2028' || characterRune == '\u2029' {
			size += 6
		} else {
			size += int64(width)
		}
		index += width
	}
	return size
}

func validEntryName(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) != 2 || (parts[1] != "activity" && parts[1] != "booking" && parts[1] != "user") {
		return false
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == parts[0]
}

func localZIPError(entry *zip.File) error {
	if entry != nil {
		return localZIPNameError(entry.Name)
	}
	return errors.New("invalid local ZIP structure")
}

func localZIPNameError(name string) error {
	if validEntryName(name) {
		return fmt.Errorf("%s: invalid local ZIP structure", name)
	}
	return errors.New("invalid local ZIP structure")
}

func validateLocalZIP(input []byte, archive *zip.Reader) error {
	directory, directoryEnd, err := zipDirectoryBounds(input, len(archive.File))
	if err != nil {
		return err
	}
	position := directory
	for index := 0; index < len(archive.File); index++ {
		if directoryEnd-position < 46 || binary.LittleEndian.Uint32(input[position:]) != 0x02014b50 {
			return errors.New("invalid ZIP directory structure")
		}
		header := input[position:]
		if binary.LittleEndian.Uint16(header[34:]) != 0 {
			return localZIPError(archive.File[index])
		}
		nameLength := int(binary.LittleEndian.Uint16(header[28:]))
		extraLength := int(binary.LittleEndian.Uint16(header[30:]))
		length := 46 + nameLength + extraLength + int(binary.LittleEndian.Uint16(header[32:]))
		if length > directoryEnd-position {
			return localZIPError(archive.File[index])
		}
		if !validZIPExtra(header[46+nameLength : 46+nameLength+extraLength]) {
			return localZIPError(archive.File[index])
		}
		position += length
	}
	if position != directoryEnd {
		return errors.New("invalid ZIP directory structure")
	}
	entries := make(map[int64]*zip.File, len(archive.File))
	for _, entry := range archive.File {
		offset, err := entry.DataOffset()
		if err != nil || offset < 0 || offset > int64(directory) || entries[offset] != nil {
			return localZIPError(entry)
		}
		entries[offset] = entry
	}
	position = 0
	for position < directory {
		if directory-position < 30 || binary.LittleEndian.Uint32(input[position:]) != 0x04034b50 {
			return localZIPError(nil)
		}
		header := input[position:]
		nameLength := int(binary.LittleEndian.Uint16(header[26:]))
		extraLength := int(binary.LittleEndian.Uint16(header[28:]))
		dataOffset := position + 30 + nameLength + extraLength
		if dataOffset > directory {
			return localZIPError(nil)
		}
		entry := entries[int64(dataOffset)]
		if entry == nil {
			return localZIPNameError(string(header[30 : 30+nameLength]))
		}
		delete(entries, int64(dataOffset))
		if !validZIPExtra(header[30+nameLength : dataOffset-position]) {
			return localZIPError(entry)
		}
		flags := binary.LittleEndian.Uint16(header[6:])
		if string(header[30:30+nameLength]) != entry.Name || flags != entry.Flags ||
			binary.LittleEndian.Uint16(header[4:]) != entry.ReaderVersion ||
			binary.LittleEndian.Uint16(header[8:]) != entry.Method ||
			binary.LittleEndian.Uint16(header[10:]) != entry.ModifiedTime ||
			binary.LittleEndian.Uint16(header[12:]) != entry.ModifiedDate ||
			entry.CompressedSize64 > uint64(directory-dataOffset) {
			return localZIPError(entry)
		}
		localCRC := binary.LittleEndian.Uint32(header[14:])
		compressed := binary.LittleEndian.Uint32(header[18:])
		uncompressed := binary.LittleEndian.Uint32(header[22:])
		if flags&8 == 0 {
			if localCRC != entry.CRC32 || !localZIPSizeMatches(compressed, uncompressed, header[30+nameLength:dataOffset-position], entry) {
				return localZIPError(entry)
			}
		} else if (localCRC != 0 && localCRC != entry.CRC32) ||
			(compressed != 0 && compressed != ^uint32(0) && uint64(compressed) != entry.CompressedSize64) ||
			(uncompressed != 0 && uncompressed != ^uint32(0) && uint64(uncompressed) != entry.UncompressedSize64) {
			return localZIPError(entry)
		}
		position = dataOffset + int(entry.CompressedSize64)
		if flags&8 != 0 {
			position = descriptorEnd(input, position, directory, entry)
			if position < 0 {
				return localZIPError(entry)
			}
		}
	}
	if position != directory || len(entries) != 0 {
		return localZIPError(nil)
	}
	return nil
}

func validZIPExtra(extra []byte) bool {
	for len(extra) > 0 {
		if len(extra) < 4 {
			return false
		}
		length := int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if length > len(extra) {
			return false
		}
		extra = extra[length:]
	}
	return true
}

func localZIPSizeMatches(compressed, uncompressed uint32, extra []byte, entry *zip.File) bool {
	compressed64, uncompressed64 := uint64(compressed), uint64(uncompressed)
	if compressed == ^uint32(0) || uncompressed == ^uint32(0) {
		for len(extra) >= 4 {
			kind, length := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
			extra = extra[4:]
			if length > len(extra) {
				return false
			}
			if kind == 1 {
				value := extra[:length]
				if uncompressed == ^uint32(0) {
					if len(value) < 8 {
						return false
					}
					uncompressed64, value = binary.LittleEndian.Uint64(value), value[8:]
				}
				if compressed == ^uint32(0) {
					if len(value) < 8 {
						return false
					}
					compressed64 = binary.LittleEndian.Uint64(value)
				}
				return compressed64 == entry.CompressedSize64 && uncompressed64 == entry.UncompressedSize64
			}
			extra = extra[length:]
		}
		return false
	}
	return compressed64 == entry.CompressedSize64 && uncompressed64 == entry.UncompressedSize64
}

func descriptorEnd(input []byte, start, directory int, entry *zip.File) int {
	for _, signature := range []bool{true, false} {
		position := start
		if signature {
			if directory-position < 4 || binary.LittleEndian.Uint32(input[position:]) != 0x08074b50 {
				continue
			}
			position += 4
		}
		for _, zip64 := range []bool{false, true} {
			length := 12
			if zip64 {
				length = 20
			}
			if directory-position < length || binary.LittleEndian.Uint32(input[position:]) != entry.CRC32 {
				continue
			}
			var compressed, uncompressed uint64
			if zip64 {
				compressed = binary.LittleEndian.Uint64(input[position+4:])
				uncompressed = binary.LittleEndian.Uint64(input[position+12:])
			} else {
				compressed = uint64(binary.LittleEndian.Uint32(input[position+4:]))
				uncompressed = uint64(binary.LittleEndian.Uint32(input[position+8:]))
			}
			end := position + length
			if compressed == entry.CompressedSize64 && uncompressed == entry.UncompressedSize64 &&
				(end == directory || (directory-end >= 4 && binary.LittleEndian.Uint32(input[end:]) == 0x04034b50)) {
				return end
			}
		}
	}
	return -1
}

func zipDirectoryBounds(input []byte, count int) (int, int, error) {
	invalid := errors.New("invalid ZIP directory structure")
	start := len(input) - 22 - 65535
	if start < 0 {
		start = 0
	}
	end := -1
	for position := len(input) - 22; position >= start; position-- {
		if binary.LittleEndian.Uint32(input[position:]) == 0x06054b50 && position+22+int(binary.LittleEndian.Uint16(input[position+20:])) == len(input) {
			end = position
			break
		}
	}
	if end < 0 {
		return 0, 0, invalid
	}
	if binary.LittleEndian.Uint16(input[end+4:]) != 0 || binary.LittleEndian.Uint16(input[end+6:]) != 0 ||
		binary.LittleEndian.Uint16(input[end+8:]) != binary.LittleEndian.Uint16(input[end+10:]) {
		return 0, 0, invalid
	}
	offset := uint64(binary.LittleEndian.Uint32(input[end+16:]))
	size := uint64(binary.LittleEndian.Uint32(input[end+12:]))
	directoryEnd := uint64(end)
	if offset == uint64(^uint32(0)) || size == uint64(^uint32(0)) || binary.LittleEndian.Uint16(input[end+10:]) == ^uint16(0) {
		if end < 20 || binary.LittleEndian.Uint32(input[end-20:]) != 0x07064b50 {
			return 0, 0, invalid
		}
		if binary.LittleEndian.Uint32(input[end-16:]) != 0 || binary.LittleEndian.Uint32(input[end-4:]) != 1 {
			return 0, 0, invalid
		}
		zip64Offset := binary.LittleEndian.Uint64(input[end-12:])
		if zip64Offset > uint64(end-20) || uint64(end-20)-zip64Offset < 56 {
			return 0, 0, invalid
		}
		record := input[int(zip64Offset) : end-20]
		if binary.LittleEndian.Uint32(record) != 0x06064b50 || binary.LittleEndian.Uint64(record[4:]) != uint64(len(record)-12) {
			return 0, 0, invalid
		}
		if binary.LittleEndian.Uint32(record[16:]) != 0 || binary.LittleEndian.Uint32(record[20:]) != 0 ||
			binary.LittleEndian.Uint64(record[24:]) != uint64(count) || binary.LittleEndian.Uint64(record[32:]) != uint64(count) {
			return 0, 0, invalid
		}
		size, offset = binary.LittleEndian.Uint64(record[40:]), binary.LittleEndian.Uint64(record[48:])
		directoryEnd = zip64Offset
	} else if int(binary.LittleEndian.Uint16(input[end+10:])) != count {
		return 0, 0, invalid
	}
	if offset > directoryEnd || size != directoryEnd-offset {
		return 0, 0, invalid
	}
	return int(offset), int(directoryEnd), nil
}

func objectFields(content []byte) (map[string]json.RawMessage, error) {
	if !validSurrogates(content) {
		return nil, errors.New("invalid Unicode escape")
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, errors.New("expected object")
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		if len(fields) == 7 {
			return nil, errors.New("too many fields")
		}
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok || fields[key] != nil {
			return nil, errors.New("duplicate or invalid key")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = value
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, errors.New("invalid object")
	}
	if _, err = decoder.Token(); err != io.EOF {
		return nil, errors.New("trailing data")
	}
	return fields, nil
}

func validSurrogates(content []byte) bool {
	inside := false
	for index := 0; index < len(content); index++ {
		if content[index] == '"' {
			inside = !inside
			continue
		}
		if !inside || content[index] != '\\' {
			continue
		}
		index++
		if index >= len(content) {
			return false
		}
		if content[index] != 'u' {
			continue
		}
		if index+4 >= len(content) {
			return false
		}
		value, err := strconv.ParseUint(string(content[index+1:index+5]), 16, 16)
		if err != nil {
			return false
		}
		index += 4
		if value >= 0xdc00 && value <= 0xdfff {
			return false
		}
		if value >= 0xd800 && value <= 0xdbff {
			if index+6 >= len(content) || content[index+1] != '\\' || content[index+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(content[index+3:index+7]), 16, 16)
			if err != nil || low < 0xdc00 || low > 0xdfff {
				return false
			}
			index += 6
		}
	}
	return true
}

func get(fields map[string]json.RawMessage, name string, value any) error {
	raw, ok := fields[name]
	delete(fields, name)
	if !ok || bytes.Equal(raw, []byte("null")) {
		return errors.New("missing field")
	}
	return json.Unmarshal(raw, value)
}

type legacyNumbers []int

func (values *legacyNumbers) UnmarshalJSON(content []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil || token != json.Delim('[') {
		return errors.New("expected array")
	}
	for decoder.More() {
		if len(*values) == 4 {
			return errors.New("too many array elements")
		}
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		number, ok := token.(json.Number)
		if !ok {
			return errors.New("expected integer")
		}
		value, err := strconv.ParseInt(string(number), 10, strconv.IntSize)
		if err != nil {
			return err
		}
		*values = append(*values, int(value))
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim(']') {
		return errors.New("invalid array")
	}
	return nil
}

func parseDate(values []int) (string, error) {
	if len(values) != 3 || values[0] < 1 || values[0] > 9999 || values[1] < 1 || values[1] > 12 || values[2] < 1 || values[2] > 31 {
		return "", errors.New("invalid date")
	}
	date := fmt.Sprintf("%04d-%02d-%02d", values[0], values[1], values[2])
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return "", err
	}
	return date, nil
}

func parseTime(values []int) (string, error) {
	if len(values) < 2 || len(values) > 4 || values[0] < 0 || values[0] > 23 || values[1] < 0 || values[1] > 59 || (len(values) > 2 && (values[2] < 0 || values[2] > 59)) || (len(values) > 3 && (values[3] < 0 || values[3] > 999999999)) {
		return "", errors.New("invalid time")
	}
	return fmt.Sprintf("%02d:%02d", values[0], values[1]), nil
}

func timeBefore(start, end []int) bool {
	var startComponents, endComponents [4]int
	copy(startComponents[:], start)
	copy(endComponents[:], end)
	for index := range startComponents {
		if startComponents[index] != endComponents[index] {
			return startComponents[index] < endComponents[index]
		}
	}
	return false
}
