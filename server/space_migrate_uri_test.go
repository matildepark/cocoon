package server

import (
	"log/slog"
	"testing"

	"github.com/haileyok/cocoon/models"
)

func TestLegacySpaceURI(t *testing.T) {
	for in, want := range map[string]string{
		"at://did:plc:a/space/com.example.group/s":                                "at:space/did:plc:a/com.example.group/s",
		"at://did:plc:a/space/com.example.group/s/did:plc:b/app.bsky.feed.post/1": "at:space/did:plc:a/com.example.group/s/did:plc:b/app.bsky.feed.post/1",
		"at://did:web:example.com/space/com.example.group/s":                      "at:space/did:web:example.com/com.example.group/s",
	} {
		got, ok := legacySpaceURI(in)
		if !ok || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, s := range []string{
		"at:space/did:plc:a/com.example.group/s",     // already current
		"at://did:plc:a/app.bsky.feed.post/1",        // a public record
		"at://did:plc:a/space/com.example.group",     // too short
		"at://handle.test/space/com.example.group/s", // not a DID
	} {
		if got, ok := legacySpaceURI(s); ok {
			t.Errorf("%q converted to %q", s, got)
		}
	}
}

// Rows written before the November 23 alpha name spaces and records as
// at://{authority}/space/...; the migration rewrites every stored URI to
// at:space/{authority}/..., so existing spaces stay reachable.
func TestSpaceMigrateRewritesLegacyURIs(t *testing.T) {
	gdb := openSpaceMigrateDB(t)
	if err := migrateSpaceTables(gdb, slog.Default()); err != nil {
		t.Fatal(err)
	}
	const (
		oldSpace  = "at://did:plc:authority/space/com.example.group/s"
		newSpace  = "at:space/did:plc:authority/com.example.group/s"
		oldRecord = oldSpace + "/did:plc:alice/com.example.post/1"
		newRecord = newSpace + "/did:plc:alice/com.example.post/1"
		rev       = "3kbcq3p7ad400"
	)
	rows := []any{
		&models.Space{Did: "did:plc:authority", Uri: oldSpace, Authority: "did:plc:authority", Type: "com.example.group", CreatedAt: "t"},
		&models.SpacePolicy{Did: "did:plc:authority", Uri: oldSpace, PolicyJson: "{}"},
		&models.MemberspaceMember{Did: "did:plc:authority", Space: oldSpace, MemberDid: "did:plc:alice", Read: true, Write: true},
		&models.SpaceRecord{Uri: oldRecord, Did: "did:plc:alice", Space: oldSpace, Collection: "com.example.post", Rkey: "1", Cid: "bafy", Value: []byte{1}, RepoRev: rev, IndexedAt: "t"},
		&models.SpaceRecordBlob{Did: "did:plc:alice", BlobCid: "bafyblob", RecordUri: oldRecord},
		&models.SpaceRepo{Did: "did:plc:alice", Space: oldSpace},
		&models.SpaceRecordOplog{Did: "did:plc:alice", Space: oldSpace, Rev: rev, Idx: 0, Action: "create", Uri: oldRecord, Collection: "com.example.post", Rkey: "1"},
		&models.SpaceWriter{Did: "did:plc:authority", Space: oldSpace, WriterDid: "did:plc:alice", RepoRev: rev, SpaceRev: rev, Data: []byte{1}},
		&models.SpaceNotifyRegistration{Did: "did:plc:authority", Space: oldSpace, Endpoint: "https://syncer.example", Token: "tok", ExpiresAt: "t"},
		&models.SpaceNotificationRetry{Repo: "did:plc:alice", Space: oldSpace, RepoRev: rev, Data: []byte{1}, Attempts: 1, RetryAt: 1, ExpiresAt: 2},
		&models.SpaceSyncerNotificationRetry{Space: oldSpace, Endpoint: "https://syncer.example", Token: "tok", NoticeJson: "{}", Attempts: 1, RetryAt: 1, ExpiresAt: 2},
		&models.RevokedSpaceCredential{Space: oldSpace, Jti: "jti", ExpiresAt: "t"},
		// A row that is already current is left as it is.
		&models.Space{Did: "did:plc:authority", Uri: "at:space/did:plc:authority/com.example.group/new", Authority: "did:plc:authority", Type: "com.example.group", CreatedAt: "t"},
	}
	for _, r := range rows {
		if err := gdb.Create(r).Error; err != nil {
			t.Fatalf("%T: %v", r, err)
		}
	}

	// Twice: a restart runs the migration again.
	for range 2 {
		if err := migrateSpaceTables(gdb, slog.Default()); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range spaceURIColumns {
		var old int64
		if err := gdb.Table(c.table).Where(c.column+" LIKE ?", "at://%").Count(&old).Error; err != nil {
			t.Fatal(err)
		}
		if old != 0 {
			t.Errorf("%s.%s: %d rows keep the old form", c.table, c.column, old)
		}
	}
	var spaces []string
	gdb.Model(&models.Space{}).Order("uri").Pluck("uri", &spaces)
	if len(spaces) != 2 || spaces[0] != "at:space/did:plc:authority/com.example.group/new" || spaces[1] != newSpace {
		t.Errorf("spaces: %v", spaces)
	}
	var rec models.SpaceRecord
	if err := gdb.Where("uri = ? AND space = ?", newRecord, newSpace).First(&rec).Error; err != nil {
		t.Errorf("record: %v", err)
	}
	var op models.SpaceRecordOplog
	if err := gdb.Where("space = ? AND uri = ?", newSpace, newRecord).First(&op).Error; err != nil {
		t.Errorf("oplog: %v", err)
	}
	var blob models.SpaceRecordBlob
	if err := gdb.Where("record_uri = ?", newRecord).First(&blob).Error; err != nil {
		t.Errorf("record blob: %v", err)
	}
}
