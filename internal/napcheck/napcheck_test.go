package napcheck_test

import (
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/napcheck"
)

func TestCheck(t *testing.T) {
	sources := []string{
		"#0 2026-07-28 Matheus shipped the Gentis pubsub engine on 2026-07-28",
		"#1 2026-07-28 the deploy to farmers-core-service took 47 minutes",
		"#2 2026-07-29 he read internal/store/store.go and fixed the tail repair",
		"#3 2026-07-29 the team agreed to use Postgres with 3 read replicas",
	}

	tests := []struct {
		name        string
		summary     string
		wantNumbers string
		wantNames   string
	}{
		{
			name:    "faithful summary",
			summary: "Matheus shipped Gentis and deployed farmers-core-service in 47 minutes",
		},
		{
			name:    "dates copied from the source",
			summary: "between 2026-07-28 and 2026-07-29 the work landed",
		},
		{
			name:        "invented year",
			summary:     "Matheus shipped Gentis in 2019",
			wantNumbers: "2019",
		},
		{
			name:        "invented duration",
			summary:     "the deploy took 470 minutes",
			wantNumbers: "470",
		},
		{
			name:    "small counts are allowed",
			summary: "he closed 2 tasks and opened 11 more",
		},
		{
			name:        "large counts are checked",
			summary:     "he closed 130 tasks",
			wantNumbers: "130",
		},
		{
			name:    "leading zeros do not matter",
			summary: "the deploy took 047 minutes",
		},
		{
			name:      "invented name",
			summary:   "Matheus shipped Gentis with help from Fernanda",
			wantNames: "Fernanda",
		},
		{
			name:    "a sentence starter echoing the source is grounded",
			summary: "Shipped Gentis and the deploy finished",
		},
		{
			name:      "invented path",
			summary:   "he fixed internal/index/segment.go",
			wantNames: "internal/index/segment.go",
		},
		{
			name:    "source path is grounded",
			summary: "he fixed internal/store/store.go",
		},
		{
			name:      "invented identifier",
			summary:   "the fix landed in tailRepair",
			wantNames: "tailRepair",
		},
		{
			name:    "grounded name in another case",
			summary: "they chose POSTGRES for storage",
		},
		{
			name:    "part of a longer source word is grounded",
			summary: "the deploy to farmers-core finished",
		},
		{
			name:        "several inventions at once",
			summary:     "Fernanda deployed 2019 builds of PaymentGateway",
			wantNumbers: "2019",
			wantNames:   "Fernanda,PaymentGateway",
		},
		{
			name:    "short capitalised words are ignored",
			summary: "the CI and QA gates passed",
		},
		{
			name:    "ordinary words are never names",
			summary: "the deploy finished and everything worked",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := napcheck.Check(tt.summary, sources)

			if strings.Join(report.Numbers, ",") != tt.wantNumbers {
				t.Fatalf("numbers = %v, want %q", report.Numbers, tt.wantNumbers)
			}
			if strings.Join(report.Names, ",") != tt.wantNames {
				t.Fatalf("names = %v, want %q", report.Names, tt.wantNames)
			}
			if report.Grounded() != (tt.wantNumbers == "" && tt.wantNames == "") {
				t.Fatalf("Grounded = %v with %+v", report.Grounded(), report)
			}
		})
	}
}

func TestCheckReportsEachInventionOnce(t *testing.T) {
	report := napcheck.Check("Fernanda and Fernanda agreed on 2019 and 2019", []string{"#0 2026-07-28 nothing here"})

	if strings.Join(report.Numbers, ",") != "2019" {
		t.Fatalf("numbers = %v, want one entry", report.Numbers)
	}
	if strings.Join(report.Names, ",") != "Fernanda" {
		t.Fatalf("names = %v, want one entry", report.Names)
	}
}

func TestCheckWithoutSources(t *testing.T) {
	report := napcheck.Check("Fernanda arrived in 2019", nil)

	if report.Grounded() {
		t.Fatal("a summary with no source cannot be grounded")
	}
}

func TestCheckOfAnEmptySummary(t *testing.T) {
	report := napcheck.Check("", []string{"#0 2026-07-28 something"})

	if !report.Grounded() {
		t.Fatalf("empty summary reported %+v", report)
	}
}
