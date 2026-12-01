package youtrack

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// helpdeskProjectEnv optionally names an existing helpdesk project (short name
// or database ID) the helpdesk integration test adds customer groups to. When
// it is not set, the test creates a throwaway helpdesk project and deletes it
// again.
const helpdeskProjectEnv = "YOUTRACK_TEST_HELPDESK_PROJECT"

func requireHelpdeskProject(t *testing.T) (*Client, context.Context, string) {
	t.Helper()

	client, ctx := requireIntegrationConfig(t)
	if project := strings.TrimSpace(os.Getenv(helpdeskProjectEnv)); project != "" {
		return client, ctx, project
	}

	return client, ctx, createIntegrationHelpdeskProject(t, ctx, client).ID
}

// createIntegrationHelpdeskProject creates a helpdesk project that is deleted
// when the test ends, and checks that YouTrack reports it as one.
func createIntegrationHelpdeskProject(t *testing.T, ctx context.Context, client *Client) *Project {
	t.Helper()

	leader, err := client.GetUserByLogin(ctx, defaultIntegrationLeader)
	if err != nil {
		t.Skipf("skipping helpdesk integration tests: cannot resolve project leader %q: %v", defaultIntegrationLeader, err)
	}

	stamp := integrationStamp()
	project, err := client.CreateProjectFromTemplate(ctx, ProjectTemplateHelpdesk, ProjectCreatePayload{
		Name:      "IT Helpdesk " + stamp,
		ShortName: "ITHD" + stamp,
		Leader:    &UserRef{ID: leader.Id},
	})
	if err != nil {
		t.Fatalf("failed to create helpdesk project: %v", err)
	}
	t.Cleanup(func() {
		if err := client.DeleteProject(context.Background(), project.ID); err != nil {
			t.Errorf("failed to delete helpdesk project %s: %v", project.ID, err)
		}
	})

	if !project.IsHelpdesk() {
		t.Fatalf("project created from the helpdesk template is not a helpdesk project: %+v", project.Plugins)
	}
	read, err := client.GetProject(ctx, project.ID)
	if err != nil {
		t.Fatalf("failed to read back helpdesk project: %v", err)
	}
	if !read.IsHelpdesk() {
		t.Fatal("helpdesk project reads back as a standard project")
	}

	return project
}

// TestIntegrationYouTrackProjectTemplates checks that only the helpdesk
// template makes a helpdesk project, and that an unknown template is refused.
func TestIntegrationYouTrackProjectTemplates(t *testing.T) {
	client, ctx := requireIntegrationConfig(t)

	createIntegrationHelpdeskProject(t, ctx, client)

	leader, err := client.GetUserByLogin(ctx, defaultIntegrationLeader)
	if err != nil {
		t.Skipf("skipping: cannot resolve project leader %q: %v", defaultIntegrationLeader, err)
	}

	for _, template := range []string{"", ProjectTemplateScrum} {
		stamp := integrationStamp()
		project, err := client.CreateProjectFromTemplate(ctx, template, ProjectCreatePayload{
			Name: "IT Template " + stamp, ShortName: "ITTP" + stamp, Leader: &UserRef{ID: leader.Id},
		})
		if err != nil {
			t.Fatalf("failed to create project from template %q: %v", template, err)
		}
		if err := client.DeleteProject(ctx, project.ID); err != nil {
			t.Errorf("failed to delete project %s: %v", project.ID, err)
		}
		if project.IsHelpdesk() {
			t.Fatalf("project from template %q is a helpdesk project", template)
		}
	}

	stamp := integrationStamp()
	_, err = client.CreateProjectFromTemplate(ctx, "bogus", ProjectCreatePayload{
		Name: "IT Template " + stamp, ShortName: "ITTP" + stamp, Leader: &UserRef{ID: leader.Id},
	})
	if !IsNotFoundError(err) {
		t.Fatalf("unknown template: error = %v, want a not found error", err)
	}
}

func helpdeskGroupIDs(t *testing.T, list func(context.Context, string) ([]HelpdeskGroup, error), ctx context.Context, project string) map[string]bool {
	t.Helper()

	groups, err := list(ctx, project)
	if err != nil {
		t.Fatalf("failed to list helpdesk groups: %v", err)
	}

	ids := make(map[string]bool, len(groups))
	for _, g := range groups {
		ids[g.ID] = true
	}

	return ids
}

// TestIntegrationYouTrackHelpdeskCustomerGroupLifecycle covers a customer group
// from creation to deletion: its kind survives an update, and it can be added
// to a helpdesk project's catalog and auto-shared, which a standard group
// cannot.
func TestIntegrationYouTrackHelpdeskCustomerGroupLifecycle(t *testing.T) {
	client, ctx, project := requireHelpdeskProject(t)
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())

	customer, err := client.CreateGroup(ctx, NestedGroup{Name: "it-customer-" + stamp, IsCustomerGroup: true})
	if err != nil {
		t.Fatalf("failed to create customer group: %v", err)
	}
	registerCleanupGroup(t, client, &customer)
	standard := createIntegrationGroup(t, ctx, client, stamp)
	registerCleanupGroup(t, client, &standard)

	if !customer.IsCustomerGroup || standard.IsCustomerGroup {
		t.Fatalf("IsCustomerGroup after create: customer=%v standard=%v", customer.IsCustomerGroup, standard.IsCustomerGroup)
	}

	updated, err := client.UpdateGroup(ctx, customer.ID, NestedGroup{Description: "updated", IsCustomerGroup: true})
	if err != nil {
		t.Fatalf("failed to update customer group: %v", err)
	}
	if !updated.IsCustomerGroup || updated.Description != "updated" {
		t.Fatalf("customer group after update: %+v", *updated)
	}

	if err := client.AddHelpdeskCustomerGroup(ctx, project, standard.ID); err == nil {
		t.Fatal("adding a standard group to the customer group catalog succeeded, want an error")
	}
	if err := client.EnableHelpdeskAutoShare(ctx, project, customer.ID); err == nil {
		t.Fatal("auto-sharing a group outside the catalog succeeded, want an error")
	}

	for range 2 { // adding twice succeeds
		if err := client.AddHelpdeskCustomerGroup(ctx, project, customer.ID); err != nil {
			t.Fatalf("failed to add customer group to catalog: %v", err)
		}
		if err := client.EnableHelpdeskAutoShare(ctx, project, customer.ID); err != nil {
			t.Fatalf("failed to enable auto-share: %v", err)
		}
	}
	if !helpdeskGroupIDs(t, client.ListHelpdeskCustomerGroups, ctx, project)[customer.ID] {
		t.Fatal("customer group missing from catalog after add")
	}
	if !helpdeskGroupIDs(t, client.ListHelpdeskAutoSharedGroups, ctx, project)[customer.ID] {
		t.Fatal("customer group missing from auto-shared groups after enable")
	}

	if err := client.DisableHelpdeskAutoShare(ctx, project, customer.ID); err != nil {
		t.Fatalf("failed to disable auto-share: %v", err)
	}
	if helpdeskGroupIDs(t, client.ListHelpdeskAutoSharedGroups, ctx, project)[customer.ID] {
		t.Fatal("customer group still auto-shared after disable")
	}

	// Removing from the catalog also turns auto-share off.
	if err := client.EnableHelpdeskAutoShare(ctx, project, customer.ID); err != nil {
		t.Fatalf("failed to re-enable auto-share: %v", err)
	}
	for range 2 { // removing twice succeeds
		if err := client.RemoveHelpdeskCustomerGroup(ctx, project, customer.ID); err != nil {
			t.Fatalf("failed to remove customer group from catalog: %v", err)
		}
		if err := client.DisableHelpdeskAutoShare(ctx, project, customer.ID); err != nil {
			t.Fatalf("failed to disable auto-share of a removed group: %v", err)
		}
	}
	if helpdeskGroupIDs(t, client.ListHelpdeskCustomerGroups, ctx, project)[customer.ID] ||
		helpdeskGroupIDs(t, client.ListHelpdeskAutoSharedGroups, ctx, project)[customer.ID] {
		t.Fatal("customer group still listed after removal from catalog")
	}

	deleteGroupOrFail(t, ctx, client, customer.ID)
	customer = nil
}
