package contextmenu

import (
	"path/filepath"

	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"howett.net/plist"
)

// Finder discovers Quick Actions from Info.plist + document.wflow and runs the shell action.
func nativeMenus(exe string, lang i18n.Language) (map[string]Tree, error) {
	home, err := userdirs.Home()
	if err != nil {
		return nil, err
	}
	env, err := userdirs.DesktopDirectoryEnv()
	if err != nil {
		return nil, err
	}
	cmdExe := launcher(exe, env, shellQuote)
	files := map[string]Tree{}
	for _, a := range menuActions {
		label := darwinMenuLabel(a.key, lang)
		dir := filepath.Join(home, "Library/Services", label+".workflow", "Contents")
		infoObj, wflowObj := buildDarwinQuickAction(a, label, cmdExe)
		for name, obj := range map[string]map[string]any{"Info.plist": infoObj, "document.wflow": wflowObj} {
			data, err := plist.Marshal(obj, plist.XMLFormat)
			if err != nil {
				return nil, err
			}
			files[filepath.Join(dir, name)] = menuFile(string(data), 0600)
		}
	}
	return files, nil
}

func buildDarwinQuickAction(a menuAction, label, cmdExe string) (map[string]any, map[string]any) {
	sendTypes := []string{"public.item"}
	inputType := "com.apple.Automator.fileSystemObject"
	if a.id == "policy" {
		sendTypes = []string{"public.folder"}
		inputType = "com.apple.Automator.folder"
	}
	service := map[string]any{
		"NSIconName":        "NSActionTemplate",
		"NSMenuItem":        map[string]any{"default": label},
		"NSMessage":         "runWorkflowAsService",
		"NSRequiredContext": map[string]any{"NSApplicationIdentifier": "com.apple.finder"},
		"NSSendFileTypes":   sendTypes,
	}
	infoObj := map[string]any{"NSServices": []map[string]any{service}}
	return infoObj, buildDarwinQuickActionWorkflow(a.darwinCommand(cmdExe, "\"$@\""), inputType)
}

func buildDarwinQuickActionWorkflow(command, inputType string) map[string]any {
	type dict = map[string]any
	action := dict{
		"AMAccepts":             dict{"Container": "List", "Optional": true, "Types": []string{"com.apple.cocoa.string"}},
		"AMActionVersion":       "2.0.3",
		"AMApplication":         []string{"Automator"},
		"AMParameterProperties": dict{},
		"AMProvides":            dict{"Container": "List", "Types": []string{"com.apple.cocoa.string"}},
		"ActionBundlePath":      "/System/Library/Automator/Run Shell Script.action",
		"ActionName":            "Run Shell Script",
		"ActionParameters":      dict{"COMMAND_STRING": command, "inputMethod": 1, "shell": "/bin/sh", "source": ""},
		"BundleIdentifier":      "com.apple.RunShellScript",
		"Class Name":            "RunShellScriptAction",
		"InputUUID":             "09072222-443B-473E-9576-905F914E0278",
		"OutputUUID":            "37B9677B-EF7D-410A-BE64-C6808E55FBEC",
		"UUID":                  "307857C3-7E1D-48F0-AD3C-F98A288923E1",
		"isViewVisible":         true,
	}
	meta := dict{
		"presentationMode":            15,
		"serviceApplicationBundleID":  "com.apple.finder",
		"serviceApplicationPath":      "/System/Library/CoreServices/Finder.app",
		"serviceInputTypeIdentifier":  inputType,
		"serviceOutputTypeIdentifier": "com.apple.Automator.nothing",
		"serviceProcessesInput":       0,
		"systemImageName":             "NSActionTemplate",
		"useAutomaticInputType":       0,
		"workflowTypeIdentifier":      "com.apple.Automator.quickAction",
	}
	return dict{
		"AMApplicationBuild":   "523",
		"AMApplicationVersion": "2.10",
		"AMDocumentVersion":    "2",
		"actions":              []dict{{"action": action, "isViewVisible": true}},
		"connectors":           dict{},
		"workflowMetaData":     meta,
	}
}

func legacyMenus() ([]string, error) {
	home, err := userdirs.Home()
	if err != nil {
		return nil, err
	}
	return legacyDarwinMenuPaths(home), nil
}
