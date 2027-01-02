// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package config

import (
	"encoding/json"
	"os"
	"testing"
)

// Ground: contract — editor hints must require weights exactly for weighted selection.
func TestEditorSchema_WeightedDatasetConditions(t *testing.T) {
	raw, err := os.ReadFile("../../config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type ref struct {
		Ref string `json:"$ref"`
	}
	type rule struct {
		If struct {
			Required   []string `json:"required"`
			Properties map[string]struct {
				Const any `json:"const"`
			} `json:"properties"`
		} `json:"if"`
		Then struct {
			Required   []string `json:"required"`
			Properties map[string]struct {
				Const any `json:"const"`
			} `json:"properties"`
		} `json:"then"`
	}
	var root struct {
		Defs map[string]struct {
			AllOf []ref `json:"allOf"`
		} `json:"$defs"`
	}
	if err = json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Call", "Step"} {
		found := false
		for _, r := range root.Defs[name].AllOf {
			if r.Ref == "#/$defs/WeightedDatasetOrder" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s lacks weighted dataset condition", name)
		}
	}
	var ruleRoot struct {
		Defs map[string]struct {
			AllOf []rule `json:"allOf"`
		} `json:"$defs"`
	}
	if err = json.Unmarshal(raw, &ruleRoot); err != nil {
		t.Fatal(err)
	}
	rules := ruleRoot.Defs["WeightedDatasetOrder"].AllOf
	if len(rules) != 2 || len(rules[0].If.Required) != 1 || rules[0].If.Required[0] != "dataset_order" ||
		rules[0].If.Properties["dataset_order"].Const != "weighted" || len(rules[0].Then.Required) != 1 ||
		rules[0].Then.Required[0] != "dataset_weights" || len(rules[1].If.Required) != 1 ||
		rules[1].If.Required[0] != "dataset_weights" || len(rules[1].Then.Required) != 1 ||
		rules[1].Then.Required[0] != "dataset_order" || rules[1].Then.Properties["dataset_order"].Const != "weighted" {
		t.Error("weighted selection and weights must require each other")
	}
}
