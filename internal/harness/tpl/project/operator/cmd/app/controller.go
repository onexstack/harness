// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

// Package app implements a server that runs a set of active components.
package app

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	signals "k8s.io/apiserver/pkg/server/signals"
	utilfeature "k8s.io/apiserver/pkg/util/feature"
	restclient "k8s.io/client-go/rest"
	cliflag "k8s.io/component-base/cli/flag"
	"k8s.io/component-base/cli/globalflag"
	"k8s.io/component-base/logs"
	logsapi "k8s.io/component-base/logs/api/v1"
	"k8s.io/component-base/metrics/features"
	featuremetrics "k8s.io/component-base/metrics/prometheus/feature"
	"k8s.io/component-base/term"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/onexstack/onexstack/pkg/version"

	"{{ .M.ModuleName }}/cmd/{{ .Op.BinaryName }}/app/config"
	"{{ .M.ModuleName }}/cmd/{{ .Op.BinaryName }}/app/options"
	"{{ .M.ModuleName }}/internal/pkg/util/tracing"
)

func init() {
	utilruntime.Must(logsapi.AddFeatureGates(utilfeature.DefaultMutableFeatureGate))
	utilruntime.Must(features.AddFeatureGates(utilfeature.DefaultMutableFeatureGate))
}

// NewControllerCommand creates a *cobra.Command object with default parameters.
func NewControllerCommand() *cobra.Command {
	o, err := options.NewOptions()
	if err != nil {
		klog.Background().Error(err, "Unable to initialize command options")
		klog.FlushAndExit(klog.ExitFlushTimeout, 1)
	}

	cmd := &cobra.Command{
		Use: "{{ .Op.BinaryName }}",
		Long: `The operator is a daemon that embeds the core control loops.
A controller is a control loop that watches the shared state of the resources
through the apiserver and makes changes attempting to move the current state
towards the desired state.`,
		PersistentPreRunE: func(*cobra.Command, []string) error {
			// silence client-go warnings.
			restclient.SetDefaultWarningHandler(restclient.NoWarnings{})
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			version.PrintAndExitIfRequested()

			// Activate logging as soon as possible, after that
			// show flags with the final logging configuration.
			if err := logsapi.ValidateAndApply(o.Logs, utilfeature.DefaultFeatureGate); err != nil {
				return err
			}
			ctrl.SetLogger(klog.Background())

			cliflag.PrintFlags(cmd.Flags())

			// klog.Background will automatically use the right logger. Here use the
			// global klog.logging initialized by `logsapi.ValidateAndApply`.
			if err := o.Complete(); err != nil {
				return err
			}

			if err := o.Validate(); err != nil {
				return err
			}

			c, err := o.Config()
			if err != nil {
				return err
			}

			if err := options.LogOrWriteConfig(o.WriteConfigTo, c.ComponentConfig); err != nil {
				return err
			}

			// add feature enablement metrics
			utilfeature.DefaultMutableFeatureGate.AddMetrics(featuremetrics.RecordFeatureInfo)
			return Run(signals.SetupSignalContext(), c)
		},
		Args: func(cmd *cobra.Command, args []string) error {
			for _, arg := range args {
				if len(arg) > 0 {
					return fmt.Errorf("%q does not take any arguments, got %q", cmd.CommandPath(), args)
				}
			}
			return nil
		},
	}

	fs := cmd.Flags()
	namedFlagSets := o.Flags()
	version.AddFlags(namedFlagSets.FlagSet("global"))
	globalflag.AddGlobalFlags(namedFlagSets.FlagSet("global"), cmd.Name(), logs.SkipLoggingConfigurationFlags())
	for _, f := range namedFlagSets.FlagSets {
		fs.AddFlagSet(f)
	}

	cols, _, _ := term.TerminalSize(cmd.OutOrStdout())
	cliflag.SetUsageAndHelpFunc(cmd, namedFlagSets, cols)

	if err := cmd.MarkFlagFilename("config", "yaml", "yml", "json"); err != nil {
		klog.Background().Error(err, "Failed to mark flag filename")
	}

	return cmd
}

// Run runs the operator control loops. This should never exit.
func Run(ctx context.Context, c *config.Config) error {
	// To help debugging, immediately log version
	klog.InfoS("Starting controller", "version", version.Get().String())

	klog.InfoS("Golang settings", "GOGC", os.Getenv("GOGC"), "GOMAXPROCS", os.Getenv("GOMAXPROCS"), "GOTRACEBACK", os.Getenv("GOTRACEBACK"))

	var watchNamespaces map[string]cache.Config
	if c.ComponentConfig.Generic.Namespace != "" {
		watchNamespaces = map[string]cache.Config{
			c.ComponentConfig.Generic.Namespace: {},
		}
	}

	ctrlOptions := ctrl.Options{
		LeaderElection:             c.ComponentConfig.Generic.LeaderElection.LeaderElect,
		LeaderElectionID:           c.ComponentConfig.Generic.LeaderElection.ResourceName,
		LeaseDuration:              &c.ComponentConfig.Generic.LeaderElection.LeaseDuration.Duration,
		RenewDeadline:              &c.ComponentConfig.Generic.LeaderElection.RenewDeadline.Duration,
		RetryPeriod:                &c.ComponentConfig.Generic.LeaderElection.RetryPeriod.Duration,
		LeaderElectionResourceLock: c.ComponentConfig.Generic.LeaderElection.ResourceLock,
		LeaderElectionNamespace:    c.ComponentConfig.Generic.LeaderElection.ResourceNamespace,
		HealthProbeBindAddress:     c.ComponentConfig.Generic.HealthzBindAddress,
		Metrics: metricsserver.Options{
			SecureServing: false,
			BindAddress:   c.ComponentConfig.Generic.MetricsBindAddress,
		},
		Cache: cache.Options{
			DefaultNamespaces: watchNamespaces,
			SyncPeriod:        &c.ComponentConfig.Generic.SyncPeriod.Duration,
		},
	}

	// Optionally wire OpenTelemetry tracing for the apiserver client. Disabled when
	// ONEX_OTEL_ENDPOINT is unset.
	tracingServiceName := os.Getenv("ONEX_OTEL_SERVICE_NAME")
	if tracingServiceName == "" {
		tracingServiceName = "{{ .Op.BinaryName }}"
	}
	wrapTracingTransport, err := tracing.Setup(ctx, tracingServiceName, os.Getenv("ONEX_OTEL_ENDPOINT"))
	if err != nil {
		klog.ErrorS(err, "Unable to set up tracing")
		return err
	}
	if wrapTracingTransport != nil {
		c.Kubeconfig.WrapTransport = wrapTracingTransport
	}

	// Create a new manager to provide shared dependencies and start components.
	mgr, err := ctrl.NewManager(c.Kubeconfig, ctrlOptions)
	if err != nil {
		klog.ErrorS(err, "Unable to new controller manager")
		return err
	}

	// Register every watched CRD group/version into the manager scheme.
	addWatchedVersionsToScheme(mgr)

	setupChecks(mgr)

	// Wire every generated reconciler into the manager.
	if err := setupControllers(ctx, mgr, c); err != nil {
		klog.ErrorS(err, "Unable to set up controllers")
		return err
	}

	return mgr.Start(ctx)
}

func setupChecks(mgr ctrl.Manager) {
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		klog.Exitf("Unable to set up health check: %v", err)
	}

	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		klog.Exitf("Unable to set up ready check: %v", err)
	}
}
