package remote

import (
	"strings"
	"testing"
)

func TestParseStorageDetailSortsAndMarksReasons(t *testing.T) {
	out := strings.Join([]string{
		"FILESYSTEM\t/dev/vda1",
		"DF\t167772160\t65011712\t94371840\t41%",
		"PATH\t/",
		"ENTRY\t1073741824\tfolder\t/var/log",
		"ENTRY\t1048576\tfolder\t/var/cache/nginx",
		"ENTRY\t2097152\tfile\t/etc/passwd",
	}, "\n")
	detail := parseStorageDetail(out, "/", "/")
	if len(detail.Entries) != 3 {
		t.Fatalf("entries = %d", len(detail.Entries))
	}
	if detail.Entries[0].Name != "log" || detail.Entries[0].Kind != "folder" {
		t.Fatalf("largest entry = %+v", detail.Entries[0])
	}
	if !strings.Contains(detail.Entries[0].Reason, "Logs") {
		t.Errorf("log reason = %q", detail.Entries[0].Reason)
	}
	if detail.Entries[0].Protected {
		t.Error("/var/log should be manageable")
	}
	if !strings.Contains(detail.Entries[1].Reason, "configuration") || !detail.Entries[1].Protected || detail.Entries[1].Deletable {
		t.Errorf("etc entry = %+v", detail.Entries[1])
	}
	if !strings.Contains(detail.Entries[2].Reason, "Caches") {
		t.Errorf("cache reason = %q", detail.Entries[2].Reason)
	}
	if detail.Entries[2].Protected || !detail.Entries[2].Deletable {
		t.Error("/var/cache/nginx should be manageable")
	}
	if detail.TotalBytes != 1076887552 {
		t.Errorf("total bytes = %d", detail.TotalBytes)
	}
	if detail.MountPercent != "41%" || detail.MountSize != "160.0 GiB" {
		t.Errorf("mount = %q size = %q", detail.MountPercent, detail.MountSize)
	}
	if detail.Crumbs[0].Path != "/" {
		t.Errorf("crumbs = %+v", detail.Crumbs)
	}
}

func TestStoragePathValidationAndProtection(t *testing.T) {
	mount, target, err := cleanStorageTarget("/data", "/data/app/releases")
	if err != nil || mount != "/data" || target != "/data/app/releases" {
		t.Fatalf("valid path failed: %q %q %v", mount, target, err)
	}
	for _, bad := range []string{"/etc/shadow", "/data/../etc", "/data/a\nb", "relative/path"} {
		if _, _, err := cleanStorageTarget("/data", bad); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
	if _, _, err := cleanStorageTarget("/data", "/data2/app"); err == nil {
		t.Error("sibling prefix must be rejected")
	}
	if !storageProtected("/", "/etc") || !storageProtected("/", "/var/lib/docker") {
		t.Error("critical root paths must be protected")
	}
	if storageProtected("/", "/var/log") || storageProtected("/data", "/data/app") {
		t.Error("manageable folders should not be protected")
	}
}

func TestParseStorageDelete(t *testing.T) {
	res, err := parseStorageDelete("DELETED\t/var/log/old.log\nDELETED\t/var/cache/x\n", 2)
	if err != nil || len(res.Deleted) != 2 || res.Message != "Deleted 2 entries" {
		t.Fatalf("result = %+v err=%v", res, err)
	}
	res, err = parseStorageDelete("DELETED\t/a\nFAILED\t/b\n", 2)
	if err != nil || len(res.Failed) != 1 || !strings.Contains(res.Message, "1 failed") {
		t.Fatalf("partial result = %+v err=%v", res, err)
	}
	if _, err := parseStorageDelete("FAILED\t/a\n", 1); err == nil {
		t.Error("all-failed deletion should return an error")
	}
}

func TestParseHealthDetailAndAlerts(t *testing.T) {
	out := strings.Join([]string{
		"UPTIME\tup 2 days",
		"CORES\t4",
		"CPU_MODEL\tTest CPU",
		"CPU\t%CPU(s): 95.0 us, 0.0 sy, 5.0 id",
		"LOAD\t0.40 0.35 0.30",
		"MEM\t17179869184\t16106127360\t1073741824\t1073741824",
		"SWAP\t2147483648\t1932735283",
		"SWAPPINESS\t60",
		"PROC_TOTAL\t150",
		"PROC\t123\troot\t62.5\t12.0\t204800\tphp\tphp-fpm: pool www",
		"PROC\t456\tdeploy\t4.0\t30.0\t512000\tpostgres\tpostgres: writer",
	}, "\n")
	detail := parseHealthDetail(out)
	if detail.Cores != "4" || detail.CPUModel != "Test CPU" {
		t.Fatalf("basic fields = %+v", detail)
	}
	if detail.CPUPercent < 94 || detail.CPUPercent > 96 {
		t.Errorf("cpu percent = %v", detail.CPUPercent)
	}
	if detail.MemoryPercent < 93 || detail.MemoryPercent > 94 {
		t.Errorf("memory percent = %v", detail.MemoryPercent)
	}
	if detail.SwapPercent < 89 || detail.SwapPercent > 91 {
		t.Errorf("swap percent = %v", detail.SwapPercent)
	}
	if detail.ProcessCount != 150 || len(detail.TopCPU) != 2 || detail.TopCPU[0].Name != "php" {
		t.Errorf("processes = %+v", detail)
	}
	if detail.TopCPU[0].RSS != "200.0 MiB" || detail.TopCPU[0].Command != "php-fpm: pool www" {
		t.Errorf("process parse = %+v", detail.TopCPU[0])
	}
	if len(detail.Alerts) < 3 {
		t.Errorf("expected high CPU/memory/swap alerts, got %+v", detail.Alerts)
	}
	if detail.TopMemory[0].Name != "postgres" {
		t.Errorf("top memory = %+v", detail.TopMemory[0])
	}
}
