package app

import "testing"

func TestCareHoldRolloutKeepsAutoCompletionDisabled(t *testing.T) {
	s := &Service{C: Config{AutoComplete: true}}
	t.Setenv("ORDER_CARE_RETURN_HOLDS_ENABLED", "false")
	if err := s.EnableCareHoldsFromEnv(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORDER_CARE_RETURN_HOLDS_ENABLED", "true")
	if err := s.EnableCareHoldsFromEnv(); err == nil {
		t.Fatal("unsafe auto-completion rollout accepted")
	}
}
