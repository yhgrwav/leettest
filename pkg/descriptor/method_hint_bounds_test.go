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

package descriptor

import (
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// No large schema allocation is needed to observe visits or inventory limits.
type countedMethods struct {
	protoreflect.MethodDescriptors
	visits int
}

func (m *countedMethods) Len() int { return 4097 }
func (m *countedMethods) Get(i int) protoreflect.MethodDescriptor {
	m.visits++
	return m.MethodDescriptors.Get(0)
}

type countedService struct {
	protoreflect.ServiceDescriptor
	methods *countedMethods
}

func (s countedService) Methods() protoreflect.MethodDescriptors { return s.methods }

type countedServices struct {
	protoreflect.ServiceDescriptors
	service countedService
}

func (s countedServices) Get(int) protoreflect.ServiceDescriptor { return s.service }

type countedFile struct {
	protoreflect.FileDescriptor
	services countedServices
}

func (f countedFile) Services() protoreflect.ServiceDescriptors { return f.services }

// Ground: boundary - large descriptor sets must not visit methods just to
// decide that an optional typo suggestion is too expensive.
func TestMethodHint_LargeSchemaBound(t *testing.T) {
	file := grpc_health_v1.File_grpc_health_v1_health_proto
	service := file.Services().Get(0)
	methods := &countedMethods{MethodDescriptors: service.Methods()}
	sd := countedService{ServiceDescriptor: service, methods: methods}
	const misspelled = "grpc.health.v1.Health/Chekc"

	err := reflectedMethodNotFound(sd, misspelled, false)
	if !errors.Is(err, ErrMethodNotFound) || strings.Contains(err.Error(), "did you mean") || methods.visits != 0 {
		t.Errorf("reflected visits = %d, err = %v", methods.visits, err)
	}

	methods.visits = 0
	r := newFileResolver(new(protoregistry.Files), []protoreflect.FileDescriptor{
		countedFile{FileDescriptor: file, services: countedServices{ServiceDescriptors: file.Services(), service: sd}},
	})
	err = r.fileMethodNotFound(misspelled, false)
	if !errors.Is(err, ErrMethodNotFound) || strings.Contains(err.Error(), "did you mean") ||
		strings.Count(err.Error(), "grpc.health.v1.Health/Check") != 20 ||
		!strings.Contains(err.Error(), "and 4077 more") || methods.visits != 20 {
		t.Fatalf("local visits = %d, err = %v", methods.visits, err)
	}
}
