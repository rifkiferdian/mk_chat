package chat

import (
	"context"
	"testing"
)

func TestNotificationsBaselineAndCatchupAreScoped(t *testing.T) {
	r := actionRepository(t, "allowed")
	baseline, err := r.Notifications(context.Background(), 1, nil)
	if err != nil || baseline.Cursor != 6 || len(baseline.Messages) != 0 || baseline.More {
		t.Fatalf("invalid baseline: %#v %v", baseline, err)
	}
	batch, err := r.Notifications(context.Background(), 1, &baseline.Cursor)
	if err != nil || batch.Cursor != 7 || len(batch.Messages) != 1 || batch.Messages[0].ConversationID != 9 || batch.Messages[0].SenderID != 2 || batch.More {
		t.Fatalf("invalid catchup: %#v %v", batch, err)
	}
}
