// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccLargeBoard(t *testing.T) {
	api := newAcceptanceAPI(t)
	const address = "kaneo_task.test"
	base := api.projectConfig("Large Board", "LARGE")
	config := func(description string) string {
		return base + fmt.Sprintf(`
resource "kaneo_task" "test" {
 project_id = kaneo_project.test.id
 title = "Managed task"
 description = %q
}
resource "kaneo_label" "test" {
 workspace_id = kaneo_workspace.test.id
 name = "Batch"
 color = "#ef4444"
}
`, description)
	}
	var workspace, project, task, label string
	var copies []string
	populate := func() {
		// Cross both the 100-task page boundary and the 25-copy delete boundary.
		for i := range 101 {
			var other struct{ ID string }
			if err := api.request(http.MethodPost, "/task/"+url.PathEscape(project), map[string]string{
				"title": fmt.Sprintf("Other task %d", i), "status": "to-do", "priority": "low", "description": "",
			}, &other); err != nil {
				t.Fatal(err)
			}
			if i < 26 {
				var copy struct{ ID string }
				if err := api.request(http.MethodPut, "/label/"+url.PathEscape(label)+"/task", map[string]string{"taskId": other.ID}, &copy); err != nil {
					t.Fatal(err)
				}
				copies = append(copies, copy.ID)
			}
		}
		if err := api.request(http.MethodDelete, "/task/"+url.PathEscape(task), nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	long := config(strings.Repeat("x", 70000))
	empty := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptanceProviderFactories,
		CheckDestroy:             api.checkDestroy,
		Steps: []resource.TestStep{
			{Config: config("short")},
			{Config: long, Check: resource.ComposeAggregateTestCheckFunc(api.checkTask(address), func(state *terraform.State) error {
				r := state.RootModule().Resources
				workspace, project = r["kaneo_workspace.test"].Primary.ID, r["kaneo_project.test"].Primary.ID
				task, label = r[address].Primary.ID, r["kaneo_label.test"].Primary.ID
				return nil
			})},
			{Config: long, ConfigPlanChecks: empty},
			{PreConfig: populate, Config: long, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate)}}, Check: api.checkTask(address)},
			{Config: long, ConfigPlanChecks: empty},
			{Config: base, Check: func(_ *terraform.State) error {
				var remaining []struct{ ID string }
				if err := api.request(http.MethodGet, "/label/workspace/"+url.PathEscape(workspace), nil, &remaining); err != nil {
					return err
				}
				for _, row := range remaining {
					if row.ID == label || slices.Contains(copies, row.ID) {
						return fmt.Errorf("label %s still exists after batched deletion", row.ID)
					}
				}
				return nil
			}},
		},
	})
}

func TestAccArchivedWorkspace(t *testing.T) {
	api := newAcceptanceAPI(t)
	config := api.providerConfig() + acceptanceWorkspaceConfig("test", "Archive test")
	var id string
	change := func(action string) func() {
		return func() {
			if err := api.request(http.MethodPost, "/admin/workspaces/"+url.PathEscape(id)+"/"+action, nil, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptanceProviderFactories,
		CheckDestroy:             api.checkDestroy,
		Steps: []resource.TestStep{
			{Config: config, Check: func(state *terraform.State) error {
				id = state.RootModule().Resources["kaneo_workspace.test"].Primary.ID
				return nil
			}},
			{PreConfig: change("archive"), Config: config, PlanOnly: true, ExpectError: regexp.MustCompile("Unable to Read Workspace")},
			{PreConfig: change("restore"), Config: config, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
		},
	})
}

func TestAccFilteredInvitations(t *testing.T) {
	api := newAcceptanceAPI(t)
	viewer := userAcceptanceSession(api, "viewer-"+uuid.NewV4().String()+"@example.com", uuid.NewV4().String())
	if err := viewer.request(http.MethodPost, "/auth/sign-up/email", map[string]string{"name": "Viewer", "email": viewer.username, "password": viewer.password}, nil); err != nil {
		t.Fatal(err)
	}
	var ws, invitation struct{ ID string }
	if err := api.request(http.MethodPost, "/auth/organization/create", map[string]string{"name": "Visibility", "slug": "visibility-" + uuid.NewV4().String()}, &ws); err != nil {
		t.Fatal(err)
	}
	if err := api.request(http.MethodPost, "/auth/organization/invite-member", map[string]string{"organizationId": ws.ID, "email": viewer.username, "role": "viewer"}, &invitation); err != nil {
		t.Fatal(err)
	}
	if err := viewer.request(http.MethodPost, "/auth/organization/accept-invitation", map[string]string{"invitationId": invitation.ID}, nil); err != nil {
		t.Fatal(err)
	}
	member := fmt.Sprintf(`
resource "kaneo_workspace_member" "test" {
 workspace_id = %q
 email = "pending@example.com"
 role = "member"
}
`, ws.ID)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptanceProviderFactories,
		Steps: []resource.TestStep{
			{Config: api.providerConfig() + member},
			{Config: viewer.providerConfig() + member, PlanOnly: true, ExpectError: regexp.MustCompile("Unable to Read Workspace Member")},
			{Config: api.providerConfig() + member, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
		},
	})
}
