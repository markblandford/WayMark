package tree

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"
)

// FileFormat is the WayMark file format's version (specs/tree-history,
// "Download a version or snapshot").
const FileFormat = 1

// FileInfo says what a WayMark file holds: a version or a snapshot, its
// number, when it was made and from where. Bookmarks and Folders are counted
// from the tree; a file's own counts are only ever informational.
type FileInfo struct {
	Kind      string // "version" or "snapshot"
	Number    int64
	CreatedAt time.Time
	From      string
	Bookmarks int
	Folders   int
}

// FileName is the download's name, such as waymark-version-42-2027-03-03.json.
func (f FileInfo) FileName() string {
	return fmt.Sprintf("waymark-%s-%d-%s.json", f.Kind, f.Number, f.CreatedAt.UTC().Format("2006-01-02"))
}

// Label describes the file for History once restored, such as
// "version 42 from Laptop Chrome, 3 Mar 2027".
func (f FileInfo) Label() string {
	what := f.Kind
	if f.Kind == "version" {
		what += " " + strconv.FormatInt(f.Number, 10)
	}
	if f.From != "" {
		what += " from " + f.From
	}
	if !f.CreatedAt.IsZero() {
		what += ", " + f.CreatedAt.UTC().Format("2 Jan 2006")
	}
	return what
}

type fileJSON struct {
	WayMark   int             `json:"waymark"`
	Kind      string          `json:"kind"`
	Number    int64           `json:"number"`
	CreatedAt string          `json:"createdAt"`
	From      string          `json:"from"`
	Bookmarks int             `json:"bookmarks"`
	Folders   int             `json:"folders"`
	Roots     json.RawMessage `json:"roots"`
}

// EncodeFile writes a WayMark file: the tree in the sync format and what it
// is, indented so it's readable in a text editor.
func EncodeFile(info FileInfo, roots Roots) ([]byte, error) {
	rj, err := json.Marshal(roots)
	if err != nil {
		return nil, err
	}
	bm, folders := roots.Counts()
	return json.MarshalIndent(fileJSON{
		WayMark: FileFormat, Kind: info.Kind, Number: info.Number,
		CreatedAt: info.CreatedAt.UTC().Format(time.RFC3339), From: info.From,
		Bookmarks: bm, Folders: folders, Roots: rj,
	}, "", "  ")
}

// notWayMark is the message for anything that isn't a WayMark file.
const notWayMark = "This isn't a WayMark file. Download one from History. " +
	"A browser's bookmarks file (.html) can be imported straight into the browser instead."

// DecodeFile reads and checks a WayMark file, with the same limits as a
// sync. Problems are *ValidationError with a message for the user.
func DecodeFile(r io.Reader) (FileInfo, Roots, error) {
	body, err := io.ReadAll(io.LimitReader(r, MaxBodyBytes+1))
	if err != nil {
		return FileInfo{}, Roots{}, err
	}
	if len(body) > MaxBodyBytes {
		return FileInfo{}, Roots{}, &ValidationError{Msg: "The file is larger than 10 MB."}
	}
	var f fileJSON
	if err := json.Unmarshal(body, &f); err != nil || f.WayMark == 0 {
		return FileInfo{}, Roots{}, &ValidationError{Msg: notWayMark}
	}
	if f.WayMark > FileFormat {
		return FileInfo{}, Roots{}, &ValidationError{Msg: "This file is from a newer version of WayMark."}
	}
	if len(bytes.TrimSpace(f.Roots)) == 0 || string(f.Roots) == "null" {
		return FileInfo{}, Roots{}, &ValidationError{Msg: "This WayMark file has no bookmarks in it."}
	}
	var roots Roots
	if err := decodeStrict(f.Roots, &roots); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			return FileInfo{}, Roots{}, ve
		}
		return FileInfo{}, Roots{}, &ValidationError{Msg: "The bookmarks in this file can't be read: " + err.Error()}
	}
	if err := roots.Validate(); err != nil {
		return FileInfo{}, Roots{}, err
	}
	info := FileInfo{Kind: f.Kind, Number: f.Number, From: f.From}
	if info.Kind != "snapshot" {
		info.Kind = "version"
	}
	info.CreatedAt, _ = time.Parse(time.RFC3339, f.CreatedAt) // zero if missing
	info.Bookmarks, info.Folders = roots.Counts()
	return info, roots, nil
}
