package java

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A class is loaded by its full name and compiled from the path its source is given at: the name,
// the path and the source's own package and class must agree, and the tool must be given the
// source, or Android finds no class when Go asks for it.
func TestEveryClassIsWhereItsNameSaysAndIsCompiled(test *testing.T) {
	for _, class := range []struct{ name, path, source string }{
		{ScreenReaderClass, ScreenReaderPath, ScreenReader},
		{EmojiPictureClass, EmojiPicturePath, EmojiPicture},
		{FileChooserClass, FileChooserPath, FileChooser},
		{ActivityClass, ActivityPath, Activity},
	} {
		packageName, shortName, _ := cutLast(class.name, ".")
		if class.path != strings.ReplaceAll(class.name, ".", "/")+".java" ||
			!strings.Contains(class.source, "package "+packageName+";") ||
			!strings.Contains(class.source, "class "+shortName+" ") {
			test.Errorf("%s: the class's package, name and path %s disagree", class.name, class.path)
		}
		if !slices.Contains(Sources, Source{Path: class.path, Text: class.source}) {
			test.Errorf("%s: the tool is not given the class to compile", class.name)
		}
	}
}

// cutLast slices text around the last separator.
func cutLast(text, separator string) (before, after string, found bool) {
	index := strings.LastIndex(text, separator)
	if index < 0 {
		return text, "", false
	}
	return text[:index], text[index+len(separator):], true
}

// The C side of the bridge finds each Java method by name and JNI signature: the natives it
// registers (RegisterNatives) and the static methods it calls (GetStaticMethodID). A name or a
// signature that no longer matches the Java fails only on a phone, where the feature quietly
// turns itself off, so each one is checked here against the class's own declaration.
func TestEveryMethodTheBridgeLooksUpIsDeclaredInItsClass(test *testing.T) {
	bridges, err := filepath.Glob(filepath.Join("..", "*.c"))
	if err != nil || len(bridges) == 0 {
		test.Fatalf("no C bridge found next to the package (%v)", err)
	}
	lookedUp := 0
	for _, bridge := range bridges {
		code, err := os.ReadFile(bridge)
		if err != nil {
			test.Fatal(err)
		}
		className := classDefined.FindSubmatch(code)
		if className == nil {
			continue // a bridge to Android's own classes only
		}
		source := sourceOfClass(string(className[1]))
		if source == "" {
			test.Errorf("%s loads %s, which the package does not carry", bridge, className[1])
			continue
		}
		for _, method := range methodsLookedUp.FindAllSubmatch(code, -1) {
			name, signature := string(method[1]), string(method[2])+string(method[3])
			lookedUp++
			if declared := javaSignatures(source)[name]; !slices.Contains(declared, signature) {
				test.Errorf("%s looks up %s%s in %s, which declares %v", filepath.Base(bridge), name, signature, className[1], declared)
			}
		}
	}
	if lookedUp == 0 {
		test.Fatal("no method looked up in the bridge: the patterns no longer match the C")
	}
}

// classDefined finds the package's class a bridge loads; methodsLookedUp the name and signature
// (written on one line or split in two strings) of each native table entry and each static method
// a bridge finds in it.
var (
	classDefined    = regexp.MustCompile(`#define \w+_CLASS "io\.github\.akrck02\.gorenderer\.(\w+)"`)
	methodsLookedUp = regexp.MustCompile(`(?:\{|GetStaticMethodID\(env, found,)\s*"(\w+)",\s*"([^"]*)"\s*(?:"([^"]*)")?`)
	javaMethod      = regexp.MustCompile(`(?:static native|public static)\s+([\w\[\]]+)\s+(\w+)\s*\(([^)]*)\)`)
)

// sourceOfClass is the source of one of the package's classes, by its short name.
func sourceOfClass(shortName string) string {
	for _, source := range Sources {
		if strings.HasSuffix(source.Path, "/"+shortName+".java") {
			return source.Text
		}
	}
	return ""
}

// javaSignatures are the JNI signatures of a source's native and public static methods, by name.
func javaSignatures(source string) map[string][]string {
	signatures := map[string][]string{}
	for _, method := range javaMethod.FindAllStringSubmatch(source, -1) {
		signature := "("
		for _, parameter := range strings.Split(method[3], ",") {
			if fields := strings.Fields(parameter); len(fields) >= 2 {
				signature += jniType(fields[len(fields)-2])
			}
		}
		signatures[method[2]] = append(signatures[method[2]], signature+")"+jniType(method[1]))
	}
	return signatures
}

// jniType is a Java type as a JNI signature writes it; "?" for a type the bridge does not use, so
// a method taking it matches nothing and the test says so.
func jniType(javaType string) string {
	if element, isArray := strings.CutSuffix(javaType, "[]"); isArray {
		return "[" + jniType(element)
	}
	switch javaType {
	case "void":
		return "V"
	case "boolean":
		return "Z"
	case "int":
		return "I"
	case "long":
		return "J"
	case "float":
		return "F"
	case "byte":
		return "B"
	case "String":
		return "Ljava/lang/String;"
	case "Activity":
		return "Landroid/app/Activity;"
	}
	return "?"
}
