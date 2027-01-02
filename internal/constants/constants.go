/*
Copyright 2019 The KubeSphere Authors.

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

// Taken from petasus-ai/openpitrix-jobs (pkg/constants, ad585b8). Changed for kaas-catalog
// (2026): the label of the catalog's own apps.

package constants

const (
	CategoryKeyInChart                = "app.kubesphere.io/category"
	ChartDisplayName                  = "app.kubesphere.io/display-name"
	ClusterNameLabelKey               = "kubesphere.io/cluster"
	WorkspaceLabelKey                 = "kubesphere.io/workspace"
	NamespaceLabelKey                 = "kubesphere.io/namespace"
	ChartRepoIdLabelKey               = "application.kubesphere.io/repo-id"
	ChartApplicationIdLabelKey        = "application.kubesphere.io/app-id"
	ChartApplicationVersionIdLabelKey = "application.kubesphere.io/app-version-id"
	CategoryIdLabelKey                = "application.kubesphere.io/app-category-id"
	CreatorAnnotationKey              = "kubesphere.io/creator"
	KubeSphereNamespace               = "kubesphere-system"

	SystemWorkspace = "system-workspace"

	// CatalogChartLabelKey is on an app the catalog made, with its chart's name, and so on the
	// app's store copy, which has the labels of its app. It tells the catalog's apps from others
	// of the same name: a user's, and those openpitrix-jobs imported, which are built-in too.
	CatalogChartLabelKey = "catalog.petasus.io/chart"

	// IconAnnotationKey, on a stack template, is its drawing for the App Store: a data URI of an
	// SVG, black lines on nothing, 24 by 24. The console colors it and draws the frame.
	IconAnnotationKey = "catalog.petasus.io/icon"
	// AreaAnnotationKey, on a stack template, is the area the console's frame is colored for: ai,
	// database, data, devops, platform or web. An app's area comes from its category.
	AreaAnnotationKey = "catalog.petasus.io/area"
	// BadgeAnnotationKey, on a chart and on its app, is the word the console writes on the app's
	// icon, where apps share a logo: up to four letters and digits, such as HA or GUI.
	BadgeAnnotationKey = "catalog.petasus.io/badge"
	// DescriptionsAnnotationKey, on an app, is its description in the console's other languages, a
	// JSON object by language (catalog/descriptions). The console's API server takes it off when
	// someone writes another description for the app.
	DescriptionsAnnotationKey = "catalog.petasus.io/descriptions"
	// SummariesAnnotationKey, on an app and on a stack template, is what it is in one line, for its
	// card and the head of its page: a JSON object by language, English too. An empty object says
	// that the description is someone's own, which has no summary.
	SummariesAnnotationKey = "catalog.petasus.io/summaries"
	// CategoryAnnotationKey, on an app, is the name of the category that the catalog last gave it. When the
	// catalog gives another one, the app moves only if it is still in this one: an administrator may have
	// chosen its category.
	CategoryAnnotationKey = "catalog.petasus.io/category"
	// SingleInstanceAnnotationKey, "true" on a chart, says a cluster takes one release of it: it has
	// custom resource definitions, or other objects of the cluster under names of their own.
	SingleInstanceAnnotationKey = "catalog.petasus.io/single-instance"
	// SingleInstanceLabelKey, "true" on an app of the App Store, makes the platform refuse a second
	// release of the app, in words that say where the first one is.
	SingleInstanceLabelKey = "application.kubesphere.io/single-instance"
	// ModelAnnotationKey, on the chart of a model (catalog/models), is the model's kind, chat or
	// embedding.
	ModelAnnotationKey = "catalog.petasus.io/model"
	// ModelLabelKey is the same on the model's app of the App Store. The console tells models from
	// other apps by it.
	ModelLabelKey = "catalog.petasus.io/model"
	// LicenseAnnotationKey, on a chart, names the licenses of what it installs (docs/apps.md).
	LicenseAnnotationKey = "catalog.petasus.io/license"
)
