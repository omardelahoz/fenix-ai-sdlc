package envcheck

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// RefreshProcessPath appends any missing Machine or User PATH entries from the Windows registry
// into the current process PATH so child processes (e.g., flutter.bat, .dotnet\tools) work even
// when fenix ui was launched from an older shell session. No-op on non-Windows platforms.
func RefreshProcessPath() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	machinePath := queryWindowsRegPath(`HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Environment`)
	userPath := queryWindowsRegPath(`HKCU\Environment`)
	return mergePathEnv(machinePath + ";" + userPath)
}

func queryWindowsRegPath(key string) string {
	out, err := exec.Command("reg", "query", key, "/v", "Path").Output()
	if err != nil {
		return ""
	}
	return parseRegQueryPath(string(out))
}

func parseRegQueryPath(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		low := strings.ToLower(trimmed)
		if !strings.HasPrefix(low, "path") {
			continue
		}
		// Format: Path    REG_EXPAND_SZ    C:\...;C:\...
		fields := strings.Fields(trimmed)
		if len(fields) < 3 {
			continue
		}
		idx := strings.Index(trimmed, fields[1])
		if idx < 0 {
			continue
		}
		val := strings.TrimSpace(trimmed[idx+len(fields[1]):])
		return os.ExpandEnv(val)
	}
	return ""
}

func mergePathEnv(extra string) []string {
	cur := os.Getenv("PATH")
	seen := make(map[string]bool)
	var merged []string
	add := func(p string) bool {
		t := strings.TrimSpace(p)
		if t == "" {
			return false
		}
		norm := strings.ToLower(strings.TrimRight(t, `\/`))
		if seen[norm] {
			return false
		}
		seen[norm] = true
		merged = append(merged, t)
		return true
	}
	for _, p := range strings.Split(cur, string(os.PathListSeparator)) {
		add(p)
	}
	var added []string
	for _, p := range strings.Split(extra, ";") {
		if add(p) {
			added = append(added, strings.TrimSpace(p))
		}
	}
	if len(added) > 0 {
		_ = os.Setenv("PATH", strings.Join(merged, string(os.PathListSeparator)))
	}
	return added
}
