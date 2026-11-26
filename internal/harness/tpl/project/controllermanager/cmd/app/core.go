package app

import (
	"context"
	"fmt"
	"time"

	"k8s.io/client-go/metadata"
	"k8s.io/kubernetes/pkg/controller/garbagecollector"
	ctrl "sigs.k8s.io/controller-runtime"

	"{{ .M.ModuleName }}/cmd/{{ .CM.BinaryName }}/names"
	namespacecontroller "{{ .M.ModuleName }}/internal/controller/namespace"
)

func newGarbageCollectorControllerDescriptor() *ControllerDescriptor {
	return &ControllerDescriptor{
		name:    names.GarbageCollectorController,
		aliases: []string{"garbagecollector"},
		addFunc: addGarbageCollectorController,
	}
}

func newNamespacedResourcesDeleterControllerDescriptor() *ControllerDescriptor {
	return &ControllerDescriptor{
		name:    names.NamespacedResourcesDeleterController,
		aliases: []string{"namespaced-resource-deleter"},
		addFunc: addNamespacedResourcesDeleterController,
	}
}

// add functions
func addNamespacedResourcesDeleterController(ctx context.Context, mgr ctrl.Manager, cctx ControllerContext) (bool, error) {
	return true, namespacecontroller.NewNamespacedResourcesDeleter(mgr, cctx.Config.Client, cctx.MetadataClient).
		SetupWithManager(mgr, cctx.ControllerManagerOptions)
}

// garbageCollector used to defines a garbage collector controller.
type garbageCollector struct {
	cctx ControllerContext
}

// Start implement manager.Runnable interface.
func (gc *garbageCollector) Start(ctx context.Context) error {
	if _, err := startGarbageCollectorController(ctx, gc.cctx); err != nil {
		return err
	}

	// The manager treats a Runnable whose Start returns as finished and drops
	// it from the health/leadership accounting. Block until shutdown so the
	// garbage collector stays registered for the lifetime of the process.
	<-ctx.Done()
	return nil
}

// NeedLeaderElection reports true: only the elected leader may garbage collect.
func (gc *garbageCollector) NeedLeaderElection() bool { return true }

func addGarbageCollectorController(ctx context.Context, mgr ctrl.Manager, cctx ControllerContext) (bool, error) {
	return true, mgr.Add(&garbageCollector{cctx})
}

func startGarbageCollectorController(ctx context.Context, cctx ControllerContext) (bool, error) {
	if !cctx.Config.ComponentConfig.GarbageCollectorController.EnableGarbageCollector {
		return false, nil
	}

	gcClientset := cctx.ClientBuilder.ClientOrDie("generic-garbage-collector")
	discoveryClient := cctx.ClientBuilder.DiscoveryClientOrDie("generic-garbage-collector")

	config := cctx.ClientBuilder.ConfigOrDie("generic-garbage-collector")
	// Increase garbage collector controller's throughput: each object deletion takes two API calls,
	// so to get |config.QPS| deletion rate we need to allow 2x more requests for this controller.
	config.QPS *= 2
	metadataClient, err := metadata.NewForConfig(config)
	if err != nil {
		return true, err
	}

	garbageCollector, err := garbagecollector.NewComposedGarbageCollector(
		ctx,
		gcClientset,
		metadataClient,
		cctx.RESTMapper,
		cctx.GraphBuilder,
	)
	if err != nil {
		return true, fmt.Errorf("failed to start the generic garbage collector: %w", err)
	}

	// Start the garbage collector.
	workers := int(cctx.Config.ComponentConfig.GarbageCollectorController.ConcurrentGCSyncs)
	const syncPeriod = 30 * time.Second
	go garbageCollector.Run(ctx, workers, syncPeriod)

	// Periodically refresh the RESTMapper with new discovery information and sync
	// the garbage collector.
	go garbageCollector.Sync(ctx, discoveryClient, syncPeriod)

	return true, nil
}
