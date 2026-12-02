package database

import (
	"os"
	"strings"
	"testing"
)

func TestInitialMigrationContainsRequiredTables(t *testing.T) {
	b, err := os.ReadFile("../../migrations/00001_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.ToLower(string(b))
	for _, table := range []string{"departments", "users", "roles", "permissions", "model_has_roles", "role_has_permissions", "model_has_permissions", "user_sessions", "conversations", "conversation_members", "messages", "message_attachments", "message_reactions", "message_receipts", "message_pins", "message_bookmarks", "announcements", "audit_logs", "system_settings"} {
		if !strings.Contains(sql, "create table "+table) {
			t.Errorf("missing table %s", table)
		}
	}
	for _, forbidden := range []string{" json_table(", " invisible index", " generated always as row"} {
		if strings.Contains(sql, forbidden) {
			t.Errorf("migration contains unsupported MariaDB 10.4 feature %q", forbidden)
		}
	}
}
