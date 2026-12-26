// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"

	kaneoclient "github.com/glitchedmob/terraform-provider-kaneo/internal/client"
)

func authErrorCode(body []byte, code string) bool {
	var payload struct {
		Code string `json:"code"`
	}
	return json.Unmarshal(body, &payload) == nil && payload.Code == code
}

// Organization lists hide archived and inaccessible workspaces. The admin
// roles endpoint checks workspaces:read before looking up the workspace ID.
func confirmWorkspaceDeleted(ctx context.Context, client *kaneoclient.ClientWithResponses, id string) error {
	response, err := client.ListAdminWorkspaceRolesWithResponse(ctx, id)
	if err != nil {
		return fmt.Errorf("confirm workspace deletion: %w", err)
	}
	if response.JSON404 != nil && response.JSON404.Code == "NOT_FOUND" && response.JSON404.Message == "Workspace not found" {
		return nil
	}
	if response.StatusCode() == 200 {
		return fmt.Errorf("workspace %q still exists but is not visible to this account; check membership, workspace:read and archive status", id)
	}
	return fmt.Errorf("cannot confirm deletion of workspace %q (HTTP %d); restore access or use an operator with workspaces:read", id, response.StatusCode())
}

func workspacePresent(ctx context.Context, client *kaneoclient.ClientWithResponses, id string) (bool, error) {
	response, err := client.GetWorkspacePresenceWithResponse(ctx, &kaneoclient.GetWorkspacePresenceParams{OrganizationId: id})
	if err != nil {
		return false, fmt.Errorf("get workspace presence: %w", err)
	}
	if response.StatusCode() == 400 && authErrorCode(response.Body, "ORGANIZATION_NOT_FOUND") {
		return false, nil
	}
	if response.StatusCode() == 403 && authErrorCode(response.Body, "MISSING_PERMISSION") {
		return false, confirmWorkspaceDeleted(ctx, client, id)
	}
	if response.StatusCode() != 200 {
		return false, apiResponseError("get workspace presence", response.StatusCode(), response.Body)
	}
	if response.JSON200 == nil || response.JSON200.Id != id {
		return false, fmt.Errorf("get workspace presence: response did not contain the requested workspace ID")
	}
	return true, nil
}
