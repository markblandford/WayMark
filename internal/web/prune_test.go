package web

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"
)

// pruneFirst marks the user's first n versions pruned, as tree.Prune does.
func (e *env) pruneFirst(n int) {
	e.t.Helper()
	if _, err := e.db.Exec(`UPDATE tree_versions SET tree_gz = x'', pruned_at = ? WHERE user_id = ? AND version <= ?`,
		time.Now().UTC().Format(time.RFC3339), e.friend.ID, n); err != nil {
		e.t.Fatal(err)
	}
}

func TestHistory_Pruned(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop")
	base := ""
	for i := 1; i <= 4; i++ {
		e.pushOK(key, base, "v"+strconv.Itoa(i))
		base = strconv.Itoa(i)
	}
	page := e.web("GET", "/history", "friend@example.com", nil)
	if strings.Contains(page.body, "Older versions are pruned") {
		t.Error("the pruning note shows before anything was pruned")
	}
	e.pruneFirst(2)
	page = e.web("GET", "/history", "friend@example.com", nil)
	want(t, page, 200, "Older versions are pruned", `href="/history/4"`, `href="/history/3"`)
	if strings.Contains(page.body, `href="/history/2"`) || strings.Contains(page.body, `href="/history/1"`) {
		t.Error("pruned versions are listed")
	}
	want(t, e.web("GET", "/history/2", "friend@example.com", nil), 404, "This version was pruned.")
	want(t, e.web("POST", "/history/2/restore", "friend@example.com", map[string][]string{}), 404, "This version was pruned.")
	var rows int
	e.db.QueryRow(`SELECT COUNT(*) FROM tree_versions WHERE user_id = ?`, e.friend.ID).Scan(&rows)
	if rows != 4 {
		t.Errorf("restoring a pruned version created one: %d versions", rows)
	}
	// Snapshots.
	r, _ := e.apiReq("POST", "/api/ext/snapshots", key, `{"reason":"conflict","roots":{"toolbar":[{"type":"bookmark","title":"s","url":"https://s/"}],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 201)
	if _, err := e.db.Exec(`UPDATE tree_snapshots SET tree_gz = x'', pruned_at = 't' WHERE user_id = ?`, e.friend.ID); err != nil {
		t.Fatal(err)
	}
	var id int64
	e.db.QueryRow(`SELECT id FROM tree_snapshots WHERE user_id = ?`, e.friend.ID).Scan(&id)
	sid := strconv.FormatInt(id, 10)
	want(t, e.web("GET", "/history/snapshots/"+sid, "friend@example.com", nil), 404, "This snapshot was pruned.")
	want(t, e.web("POST", "/history/snapshots/"+sid+"/restore", "friend@example.com", map[string][]string{}), 404, "This snapshot was pruned.")
	if strings.Contains(e.web("GET", "/history", "friend@example.com", nil).body, "<h2>Saved snapshots</h2>") {
		t.Error("a pruned snapshot is listed")
	}
}

// A browser that last synced a pruned version is not told WayMark was reset.
func TestTreeGet_SyncedKnownAfterPrune(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	v1, _ := e.tree.CurrentID(context.Background(), e.friend.ID)
	e.pushOK(key, "1", "b")
	e.pruneFirst(1)
	r, _ := e.apiReq("GET", "/api/ext/tree?synced="+v1.String(), key, "")
	want(t, r, 200, `"version":2`, `"syncedKnown":true`)
}
