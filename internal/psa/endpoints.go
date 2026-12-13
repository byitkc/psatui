package psa

import (
	"context"
	"strconv"

	"github.com/byitkc/psatui/internal/psa/model"
)

// SystemInfo returns GET /system/info. Use it as the connection test.
func (c *Client) SystemInfo(ctx context.Context) (model.SystemInfo, error) {
	return Get[model.SystemInfo](ctx, c, "/system/info", "version", "isCloud", "cloudRegion", "serverTimeZone")
}

// CurrentMember returns the member the API keys belong to.
func (c *Client) CurrentMember(ctx context.Context) (model.Member, error) {
	return Get[model.Member](ctx, c, "/system/myMembers", memberFields...)
}

var (
	namedFields    = []string{"id", "name"}
	memberFields   = []string{"id", "identifier", "firstName", "lastName"}
	statusFields   = []string{"id", "name", "sortOrder", "closedStatus", "defaultFlag"}
	priorityFields = []string{"id", "name", "sortOrder", "defaultFlag", "color"}
)

func boardPath(boardID int, sub string) string {
	return "/service/boards/" + strconv.Itoa(boardID) + "/" + sub
}

// Boards returns active service (non-project) boards, by name.
func (c *Client) Boards(ctx context.Context) ([]model.Named, error) {
	return List[model.Named](ctx, c, "/service/boards", Query{
		Conditions: And(Eq("inactiveFlag", false), Eq("projectFlag", false)),
		OrderBy:    "name",
		Fields:     namedFields,
	})
}

// BoardStatuses returns a board's active statuses in board order.
func (c *Client) BoardStatuses(ctx context.Context, boardID int) ([]model.BoardStatus, error) {
	return List[model.BoardStatus](ctx, c, boardPath(boardID, "statuses"), Query{
		Conditions: Eq("inactive", false),
		OrderBy:    "sortOrder",
		Fields:     statusFields,
	})
}

// BoardTypes returns a board's active types, by name.
func (c *Client) BoardTypes(ctx context.Context, boardID int) ([]model.Named, error) {
	return c.boardNamed(ctx, boardID, "types")
}

// BoardSubTypes returns a board's active subtypes, by name.
func (c *Client) BoardSubTypes(ctx context.Context, boardID int) ([]model.Named, error) {
	return c.boardNamed(ctx, boardID, "subtypes")
}

// BoardItems returns a board's active items, by name.
func (c *Client) BoardItems(ctx context.Context, boardID int) ([]model.Named, error) {
	return c.boardNamed(ctx, boardID, "items")
}

func (c *Client) boardNamed(ctx context.Context, boardID int, sub string) ([]model.Named, error) {
	return List[model.Named](ctx, c, boardPath(boardID, sub), Query{
		Conditions: Eq("inactiveFlag", false),
		OrderBy:    "name",
		Fields:     namedFields,
	})
}

// Priorities returns all priorities in sort order.
func (c *Client) Priorities(ctx context.Context) ([]model.Priority, error) {
	return List[model.Priority](ctx, c, "/service/priorities", Query{
		OrderBy: "sortOrder",
		Fields:  priorityFields,
	})
}

// Members returns active members, by identifier.
func (c *Client) Members(ctx context.Context) ([]model.Member, error) {
	return List[model.Member](ctx, c, "/system/members", Query{
		Conditions: Eq("inactiveFlag", false),
		OrderBy:    "identifier",
		Fields:     memberFields,
	})
}
