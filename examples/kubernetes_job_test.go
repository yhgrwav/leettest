// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package examples_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/goccy/go-yaml"

	"github.com/yhgrwav/leettest/internal/cli"
)

func recipeField[T any](t *testing.T, data []byte, path string) T {
	t.Helper()
	p, err := yaml.PathString(path)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := p.Read(bytes.NewReader(data), &out); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return out
}

func readRecipe(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Ground: contract — the Job must run the same loopback service it waits for,
// with only the files supplied in the ConfigMap, and not retry a failed run.
func TestKubernetesJob(t *testing.T) {
	k := readRecipe(t, "Kustomization")
	job := readRecipe(t, recipeField[string](t, k, "$.resources[0]"))
	const pod = "$.spec.template.spec"
	if recipeField[int](t, job, "$.spec.backoffLimit") != 0 ||
		recipeField[string](t, job, pod+".restartPolicy") != "Never" ||
		recipeField[bool](t, job, pod+".automountServiceAccountToken") {
		t.Fatal("demo Job may retry the run or mount cluster credentials")
	}

	volume := recipeField[string](t, job, pod+".volumes[0].name")
	if got := recipeField[string](t, job, pod+".volumes[0].configMap.name"); got != recipeField[string](t, k, "$.configMapGenerator[0].name") {
		t.Fatalf("no matching ConfigMap for %q", got)
	}
	for _, ctr := range []string{".containers[0]", ".initContainers[0]"} {
		mount := pod + ctr + ".volumeMounts[0]"
		if recipeField[string](t, job, mount+".name") != volume ||
			!recipeField[bool](t, job, mount+".readOnly") ||
			recipeField[string](t, job, mount+".mountPath") != recipeField[string](t, job, pod+ctr+".workingDir") {
			t.Fatalf("%s cannot read its recipe from the ConfigMap", ctr)
		}
	}

	// Recreate exactly the files projected into the Pod, not the whole checkout.
	dir := t.TempDir()
	for _, name := range recipeField[[]string](t, k, "$.configMapGenerator[0].files") {
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(name)), readRecipe(t, name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := recipeField[[]string](t, job, pod+".containers[0].args")
	i := slices.Index(run, "-c")
	if i < 0 || i+1 >= len(run) {
		t.Fatal("run has no config")
	}
	cfgFile := run[i+1]
	if err := cli.RunCheck([]string{"-c", filepath.Join(dir, cfgFile)}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	cfg := loadExample(t, filepath.Join(dir, cfgFile))
	const loopback = "127.0.0.1:50051"
	if cfg.App.Address != loopback || cfg.App.Protoset == "" {
		t.Fatal("expected a local descriptor and loopback target")
	}
	sidecar := pod + ".initContainers[0]"
	if recipeField[string](t, job, sidecar+".restartPolicy") != "Always" ||
		!slices.Equal(recipeField[[]string](t, job, sidecar+".args"), []string{"-addr", loopback, "-delay", "20ms"}) ||
		!slices.Equal(recipeField[[]string](t, job, sidecar+".startupProbe.exec.command"), []string{"/usr/local/bin/leettest", "-dry-run", "-c", cfgFile}) {
		t.Fatal("expected the native sidecar to answer a trial RPC on the measured target before the run")
	}
}
