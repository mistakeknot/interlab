package orchestration

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func callDispatch(t *testing.T, parentBeadID string) string {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{
		"parent_bead_id": parentBeadID,
	}
	res, err := HandleDispatchCampaigns(context.Background(), req)
	if err != nil {
		t.Fatalf("HandleDispatchCampaigns error: %v", err)
	}
	if len(res.Content) == 0 {
		t.Fatal("HandleDispatchCampaigns returned empty content")
	}
	tc, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", res.Content[0])
	}
	return tc.Text
}

func TestDispatchCampaignsBdAbsent(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	out := callDispatch(t, "epic-1")
	if !strings.Contains(out, "bd CLI is not available") {
		t.Errorf("expected bd-absent message, got:\n%s", out)
	}
}

func TestDispatchCampaignsClaimSuccess(t *testing.T) {
	fakeBD(t, `case "$1 $2 $3" in
  "state epic-1 campaign_ids") echo "camp-1,camp-2" ;;
  "state camp-1 campaign_name") echo "speed" ;;
  "state camp-1 campaign_dir") echo "/campaigns/speed" ;;
  "state camp-2 campaign_name") echo "memory" ;;
  "state camp-2 campaign_dir") echo "/campaigns/memory" ;;
  "show camp-1 ") printf "Title: speed\nStatus: open\n" ;;
  "show camp-2 ") printf "Title: memory\nStatus: in_progress\n" ;;
  "update camp-1 --claim")
    if [ "$#" -ne 3 ]; then
      echo "unexpected extra args: $*" >&2
      exit 2
    fi
    exit 0
    ;;
  *)
    echo "unexpected bd call: $*" >&2
    exit 9
    ;;
esac`)

	out := callDispatch(t, "epic-1")
	for _, want := range []string{
		"▶ 1 ready | ◐ 1 in_progress | ✓ 0 completed",
		"- ▶ **speed** (`camp-1`) → `/campaigns/speed`",
		"- ◐ **memory** (`camp-2`) → `/campaigns/memory`",
		"**Next step:** Run experiments for the 1 ready campaign(s) above.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dispatch output missing %q\nfull output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "claim_failed") {
		t.Errorf("unexpected claim_failed in output:\n%s", out)
	}
}

func TestDispatchCampaignsClaimRefusedNotDispatched(t *testing.T) {
	fakeBD(t, `case "$1 $2 $3" in
  "state epic-1 campaign_ids") echo "camp-1" ;;
  "state camp-1 campaign_name") echo "speed" ;;
  "state camp-1 campaign_dir") echo "/campaigns/speed" ;;
  "show camp-1 ") printf "Title: speed\nStatus: open\n" ;;
  "update camp-1 --claim")
    echo "claim refused: already owned by another holder" >&2
    exit 1
    ;;
  *)
    echo "unexpected bd call: $*" >&2
    exit 9
    ;;
esac`)

	out := callDispatch(t, "epic-1")

	for _, want := range []string{
		"▶ 0 ready",
		"✗ 1 claim_failed",
		"✗ **speed** (`camp-1`)",
		"already owned by another holder",
		"not dispatched",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dispatch output missing %q\nfull output:\n%s", want, out)
		}
	}
	for _, forbid := range []string{
		"▶ **speed**",
		"/campaigns/speed",
		"**Next step:** Run experiments",
		"ready (claim failed)",
	} {
		if strings.Contains(out, forbid) {
			t.Errorf("dispatch output must not contain %q when claim failed\nfull output:\n%s", forbid, out)
		}
	}
}

func TestDispatchCampaignsMixedClaimSuccessAndRefusal(t *testing.T) {
	fakeBD(t, `case "$1 $2 $3" in
  "state epic-1 campaign_ids") echo "camp-1,camp-2" ;;
  "state camp-1 campaign_name") echo "speed" ;;
  "state camp-1 campaign_dir") echo "/campaigns/speed" ;;
  "state camp-2 campaign_name") echo "memory" ;;
  "state camp-2 campaign_dir") echo "/campaigns/memory" ;;
  "show camp-1 ") printf "Title: speed\nStatus: open\n" ;;
  "show camp-2 ") printf "Title: memory\nStatus: open\n" ;;
  "update camp-1 --claim") exit 0 ;;
  "update camp-2 --claim")
    echo "claim refused: claimant identity required" >&2
    exit 1
    ;;
  *)
    echo "unexpected bd call: $*" >&2
    exit 9
    ;;
esac`)

	out := callDispatch(t, "epic-1")

	for _, want := range []string{
		"▶ 1 ready | ◐ 0 in_progress | ✓ 0 completed | ✗ 1 claim_failed",
		"- ▶ **speed** (`camp-1`) → `/campaigns/speed`",
		"✗ **memory** (`camp-2`)",
		"claimant identity required",
		"**Next step:** Run experiments for the 1 ready campaign(s) above.",
		"could not be claimed and were not dispatched",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dispatch output missing %q\nfull output:\n%s", want, out)
		}
	}
	for _, forbid := range []string{
		"▶ **memory**",
		"/campaigns/memory",
		"for the 2 ready campaign(s)",
	} {
		if strings.Contains(out, forbid) {
			t.Errorf("dispatch output must not contain %q\nfull output:\n%s", forbid, out)
		}
	}
}

func TestDispatchCampaignsBdDisappearsBeforeClaim(t *testing.T) {
	rmPath := systemBin(t, "rm")

	fakeBD(t, fmt.Sprintf(`case "$1 $2 $3" in
  "state epic-1 campaign_ids") echo "camp-1" ;;
  "state camp-1 campaign_name") echo "speed" ;;
  "state camp-1 campaign_dir") echo "/campaigns/speed" ;;
  "show camp-1 ")
    printf "Title: speed\nStatus: open\n"
    "%s" -f "$0"
    ;;
  *)
    echo "unexpected bd call: $*" >&2
    exit 9
    ;;
esac`, rmPath))

	out := callDispatch(t, "epic-1")

	for _, want := range []string{
		"▶ 0 ready",
		"✗ 1 claim_failed",
		"✗ **speed** (`camp-1`)",
		"not dispatched",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dispatch output missing %q when bd disappears before claim\nfull output:\n%s", want, out)
		}
	}
	for _, forbid := range []string{
		"▶ **speed**",
		"/campaigns/speed",
		"**Next step:** Run experiments",
	} {
		if strings.Contains(out, forbid) {
			t.Errorf("dispatch output must not contain %q when bd disappears before claim\nfull output:\n%s", forbid, out)
		}
	}
}
