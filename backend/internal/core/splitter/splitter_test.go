package splitter

import (
	"errors"
	"testing"
	"time"
)

func rule(id string, priority int, bps int64, dest Destination) Rule {
	return Rule{ID: id, Name: id, Priority: priority, ValueBps: bps, Destination: dest}
}

var savings = Name{Type: Save, Label: "Savings"}

func TestPriorityOrder(t *testing.T) {
	rules := []Rule{
		rule("rent", 3, 3000, Bills),
		rule("mum", 1, 2000, Transfer),
		rule("save", 2, 1000, Save),
	}

	plan, err := Build(100_000, rules, savings)
	if err != nil {
		t.Fatal(err)
	}

	got := []string{plan.Allocations[0].RuleID, plan.Allocations[1].RuleID, plan.Allocations[2].RuleID}
	want := []string{"mum", "save", "rent"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order: got %v, want %v", got, want)
		}
	}
}

func TestTieBreakByID(t *testing.T) {
	plan, err := Build(100_000, []Rule{
		rule("b", 1, 1000, Save),
		rule("a", 1, 1000, Save),
	}, savings)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Allocations[0].RuleID != "a" {
		t.Fatalf("tie-break: got %s first", plan.Allocations[0].RuleID)
	}
}

func TestTieBreakByCreatedAt(t *testing.T) {
	now := time.Now()
	older := rule("z", 1, 1000, Save)
	older.CreatedAt = now.Add(-time.Hour)
	newer := rule("a", 1, 1000, Save)
	newer.CreatedAt = now

	plan, err := Build(100_000, []Rule{newer, older}, savings)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Allocations[0].RuleID != "z" {
		t.Fatalf("tie-break: got %s first, want the earlier-created rule", plan.Allocations[0].RuleID)
	}
}

func TestPercentOfOriginalSalary(t *testing.T) {
	// 10% and 20% of 50,000 is 5,000 and 10,000, not a share of the remainder.
	plan, err := Build(50_000, []Rule{
		rule("a", 1, 1000, Save),
		rule("b", 2, 2000, Save),
	}, savings)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Allocations[0].AmountKobo != 5_000 || plan.Allocations[1].AmountKobo != 10_000 {
		t.Fatalf("got %d and %d", plan.Allocations[0].AmountKobo, plan.Allocations[1].AmountKobo)
	}
}

func TestFloorRounding(t *testing.T) {
	// 1001 kobo at 3333 bps is 333.6333 kobo, floored to 333.
	plan, err := Build(1001, []Rule{rule("a", 1, 3333, Save)}, savings)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Allocations[0].AmountKobo != 333 {
		t.Fatalf("got %d", plan.Allocations[0].AmountKobo)
	}
	if plan.TotalKobo() != 1001 {
		t.Fatalf("plan must keep every kobo, got %d", plan.TotalKobo())
	}
}

func TestSkipNotPartial(t *testing.T) {
	// 60% is paid. 50% does not fit any more, so it is skipped whole.
	plan, err := Build(100_000, []Rule{
		rule("big", 1, 6000, Transfer),
		rule("next", 2, 5000, Transfer),
	}, savings)
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Allocations) != 3 {
		t.Fatalf("got %d allocations, want 3 including the skipped rule", len(plan.Allocations))
	}
	if plan.Allocations[1].Status != "skipped" || plan.Allocations[1].RequestedKobo != 50_000 {
		t.Fatalf("skipped rule: got %+v", plan.Allocations[1])
	}
	if plan.Allocations[2].Kind != "remainder" || plan.Allocations[2].AmountKobo != 40_000 {
		t.Fatalf("remainder: got %+v", plan.Allocations[2])
	}
}

func TestRemainderToSavings(t *testing.T) {
	plan, err := Build(250_000, []Rule{rule("rent", 1, 2500, Bills)}, savings)
	if err != nil {
		t.Fatal(err)
	}

	last := plan.Allocations[len(plan.Allocations)-1]
	if last.Type != Save || last.Kind != "remainder" || last.AmountKobo != 187_500 {
		t.Fatalf("remainder: got %+v", last)
	}
	if plan.TotalKobo() != 250_000 {
		t.Fatalf("total: got %d", plan.TotalKobo())
	}
}

func TestFullSplitHasNoRemainder(t *testing.T) {
	plan, err := Build(10_000, []Rule{rule("all", 1, 10_000, Save)}, savings)
	if err != nil {
		t.Fatal(err)
	}

	if plan.RemainderKobo != 0 || len(plan.Allocations) != 1 {
		t.Fatalf("got remainder %d and %d allocations", plan.RemainderKobo, len(plan.Allocations))
	}
}

func TestBadInput(t *testing.T) {
	if _, err := Build(0, nil, savings); !errors.Is(err, ErrSalary) {
		t.Fatalf("zero salary: got %v", err)
	}
	if _, err := Build(100, []Rule{rule("x", 1, 10_001, Save)}, savings); !errors.Is(err, ErrValueBp) {
		t.Fatalf("over 100%%: got %v", err)
	}
}

func TestValidateRules(t *testing.T) {
	if err := ValidateRules([]int64{5000, 5000}); err != nil {
		t.Fatalf("100%% must pass: %v", err)
	}
	if err := ValidateRules([]int64{5000, 6000}); err == nil {
		t.Fatal("110% must fail")
	}
	if err := ValidateRules([]int64{0}); err == nil {
		t.Fatal("zero bps must fail")
	}
}
