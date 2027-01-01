// Copyright © 2026 Peter Williams. All rights reserved.

package docs

// Package docs holds machine-checked documentation ledgers for pagecount.
//
// CompatRules mirrors COMPATIBILITY.md so `go test ./...` verifies that every repair, fallback,
// or damage-warning branch in internal/pdf is documented, tested, and tied to an ablation hook.

// EvidenceStatus records what existing corpus and arbiter archives show for a rule.
type EvidenceStatus string

const (
	Verified EvidenceStatus = "verified"
	Missing  EvidenceStatus = "missing"
	Refuted  EvidenceStatus = "refuted"
)

// RuleStatus records whether a compatibility rule is currently implemented or retired.
type RuleStatus string

const (
	RuleActive  RuleStatus = "active"
	RuleRetired RuleStatus = "retired"
)

// RuleEvidence summarizes archived evidence across validation, held-out, and strict-ablation runs.
type RuleEvidence struct {
	RECAP200       EvidenceStatus
	Damaged45      EvidenceStatus
	HeldOutArbiter EvidenceStatus
	StrictAblation EvidenceStatus
}

// CompatRule maps one compatibility/repair behavior to its source site, test, and ablation hook.
type CompatRule struct {
	ID            string
	Status        RuleStatus
	File          string // repo-relative Go file in internal/pdf
	Func          string // enclosing function or method name (empty if retired with the function)
	WarnFormat    string // exact d.warn format string, or "" for silent/retired rules
	RetiredSymbol string // symbol name that must stay absent when Status == RuleRetired
	TestName      string // Test* function in internal/pdf/*_test.go covering the rule
	AblationHook  string // concrete branch/commit/guard to toggle strict vs. compat behavior
	Evidence      RuleEvidence
}

// CompatRules is the authoritative ledger of compatibility behaviors in internal/pdf.
var CompatRules = []CompatRule{
	{
		ID:            "COMPAT-XREF-SCAN",
		Status:        RuleRetired,
		File:          "internal/pdf/xref.go",
		RetiredSymbol: "rebuild",
		TestName:      "TestDamagedXref",
		AblationHook:  "git diff c7a5c09..af28760 -- internal/pdf/xref.go internal/pdf/pages.go",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Verified,
			StrictAblation: Verified,
		},
	},
	{
		ID:            "COMPAT-TRAILER-UNION",
		Status:        RuleRetired,
		File:          "internal/pdf/xref.go",
		RetiredSymbol: "headerBefore",
		TestName:      "TestXRefStreamWidths",
		AblationHook:  "git diff c7a5c09..af28760 -- internal/pdf/xref.go (L175-L192 at c7a5c09)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Missing,
			HeldOutArbiter: Missing,
			StrictAblation: Verified,
		},
	},
	{
		ID:            "COMPAT-CATALOG-FALLBACK",
		Status:        RuleRetired,
		File:          "internal/pdf/xref.go",
		RetiredSymbol: "errXrefDamaged",
		TestName:      "TestDamagedXref",
		AblationHook:  "git diff c7a5c09..af28760 -- internal/pdf/xref.go (L196-L201 at c7a5c09)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Missing,
			HeldOutArbiter: Verified,
			StrictAblation: Verified,
		},
	},
	{
		ID:           "COMPAT-WARN-XREF-NEARBY",
		Status:       RuleActive,
		File:         "internal/pdf/xref.go",
		Func:         "openDocument",
		WarnFormat:   "startxref %d adjusted to offset %d",
		TestName:     "TestXrefLocalRecovery",
		AblationHook: "internal/pdf/xref.go:openDocument (drop findNearbyXref fallback)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Verified,
			StrictAblation: Verified,
		},
	},
	{
		ID:           "COMPAT-WARN-XREF-CATALOG",
		Status:       RuleActive,
		File:         "internal/pdf/xref.go",
		Func:         "openDocument",
		WarnFormat:   "trailer missing or invalid; using catalog %d %d R from xref",
		TestName:     "TestXrefLocalRecovery",
		AblationHook: "internal/pdf/xref.go:openDocument (refuse on trailerErr instead of findCatalog)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Missing,
			HeldOutArbiter: Verified,
			StrictAblation: Verified,
		},
	},
	{
		ID:           "COMPAT-WARN-COUNT-DISAGREE",
		Status:       RuleActive,
		File:         "internal/pdf/pages.go",
		Func:         "count",
		WarnFormat:   "/Count %s disagrees with walked tree %d",
		TestName:     "TestRootCount",
		AblationHook: "internal/pdf/pages.go:count (refuse on /Count disagreement)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Verified,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-WARN-CYCLE",
		Status:       RuleActive,
		File:         "internal/pdf/pages.go",
		Func:         "walk",
		WarnFormat:   "cycle in page tree",
		TestName:     "TestTreeDamage",
		AblationHook: "internal/pdf/pages.go:walk (return error instead of skipping onPath[r])",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-WARN-NON-DICT-KID",
		Status:       RuleActive,
		File:         "internal/pdf/pages.go",
		Func:         "walk",
		WarnFormat:   "page tree: kid %s is not a dictionary; counted as a page",
		TestName:     "TestTreeDamage",
		AblationHook: "internal/pdf/pages.go:walk (refuse non-Dict kid instead of n++)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Refuted,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-WARN-UNTYPED-INNER",
		Status:       RuleActive,
		File:         "internal/pdf/pages.go",
		Func:         "walk",
		WarnFormat:   "page tree: node with /Kids has no /Type; walked as /Pages",
		TestName:     "TestTreeDamage",
		AblationHook: "internal/pdf/pages.go:isInner (require typ == Name(\"Pages\"))",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Missing,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-WARN-ROOT-NOT-PAGES",
		Status:       RuleActive,
		File:         "internal/pdf/pages.go",
		Func:         "walk",
		WarnFormat:   "catalog /Pages is not a /Pages node; counted as one page",
		TestName:     "TestTreeDamage",
		AblationHook: "internal/pdf/pages.go:walk (refuse root when !isInner)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-WARN-LEAF-TYPE",
		Status:       RuleActive,
		File:         "internal/pdf/pages.go",
		Func:         "walk",
		WarnFormat:   "page tree: node with /Type %s counted as a page",
		TestName:     "TestTreeDamage",
		AblationHook: "internal/pdf/pages.go:walk (refuse leaf when typ != Name(\"Page\"))",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-WARN-OBJSTM-N",
		Status:       RuleActive,
		File:         "internal/pdf/objstm.go",
		Func:         "loadObjStm",
		WarnFormat:   "object stream %d: header holds %d of /N %d pairs",
		TestName:     "TestObjStmHeader",
		AblationHook: "internal/pdf/objstm.go:loadObjStm (return error on short /N header)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:     "COMPAT-WARN-OBJSTM-FIRST",
		Status: RuleActive,
		File:   "internal/pdf/objstm.go",
		Func:   "loadObjStm",
		WarnFormat: "object stream %d: /First outside the data; " +
			"objects taken to start after the header",
		TestName:     "TestObjStmHeader",
		AblationHook: "internal/pdf/objstm.go:loadObjStm (return error when badFirst)",
		Evidence: RuleEvidence{
			RECAP200:       Refuted,
			Damaged45:      Verified,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-SILENT-ZLIB-EOF",
		Status:       RuleActive,
		File:         "internal/pdf/objstm.go",
		Func:         "decodeStream",
		TestName:     "TestDecodeStream",
		AblationHook: "internal/pdf/objstm.go:decodeStream (drop io.ErrUnexpectedEOF exemption)",
		Evidence: RuleEvidence{
			RECAP200:       Missing,
			Damaged45:      Missing,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-SILENT-STREAM-CR",
		Status:       RuleActive,
		File:         "internal/pdf/object.go",
		Func:         "parseIndirect",
		TestName:     "TestStreamEOL",
		AblationHook: "internal/pdf/object.go:parseIndirect (require CRLF or LF after stream)",
		Evidence: RuleEvidence{
			RECAP200:       Missing,
			Damaged45:      Verified,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
	{
		ID:           "COMPAT-SILENT-XREF-19BYTE",
		Status:       RuleActive,
		File:         "internal/pdf/xref.go",
		Func:         "readTable",
		TestName:     "TestDamaged",
		AblationHook: "internal/pdf/xref.go:readTable (require 20-byte fixed xref rows)",
		Evidence: RuleEvidence{
			RECAP200:       Missing,
			Damaged45:      Verified,
			HeldOutArbiter: Missing,
			StrictAblation: Missing,
		},
	},
}
