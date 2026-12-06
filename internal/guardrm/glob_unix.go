//go:build !windows

package guardrm

func checkLeadingGlob(cwd string) string {
	return checkLeadingGlobScan(cwd)
}
