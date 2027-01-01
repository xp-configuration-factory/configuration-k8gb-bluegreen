// Package main generates the composition tests of GlobalApp. Every test expects
// all composed objects and the whole status: cases.go has the inputs and what
// they render, objects.go the objects, and testcase.go says how a test is put
// together.
package main

import (
	"fmt"
	"os"
	"slices"

	"sigs.k8s.io/yaml"

	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

func main() {
	var tests []metav1alpha1.CompositionTest
	for _, c := range slices.Concat(exampleCases(), defaultsCases(), applicationCases(), gslbCases(), policyCases()) {
		tests = append(tests, c.build())
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}
