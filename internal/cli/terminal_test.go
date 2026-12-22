package cli

import "testing"

func TestTerminalEnvironmentSupportsKittyGraphics(t *testing.T) {
	clearTerminalEnvironment(t)

	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "kitty window", key: "KITTY_WINDOW_ID", value: "1"},
		{name: "wezterm executable", key: "WEZTERM_EXECUTABLE", value: "/usr/bin/wezterm"},
		{name: "ghostty resources", key: "GHOSTTY_RESOURCES_DIR", value: "/Applications/Ghostty.app/Contents/Resources"},
		{name: "term program", key: "TERM_PROGRAM", value: "WezTerm"},
		{name: "term", key: "TERM", value: "xterm-kitty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearTerminalEnvironment(t)
			t.Setenv(tt.key, tt.value)
			if !terminalEnvironmentSupportsKittyGraphics() {
				t.Fatalf("expected %s=%q to report Kitty graphics support", tt.key, tt.value)
			}
		})
	}
}

func TestTerminalEnvironmentDoesNotReportUnknownTerminal(t *testing.T) {
	clearTerminalEnvironment(t)
	t.Setenv("TERM", "xterm-256color")

	if terminalEnvironmentSupportsKittyGraphics() {
		t.Fatal("unexpected Kitty graphics support from generic TERM")
	}
}

func TestTerminalEnvironmentIgnoresVariablesInheritedByAnotherTerminal(t *testing.T) {
	for _, inherited := range []string{"KITTY_WINDOW_ID", "WEZTERM_EXECUTABLE", "GHOSTTY_RESOURCES_DIR"} {
		t.Run(inherited, func(t *testing.T) {
			clearTerminalEnvironment(t)
			t.Setenv(inherited, "1")
			t.Setenv("TERM", "xterm-256color")
			t.Setenv("TERM_PROGRAM", "vscode")
			if terminalEnvironmentSupportsKittyGraphics() {
				t.Fatalf("unexpected Kitty graphics support from inherited %s", inherited)
			}
		})
	}

	// Kitty sets TERM but not TERM_PROGRAM, so the latter can be inherited.
	clearTerminalEnvironment(t)
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	if !terminalEnvironmentSupportsKittyGraphics() {
		t.Fatal("expected Kitty graphics support from TERM")
	}
}

func TestInsideTerminalMultiplexer(t *testing.T) {
	clearTerminalEnvironment(t)
	t.Setenv("KITTY_WINDOW_ID", "1")
	if insideTerminalMultiplexer() {
		t.Fatal("unexpected multiplexer in a plain Kitty environment")
	}

	for _, name := range []string{"TMUX", "STY", "ZELLIJ"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "0")
			if !insideTerminalMultiplexer() {
				t.Fatalf("expected %s to report a multiplexer", name)
			}
		})
	}
}

func clearTerminalEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"KITTY_WINDOW_ID",
		"WEZTERM_EXECUTABLE",
		"GHOSTTY_RESOURCES_DIR",
		"GHOSTTY_BIN_DIR",
		"TERM_PROGRAM",
		"TERM",
		"TMUX",
		"STY",
		"ZELLIJ",
	} {
		t.Setenv(key, "")
	}
}
