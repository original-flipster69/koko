package config

import (
	"strings"
	"testing"
)

func TestOutputModeValidate(t *testing.T) {
	for _, ok := range []OutputMode{"", OutputFull, OutputInfo, OutputMinimal, OutputQuiet} {
		if err := ok.Validate(); err != nil {
			t.Errorf("mode %q should be valid: %v", ok, err)
		}
	}
	for _, bad := range []OutputMode{"loud", "verbose", "DEBUG"} {
		if err := bad.Validate(); err == nil {
			t.Errorf("mode %q should be rejected", bad)
		}
	}
}

func TestDefaultOutputModeIsInfo(t *testing.T) {
	cfg := defaultConf()
	if cfg.Style.OutputMode != OutputInfo {
		t.Errorf("default output_mode: got %q, want %q", cfg.Style.OutputMode, OutputInfo)
	}
	if err := cfg.Style.OutputMode.Validate(); err != nil {
		t.Errorf("default output_mode should validate: %v", err)
	}
}

func TestConfigValidateRejectsBadOutputMode(t *testing.T) {
	cfg := defaultConf()
	cfg.Llm.Provider = Ollama // no API key needed
	cfg.Llm.Model = "llama3"
	cfg.Style.OutputMode = "chatty"
	if err := cfg.Validate(); err == nil {
		t.Error("expected validation error for unknown output_mode")
	} else if !strings.Contains(err.Error(), "output_mode") {
		t.Errorf("error should mention output_mode: %v", err)
	}
}

func TestDiffOutputModeIsLive(t *testing.T) {
	cur := baseConfig()
	next := baseConfig()
	next.Style.OutputMode = OutputMinimal
	d := cur.Diff(next)
	if !d.OutputMode {
		t.Error("output_mode change should be detected as live")
	}
	if len(d.RestartLabels()) != 0 {
		t.Errorf("output_mode change must not require restart, got %v", d.RestartLabels())
	}
}
