package youtrack

import (
	"fmt"
	"testing"
	"time"
)

func TestIntegrationYouTrackIssueLinkTypeLifecycle(t *testing.T) {
	client, ctx := requireIntegrationConfig(t)

	name := fmt.Sprintf("Client IT Link %d", time.Now().UnixMilli())
	created, err := client.CreateIssueLinkType(ctx, IssueLinkType{
		Name:           name,
		SourceToTarget: name + " out",
		TargetToSource: name + " in",
		Directed:       true,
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

	renamed := name + " renamed"
	updated, err := client.UpdateIssueLinkType(ctx, created.ID, IssueLinkType{Name: renamed})
	if err != nil {
		t.Fatalf("UpdateIssueLinkType: %v", err)
	}
	if updated.Name != renamed || !updated.Directed {
		t.Fatalf("partial update: got name %q directed %t, want %q and still directed", updated.Name, updated.Directed, renamed)
	}

	current := *updated
	current.Directed = false
	replaced, err := client.ReplaceIssueLinkType(ctx, created.ID, current)
	if err != nil {
		t.Fatalf("ReplaceIssueLinkType: %v", err)
	}
	if replaced.Directed || replaced.Name != renamed {
		t.Fatalf("replace: got name %q directed %t, want %q and undirected", replaced.Name, replaced.Directed, renamed)
	}
}
