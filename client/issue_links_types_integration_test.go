package youtrack

import (
	"fmt"
	"testing"
	"time"
)

func TestIntegrationYouTrackIssueLinkTypeByName(t *testing.T) {
	client, ctx := requireIntegrationConfig(t)

	name := fmt.Sprintf("Client IT Link %d", time.Now().UnixMilli())
	created, err := client.CreateIssueLinkType(ctx, IssueLinkType{
		Name:           name,
		SourceToTarget: name + " out",
		TargetToSource: name + " in",
	})
	if err != nil {
		t.Fatalf("failed to create issue link type: %v", err)
	}
	t.Cleanup(func() {
		if err := client.DeleteIssueLinkType(ctx, created.ID); err != nil && !IsNotFound(err) {
			t.Errorf("failed to delete issue link type %s: %v", created.ID, err)
		}
	})

	got, err := client.GetIssueLinkTypeByName(ctx, name)
	if err != nil {
		t.Fatalf("GetIssueLinkTypeByName: %v", err)
	}
	if got.ID != created.ID {
		t.Fatalf("got ID %q, want %q", got.ID, created.ID)
	}

	if _, err := client.GetIssueLinkTypeByName(ctx, name+" missing"); !IsNotFound(err) {
		t.Fatalf("expected not found for a missing name, got %v", err)
	}
}
