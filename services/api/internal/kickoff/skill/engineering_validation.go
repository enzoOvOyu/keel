package skill

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Coordinates are local physical indexes in a parsed section; source locators
// retain the original sheet coordinates, including horizontally selected regions.
type SourceSpan struct {
	Start   int   `json:"start_row"`
	End     int   `json:"end_row"`
	Columns []int `json:"columns"`
	Width   int   `json:"width,omitempty"`
}
type SourceBounds struct {
	Start         int          `json:"start_row"`
	End           int          `json:"end_row"`
	Columns       int          `json:"columns"`
	Spans         []SourceSpan `json:"spans,omitempty"`
	OptionalSpans []SourceSpan `json:"optional_spans,omitempty"`
	LayoutRanges  []string     `json:"layout_ranges,omitempty"`
}

func validateEngineeringPlan(plan EngineeringPlan, bounds *SourceBounds) (EngineeringPlan, []string) {
	valid := EngineeringPlan{}
	issues := []string{}
	for _, region := range plan.Regions {
		problem := ""
		if region.Start < 1 || region.End < region.Start {
			problem = "start_row must be <= end_row"
		}
		if bounds != nil && (region.Start < bounds.Start || region.End > bounds.End) {
			problem = "row range outside source bounds"
		}
		limit := 0
		if bounds != nil {
			limit = bounds.Columns
			localWidth := 0
			for _, span := range bounds.Spans {
				if span.Start <= region.End && span.End >= region.Start {
					localWidth = max(localWidth, span.Width)
				}
			}
			if localWidth > 0 {
				limit = localWidth
			}
		}
		check := func(col int) {
			if col < 1 || (bounds != nil && col > limit) {
				problem = fmt.Sprintf("column %d outside source bounds", col)
			}
		}
		for _, b := range region.Bindings {
			check(b.Column)
		}
		for _, col := range region.Required {
			check(col)
		}
		for _, col := range region.Groups {
			check(col)
		}
		for _, rule := range region.NamingRules {
			check(rule.Column)
			re, err := regexp.Compile(rule.Pattern)
			if err != nil {
				problem = "invalid RE2 naming rule"
				continue
			}
			capture := false
			for _, name := range re.SubexpNames() {
				if name == "rack" || name == "u_start" || name == "u_height" {
					capture = true
				}
			}
			if !capture {
				problem = "naming rule has no rack/u_start/u_height capture"
			}
		}
		if problem != "" {
			issues = append(issues, fmt.Sprintf("region %q: %s", region.Name, problem))
			continue
		}
		valid.Regions = append(valid.Regions, region)
	}
	if bounds != nil {
		// Check coverage of occupied cells, not merely row counts. Two side-by-side
		// tables are legal; their bindings jointly cover a source row.
		for _, span := range bounds.Spans {
			cuts := []int{span.Start, span.End + 1}
			for _, region := range valid.Regions {
				if region.Start > span.Start && region.Start <= span.End {
					cuts = append(cuts, region.Start)
				}
				if region.End >= span.Start && region.End < span.End {
					cuts = append(cuts, region.End+1)
				}
			}
			sort.Ints(cuts)
			for i := 0; i < len(cuts)-1; i++ {
				if cuts[i] == cuts[i+1] {
					continue
				}
				covered := map[int]bool{}
				for _, region := range valid.Regions {
					if cuts[i] < region.Start || cuts[i] > region.End {
						continue
					}
					for _, binding := range region.Bindings {
						covered[binding.Column] = true
					}
					for _, col := range region.Groups {
						covered[col] = true
					}
				}
				missing := []int{}
				for _, col := range span.Columns {
					if !covered[col] {
						missing = append(missing, col)
					}
				}
				if len(missing) > 0 {
					issues = append(issues, fmt.Sprintf("rows %d-%d: uncovered columns %v (interpret or retain as source context)", cuts[i], cuts[i+1]-1, missing))
				}
			}
		}
	}
	// Diagnostics are bounded, while extraction counts every source row/cell.
	if len(issues) > 16 {
		issues = append(issues[:16], fmt.Sprintf("and %d further coverage issues", len(issues)-16))
	}
	return valid, issues
}

func engineeringPlanDiagnostic(issues []string) string {
	return "ENGINEERING_PLAN_COVERAGE: " + strings.Join(issues, "; ")
}

var rateOnly = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?\s*(?:[gmk]bps|g|m|bps)\s*[-_]?$`)
var connectorOnly = regexp.MustCompile(`(?i)^(?:rj[- ]?45|lc(?:[-/ ]lc)?|sc(?:[-/ ]sc)?|mpo(?:[- ]?(?:8|12|16|24))?|mtp(?:[- ]?(?:8|12|16|24))?|qsfp(?:[+]|28|56|112|[- ]?dd)?|sfp(?:[+]|28|56)?|osfp)$`)

func IsPortDescriptor(value string) bool {
	value = strings.TrimSpace(value)
	return rateOnly.MatchString(value) || connectorOnly.MatchString(value)
}

func invalidTypedBindings(plan EngineeringPlan, in Input) (EngineeringPlan, []string) {
	var issues []string
	regions := plan.Regions[:0]
	for _, region := range plan.Regions {
		bindings := region.Bindings[:0]
		for _, b := range region.Bindings {
			valid := typedSampleValidator(b.Path)
			if valid != nil {
				populated, compatible := false, false
				for _, ev := range in.Evidence {
					row, _ := ev.Locator["row"].(int)
					if row < region.Start || row > region.End {
						continue
					}
					raw, _ := ev.Raw.(map[string]any)
					cells, _ := raw["cells"].(map[string]any)
					value, _ := cells[strconv.Itoa(b.Column)].(string)
					value = strings.TrimSpace(value)
					if value == "" || strings.HasPrefix(value, "#") || value == "-" || value == "—" {
						continue
					}
					populated = true
					compatible = compatible || valid(value)
				}
				if populated && !compatible {
					issues = append(issues, fmt.Sprintf("region %q: column %d values do not support %s", region.Name, b.Column, b.Path))
					continue
				}
			}
			bindings = append(bindings, b)
		}
		if len(bindings) > 0 {
			region.Bindings = bindings
			regions = append(regions, region)
		}
	}
	plan.Regions = regions
	return plan, issues
}

func typedSampleValidator(path string) func(string) bool {
	switch path {
	case "endpoint_a.port", "endpoint_b.port", "interface.port":
		return func(value string) bool { return !IsPortDescriptor(value) }
	case "interface.mac":
		return func(value string) bool { _, err := net.ParseMAC(value); return err == nil }
	case "interface.address", "network.management_ip", "network.loopback_ip":
		return func(value string) bool {
			if _, err := netip.ParseAddr(value); err == nil {
				return true
			}
			_, err := netip.ParsePrefix(value)
			return err == nil
		}
	}
	return nil
}
