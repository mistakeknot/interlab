package orchestration

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// DispatchInstruction describes the dispatch status of a campaign.
type DispatchInstruction struct {
	Name             string `json:"name"`
	BeadID           string `json:"bead_id"`
	Directory        string `json:"directory,omitempty"`
	BenchmarkCommand string `json:"benchmark_command,omitempty"`
	Status           string `json:"status"`
	WaitingOn        string `json:"waiting_on,omitempty"`
	ClaimError       string `json:"claim_error,omitempty"`
}

// DispatchCampaignsTool is the MCP tool definition for dispatch_campaigns.
var DispatchCampaignsTool = mcp.NewTool("dispatch_campaigns",
	mcp.WithDescription("Identify and claim ready campaigns, returning dispatch instructions. Campaigns whose claim fails are reported as claim_failed with the bd error and are not dispatched. Idempotent — call again after campaigns complete to dispatch newly unblocked ones."),
	mcp.WithString("parent_bead_id", mcp.Required(), mcp.Description("Parent bead ID from plan_campaigns")),
)

// HandleDispatchCampaigns implements the dispatch_campaigns tool.
func HandleDispatchCampaigns(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	parentBeadID := req.GetString("parent_bead_id", "")
	if parentBeadID == "" {
		return mcp.NewToolResultText("parent_bead_id is required"), nil
	}

	if !bdAvailable() {
		return mcp.NewToolResultText("bd CLI is not available — cannot dispatch campaigns without bead tracking"), nil
	}

	// Read campaign IDs from parent bead state.
	campaignIDsRaw := bdGetState(parentBeadID, "campaign_ids")
	if campaignIDsRaw == "" {
		return mcp.NewToolResultText(fmt.Sprintf("no campaign_ids state found on parent bead %s — run plan_campaigns first", parentBeadID)), nil
	}

	campaignIDs := strings.Split(campaignIDsRaw, ",")

	var instructions []DispatchInstruction
	readyCount := 0
	inProgressCount := 0
	completedCount := 0
	claimFailedCount := 0
	waitingCount := 0

	for _, cid := range campaignIDs {
		cid = strings.TrimSpace(cid)
		if cid == "" {
			continue
		}

		// Read campaign metadata from bead state.
		name := bdGetState(cid, "campaign_name")
		dir := bdGetState(cid, "campaign_dir")

		// Get bead status.
		bs, err := bdShow(cid)
		if err != nil || bs == nil {
			instructions = append(instructions, DispatchInstruction{
				Name:   name,
				BeadID: cid,
				Status: "unknown",
			})
			continue
		}

		statusLower := strings.ToLower(bs.Status)

		var status string
		switch {
		case statusLower == "closed":
			status = "completed"
			completedCount++
		case statusLower == "in_progress" || statusLower == "in progress":
			status = "in_progress"
			inProgressCount++
		default:
			if err := bdUpdateClaimRequired(cid); err != nil {
				instructions = append(instructions, DispatchInstruction{
					Name:       name,
					BeadID:     cid,
					Status:     "claim_failed",
					ClaimError: err.Error(),
				})
				claimFailedCount++
				continue
			}
			status = "ready"
			readyCount++
		}

		instructions = append(instructions, DispatchInstruction{
			Name:      name,
			BeadID:    cid,
			Directory: dir,
			Status:    status,
		})
	}

	waitingCount = len(instructions) - readyCount - inProgressCount - completedCount - claimFailedCount

	// Build markdown summary.
	var b strings.Builder
	fmt.Fprintf(&b, "## Dispatch Status\n\n")
	fmt.Fprintf(&b, "**Parent bead:** %s\n", parentBeadID)
	fmt.Fprintf(&b, "**Campaigns:** %d total | ", len(instructions))
	fmt.Fprintf(&b, "▶ %d ready | ◐ %d in_progress | ✓ %d completed", readyCount, inProgressCount, completedCount)
	if claimFailedCount > 0 {
		fmt.Fprintf(&b, " | ✗ %d claim_failed", claimFailedCount)
	}
	if waitingCount > 0 {
		fmt.Fprintf(&b, " | ⏳ %d waiting", waitingCount)
	}
	fmt.Fprintf(&b, "\n\n")

	for _, inst := range instructions {
		var icon string
		switch inst.Status {
		case "ready":
			icon = "▶"
		case "in_progress":
			icon = "◐"
		case "completed":
			icon = "✓"
		case "claim_failed":
			icon = "✗"
		default:
			icon = "⏳"
		}

		fmt.Fprintf(&b, "- %s **%s** (`%s`)", icon, inst.Name, inst.BeadID)
		if inst.Directory != "" {
			fmt.Fprintf(&b, " → `%s`", inst.Directory)
		}
		if inst.WaitingOn != "" {
			fmt.Fprintf(&b, " [waiting on: %s]", inst.WaitingOn)
		}
		if inst.ClaimError != "" {
			fmt.Fprintf(&b, " [claim_failed: %s]", inst.ClaimError)
		}
		fmt.Fprintf(&b, "\n")
	}

	if readyCount > 0 {
		fmt.Fprintf(&b, "\n**Next step:** Run experiments for the %d ready campaign(s) above.\n", readyCount)
		if claimFailedCount > 0 {
			fmt.Fprintf(&b, "\n**Claim failures:** %d campaign(s) could not be claimed and were not dispatched. Resolve the claim error(s) above before retrying.\n", claimFailedCount)
		}
	} else if claimFailedCount > 0 {
		if inProgressCount > 0 {
			fmt.Fprintf(&b, "\n**Status:** %d campaign(s) are in progress; %d campaign(s) could not be claimed and were not dispatched. Resolve the claim error(s) above before retrying.\n", inProgressCount, claimFailedCount)
		} else {
			fmt.Fprintf(&b, "\n**Blocked:** %d campaign(s) could not be claimed and were not dispatched. Resolve the claim error(s) above before retrying.\n", claimFailedCount)
		}
	} else if inProgressCount > 0 {
		fmt.Fprintf(&b, "\n**Status:** All dispatchable campaigns are in progress. Call again after they complete.\n")
	} else if len(instructions) > 0 && completedCount == len(instructions) {
		fmt.Fprintf(&b, "\n**All campaigns completed.** The experiment plan is done.\n")
	}

	return mcp.NewToolResultText(b.String()), nil
}
