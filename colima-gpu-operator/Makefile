IMAGE_NAME ?= colima-gpu-operator
//IMAGE_TAG  ?= v0.1.0
IMAGE_TAG  ?= v2.1.0
REGISTRY   ?= localhost:5000
FULL_IMAGE := $(REGISTRY)/$(IMAGE_NAME):$(IMAGE_TAG)

.PHONY: help test run build push deploy undeploy logs all

help: ## Show available Makefile targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

test: ## Run offline unit tests
	go test -v ./...

run: ## Run the operator locally on macOS against the active kubeconfig
	go run ./cmd/operator

build: ## Build the multi-stage ARM64 distroless Docker image
	docker build -f Dockerfile.operator -t $(IMAGE_NAME):$(IMAGE_TAG) .

push: build ## Tag and push the image to the local registry
	docker tag $(IMAGE_NAME):$(IMAGE_TAG) $(FULL_IMAGE)
	docker push $(FULL_IMAGE)

deploy: ## Install RBAC and Deployment into Colima k3s
	go run ./cmd/operator --deploy --image $(FULL_IMAGE)

undeploy: ## Remove Deployment and RBAC resources from Colima k3s
	go run ./cmd/operator --undeploy

logs: ## Stream logs from the running operator pod
	kubectl logs -f deployment/colima-gpu-operator

all: test push deploy ## Run tests, build & push image, and deploy to Colima k3s
