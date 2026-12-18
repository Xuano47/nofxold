package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func buildOpenAIResp(content, reasoningContent, reasoning string) []byte {
	payload := map[string]any{
		"choices": []any{
			map[string]any{
				"message": map[string]any{
					"content":           content,
					"reasoning_content": reasoningContent,
					"reasoning":         reasoning,
				},
			},
		},
	}
	b, _ := json.Marshal(payload)
	return b
}

func buildOpenAIRespWithDetails(content string, details []map[string]any) []byte {
	payload := map[string]any{
		"choices": []any{
			map[string]any{
				"message": map[string]any{
					"content":           content,
					"reasoning_details": details,
				},
			},
		},
	}
	b, _ := json.Marshal(payload)
	return b
}

func TestParseMCPResponse_PreservesOutOfBandReasoning(t *testing.T) {
	c := NewClient(WithLogger(NewMockLogger())).(*Client)

	t.Run("content_only_decision_and_reasoning_content", func(t *testing.T) {
		body := buildOpenAIResp(
			"<decision>\n[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"no edge\"}]\n</decision>",
			"BTC 4h CVD negative, holding cash.",
			"",
		)
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !strings.Contains(got, "<reasoning>\nBTC 4h CVD negative, holding cash.\n</reasoning>") {
			t.Fatalf("expected merged <reasoning>, got:\n%s", got)
		}
		if !strings.Contains(got, "<decision>") {
			t.Fatalf("expected <decision> preserved, got:\n%s", got)
		}
	})

	t.Run("empty_reasoning_tag_filled_from_reasoning_content", func(t *testing.T) {
		body := buildOpenAIResp(
			"<reasoning>\n  \n</reasoning>\n<decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"flat\"}]</decision>",
			"Filled from reasoning_content",
			"",
		)
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !strings.Contains(got, "<reasoning>\nFilled from reasoning_content\n</reasoning>") {
			t.Fatalf("expected empty <reasoning> tag to be filled, got:\n%s", got)
		}
	})

	t.Run("non_empty_reasoning_tag_kept_intact", func(t *testing.T) {
		body := buildOpenAIResp(
			"<reasoning>Primary analysis</reasoning>\n<decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"ok\"}]</decision>",
			"Separate internal trace",
			"",
		)
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !strings.Contains(got, "<reasoning>Primary analysis</reasoning>") {
			t.Fatalf("expected existing <reasoning> to be preserved, got:\n%s", got)
		}
		if strings.Contains(got, "Separate internal trace") {
			t.Fatalf("did not expect duplicate overwrite when <reasoning> is already populated:\n%s", got)
		}
	})

	t.Run("openrouter_reasoning_alias_used", func(t *testing.T) {
		body := buildOpenAIResp(
			"```json\n[{\"symbol\":\"ETHUSDT\",\"action\":\"wait\",\"reasoning\":\"range\"}]\n```",
			"",
			"OpenRouter reasoning trace",
		)
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !strings.Contains(got, "<reasoning>\nOpenRouter reasoning trace\n</reasoning>") {
			t.Fatalf("expected OpenRouter reasoning alias merged, got:\n%s", got)
		}
	})

	t.Run("empty_content_without_decision_still_rejected", func(t *testing.T) {
		body := buildOpenAIResp(
			"   ",
			"Thinking aloud about <reasoning> tags without a real decision block",
			"",
		)
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if strings.TrimSpace(got) != "" {
			t.Fatalf("expected empty string when content is empty and reasoning_content lacks <decision>, got:\n%s", got)
		}
	})

	t.Run("empty_content_with_decision_in_reasoning_falls_back", func(t *testing.T) {
		raw := "<reasoning>Deep trace</reasoning><decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"ok\"}]</decision>"
		body := buildOpenAIResp("", raw, "")
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got != raw {
			t.Fatalf("expected fallback to reasoning_content, got:\n%s", got)
		}
	})

	t.Run("openrouter_reasoning_details_array_merged", func(t *testing.T) {
		body := buildOpenAIRespWithDetails(
			"<decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"flat\"}]</decision>",
			[]map[string]any{
				{"type": "reasoning.text", "text": "Step 1: check OI."},
				{"type": "reasoning.summary", "summary": "Step 2: wait."},
			},
		)
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !strings.Contains(got, "<reasoning>\nStep 1: check OI.\n\nStep 2: wait.\n</reasoning>") {
			t.Fatalf("expected reasoning_details merged, got:\n%s", got)
		}
	})

	t.Run("xml_fenced_decision_and_reasoning_content_merged", func(t *testing.T) {
		body := buildOpenAIResp(
			"```xml\n<decision>[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"flat\"}]</decision>\n```",
			"Thinking trace before xml fence",
			"",
		)
		got, err := c.parseMCPResponse(body)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !strings.Contains(got, "<reasoning>\nThinking trace before xml fence\n</reasoning>") {
			t.Fatalf("expected merged <reasoning> before xml fence, got:\n%s", got)
		}
	})
}

func TestClaudeParseMCPResponse_PreservesThinkingBlocks(t *testing.T) {
	cc := NewClaudeClientWithOptions(WithLogger(NewMockLogger())).(*ClaudeClient)
	payload := map[string]any{
		"content": []any{
			map[string]any{
				"type":     "thinking",
				"thinking": "Evaluating order flow and funding exhaustion.",
			},
			map[string]any{
				"type": "text",
				"text": "<decision>\n[{\"symbol\":\"BTCUSDT\",\"action\":\"wait\",\"reasoning\":\"flat\"}]\n</decision>",
			},
		},
	}
	b, _ := json.Marshal(payload)

	got, err := cc.parseMCPResponse(b)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.Contains(got, "<reasoning>\nEvaluating order flow and funding exhaustion.\n</reasoning>") {
		t.Fatalf("expected Claude thinking block merged into <reasoning>, got:\n%s", got)
	}
	if !strings.Contains(got, "<decision>") {
		t.Fatalf("expected <decision> preserved, got:\n%s", got)
	}
}
