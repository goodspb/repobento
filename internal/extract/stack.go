package extract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// nodeFrameworks are checked in order; the first entry of a pair "hides"
// later ones listed in its suppress set (e.g. Next.js implies React).
var nodeFrameworks = []struct {
	dep, label string
	suppress   []string
}{
	{"next", "Next.js", []string{"react"}},
	{"nuxt", "Nuxt", []string{"vue"}},
	{"react-native", "React Native", []string{"react"}},
	{"@nestjs/core", "NestJS", []string{"express"}},
	{"@angular/core", "Angular", nil},
	{"react", "React", nil},
	{"vue", "Vue", nil},
	{"svelte", "Svelte", nil},
	{"electron", "Electron", nil},
	{"express", "Express", nil},
}

// Stack infers the technology stack of dir from marker files.
func Stack(dir string) []string {
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}
	var stack []string
	if has("go.mod") {
		stack = append(stack, "Go")
	}
	if has("package.json") {
		stack = append(stack, nodeStack(dir, has("tsconfig.json"))...)
	}
	if jvm := jvmStack(dir, has); jvm != "" {
		stack = append(stack, jvm)
	}
	if has("pyproject.toml") || has("requirements.txt") || has("setup.py") {
		stack = append(stack, "Python")
	}
	if has("Cargo.toml") {
		stack = append(stack, "Rust")
	}
	if has("pubspec.yaml") {
		stack = append(stack, dartStack(dir))
	}
	if has("Package.swift") {
		stack = append(stack, "Swift")
	}
	return stack
}

func nodeStack(dir string, hasTSConfig bool) []string {
	data, _ := readSmallFile(filepath.Join(dir, "package.json"))
	var pkg struct {
		Deps    map[string]string `json:"dependencies"`
		DevDeps map[string]string `json:"devDependencies"`
	}
	_ = json.Unmarshal([]byte(data), &pkg) // malformed package.json still means Node
	dep := func(name string) bool {
		_, a := pkg.Deps[name]
		_, b := pkg.DevDeps[name]
		return a || b
	}

	lang := "Node.js"
	if hasTSConfig || dep("typescript") {
		lang = "TypeScript"
	}
	out := []string{lang}
	suppressed := map[string]bool{}
	for _, fw := range nodeFrameworks {
		if suppressed[fw.dep] || !dep(fw.dep) {
			continue
		}
		out = append(out, fw.label)
		for _, s := range fw.suppress {
			suppressed[s] = true
		}
	}
	return out
}

func jvmStack(dir string, has func(string) bool) string {
	switch {
	case has("build.gradle.kts"):
		return "Kotlin"
	case has("build.gradle"):
		data, _ := readSmallFile(filepath.Join(dir, "build.gradle"))
		if strings.Contains(strings.ToLower(data), "kotlin") {
			return "Kotlin"
		}
		return "Java"
	case has("pom.xml"):
		return "Java"
	}
	return ""
}

func dartStack(dir string) string {
	data, _ := readSmallFile(filepath.Join(dir, "pubspec.yaml"))
	if strings.Contains(data, "sdk: flutter") {
		return "Flutter"
	}
	return "Dart"
}
