/*
Copyright 2025.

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

package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.).
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/certwatcher"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
	"github.com/bedag/storagegrid-operator/internal/controller"
	s3accessctrl "github.com/bedag/storagegrid-operator/internal/controller/s3access"
	s3polctrl "github.com/bedag/storagegrid-operator/internal/controller/s3policies"
	"github.com/bedag/storagegrid-operator/internal/metrics"
	s3webhook "github.com/bedag/storagegrid-operator/internal/webhook"
	"github.com/bedag/storagegrid-operator/pkg/grid"
	// +kubebuilder:scaffold:imports
)

var (
	scheme                   = runtime.NewScheme()
	setupLog                 = ctrl.Log.WithName("setup")
	defaultOperatorNamespace = "storagegrid-operator-system" // Default namespace for the operator, can be overridden by OPERATOR_NAMESPACE env variable
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	utilruntime.Must(s3v1alpha1.AddToScheme(scheme))
	// +kubebuilder:scaffold:scheme
}

func main() {
	var metricsAddr string
	var metricsCertPath, metricsCertName, metricsCertKey string
	var webhookCertPath, webhookCertName, webhookCertKey string
	var enableLeaderElection bool
	var probeAddr string
	var secureMetrics bool
	var enableHTTP2 bool
	var gridMetrics metrics.GridCollectorOptions
	var tlsOpts []func(*tls.Config)
	flag.StringVar(&metricsAddr, "metrics-bind-address", "0", "The address the metrics endpoint binds to. "+
		"Use :8443 for HTTPS or :8080 for HTTP, or leave as 0 to disable the metrics service.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.BoolVar(&secureMetrics, "metrics-secure", true,
		"If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=false to use HTTP instead.")
	flag.StringVar(&webhookCertPath, "webhook-cert-path", "", "The directory that contains the webhook certificate.")
	flag.StringVar(&webhookCertName, "webhook-cert-name", "tls.crt", "The name of the webhook certificate file.")
	flag.StringVar(&webhookCertKey, "webhook-cert-key", "tls.key", "The name of the webhook key file.")
	flag.StringVar(&metricsCertPath, "metrics-cert-path", "",
		"The directory that contains the metrics server certificate.")
	flag.StringVar(&metricsCertName, "metrics-cert-name", "tls.crt", "The name of the metrics server certificate file.")
	flag.StringVar(&metricsCertKey, "metrics-cert-key", "tls.key", "The name of the metrics server key file.")

	flag.DurationVar(&gridMetrics.Timeout, "grid-metrics-timeout", 10*time.Second,
		"Deadline for collecting the live metrics of one StorageGrid on /metrics/grid. Must be > 0.")
	flag.DurationVar(&gridMetrics.CacheTTL, "grid-metrics-cache-ttl", 15*time.Second,
		"How long a StorageGrid's live metrics are reused between scrapes. 0 disables reuse.")
	flag.IntVar(&gridMetrics.BucketConcurrency, "grid-metrics-bucket-concurrency", 8,
		"Maximum bucket usage requests in flight per StorageGrid. Must be >= 1.")
	flag.BoolVar(&enableHTTP2, "enable-http2", false,
		"If set, HTTP/2 will be enabled for the metrics and webhook servers")
	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	if gridMetrics.Timeout <= 0 || gridMetrics.CacheTTL < 0 || gridMetrics.BucketConcurrency < 1 {
		setupLog.Error(nil, "invalid grid metrics flags: --grid-metrics-timeout must be > 0, "+
			"--grid-metrics-cache-ttl >= 0, --grid-metrics-bucket-concurrency >= 1")
		os.Exit(1)
	}

	// if the enable-http2 flag is false (the default), http/2 should be disabled.
	// due to its vulnerabilities. More specifically, disabling http/2 will.
	// prevent from being vulnerable to the HTTP/2 Stream Cancellation and.
	// Rapid Reset CVEs. For more information see:.
	// - https://github.com/advisories/GHSA-qppj-fm5r-hxr3
	// - https://github.com/advisories/GHSA-4374-p667-p6c8
	disableHTTP2 := func(c *tls.Config) {
		setupLog.Info("disabling http/2")
		c.NextProtos = []string{"http/1.1"}
	}

	if !enableHTTP2 {
		tlsOpts = append(tlsOpts, disableHTTP2)
	}

	ctx := ctrl.SetupSignalHandler()

	// Create watchers for metrics and webhooks certificates
	var metricsCertWatcher, webhookCertWatcher *certwatcher.CertWatcher

	// Initial webhook TLS options
	webhookTLSOpts := tlsOpts

	if webhookCertPath != "" {
		setupLog.Info("Initializing webhook certificate watcher using provided certificates",
			"webhook-cert-path", webhookCertPath, "webhook-cert-name", webhookCertName, "webhook-cert-key", webhookCertKey)

		var err error
		webhookCertWatcher, err = certwatcher.New(
			filepath.Join(webhookCertPath, webhookCertName),
			filepath.Join(webhookCertPath, webhookCertKey),
		)
		if err != nil {
			setupLog.Error(err, "Failed to initialize webhook certificate watcher")
			os.Exit(1)
		}

		webhookTLSOpts = append(webhookTLSOpts, func(config *tls.Config) {
			config.GetCertificate = webhookCertWatcher.GetCertificate
		})
	}

	webhookServer := webhook.NewServer(webhook.Options{
		TLSOpts: webhookTLSOpts,
	})

	// Metrics endpoint is enabled in 'config/default/kustomization.yaml'. The Metrics options configure the server.
	// More info:.
	// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.18.4/pkg/metrics/server
	// - https://book.kubebuilder.io/reference/metrics.html
	metricsServerOptions := metricsserver.Options{
		BindAddress:   metricsAddr,
		SecureServing: secureMetrics,
		// TLSOpts is used to allow configuring the TLS config used for the server. If certificates are.
		// not provided, self-signed certificates will be generated by default. This option is not recommended for.
		// production environments as self-signed certificates do not offer the same level of trust and security.
		// as certificates issued by a trusted Certificate Authority (CA). The primary risk is potentially allowing.
		// unauthorized access to sensitive metrics data. Consider replacing with CertDir, CertName, and KeyName.
		// to provide certificates, ensuring the server communicates using trusted and secure certificates.
		TLSOpts: tlsOpts,
	}

	// Live grid metrics are served on their own path so a slow grid never delays /metrics.
	gridRegistry := prometheus.NewRegistry()
	metricsServerOptions.ExtraHandlers = map[string]http.Handler{
		"/metrics/grid": promhttp.HandlerFor(gridRegistry, promhttp.HandlerOpts{ErrorHandling: promhttp.ContinueOnError}),
	}

	if secureMetrics {
		// FilterProvider is used to protect the metrics endpoint with authn/authz.
		// These configurations ensure that only authorized users and service accounts.
		// can access the metrics endpoint. The RBAC are configured in 'config/rbac/kustomization.yaml'. More info:.
		// https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.18.4/pkg/metrics/filters#WithAuthenticationAndAuthorization.
		metricsServerOptions.FilterProvider = filters.WithAuthenticationAndAuthorization
	}

	if metricsCertPath != "" {
		setupLog.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", metricsCertPath, "metrics-cert-name", metricsCertName, "metrics-cert-key", metricsCertKey)

		var err error
		metricsCertWatcher, err = certwatcher.New(
			filepath.Join(metricsCertPath, metricsCertName),
			filepath.Join(metricsCertPath, metricsCertKey),
		)
		if err != nil {
			setupLog.Error(err, "to initialize metrics certificate watcher", "error", err)
			os.Exit(1)
		}

		metricsServerOptions.TLSOpts = append(metricsServerOptions.TLSOpts, func(config *tls.Config) {
			config.GetCertificate = metricsCertWatcher.GetCertificate
		})
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsServerOptions,
		WebhookServer:          webhookServer,
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "storagegrid-operator.bedag.ch",
		// LeaderElectionReleaseOnCancel defines if the leader should step down voluntarily.
		// when the Manager ends. This requires the binary to immediately end when the.
		// Manager is stopped, otherwise, this setting is unsafe. Setting this significantly.
		// speeds up voluntary leader transitions as the new leader don't have to wait.
		// LeaseDuration time first.
		//
		// In the default scaffold provided, the program ends immediately after.
		// the manager stops, so would be fine to enable this option. However,.
		// if you are doing or is intended to do any operation such as perform cleanups.
		// after the manager stops then its usage might be unsafe.
		// LeaderElectionReleaseOnCancel: true,.
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	ctrlmetrics.Registry.MustRegister(metrics.NewStateCollector(mgr.GetClient(), mgr.Elected()))
	ctrlmetrics.Registry.MustRegister(grid.RequestCollectors()...)
	clients := metrics.NewClientCache(mgr.GetClient())
	gridRegistry.MustRegister(
		metrics.NewGridCollector(mgr.GetClient(), clients.Get, clients.Drop, mgr.Elected(), gridMetrics),
		metrics.GridQueryErrors,
	)

	if err := mgr.GetFieldIndexer().IndexField(context.Background(), &s3v1alpha1.S3TenantAccount{}, "status.s3EndpointConfig.s3TenantClassName", func(rawObj client.Object) []string {
		s3Tenant := rawObj.(*s3v1alpha1.S3TenantAccount)
		if s3Tenant.Status.S3EndpointConfig == nil {
			return []string{}
		}
		return []string{s3Tenant.Status.S3EndpointConfig.S3TenantClassName}
	}); err != nil {
		setupLog.Error(err, "unable to create field index for S3Tenant")
		os.Exit(1)
	}

	if err := mgr.GetFieldIndexer().IndexField(context.Background(), &s3v1alpha1.S3Access{}, ".spec.policyRefs", func(obj client.Object) []string {
		access := obj.(*s3v1alpha1.S3Access)
		var keys []string

		for _, ref := range access.Spec.PolicyRefs {
			kind := ref.Kind
			if kind == "" {
				kind = "GlobalS3Policy"
			}

			switch kind {
			case "S3Policy":
				keys = append(keys, s3polctrl.BuildPolicyKey(
					"S3Policy",
					access.Namespace,
					ref.Name,
				))
			case "GlobalS3Policy":
				keys = append(keys, s3polctrl.BuildPolicyKey(
					"GlobalS3Policy",
					"",
					ref.Name,
				))
			}
		}

		return keys
	}); err != nil {
		setupLog.Error(err, "unable to create field index for S3Access policyRefs")
		os.Exit(1)
	}

	if err = (&controller.S3TenantReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorderFor("s3tenant-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "S3Tenant")
		os.Exit(1)
	}
	if err = (&controller.StorageGridReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorderFor("storagegrid-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "StorageGrid")
		os.Exit(1)
	}
	if os.Getenv("ENABLE_WEBHOOKS") != "false" {
		if err = (&s3webhook.StorageGridValidator{}).SetupWebhookWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create webhook", "webhook", "StorageGrid")
			os.Exit(1)
		}
	}
	if err = (&controller.S3BucketReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorderFor("s3bucket-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "S3Bucket")
		os.Exit(1)
	}

	if err = (&controller.S3TenantClassReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorderFor("s3tenantclass-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "S3TenantClass")
		os.Exit(1)
	}

	if os.Getenv("ENABLE_WEBHOOKS") != "false" {
		if err = (&s3webhook.S3TenantAccountValidator{}).SetupWebhookWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create webhook", "webhook", "S3TenantAccount")
			os.Exit(1)
		}
	}

	var operatorNamespace = os.Getenv("OPERATOR_NAMESPACE")

	if operatorNamespace == "" {
		setupLog.Error(nil, fmt.Sprintf("OPERATOR_NAMESPACE environment variable is not set, defaulting to %s", defaultOperatorNamespace))
		operatorNamespace = defaultOperatorNamespace
	}

	// Identifies this cluster in tenant descriptions when the StorageGrid sets no clusterName.
	var kubeSystem corev1.Namespace
	if err := mgr.GetAPIReader().Get(ctx, client.ObjectKey{Name: metav1.NamespaceSystem}, &kubeSystem); err != nil {
		setupLog.Error(err, "unable to read the kube-system namespace UID")
		os.Exit(1)
	}

	if err = (&controller.S3TenantAccountReconciler{
		Client:            mgr.GetClient(),
		APIReader:         mgr.GetAPIReader(),
		Scheme:            mgr.GetScheme(),
		Recorder:          mgr.GetEventRecorderFor("s3tenantaccount-controller"),
		OperatorNamespace: operatorNamespace,
		ClusterUID:        string(kubeSystem.UID),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "S3TenantAccount")
		os.Exit(1)
	}
	if os.Getenv("ENABLE_WEBHOOKS") != "false" {
		if err = (&s3webhook.S3TenantValidator{}).SetupWebhookWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create webhook", "webhook", "S3Tenant")
			os.Exit(1)
		}
	}
	if err := (&s3polctrl.S3PolicyReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorderFor("s3policy-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "S3Policy")
		os.Exit(1)
	}
	if err := (&s3polctrl.GlobalS3PolicyReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorderFor("globals3policy-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GlobalS3Policy")
		os.Exit(1)
	}
	if err := (&s3accessctrl.S3AccessReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorderFor("s3access-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "S3Access")
		os.Exit(1)
	}
	// +kubebuilder:scaffold:builder
	if os.Getenv("ENABLE_WEBHOOKS") != "false" {
		if err = (&s3webhook.S3BucketValidator{}).SetupWebhookWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create webhook", "webhook", "S3Bucket")
			os.Exit(1)
		}
	}

	if metricsCertWatcher != nil {
		setupLog.Info("Starting metrics certificate watcher")

		// Start the watcher immediately in a goroutine, independent of leader election
		// This ensures certificate reloading works on all pods, not just the leader
		go func() {
			if err := metricsCertWatcher.Start(ctx); err != nil {
				setupLog.Error(err, "metrics certificate watcher stopped with error")
			}
		}()
	}

	if webhookCertWatcher != nil {
		setupLog.Info("Starting webhook certificate watcher")

		// Register callback before starting watcher
		webhookCertWatcher.RegisterCallback(func(c tls.Certificate) {
			setupLog.Info("Webhook certificate reloaded!")
		})

		// Start the watcher immediately in a goroutine, independent of leader election
		// This ensures certificate reloading works on all pods, not just the leader
		go func() {
			if err := webhookCertWatcher.Start(ctx); err != nil {
				setupLog.Error(err, "webhook certificate watcher stopped with error")
			}
		}()
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager")
	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
