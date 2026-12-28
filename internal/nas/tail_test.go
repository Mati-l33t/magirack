package nas

import "testing"

func TestLevelOf(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"GET /errors 200": 6, "[ERROR] disk": 3, "[error] disk": 3, `{"level":"warn","msg":"x"}`: 4, "2026 WARN x": 4,
		"level=info no error": 6, "FATAL: no": 3, "[warning] x": 4,
	} {
		if got := levelOf(text); got != want {
			t.Errorf("level of %q = %d, want %d", text, got, want)
		}
	}
}
