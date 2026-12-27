package setup

import (
	"strings"
	"testing"
)

func TestUnit(t *testing.T) {
	text, err := writeUnit(Service{Role: Hub, Args: []string{"hub", "run", "--listen", ":443"}}, "/usr/bin/sysvira", false)
	if err != nil || !strings.Contains(text, "ExecStart=/usr/bin/sysvira hub run --listen :443\n") || !strings.Contains(text, "AmbientCapabilities=CAP_NET_BIND_SERVICE\n") || strings.Contains(text, "PTRACE") {
		t.Errorf("hub: %v\n%s", err, text)
	}
	text, err = writeUnit(Service{Role: Agent, Args: []string{"agent", "run"}}, "/usr/bin/sysvira", true)
	if err != nil || !strings.Contains(text, "SupplementaryGroups=docker\n") || strings.Contains(text, "NET_BIND") {
		t.Errorf("agent: %v\n%s", err, text)
	}
	if _, err := writeUnit(Service{Role: Hub, Args: []string{"x\nExecStartPre=evil"}}, "/usr/bin/sysvira", false); err == nil {
		t.Error("a line break was accepted")
	}
}
