package kernel

import "testing"

func TestExtractCoTTrace(t *testing.T) {
	t.Run("normal_reasoning_tag", func(t *testing.T) {
		raw := "<reasoning>\nLine 1\nLine 2\n</reasoning>\n<decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"ok\"}]</decision>"
		got := extractCoTTrace(raw)
		if got != "Line 1\nLine 2" {
			t.Fatalf("got %q, want %q", got, "Line 1\nLine 2")
		}
	})

	t.Run("leading_decision_tag_returns_empty_not_tag", func(t *testing.T) {
		raw := "<decision>\n[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"ok\"}]\n</decision>"
		got := extractCoTTrace(raw)
		if got != "" {
			t.Fatalf("expected empty CoT when reply starts with <decision>, got %q", got)
		}
	})

	t.Run("empty_reasoning_tag_with_prefix_before_decision", func(t *testing.T) {
		raw := "<reasoning>   </reasoning>\nMarket looks range-bound.\n<decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"ok\"}]</decision>"
		got := extractCoTTrace(raw)
		if got != "Market looks range-bound." {
			t.Fatalf("got %q, want %q", got, "Market looks range-bound.")
		}
	})

	t.Run("json_code_fence_without_decision_tag", func(t *testing.T) {
		raw := "Short analysis.\n```json\n[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"ok\"}]\n```"
		got := extractCoTTrace(raw)
		if got != "Short analysis." {
			t.Fatalf("got %q, want %q", got, "Short analysis.")
		}
	})

	t.Run("parse_full_decision_with_merged_reasoning", func(t *testing.T) {
		raw := "<reasoning>\nDeep reasoning from reasoning_content.\n</reasoning>\n<decision>\n[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"no setup\"}]\n</decision>"
		fd, err := parseFullDecisionResponse(raw, 1000, 10, 0.5)
		if err != nil {
			t.Fatalf("parseFullDecisionResponse failed: %v", err)
		}
		if fd.CoTTrace != "Deep reasoning from reasoning_content." {
			t.Fatalf("unexpected CoTTrace: %q", fd.CoTTrace)
		}
		if len(fd.Decisions) != 1 || fd.Decisions[0].Action != "wait" {
			t.Fatalf("unexpected Decisions: %+v", fd.Decisions)
		}
	})

	t.Run("xml_fenced_decision_returns_empty_not_fence", func(t *testing.T) {
		raw := "```xml\n<decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"flat\"}]</decision>\n```"
		got := extractCoTTrace(raw)
		if got != "" {
			t.Fatalf("expected empty CoT when xml-fenced decision has no reasoning, got %q", got)
		}
	})

	t.Run("decision_only_reply_uses_compact_summary_fallback", func(t *testing.T) {
		raw := "<decision>\n[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"no clear edge\"}]\n</decision>"
		fd, err := parseFullDecisionResponse(raw, 1000, 10, 0.5)
		if err != nil {
			t.Fatalf("parseFullDecisionResponse failed: %v", err)
		}
		want := "[Model omitted <reasoning>; summarized from decisions]\n- BTCUSDT (wait): no clear edge"
		if fd.CoTTrace != want {
			t.Fatalf("CoTTrace mismatch:\ngot:  %q\nwant: %q", fd.CoTTrace, want)
		}
	})
}
