# The catalog's tasks. check is what CI (.github/workflows/ci.yml) checks: change the two together.

ENVTEST_K8S_VERSION ?= 1.36.2
ENVTEST_VERSION ?= v0.25.3
CONTROLLER_GEN_VERSION ?= v0.20.1
IMAGE ?= quay.io/edgestack/kaas-catalog:dev

.PHONY: all build fmt vet generate vendor models check-engine check-engine-dynamo check-lmcache check-adapters check-apis check-apis-cpu icons apps test coverage test-integration images check-images mirror litellm-image litellm-image-name package image check-image verify-digests check-format check-generated check-chart check-signoff check-published check bump model-news

all: check

build:
	CGO_ENABLED=0 go build -trimpath -o bin/kaas-catalog ./cmd/kaas-catalog

fmt:
	gofmt -l -w cmd internal hack test

# Fails, and changes nothing: fmt puts it right.
check-format:
	@unformatted=$$(gofmt -l cmd internal hack test); \
	if [ -n "$$unformatted" ]; then echo "Not gofmt'd, run make fmt: $$unformatted"; exit 1; fi

vet:
	go vet ./...
	go vet -tags integration ./test/integration/

# The deepcopy functions of the App Store's kinds (internal/apis).
generate:
	go run sigs.k8s.io/controller-tools/cmd/controller-gen@$(CONTROLLER_GEN_VERSION) \
		object:headerFile=hack/boilerplate.go.txt paths=./internal/apis/...

check-generated: generate
	git diff --exit-code -- internal/apis

# Unit tests and the catalog's checks (test/catalog): charts, templates, the image list.
test:
	go test ./...

# The same tests, and how much of cmd and internal they run, into coverage.out. test/catalog runs much of it too, so it
# counts. CI does this in place of test.
coverage:
	go test -coverpkg=./cmd/...,./internal/... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -1

# The hook job's and the CronJob's commands against a real API server, with the console's CRDs
# and the chart's RBAC (test/integration).
test-integration:
	KUBEBUILDER_ASSETS="$$(go run sigs.k8s.io/controller-runtime/tools/setup-envtest@$(ENVTEST_VERSION) use $(ENVTEST_K8S_VERSION) -p path)" \
		go test -tags integration -count=1 ./test/integration/

# The subcharts of hack/vendor/charts, into charts/<chart>/charts.
vendor:
	go run ./hack/vendor

# What a new version of another's chart or image brings with it, once it is written in hack/vendor/charts, in a
# chart's values or in a stack template: Renovate runs this before it commits (hack/bump).
bump:
	go run ./hack/bump

# What is new on Hugging Face for the catalog's models (.github/workflows/model-news.yml).
model-news:
	@go run ./hack/model-news

# The model apps, from the model files catalog/models (docs/authoring/models.md). make apps images after it.
models:
	go run ./hack/models

# What the vLLM of charts/vllm says of the models of catalog/models, into catalog/engines. It needs Docker, 15 GB of
# disk for the image, and Hugging Face; not a GPU. A new model, commit or argument, or another vLLM, needs it.
VLLM_IMAGE = $(shell awk '/^  registry:/ {r=$$2} /^  repository:/ {n=$$2} /^  tag:/ {print r "/" n ":" $$2; exit}' charts/vllm/values.yaml)
VLLM_VERSION = $(shell awk -F'"' '/^appVersion:/ {print $$2}' charts/vllm/Chart.yaml)
check-engine:
	go run ./hack/models -requests > /tmp/requests.json
	docker run --rm -i --entrypoint python3 -v $(CURDIR)/hack/models/check-engine.py:/check-engine.py:ro \
		-v $(CURDIR)/charts/vllm/files/check-model.py:/check-model.py:ro \
		$(VLLM_IMAGE) -P /check-engine.py < /tmp/requests.json > /tmp/checks.yaml
	mv /tmp/checks.yaml catalog/engines/vllm-$(VLLM_VERSION).yaml
	cp catalog/engines/vllm-$(VLLM_VERSION).yaml charts/vllm/files/engine.yaml

# The same of the vLLM that Dynamo's image has, for the chart dynamo-model. It runs in vLLM's own image of that version for
# processors, a tenth of Dynamo's in size. Correct the version with another image of Dynamo.
DYNAMO_VLLM = 0.35.0
check-engine-dynamo:
	go run ./hack/models -requests -version $(DYNAMO_VLLM) > /tmp/requests.json
	docker run --rm -i --entrypoint python3 -v $(CURDIR)/hack/models/check-engine.py:/check-engine.py:ro \
		-v $(CURDIR)/charts/dynamo-model/files/check-model.py:/check-model.py:ro \
		docker.io/vllm/vllm-openai-cpu:v$(DYNAMO_VLLM) -P /check-engine.py < /tmp/requests.json > /tmp/checks.yaml
	mv /tmp/checks.yaml catalog/engines/vllm-$(DYNAMO_VLLM).yaml
	cp catalog/engines/vllm-$(DYNAMO_VLLM).yaml charts/dynamo-model/files/engine.yaml

# The scripts of charts/lmcache, and those of charts/vllm for it, with the LMCache of the image. It needs Docker, not a GPU.
check-lmcache:
	docker run --rm -i --network none --entrypoint python3 -e PYTHONPATH=/lmcache:/vllm -e LMCACHE_TRACK_USAGE=false \
		-v $(CURDIR)/charts/lmcache/files:/lmcache:ro -v $(CURDIR)/charts/vllm/files:/vllm:ro $(VLLM_IMAGE) -P - < images/lmcache/check.py

# Adapters that come and go while vLLM runs (charts/vllm adapters.live), with a real vLLM on a processor and a model of
# random weights. It needs Docker and 6 GB for the image; not a GPU.
check-adapters:
	docker run --rm -i --shm-size 2g --entrypoint python3 -e PYTHONPATH=/petasus -v $(CURDIR)/charts/vllm/files:/files:ro \
		-v $(CURDIR)/charts/vllm/files/petasus_adapters.py:/petasus/petasus_adapters.py:ro -v $(CURDIR)/charts/vllm/files/check-adapters.py:/petasus/check_adapters.py:ro \
		docker.io/vllm/vllm-openai-cpu:v$(VLLM_VERSION) -P - < images/vllm/adapters.py

# Which of the gateway's APIs the models of catalog/models answer to, into catalog/apis, on a processor and without
# their weights. It needs Docker, 14 GB of memory, and Hugging Face, and for the models with linear attention (Qwen3.5
# and later) a processor with bfloat16: it leaves out what does not run. It is due when check-engine is, and with
# another LiteLLM; make models after it.
check-apis:
	mkdir -p catalog/apis
	go run ./hack/models -apis | hack/models/check-apis.sh > /tmp/apis.yaml
	mv /tmp/apis.yaml catalog/apis/vllm-$(VLLM_VERSION).yaml

# The same of the models that run on processors alone, with the llama.cpp of charts/llama-cpp and their weights.
LLAMA_CPP_VERSION = $(shell awk -F'"' '/^appVersion:/ {print $$2}' charts/llama-cpp/Chart.yaml)
check-apis-cpu:
	mkdir -p catalog/apis
	go run ./hack/models -apis -engine llama-cpp | hack/models/check-apis.sh > /tmp/apis-cpu.yaml
	mv /tmp/apis-cpu.yaml catalog/apis/llama-cpp-$(LLAMA_CPP_VERSION).yaml

# The icons of catalog/icons, into the charts and the stack templates.
icons:
	go run ./hack/icons

# docs/apps.md, the list of the Helm apps.
apps:
	go run ./hack/apps

# release/catalog-images.yaml and the add-on chart's images.yaml, from the charts' renders, and
# release/image-digests.yaml. It asks a registry only for the digest of an image that is new.
images:
	go run ./hack/images

check-images: images
	git diff --exit-code release/catalog-images.yaml release/image-digests.yaml deploy/petasus-kaas-catalog/images.yaml

# Asks the registries whether each image's tag still has the digest of release/image-digests.yaml.
verify-digests:
	go run ./hack/images -verify

# The copies of Docker Hub's images at quay.io/petasus-ai/catalog (release/docker-hub-images.yaml), those
# that are missing. It needs quay.io's docker login, and QUAY_API_TOKEN for a new repository.
mirror:
	go run ./hack/mirror

# LiteLLM's image without its enterprise code, for this machine's platform, the check that nothing else
# differs from the official one but our changes, and the tests of those (images/litellm).
LITELLM_IMAGE = $(shell awk '/^  registry:/ {r=$$2} /^  repository:/ {n=$$2} /^  tag:/ {print r "/" n ":" $$2; exit}' charts/litellm/values.yaml)
litellm-image-name:
	@echo $(LITELLM_IMAGE)
litellm-image:
	docker build -t $(LITELLM_IMAGE) images/litellm
	images/litellm/compare.sh $(LITELLM_IMAGE)
	docker run --rm -i --network none --entrypoint python $(LITELLM_IMAGE) - < images/litellm/redirects.py
	docker run --rm -i --network none --entrypoint python $(LITELLM_IMAGE) - < images/litellm/passthroughs.py
	docker run --rm -i --network none -v "$(CURDIR)/charts/litellm/files:/plugin:ro" --entrypoint python $(LITELLM_IMAGE) - < images/litellm/errors.py
	docker run --rm -i --network none -v "$(CURDIR)/charts/litellm/files:/plugin:ro" --entrypoint python $(LITELLM_IMAGE) - < images/litellm/media.py
	docker run --rm -i --network none -v "$(CURDIR)/charts/litellm/files:/plugin:ro" --entrypoint python $(LITELLM_IMAGE) - < images/litellm/hooks.py
	docker run --rm -i --network none -v "$(CURDIR)/charts/litellm/files:/plugin:ro" --entrypoint python $(LITELLM_IMAGE) - < images/litellm/counts.py
	docker run --rm -i --network none -v "$(CURDIR)/charts/litellm/files:/plugin:ro" --entrypoint python $(LITELLM_IMAGE) - < images/litellm/guard_scan.py
	docker run --rm -i --network none -v "$(CURDIR)/charts/litellm/files:/plugin:ro" --entrypoint python $(LITELLM_IMAGE) - < images/litellm/guard.py
	docker run -d --rm --name litellm-bodies-db --network none --add-host chat.shop.svc:127.0.0.1 -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=guardrails docker.io/library/postgres:17-alpine
	docker run --rm -i --network container:litellm-bodies-db -v "$(CURDIR)/charts/litellm/files:/plugin:ro" --entrypoint python $(LITELLM_IMAGE) - < images/litellm/bodies.py; \
		status=$$?; docker rm -f litellm-bodies-db; exit $$status

# The charts as the image carries them, into dist/charts.
package:
	go run ./hack/package-charts charts dist/charts

image:
	docker build -t $(IMAGE) --build-arg VERSION=dev .

# Runs the image (make image) as the chart's pods do: it puts its own charts and templates in a real API server.
# The workflow Image does this before it publishes one. It needs Docker on Linux, as the API server is on the host's
# network, so it is not in check.
check-image:
	CATALOG_IMAGE=$(IMAGE) KUBEBUILDER_ASSETS="$$(go run sigs.k8s.io/controller-runtime/tools/setup-envtest@$(ENVTEST_VERSION) use $(ENVTEST_K8S_VERSION) -p path)" \
		go test -tags integration -count=1 -run '^TestTheCommandsAsTheChartRunsThem$$' ./test/integration/

# The chart of the Job that puts the catalog in a cluster.
check-chart:
	helm lint --strict deploy/petasus-kaas-catalog
	helm template kaas-catalog deploy/petasus-kaas-catalog -n petasus-system >/dev/null
	helm template kaas-catalog deploy/petasus-kaas-catalog -n petasus-system --set gpu.enabled=true,level=full,image.tag=dev >/dev/null

# Whether each commit since main is signed off by its author (CONTRIBUTING.md). check runs before the commit is made, so it is not
# in there.
check-signoff:
	hack/check-signoff.sh main

# Whether a chart or a stack template has the version of a published one and another content (hack/publish). The workflow
# Publish stops at one, and with it everything that comes after it.
check-published:
	go run ./hack/publish -check

check: check-format check-generated check-chart vet test test-integration check-images check-published
