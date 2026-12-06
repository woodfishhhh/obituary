package userdirs

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/woodfishhhh/obituary/internal/agentid"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

func homeSub(parts ...string) (string, error) {
	home, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{home}, parts...)...), nil
}

func homeOverrideSub(env string, parts ...string) (string, error) {
	home, err := agentDir(env, "")
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{home}, parts...)...), nil
}

func xdgAgentDir(env, name string) (string, error) {
	if dir := os.Getenv(env); dir != "" {
		return directoryAbs(dir)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		var err error
		if base, err = homeSub(".config"); err != nil {
			return "", err
		}
	}
	base, err := directoryAbs(base)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, name), nil
}

func expandTildePath(path string, baseHome func() (string, error)) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := baseHome()
		if err != nil {
			return "", err
		}
		path = home + path[1:]
	}
	return directoryAbs(path)
}

func AntigravityDir() (string, error)     { return homeSub(".gemini", "config") }
func ClineDir() (string, error)           { return agentDir("CLINE_DIR", ".cline") }
func CodeBuddyDir() (string, error)       { return agentDir("CODEBUDDY_CONFIG_DIR", ".codebuddy") }
func CodeBuddyIDEDir() (string, error)    { return homeSub(".codebuddy") }
func CodeBuddyLegacyMCP() (string, error) { return homeSub(".codebuddy.json") }
func CopilotDir() (string, error)         { return agentDir("COPILOT_HOME", ".copilot") }
func CursorDir() (string, error)          { return homeSub(".cursor") }
func DroidDir() (string, error)           { return homeOverrideSub("FACTORY_HOME_OVERRIDE", ".factory") }
func GeminiDir() (string, error)          { return homeOverrideSub("GEMINI_CLI_HOME", ".gemini") }
func GeminiSkillsDir() (string, error) {
	return homeOverrideSub("GEMINI_CLI_HOME", ".agents", "skills")
}
func KiloCodeDir() (string, error)   { return xdgAgentDir("KILO_CONFIG_DIR", "kilo") }
func KimiDir() (string, error)       { return agentDir("KIMI_SHARE_DIR", ".kimi") }
func KimiSkillsDir() (string, error) { return homeSub(".kimi", "skills") }
func LingmaDir() (string, error)     { return homeSub(".lingma") }
func MiniMaxDir() (string, error)    { return MiniMaxProfileDir("") }
func OpenCodeDir() (string, error)   { return xdgAgentDir("OPENCODE_CONFIG_DIR", "opencode") }
func QoderDir() (string, error)      { return agentDir("QODER_CONFIG_DIR", ".qoder") }
func QoderCNDir() (string, error)    { return agentDir("QODERCN_CONFIG_DIR", ".qoder-cn") }
func QoderWorkDir() (string, error)  { return homeSub(".qoderwork") }
func RooDir() (string, error)        { return agentDir("", ".roo") }
func TraeDir() (string, error)       { return homeSub(".trae") }
func TraeCNDir() (string, error)     { return homeSub(".trae-cn") }
func WorkBuddyDir() (string, error)  { return homeSub(".workbuddy") }
func ZCodeDir() (string, error)      { return homeSub(".zcode") }

func ClineDataDir() (string, error) {
	if dir := os.Getenv("CLINE_DATA_DIR"); dir != "" {
		return directoryAbs(dir)
	}
	dir, err := ClineDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "data"), nil
}

func DeepSeekDir() (string, error) {
	value := os.Getenv("DSH_HOME")
	if strings.TrimSpace(value) == "" {
		return homeSub(".dsh")
	}
	return expandTildePath(value, Home)
}

func DeepSeekProfileDir(name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
		return "", fmt.Errorf("DeepSeek profile must be one directory name")
	}
	root, err := DeepSeekDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, "profiles", name)
	if err := pathutil.Unchanged(path); err != nil {
		return "", err
	}
	return directoryAbs(path)
}

func HermesDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("HERMES_HOME")); dir != "" {
		if strings.HasPrefix(dir, "~") || strings.ContainsAny(dir, "$%") {
			return "", fmt.Errorf("HERMES_HOME must contain an expanded directory path")
		}
		return directoryAbs(dir)
	}
	suffix := os.Getenv("HERMES_DATA_DIR_SUFFIX")
	if strings.ContainsAny(suffix, `/\:`) || strings.HasSuffix(suffix, ".") || strings.HasSuffix(suffix, " ") {
		return "", fmt.Errorf("HERMES_DATA_DIR_SUFFIX must be a directory-name suffix")
	}
	if runtime.GOOS == "windows" {
		return hermesWindowsDir(suffix)
	}
	p, err := homeSub(".hermes" + suffix)
	if err != nil {
		return "", err
	}
	return directoryAbs(p)
}

func hermesWindowsDir(suffix string) (string, error) {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		var err error
		if base, err = homeSub("AppData", "Local"); err != nil {
			return "", err
		}
	}
	base, err := directoryAbs(base)
	if err != nil {
		return "", err
	}
	return directoryAbs(filepath.Join(base, "hermes"+suffix))
}

func MiniMaxProfileDir(profile string) (string, error) {
	for _, name := range []string{"MINIMAX_DATA_DIR", "MAVIS_DATA_DIR"} {
		if dir := strings.TrimSpace(os.Getenv(name)); dir != "" {
			return directoryAbs(dir)
		}
	}
	if strings.ContainsAny(profile, `/\:<>"|?*`) || strings.TrimSpace(profile) != profile || strings.ContainsAny(profile, "\x00\r\n") || strings.HasSuffix(profile, ".") {
		return "", fmt.Errorf("MiniMax profile must be a single stable directory suffix")
	}
	name := ".minimax"
	if profile != "" {
		name += "-" + profile
	}
	p, err := homeSub(name)
	if err != nil {
		return "", err
	}
	return directoryAbs(p)
}

func MiniMaxInstallDir() (string, error) {
	if dir := os.Getenv("MCODE_INSTALL_DIR"); dir != "" {
		return directoryAbs(dir)
	}
	return homeSub(".minimax-code")
}

func OMPDir() (string, error) {
	profile, set := os.LookupEnv("OMP_PROFILE")
	if !set {
		profile = os.Getenv("PI_PROFILE")
	}
	if profile = strings.TrimSpace(profile); profile != "" && profile != "default" {
		return "", fmt.Errorf("OMP named profiles are not supported by this installer")
	}
	if dir := os.Getenv("PI_CODING_AGENT_DIR"); dir != "" {
		return directoryAbs(dir)
	}
	home, err := Home()
	if err != nil {
		return "", err
	}
	name := os.Getenv("PI_CONFIG_DIR")
	if name == "" {
		name = ".omp"
	}
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("PI_CONFIG_DIR must be a home-relative directory name")
	}
	root := filepath.Join(home, name)
	if err := pathutil.Unchanged(root); err != nil {
		return "", err
	}
	return directoryAbs(filepath.Join(root, "agent"))
}

func OpenClawDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("OPENCLAW_STATE_DIR")); dir != "" {
		return expandTildePath(dir, openClawHome)
	}
	if profile := strings.TrimSpace(os.Getenv("OPENCLAW_PROFILE")); profile != "" && !strings.EqualFold(profile, "default") {
		return "", fmt.Errorf("OpenClaw named profiles require an explicit OPENCLAW_STATE_DIR")
	}
	home, err := openClawHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".openclaw"), nil
}

func OpenClawConfigFile() (string, error) {
	if path := strings.TrimSpace(os.Getenv("OPENCLAW_CONFIG_PATH")); path != "" {
		return expandTildePath(path, openClawHome)
	}
	dir, err := OpenClawDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "openclaw.json"), nil
}

func openClawHome() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("OPENCLAW_HOME")); dir != "" && dir != "undefined" && dir != "null" {
		return expandTildePath(dir, Home)
	}
	return Home()
}

func OpenClawSkillsDir() (string, bool, error) {
	root, err := OpenClawDir()
	if err != nil {
		return "", false, err
	}
	home, err := openClawHome()
	if err != nil {
		return "", false, err
	}
	if root == filepath.Join(home, ".openclaw") {
		return filepath.Join(home, ".agents", "skills"), true, nil
	}
	return filepath.Join(root, "skills"), false, nil
}

func OpenCodeConfigOverride() (string, error) {
	if path := os.Getenv("OPENCODE_CONFIG"); path != "" {
		return directoryAbs(path)
	}
	return "", nil
}

func PiDir() (string, error) {
	if dir := os.Getenv("PI_CODING_AGENT_DIR"); dir != "" {
		return expandTildePath(dir, Home)
	}
	return homeSub(".pi", "agent")
}

func VibeDir() (string, error) {
	if dir := os.Getenv("VIBE_HOME"); dir != "" {
		return expandTildePath(dir, Home)
	}
	return homeSub(".vibe")
}

func init() {
	for _, entry := range []AgentDirectory{
		{"antigravity", AntigravityDir}, {"cline", ClineDir}, {"codebuddy", CodeBuddyDir},
		{"codebuddy-ide", CodeBuddyIDEDir}, {"copilot", CopilotDir}, {"cursor", CursorDir},
		{"deepseek-harness", DeepSeekDir}, {"droid", DroidDir}, {"gemini", GeminiDir},
		{"hermes", HermesDir}, {"kilocode", KiloCodeDir}, {"kimi", KimiDir},
		{"lingma", LingmaDir}, {"minimax-code", MiniMaxDir}, {"omp", OMPDir},
		{"openclaw", OpenClawDir}, {"opencode", OpenCodeDir}, {"pi", PiDir},
		{"qoder", QoderDir}, {"qoder-cn", QoderCNDir}, {"qoderwork", QoderWorkDir},
		{"roo", RooDir}, {"trae", TraeDir}, {"trae-cn", TraeCNDir},
		{"vibe", VibeDir}, {"workbuddy", WorkBuddyDir}, {agentid.ZCode, ZCodeDir},
	} {
		RegisterAgentDirectory(entry)
	}
}
