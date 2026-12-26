// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"time"

	kaneoclient "github.com/glitchedmob/terraform-provider-kaneo/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/oapi-codegen/nullable"
)

type taskModel struct {
	ID          types.String `tfsdk:"id"`
	ProjectID   types.String `tfsdk:"project_id"`
	Title       types.String `tfsdk:"title"`
	Description types.String `tfsdk:"description"`
	Status      types.String `tfsdk:"status"`
	Priority    types.String `tfsdk:"priority"`
	AssigneeID  types.String `tfsdk:"assignee_id"`
	StartDate   types.String `tfsdk:"start_date"`
	DueDate     types.String `tfsdk:"due_date"`
	Number      types.Int64  `tfsdk:"number"`
	Position    types.Int64  `tfsdk:"position"`
	CreatedAt   types.String `tfsdk:"created_at"`
}

func getTask(ctx context.Context, client *kaneoclient.ClientWithResponses, id, projectID string) (*kaneoclient.Task, error) {
	response, err := client.GetTaskWithResponse(ctx, id, &kaneoclient.GetTaskParams{View: new(kaneoclient.GetTaskParamsViewDetail)})
	if err != nil {
		return nil, fmt.Errorf("get task: %w", err)
	}
	if (response.StatusCode() == 400 || response.StatusCode() == 404) && projectID != "" {
		absent, err := taskAbsent(ctx, client, id, projectID)
		if err != nil {
			return nil, err
		}
		if absent {
			return nil, nil
		}
	}
	if response.StatusCode() != 200 {
		return nil, apiResponseError("get task", response.StatusCode(), response.Body)
	}
	task := response.JSON200
	if task == nil || task.Id != id || task.ProjectId == "" {
		return nil, fmt.Errorf("get task: response did not contain the requested task and its project ID")
	}
	if task.DescriptionDeferred != nil && *task.DescriptionDeferred {
		return nil, fmt.Errorf("get task: detail response still deferred the description")
	}
	// The detail endpoint adds assignee display fields to the ordinary task.
	return &kaneoclient.Task{
		Id: task.Id, ProjectId: task.ProjectId, Title: task.Title, Description: task.Description,
		Status: task.Status, Priority: task.Priority, UserId: task.UserId,
		StartDate: task.StartDate, DueDate: task.DueDate, Number: task.Number,
		Position: task.Position, CreatedAt: task.CreatedAt,
	}, nil
}

func taskAfterMutation(ctx context.Context, client *kaneoclient.ClientWithResponses, task *kaneoclient.Task) (*kaneoclient.Task, error) {
	if task.DescriptionDeferred == nil || !*task.DescriptionDeferred {
		return task, nil
	}
	detail, err := getTask(ctx, client, task.Id, "")
	if err != nil {
		return nil, err
	}
	if detail.ProjectId != task.ProjectId {
		return nil, fmt.Errorf("get task: project changed during the operation")
	}
	return detail, nil
}

// A missing task and a failed scope lookup can return the same 400/404.
// Every task page includes the columns needed for its tasks. Related pages
// repeat those IDs and only add metadata, labels and links.
func taskAbsent(ctx context.Context, client *kaneoclient.ClientWithResponses, id, projectID string) (bool, error) {
	const limit = 100
	seen := make(map[string]bool)
	total := -1
	for page := 1; ; page++ {
		response, err := client.ListTasksWithResponse(ctx, projectID, &kaneoclient.ListTasksParams{Page: &page, Limit: new(limit)})
		if err != nil {
			return false, fmt.Errorf("list tasks: %w", err)
		}
		if response.StatusCode() != 200 {
			return false, apiResponseError("list tasks", response.StatusCode(), response.Body)
		}
		board := response.JSON200
		if board == nil || board.Data.Id != projectID || board.Data.Columns == nil || board.Data.ArchivedTasks == nil || board.Data.PlannedTasks == nil {
			return false, fmt.Errorf("list tasks: response did not contain the complete project board")
		}
		p := board.Pagination
		if p.Total == nil || *p.Total < 0 || p.Page != page || p.PageSize != limit ||
			p.TotalPages != 1+(max(1, *p.Total)-1)/limit || (page > 1 && total != *p.Total) {
			return false, fmt.Errorf("list tasks: invalid or changing pagination")
		}
		total = *p.Total
		groups := [][]kaneoclient.BoardTask{board.Data.ArchivedTasks, board.Data.PlannedTasks}
		for _, column := range board.Data.Columns {
			if column.Tasks == nil {
				return false, fmt.Errorf("list tasks: response contained an incomplete column")
			}
			groups = append(groups, column.Tasks)
		}
		for _, tasks := range groups {
			for _, task := range tasks {
				if task.Id == "" || task.ProjectId != projectID || seen[task.Id] {
					return false, fmt.Errorf("list tasks: response contained an invalid or duplicate task")
				}
				seen[task.Id] = true
			}
		}
		if len(seen) != min(page*limit, total) {
			return false, fmt.Errorf("list tasks: incomplete board page")
		}
		if seen[id] || page == p.TotalPages {
			return !seen[id], nil
		}
	}
}

func taskModelFromAPI(task kaneoclient.Task, prior taskModel) taskModel {
	assignee := types.StringNull()
	if task.UserId.IsSpecified() && !task.UserId.IsNull() {
		assignee = types.StringValue(task.UserId.GetOrEmpty())
	}
	number, position := types.Int64Null(), types.Int64Null()
	if task.Number.IsSpecified() && !task.Number.IsNull() {
		number = types.Int64Value(int64(task.Number.GetOrEmpty()))
	}
	if task.Position.IsSpecified() && !task.Position.IsNull() {
		position = types.Int64Value(int64(task.Position.GetOrEmpty()))
	}
	return taskModel{
		ID: types.StringValue(task.Id), ProjectID: types.StringValue(task.ProjectId),
		Title: types.StringValue(task.Title), Description: types.StringValue(task.Description.GetOrEmpty()),
		Status: types.StringValue(task.Status), Priority: types.StringValue(task.Priority),
		AssigneeID: assignee, StartDate: taskDateFromAPI(task.StartDate, prior.StartDate), DueDate: taskDateFromAPI(task.DueDate, prior.DueDate),
		Number: number, Position: position, CreatedAt: types.StringValue(task.CreatedAt.Format(time.RFC3339Nano)),
	}
}

func taskDateFromAPI(value nullable.Nullable[time.Time], prior types.String) types.String {
	if !value.IsSpecified() || value.IsNull() {
		return types.StringNull()
	}
	date := value.GetOrEmpty()
	// Kaneo serializes dates in UTC with millisecond precision. Keep the user's
	// spelling only when it represents exactly the same instant, including fractions.
	if previous, err := time.Parse(time.RFC3339Nano, prior.ValueString()); err == nil && previous.Equal(date) {
		return prior
	}
	return types.StringValue(date.Format(time.RFC3339Nano))
}
