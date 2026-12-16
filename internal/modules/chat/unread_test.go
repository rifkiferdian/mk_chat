package chat

import (
	"context"
	"errors"
	"testing"
)

func TestUnreadCountsUseMemberReadMarker(t *testing.T) {
	counts, err := actionRepository(t, "allowed").Unread(context.Background(), 1)
	if err != nil || len(counts) != 1 || counts[0].ConversationID != 9 || counts[0].Count != 3 || counts[0].LastMessageID != 7 {
		t.Fatalf("invalid unread counts: %#v %v", counts, err)
	}
}
func TestMarkReadChecksMembershipAndMessageConversation(t *testing.T) {
	for _, tc := range []struct {
		mode    string
		through uint64
		want    error
	}{{"allowed", 7, nil}, {"outsider", 7, ErrForbidden}, {"foreign-message", 7, ErrForbidden}, {"allowed", 0, ErrInvalid}} {
		t.Run(tc.mode, func(t *testing.T) {
			err := actionRepository(t, tc.mode).MarkRead(context.Background(), 9, 1, tc.through)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}
}
