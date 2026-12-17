# scheduled-scale-operator

A small Kubernetes operator for scheduled scaling. A `ScheduledScale` custom
resource attaches five-field cron schedules to a `Deployment`; the controller
evaluates the schedules in the configured time zone, clamps the requested
replica count to the resource bounds, and updates the target workload.

## Why

Clusters often need predictable replica counts by time of day (business hours,
batch windows, quiet nights) without adding an external autoscaler or a pile of
per-team CronJobs. `ScheduledScale` keeps that intent declarative: one CRD, one
controller, plain cron expressions, and status that reports which schedule is
currently active.

## Architecture

```
                 +-------------------------+
  kubectl apply  |  ScheduledScale (CRD)   |
  -------------> |  spec.targetRef         |
                 |  spec.schedules[]       |
                 +------------+------------+
                              |
                    watch / reconcile (every minute)
                              v
                 +-------------------------+
                 | ScheduledScaleReconciler|
                 |  - load time zone       |
                 |  - match cron window    |
                 |  - clamp min/max        |
                 |  - update Deployment    |
                 |  - write status         |
                 +------------+------------+
                              |
                              v
                 +-------------------------+
                 | apps/v1 Deployment      |
                 |  spec.replicas          |
                 +-------------------------+
```

```
api/
  v1alpha1/     ScheduledScale types and deepcopy helpers
cmd/
  manager/      operator entry point (controller-runtime manager)
internal/
  controller/   reconciliation loop for ScheduledScale resources
  scheduler/    dependency-free five-field cron evaluator
config/
  crd/          CRD manifest for platform.ahewoo.dev/v1alpha1
```

## Install

Requires Go 1.22+ and a kubeconfig pointing at a cluster where you can install
CRDs.

```sh
# Install the CRD
kubectl apply -f config/crd/bases/platform.ahewoo.dev_scheduledscales.yaml

# Build and run the controller locally against the current kubeconfig context
go mod tidy
go build -o bin/manager ./cmd/manager
./bin/manager
```

The manager exposes metrics on `:8080` and health probes on `:8081` by default;
override them with `--metrics-bind-address` and
`--health-probe-bind-address`.

## Usage

```yaml
apiVersion: platform.ahewoo.dev/v1alpha1
kind: ScheduledScale
metadata:
  name: checkout-api-hours
  namespace: prod
spec:
  targetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: checkout-api
  minReplicas: 2
  maxReplicas: 10
  timeZone: Europe/Prague
  schedules:
    - name: business-hours
      cron: "0 8 * * 1-5"
      replicas: 8
    - name: nights
      cron: "0 20 * * *"
      replicas: 2
```

Apply it next to the target Deployment:

```sh
kubectl apply -f scheduledscale.yaml
kubectl get scheduledscale -n prod checkout-api-hours -o yaml
```

Schedules are evaluated in list order and the first matching entry wins. Each
requested replica count is clamped to `[minReplicas, maxReplicas]`. If no
schedule matches the current minute, the controller leaves the target replica
count unchanged and clears `status.activeSchedule`. Day-of-month and day-of-week
follow standard cron semantics: when both are restricted, a date matches if
either matches. Set `spec.suspend: true` to pause reconciliation without
changing the current replica count.

## ScheduledScale CRD spec

Group `platform.ahewoo.dev`, version `v1alpha1`, kind `ScheduledScale`, scope
`Namespaced`, status subresource enabled.

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `spec.targetRef.apiVersion` | string | yes | API version of the target, for example `apps/v1`. |
| `spec.targetRef.kind` | string | yes | Target kind; `Deployment` is supported. |
| `spec.targetRef.name` | string | yes | Target name in the same namespace as the `ScheduledScale`. |
| `spec.minReplicas` | integer | yes | Lower bound applied to every scheduled replica count. |
| `spec.maxReplicas` | integer | yes | Upper bound applied to every scheduled replica count. |
| `spec.timeZone` | string | no | IANA time zone name; defaults to `UTC`. |
| `spec.schedules` | array | yes | Ordered list of `{name, cron, replicas}` entries. |
| `spec.suspend` | boolean | no | When true, reconciliation is paused. |
| `status.observedGeneration` | integer | - | Generation last reconciled. |
| `status.currentReplicas` | integer | - | Replica count observed on the target before this reconcile. |
| `status.desiredReplicas` | integer | - | Clamped replica count requested by the active schedule. |
| `status.activeSchedule` | string | - | Name of the matching schedule, if any. |
| `status.lastScheduleTime` | timestamp | - | Evaluation time that produced the last match. |
| `status.conditions` | array | - | Standard `Ready` condition with reason and message. |

Cron fields accept `*`, single values, lists (`1,15`), ranges (`1-5`), and
steps (`*/10`, `5/15`). Minutes run `0-59`, hours `0-23`, day-of-month `1-31`,
months `1-12`, and day-of-week `0-7` where both `0` and `7` mean Sunday.

## Layout

```
api/v1alpha1/scheduledscale_types.go       CRD Go types and scheme registration
api/v1alpha1/zz_generated.deepcopy.go      DeepCopy helpers for controller-runtime
internal/scheduler/window.go               cron compilation and schedule selection
internal/controller/scheduledscale_controller.go  reconcile loop and status updates
cmd/manager/main.go                        manager wiring and flags
config/crd/bases/                          generated-style CRD manifest
```

## License

MIT. See [LICENSE](LICENSE).
