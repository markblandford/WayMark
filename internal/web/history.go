package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/tree"
)

var rootLabels = map[string]string{
	"toolbar": "Toolbar",
	"menu":    "Menu",
	"other":   "Other bookmarks",
	"mobile":  "Mobile",
}

type historyData struct {
	Versions       []tree.Version
	Snapshots      []tree.Snapshot
	SnapshotDevice string // set after restoring a snapshot
	Restored       int64  // set after a restore created a version
	RestoredFrom   int64
	AlreadyCurrent bool
	Pruned         bool   // some versions or snapshots were pruned
	RestoredFile   string // set after restoring a file: its description
	FileError      string // why an uploaded file was refused
}

func (s *server) history(w http.ResponseWriter, r *http.Request) {
	s.historyPage(w, r, http.StatusOK, "")
}

// historyPage renders History; fileError, if set, says why an upload was refused.
func (s *server) historyPage(w http.ResponseWriter, r *http.Request, status int, fileError string) {
	ctx, userID := r.Context(), currentUser(r).ID
	versions, err := s.Tree.List(ctx, userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	snapshots, err := s.Tree.Snapshots(ctx, userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	pruned, err := s.Tree.HasPruned(ctx, userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	q := r.URL.Query()
	d := historyData{Versions: versions, Snapshots: snapshots, AlreadyCurrent: q.Get("current") == "1", Pruned: pruned, FileError: fileError}
	d.Restored, _ = strconv.ParseInt(q.Get("restored"), 10, 64)
	d.RestoredFrom, _ = strconv.ParseInt(q.Get("from"), 10, 64)
	if id, err := strconv.ParseInt(q.Get("snapshot"), 10, 64); err == nil {
		// Only a snapshot of this user can name a device here.
		if info, err := s.Tree.SnapshotInfo(ctx, userID, id); err == nil {
			d.SnapshotDevice = info.DeviceName
		}
	}
	if q.Get("file") == "1" && d.Restored > 0 {
		if info, err := s.Tree.Info(ctx, userID, d.Restored); err == nil {
			d.RestoredFile = info.RestoredFromFile
		}
	}
	s.render(w, r, status, "history.html", "History", d)
}

type rootView struct {
	Label string
	Nodes []tree.Node
}

type versionData struct {
	Version tree.Version
	Roots   []rootView // non-empty roots only
}

func pathVersion(r *http.Request) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue("version"), 10, 64)
	return v, err == nil && v > 0
}

func (s *server) historyVersion(w http.ResponseWriter, r *http.Request) {
	n, ok := pathVersion(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	userID := currentUser(r).ID
	info, err := s.Tree.Info(r.Context(), userID, n)
	if errors.Is(err, tree.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	roots, err := s.Tree.Get(r.Context(), userID, n)
	if errors.Is(err, tree.ErrPruned) {
		s.pageError(w, r, http.StatusNotFound, "This version was pruned.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d := versionData{Version: info, Roots: rootViews(roots)}
	s.render(w, r, http.StatusOK, "history_version.html", "Version "+strconv.FormatInt(n, 10), d)
}

func (s *server) historyRestore(w http.ResponseWriter, r *http.Request) {
	from, ok := pathVersion(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	v, changed, err := s.Tree.Restore(r.Context(), currentUser(r).ID, from)
	switch {
	case errors.Is(err, tree.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such version.")
	case errors.Is(err, tree.ErrPruned):
		s.pageError(w, r, http.StatusNotFound, "This version was pruned.")
	case err != nil:
		s.serverError(w, r, err)
	case !changed:
		http.Redirect(w, r, "/history?current=1", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/history?restored="+strconv.FormatInt(v, 10)+"&from="+strconv.FormatInt(from, 10), http.StatusSeeOther)
	}
}

type snapshotData struct {
	Snapshot tree.Snapshot
	Roots    []rootView
}

func pathID64(r *http.Request) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return v, err == nil && v > 0
}

func rootViews(roots tree.Roots) []rootView {
	var out []rootView
	for _, name := range tree.RootNames() {
		if nodes := roots.Root(name); len(nodes) > 0 {
			out = append(out, rootView{Label: rootLabels[name], Nodes: nodes})
		}
	}
	return out
}

func (s *server) historySnapshot(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such snapshot.")
		return
	}
	userID := currentUser(r).ID
	info, err := s.Tree.SnapshotInfo(r.Context(), userID, id)
	if errors.Is(err, tree.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such snapshot.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	roots, err := s.Tree.GetSnapshot(r.Context(), userID, id)
	if errors.Is(err, tree.ErrPruned) {
		s.pageError(w, r, http.StatusNotFound, "This snapshot was pruned.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "history_snapshot.html", "Snapshot from "+info.DeviceName,
		snapshotData{Snapshot: info, Roots: rootViews(roots)})
}

func (s *server) historySnapshotRestore(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such snapshot.")
		return
	}
	v, changed, err := s.Tree.RestoreSnapshot(r.Context(), currentUser(r).ID, id)
	switch {
	case errors.Is(err, tree.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such snapshot.")
	case errors.Is(err, tree.ErrPruned):
		s.pageError(w, r, http.StatusNotFound, "This snapshot was pruned.")
	case err != nil:
		s.serverError(w, r, err)
	case !changed:
		http.Redirect(w, r, "/history?current=1", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/history?restored="+strconv.FormatInt(v, 10)+"&snapshot="+strconv.FormatInt(id, 10), http.StatusSeeOther)
	}
}

// isWebURL reports whether a bookmark URL should be rendered as a link.
// Everything else (javascript:, place:, chrome://, file:) is shown as text.
func isWebURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// sendFile answers with a WayMark file as a download.
func (s *server) sendFile(w http.ResponseWriter, r *http.Request, info tree.FileInfo, roots tree.Roots) {
	b, err := tree.EncodeFile(info, roots)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+info.FileName()+`"`)
	w.Write(b)
}

// historyDownload is GET /history/versions/{version}/download: the version as a
// WayMark file (specs/tree-history).
func (s *server) historyDownload(w http.ResponseWriter, r *http.Request) {
	n, ok := pathVersion(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	userID := currentUser(r).ID
	info, err := s.Tree.Info(r.Context(), userID, n)
	if errors.Is(err, tree.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	roots, err := s.Tree.Get(r.Context(), userID, n)
	if errors.Is(err, tree.ErrPruned) {
		s.pageError(w, r, http.StatusNotFound, "This version was pruned.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.sendFile(w, r, tree.FileInfo{Kind: "version", Number: n, CreatedAt: info.CreatedAt, From: versionFrom(info)}, roots)
}

// historySnapshotDownload is GET /history/snapshots/{id}/download.
func (s *server) historySnapshotDownload(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such snapshot.")
		return
	}
	userID := currentUser(r).ID
	info, err := s.Tree.SnapshotInfo(r.Context(), userID, id)
	if errors.Is(err, tree.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such snapshot.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	roots, err := s.Tree.GetSnapshot(r.Context(), userID, id)
	if errors.Is(err, tree.ErrPruned) {
		s.pageError(w, r, http.StatusNotFound, "This snapshot was pruned.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.sendFile(w, r, tree.FileInfo{Kind: "snapshot", Number: id, CreatedAt: info.CreatedAt, From: info.DeviceName}, roots)
}

// historyFileUpload is POST /history/file: a WayMark file to restore. It is
// checked like a sync and kept until the user confirms or cancels
// (specs/tree-history, "Restore from a file").
func (s *server) historyFileUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, tree.MaxBodyBytes+64<<10)
	file, _, err := r.FormFile("file")
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		s.historyPage(w, r, http.StatusBadRequest, "The file is larger than 10 MB.")
		return
	case err != nil:
		s.historyPage(w, r, http.StatusBadRequest, "Choose a WayMark file to restore.")
		return
	}
	defer file.Close()
	info, roots, err := tree.DecodeFile(file)
	var invalid *tree.ValidationError
	if errors.As(err, &invalid) {
		s.historyPage(w, r, http.StatusBadRequest, invalid.Msg)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	id, err := s.Tree.SavePending(r.Context(), currentUser(r).ID, info, roots)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/history/file/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

type fileData struct {
	Pending tree.Pending
	Current *tree.Version // nil when the user has no versions
}

// pendingError answers for a missing, someone else's, or expired upload.
func (s *server) pendingError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, tree.ErrExpired):
		s.pageError(w, r, http.StatusNotFound, "This upload has expired. Choose the file again.")
	case errors.Is(err, tree.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such upload. Choose the file again.")
	default:
		s.serverError(w, r, err)
	}
}

// historyFilePreview is GET /history/file/{id}: what the upload holds, next
// to the current bookmarks, with Restore this file and Cancel.
func (s *server) historyFilePreview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		s.pendingError(w, r, tree.ErrNotFound)
		return
	}
	ctx, userID := r.Context(), currentUser(r).ID
	p, err := s.Tree.GetPending(ctx, userID, id)
	if err != nil {
		s.pendingError(w, r, err)
		return
	}
	d := fileData{Pending: p}
	if versions, err := s.Tree.List(ctx, userID); err != nil {
		s.serverError(w, r, err)
		return
	} else if len(versions) > 0 {
		d.Current = &versions[0]
	}
	s.render(w, r, http.StatusOK, "history_file.html", "Restore from a file", d)
}

// historyFileRestore is POST /history/file/{id}/restore.
func (s *server) historyFileRestore(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		s.pendingError(w, r, tree.ErrNotFound)
		return
	}
	v, changed, err := s.Tree.RestoreFile(r.Context(), currentUser(r).ID, id)
	switch {
	case err != nil:
		s.pendingError(w, r, err)
	case !changed:
		s.Tree.DeletePending(r.Context(), currentUser(r).ID, id)
		http.Redirect(w, r, "/history?current=1", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/history?restored="+strconv.FormatInt(v, 10)+"&file=1", http.StatusSeeOther)
	}
}

// historyFileCancel is POST /history/file/{id}/cancel: discard the upload.
func (s *server) historyFileCancel(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID64(r); ok {
		if err := s.Tree.DeletePending(r.Context(), currentUser(r).ID, id); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	http.Redirect(w, r, "/history", http.StatusSeeOther)
}
