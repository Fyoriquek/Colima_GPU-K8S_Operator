package controller

import (
	"context"
	"fmt"
	"time"

	"colima-gpu-operator/internal/ollama"
	"colima-gpu-operator/pkg/apis/ai/v1alpha1"
	metrics "colima-gpu-operator/internal/metrics"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	typedcorev1 "k8s.io/client-go/kubernetes/typed/core/v1"

	"k8s.io/apimachinery/pkg/fields"

	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/record"
	"k8s.io/client-go/util/workqueue"
)

type GPUOperator struct {
	clientset 	kubernetes.Interface
	typedClient	rest.Interface
	ollamaClient	*ollama.Client
	nodeQueue	workqueue.TypedRateLimitingInterface[string]
	modelQueue	workqueue.TypedRateLimitingInterface[string]
        podQueue        workqueue.TypedRateLimitingInterface[string]
	recorder	record.EventRecorder
	gpuCores	string
}

func NewGPUOperator(clientset kubernetes.Interface, typedClient rest.Interface, ollamaClient *ollama.Client, gpuCores string) *GPUOperator{

	var recorder record.EventRecorder

	if clientset != nil {
		broadcaster := record.NewBroadcaster()
		broadcaster.StartRecordingToSink(&typedcorev1.EventSinkImpl{
			Interface: clientset.CoreV1().Events(""),
		})	
		recorder = broadcaster.NewRecorder(scheme.Scheme, corev1.EventSource{Component: "colima-gpu-operator"})
	} else {
		recorder = record.NewFakeRecorder(100)
	}

	return &GPUOperator{
		clientset:      clientset,
		typedClient:    typedClient,
		ollamaClient:   ollamaClient,
		nodeQueue: 	workqueue.NewTypedRateLimitingQueue(workqueue.DefaultTypedControllerRateLimiter[string]()),
		modelQueue:	workqueue.NewTypedRateLimitingQueue(workqueue.DefaultTypedControllerRateLimiter[string]()),
		podQueue:	workqueue.NewTypedRateLimitingQueue(workqueue.DefaultTypedControllerRateLimiter[string]()),
		recorder:	recorder,
		gpuCores:	gpuCores,
	}
}

func enqueueHandlers(q workqueue.TypedRateLimitingInterface[string]) cache.ResourceEventHandlerFuncs{
	enqueue := func(obj any){
		if key, err := cache.MetaNamespaceKeyFunc(obj); err == nil {
			q.Add(key)
		}
	}
	return cache.ResourceEventHandlerFuncs{
		AddFunc: enqueue,
		UpdateFunc: func(_, newObj any) { enqueue(newObj)},
		DeleteFunc:	enqueue,
	}
	
}


func (o *GPUOperator) Run(ctx context.Context) error {

	coreFactory  := informers.NewSharedInformerFactory(o.clientset, 30 * time.Second)

	nodeInformer := coreFactory.Core().V1().Nodes().Informer()
	_, _ = nodeInformer.AddEventHandler(enqueueHandlers(o.nodeQueue))

	//pod informer
	podInformer := coreFactory.Core().V1().Pods().Informer()
	_,_ = podInformer.AddEventHandler(enqueueHandlers(o.podQueue))

	lw := cache.NewListWatchFromClient(o.typedClient, v1alpha1.ResourceName, metav1.NamespaceAll, fields.Everything())
	modelInformer := cache.NewSharedIndexInformer(lw, &v1alpha1.OllamaModel{}, 30 * time.Second, cache.Indexers{})
	_, _ = modelInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any){
			if m,ok := obj.(*v1alpha1.OllamaModel); ok{
				o.modelQueue.Add(m.Namespace + "/" + m.Name)
			}
		},

		UpdateFunc: func( _, newObj any){
			if m,ok := newObj.(*v1alpha1.OllamaModel); ok{
                                o.modelQueue.Add(m.Namespace + "/" + m.Name)
                        }
		},
		DeleteFunc: func(obj any){
			if key, err := cache.MetaNamespaceKeyFunc(obj); err == nil {
				o.modelQueue.Add(key)
			}
		},
	})
	
	coreFactory.Start(ctx.Done())
	go modelInformer.Run(ctx.Done())
	
	if !cache.WaitForCacheSync(ctx.Done(), nodeInformer.HasSynced, modelInformer.HasSynced, podInformer.HasSynced){
		return fmt.Errorf("tied out waiting for informer caches to sync")
	}

	fmt.Println("typed GPU Operator running: watching nodes and Ollama Models...")

	go o.runWorker(ctx,"node", o.nodeQueue, o.reconcileNode)
	go o.runWorker(ctx,"model",  o.modelQueue, o.reconcileModel)
        go o.runWorker(ctx,"pod",  o.podQueue, o.reconcilePod)

	<- ctx.Done()

	o.nodeQueue.ShutDown()
	o.modelQueue.ShutDown()
	o.podQueue.ShutDown()
	
	return nil
}

func (o *GPUOperator) runWorker(ctx context.Context, name string, q workqueue.TypedRateLimitingInterface[string], fn func(context.Context, string) error) {
	for {
		key, shutdown := q.Get()
		if shutdown {
			return
		}

		err := fn(ctx, key)
		q.Done(key)
		if err != nil {
			metrics.ReconcileErrorsTotal.WithLabelValues(name).Inc()
			fmt.Printf("reconcile error for %s: %v(requeueing)\n", key, err)
			q.AddRateLimited(key)
		} else {
			q.Forget(key)
		}
	}
}

