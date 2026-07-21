package main

import (
	"os"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	imagesv1 "kiln/api/v1"
	"kiln/internal/controller"
)

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(imagesv1.AddToScheme(scheme))
}

func main() {
	ctrl.SetLogger(zap.New())
	log := ctrl.Log.WithName("setup")

	pushAddr := os.Getenv("PUSH_ADDR")
	if pushAddr == "" {
		pushAddr = "registry.kiln.svc.cluster.local:5000"
	}

	pullAddr := os.Getenv("PULL_ADDR")
	if pullAddr == "" {
		pullAddr = "localhost:5000"
	}

	buildNamespace := os.Getenv("BUILD_NAMESPACE")
	if buildNamespace == "" {
		buildNamespace = "kiln"
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme: scheme,
	})
	if err != nil {
		log.Error(err, "unable to create manager")
		os.Exit(1)
	}

	if err := (&controller.ImageReconciler{
		Client:         mgr.GetClient(),
		Scheme:         mgr.GetScheme(),
		PushAddr:       pushAddr,
		PullAddr:       pullAddr,
		BuildNamespace: buildNamespace,
	}).SetupWithManager(mgr); err != nil {
		log.Error(err, "unable to create controller")
		os.Exit(1)
	}

	log.Info("starting manager", "pushAddr", pushAddr, "pullAddr", pullAddr)
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		log.Error(err, "manager exited")
		os.Exit(1)
	}
}
