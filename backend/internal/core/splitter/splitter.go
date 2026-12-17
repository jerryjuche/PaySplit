// Package splitter turns one salary into destinations. It is pure: no DB, no HTTP.
//
// Rules are percentages of the original salary in basis points (1 bp = 0.01%).
// A rule is paid in priority order. A rule that no longer fits is skipped
// completely; it is never paid in part. The left-over money goes to savings.
package splitter

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// BasisPoints is 100% in basis points.
const BasisPoints int64 = 10_000

// Destination tells where money goes.
type Destination string

const (
	Save     Destination = "save"
	Transfer Destination = "transfer"
	Bills    Destination = "bills"
)

// Rule is one saved rule of a user.
type Rule struct {
	ID               string
	Name             string
	Priority         int
	ValueBps         int64
	AllocationMethod string
	AmountKobo       int64
	Destination      Destination
	AccountName      string
	AccountNumber    string
	BankCode         string
	CreatedAt        time.Time
}

// Allocation is one planned payment.
type Allocation struct {
	RuleID        string
	Type          Destination
	Name          string
	AmountKobo    int64
	RequestedKobo int64
	AvailableKobo int64
	Status        string
	SkipReason    string
	Kind          string // "rule" or "remainder"
	Priority      int
	AccountName   string
	AccountNumber string
	BankCode      string
}

// Plan is the result for one salary payment.
type Plan struct {
	SalaryKobo    int64
	Allocations   []Allocation
	AllocatedKobo int64
	RemainderKobo int64
}

var (
	ErrSalary  = errors.New("splitter: salary must be positive")
	ErrValueBp = errors.New("splitter: value_bps must be between 0 and 10000")
)

// Build plans the split. The save destination receives the remainder.
func Build(salaryKobo int64, rules []Rule, save Name) (Plan, error) {
	if salaryKobo <= 0 {
		return Plan{}, ErrSalary
	}
	if save.Type == "" {
		save = Name{Type: Save, Label: "Savings"}
	}

	ordered := make([]Rule, len(rules))
	copy(ordered, rules)
	// FR-15: priority 1 runs first. Equal priorities run in creation order.
	// Rules without a creation time fall back to their ID for stable tests.
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Priority != ordered[j].Priority {
			return ordered[i].Priority < ordered[j].Priority
		}
		if !ordered[i].CreatedAt.Equal(ordered[j].CreatedAt) {
			return ordered[i].CreatedAt.Before(ordered[j].CreatedAt)
		}
		return ordered[i].ID < ordered[j].ID
	})

	plan := Plan{SalaryKobo: salaryKobo}
	remaining := salaryKobo

	for _, r := range ordered {
		method := r.AllocationMethod
		if method == "" {
			method = "percentage"
		}
		amount := int64(0)
		switch method {
		case "percentage":
			if r.ValueBps < 0 || r.ValueBps > BasisPoints {
				return Plan{}, fmt.Errorf("%w: rule %s", ErrValueBp, r.ID)
			}
			if r.ValueBps == 0 {
				continue
			}
			// Percent of the salary, not of what is left. Floor to whole kobo.
			amount = salaryKobo * r.ValueBps / BasisPoints
		case "fixed":
			amount = r.AmountKobo
			if amount <= 0 {
				return Plan{}, fmt.Errorf("%w: fixed rule %s has no amount", ErrValueBp, r.ID)
			}
		default:
			return Plan{}, fmt.Errorf("%w: rule %s has an unknown allocation method", ErrValueBp, r.ID)
		}
		if amount <= 0 {
			continue
		}

		if amount > remaining {
			plan.Allocations = append(plan.Allocations, Allocation{
				RuleID:        r.ID,
				Type:          r.Destination,
				Name:          r.Name,
				AmountKobo:    0,
				RequestedKobo: amount,
				AvailableKobo: remaining,
				Status:        "skipped",
				SkipReason:    "insufficient_available_balance",
				Kind:          "rule",
				Priority:      r.Priority,
				AccountName:   r.AccountName,
				AccountNumber: r.AccountNumber,
				BankCode:      r.BankCode,
			})
			continue
		}

		remaining -= amount
		plan.Allocations = append(plan.Allocations, Allocation{
			RuleID:        r.ID,
			Type:          r.Destination,
			Name:          r.Name,
			AmountKobo:    amount,
			RequestedKobo: amount,
			AvailableKobo: remaining,
			Status:        "success",
			Kind:          "rule",
			Priority:      r.Priority,
			AccountName:   r.AccountName,
			AccountNumber: r.AccountNumber,
			BankCode:      r.BankCode,
		})
	}

	if remaining > 0 {
		plan.Allocations = append(plan.Allocations, Allocation{
			Type:          save.Type,
			Name:          save.Label,
			AmountKobo:    remaining,
			RequestedKobo: remaining,
			AvailableKobo: remaining,
			Status:        "success",
			Kind:          "remainder",
		})
	}

	plan.RemainderKobo = remaining
	plan.AllocatedKobo = salaryKobo - remaining

	return plan, nil
}

// Name is a destination label, used for the remainder.
type Name struct {
	Type  Destination
	Label string
}

// TotalKobo adds the allocations. A sound plan equals the salary.
func (p Plan) TotalKobo() int64 {
	var total int64
	for _, a := range p.Allocations {
		total += a.AmountKobo
	}
	return total
}

// ValidateRules checks the sum of active percentages.
func ValidateRules(valueBps []int64) error {
	var total int64
	for _, v := range valueBps {
		if v <= 0 || v > BasisPoints {
			return ErrValueBp
		}
		total += v
	}
	if total > BasisPoints {
		return fmt.Errorf("splitter: rules total %d bps, the maximum is %d", total, BasisPoints)
	}
	return nil
}
