package monitor

import "testing"

func TestParseNvidia(t *testing.T) {
	gpus := parseNvidia("GeForce RTX 9000, 12, 1024, 8192, 48, [N/A]\nbroken line\n")
	if len(gpus) != 1 || *gpus[0].Percent != 12 || gpus[0].Memory.Total != 8192<<20 || gpus[0].Watts != nil {
		t.Fatalf("unexpected GPUs: %+v", gpus)
	}
}

func TestContainersMatchStatsByID(t *testing.T) {
	containers := parseContainers([]byte(`{"ID":"abc123","Names":"web","Image":"nginx","State":"running"}` + "\nnot json\n"))
	addStats(containers, []byte(`{"ID":"abc123","CPUPerc":"1.5%","MemUsage":"10MiB / 1GiB"}`))
	if len(containers) != 1 || containers[0].CPU != "1.5%" {
		t.Fatalf("unexpected containers: %+v", containers)
	}
}
