package server

import (
	"log/slog"
	"strings"

	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/haileyok/cocoon/space"
	"gorm.io/gorm"
)

// spaceURIColumns lists every stored column that holds a space or space
// record URI.
var spaceURIColumns = []struct{ table, column string }{
	{"spaces", "uri"},
	{"space_policies", "uri"},
	{"memberspace_members", "space"},
	{"space_records", "uri"},
	{"space_records", "space"},
	{"space_record_blobs", "record_uri"},
	{"space_repos", "space"},
	{"space_record_oplogs", "space"},
	{"space_record_oplogs", "uri"},
	{"space_writers", "space"},
	{"space_notify_registrations", "space"},
	{"space_notification_retries", "space"},
	{"space_syncer_notification_retries", "space"},
	{"revoked_space_credentials", "space"},
}

// legacySpaceURI converts a space or space record URI from the form used
// before the November 23, 2026 alpha (at://{authority}/space/{type}/{skey}...)
// to the current one (at:space/{authority}/{type}/{skey}...). It reports false
// for anything else.
func legacySpaceURI(s string) (string, bool) {
	rest, ok := strings.CutPrefix(s, "at://")
	if !ok {
		return "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 4 || parts[1] != "space" {
		return "", false
	}
	if _, err := syntax.ParseDID(parts[0]); err != nil {
		return "", false
	}
	return space.URIPrefix + parts[0] + "/" + strings.Join(parts[2:], "/"), true
}

// migrateSpaceURIs rewrites stored URIs from the legacy form to at:space/,
// in one transaction. Converted values never match the legacy form, so it is
// a no-op once done. Space repo set hashes cover collection, rkey and CID
// only, and records don't embed their space's URI, so no hash or CID changes.
func migrateSpaceURIs(db *gorm.DB, logger *slog.Logger) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, c := range spaceURIColumns {
			var olds []string
			if err := tx.Table(c.table).Distinct(c.column).Where(c.column+" LIKE ?", "at://%").Pluck(c.column, &olds).Error; err != nil {
				return err
			}
			converted := 0
			for _, old := range olds {
				uri, ok := legacySpaceURI(old)
				if !ok {
					logger.Warn("unrecognized space uri left unchanged", "table", c.table, "column", c.column, "uri", old)
					continue
				}
				if err := tx.Table(c.table).Where(c.column+" = ?", old).Update(c.column, uri).Error; err != nil {
					return err
				}
				converted++
			}
			if converted > 0 {
				logger.Info("rewrote space uris to the at:space/ form", "table", c.table, "column", c.column, "values", converted)
			}
		}
		return nil
	})
}
