package extract

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func TestStack(t *testing.T) {
	root := t.TempDir()
	files := map[string]map[string]string{
		"go":      {"go.mod": "module x"},
		"next":    {"package.json": `{"dependencies":{"next":"1","react":"1"},"devDependencies":{"typescript":"5"}}`},
		"nest":    {"package.json": `{"dependencies":{"@nestjs/core":"1","express":"4"}}`, "tsconfig.json": "{}"},
		"node":    {"package.json": `{broken`},
		"react":   {"package.json": `{"dependencies":{"react":"18","electron":"30"}}`},
		"maven":   {"pom.xml": "<project/>"},
		"gradle":  {"build.gradle": "apply plugin: 'java'"},
		"gradlek": {"build.gradle": "plugins { id 'org.jetbrains.kotlin.jvm' }"},
		"kts":     {"build.gradle.kts": ""},
		"py":      {"requirements.txt": "", "setup.py": ""},
		"rust":    {"Cargo.toml": ""},
		"flutter": {"pubspec.yaml": "dependencies:\n  flutter:\n    sdk: flutter\n"},
		"dart":    {"pubspec.yaml": "name: x\n"},
		"swift":   {"Package.swift": ""},
		"multi":   {"go.mod": "", "package.json": "{}", "pyproject.toml": ""},
		"none":    {"notes.txt": ""},
	}
	want := map[string][]string{
		"go":      {"Go"},
		"next":    {"TypeScript", "Next.js"},
		"nest":    {"TypeScript", "NestJS"},
		"node":    {"Node.js"},
		"react":   {"Node.js", "React", "Electron"},
		"maven":   {"Java"},
		"gradle":  {"Java"},
		"gradlek": {"Kotlin"},
		"kts":     {"Kotlin"},
		"py":      {"Python"},
		"rust":    {"Rust"},
		"flutter": {"Flutter"},
		"dart":    {"Dart"},
		"swift":   {"Swift"},
		"multi":   {"Go", "Node.js", "Python"},
		"none":    nil,
	}
	for dir, fs := range files {
		for name, body := range fs {
			testutil.WriteFile(t, root, dir+"/"+name, body)
		}
		if got := Stack(filepath.Join(root, dir)); !reflect.DeepEqual(got, want[dir]) {
			t.Errorf("%s: got %v, want %v", dir, got, want[dir])
		}
	}
}
