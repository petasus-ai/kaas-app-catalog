/*
Copyright 2020 The KubeSphere Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Changed for kaas-app-catalog (2026): taken from petasus-ai/openpitrix-jobs
// (pkg/apis/application/v1alpha1, ad585b8) with only the three kinds the import writes,
// HelmApplication, HelmApplicationVersion and HelmCategory; zz_generated.deepcopy.go is
// generated again for them (make generate).

// +k8s:deepcopy-gen=package,register
// +groupName=application.kubesphere.io

package v1alpha1
