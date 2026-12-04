package handler

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/testutil"
)

// contango patch 1: deleting an account removes its push devices, and only
// its own.
func TestAccountDeletionPersonalDataRemovesPushDevices(t *testing.T) {
	userID, _ := newDeletionTestUser(t, "en")
	other := dbfx.User(t, "Push Keeper", "push-keeper-"+uuid.NewString()[:8]+"@example.test")
	mine := "contango-push-del-" + uuid.NewString()
	theirs := "contango-push-keep-" + uuid.NewString()
	dbfx.Cleanup(t, `DELETE FROM push_device WHERE token = ANY($1)`, []string{mine, theirs})
	for owner, token := range map[string]string{userID: mine, other: theirs} {
		dbfx.Insert(t, "push_device", testutil.Cols{
			"user_id": owner, "platform": "ios", "token": token, "bundle_id": "xyz.contango.test", "environment": "sandbox",
		})
	}

	var report accountDeletionReport
	if err := testHandler.accountDeletionPersonalData(context.Background(), pgtype.UUID{}, parseUUID(userID), &report); err != nil {
		t.Fatalf("personal data step: %v", err)
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM push_device WHERE user_id = $1`, userID); n != 0 {
		t.Fatalf("push devices left = %d", n)
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM push_device WHERE token = $1`, theirs); n != 1 {
		t.Fatal("another account's push device was removed")
	}
}
