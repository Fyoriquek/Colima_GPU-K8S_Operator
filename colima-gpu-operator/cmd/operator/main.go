package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"colima-gpu-operator/internal/controller"
	"colima-gpu-operator/internal/deploy"
	"colima-gpu-operator/internal/hardware"
	"colima-gpu-operator/internal/ollama"
	"colima-gpu-operator/pkg/apis/ai/v1alpha1"
	"colima-gpu-operator/internal/metrics"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

func main() {
	deployFlag := flag.Bool("deploy", false, "Install RBAC and Deployment into the active Kubernetes cluster")
	undeployFlag := flag.Bool("undeploy", false, "Remove RBAC and Deployment from the active Kubernetes cluster")
	imageFlag := flag.String("image", "localhost:5000/colima-gpu-operator:v2.1.0", "Operator container image")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	config, err := loadKubeConfig()
	if err != nil {
		panic(err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		panic(err)
	}

	if *deployFlag {
		if err := deploy.Install(ctx, clientset, *imageFlag); err != nil {
			panic(err)
		}
		return
	}
	if *undeployFlag {
		if err := deploy.Uninstall(ctx, clientset); err != nil {
			panic(err)
		}
		return
	}

	// Normal operator controller startup (works both locally and in-cluster via rest.InClusterConfig)
	if err := v1alpha1.EnsureOllamaModelCRD(ctx, config); err != nil {
		panic(fmt.Errorf("CRD registration failed: %w", err))
	}

	typedClient, err := v1alpha1.NewTypedClient(config)
	if err != nil {
		panic(err)
	}

	ollamaEndpoint := os.Getenv("OLLAMA_URL")
	if ollamaEndpoint == "" {
		ollamaEndpoint = "http://127.0.0.1:11434"
	}

	cores := hardware.DetectMacGPUCores()
	fmt.Printf("Detected %s Apple GPU cores\n", cores)

	op := controller.NewGPUOperator(
		clientset,
		typedClient,
		ollama.NewClient(ollamaEndpoint),
		cores,
	)
	
	metricsAddr := os.Getenv("METRICS_ADDR")
	if metricsAddr == ""{
		metricsAddr = ":8080"
	}
	metrics.StartServer(ctx, metricsAddr)


	if err := op.Run(ctx); err != nil {
		panic(err)
	}
}

func loadKubeConfig() (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	kubeconfig := filepath.Join(homedir.HomeDir(), ".kube", "config")
	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

