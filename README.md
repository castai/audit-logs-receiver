<a href="https://cast.ai">
    <img src="https://cast.ai/wp-content/themes/cast/img/cast-logo-dark-blue.svg" align="right" height="100" />
</a>

CAST AI Audit Logs Collector Receiver
==================

This repository contains Audit Logs Receiver that can be used for building custom Open Telemetry Collector.
Additional tools / instrumentation / examples are provided for smooth experience of setting things up:
- Building and compiling Open Telemetry Collector using Make files
- Building and hosting Docker image
- Helm chart for running collector on k8s
- Several Open Telemetry examples with different destinations (file, Grafana Loki, Coralogix, raw JSON in stdout)


### Setting things up

CAST AI Audit Logs receiver is not part of ['standard' receivers provided by Open Telemetry hosted here](https://github.com/open-telemetry/opentelemetry-collector-contrib).
So it requires building a custom Open Telemetry Collector (a program that combines selected receivers, processors and exporters into a pipeline used for pushing logs / metrics / traces).

The first step in building a custom Collector is installing required tools, which can be done as simple as running(the only prerequisite is having [Go](https://golang.org/doc/install) installed):
```
make setup
```

It clones:
- [Open Telemetry Collector](https://github.com/open-telemetry/opentelemetry-collector)
  and builds required tools 
  - [Open Telemetry Metadata Generator](https://github.com/open-telemetry/opentelemetry-collector/tree/main/cmd/mdatagen)
    required to generate receiver's definition (metadata about receiver itself); for example, stability level, is this a logs or metrics receiver, etc. Audit Logs Exporter's [metadata is defined here](./auditlogsreceiver/metadata.yaml)
  - [Open Telemetry Collector Builder](https://github.com/open-telemetry/opentelemetry-collector/tree/main/cmd/builder) -
    required to generate a code that bootstraps selected components so compilation may produce an executable binary. Builder's [configuration is defined here](./builder-config.yaml)

Cloning the repository is required due to open telemetry having replace directives in go.mod file that point to local directories.

Collector can be customized (what gets included in a binary artifact) as needed by tailoring `builder-config.yaml`.
Refer to OpenTelemetry Collector Contrib Distro's (for example, [the manifest](https://github.com/open-telemetry/opentelemetry-collector-releases/blob/main/distributions/otelcol-contrib/manifest.yaml) for a full list of available components.

### Building and running an executable artifact

Building a custom Collector is as simple as:
```
make build
```

It produces few artifacts (including a binary executable file) into `castai-collector` directory.
Before running the Collector, it is required to set `CASTAI_API_URL` and `CASTAI_API_KEY` environment variables or provide them directly in `collector-config.yaml` file.
To run the newly built binary, use:
```
CASTAI_API_URL=https://api.cast.ai CASTAI_API_KEY=<api_access_key> ./castai-collector/castai-collector --config collector-config.yaml
```

It can also be executed by using a make target:
```
CASTAI_API_URL=https://api.cast.ai CASTAI_API_KEY=<api_access_key> make run
```

### Building and running as Docker container
Both building and running are support by Make targets and can be run as:
```
CASTAI_API_URL=https://api.cast.ai CASTAI_API_KEY=<api_access_key> make docker run-docker
```

There is one additional Make target to start Grafana with Loki (available via http://0.0.0.0:3000),
which may be useful if logs are exported to this destination.
In this scenario, one would start Loki first before running custom Collector:
```
make run-loki-server
```

### Helm Chart Support
A custom collector with Audit Logs receiver may be hosted on Kubernetes,
so to facilitate that a Helm Chart is published in [castai/helm-charts](https://github.com/castai/helm-charts).

One important aspect of hosting this collector on Kubernetes is that it is deployed as StatefulSet and uses PersistentVolumeClaim for storing data about fetching Audit Logs.
This data is required to ensure that all Audit Logs are collected even in case when Collector's pod got restarted.

### Usage
[Helm](https://helm.sh) must be installed to use the charts.
Please refer to Helm's [documentation](https://helm.sh/docs/) to get started.

Once Helm is set up properly, add [castai/helm-charts](https://github.com/castai/helm-charts) repository as follows:

```console
helm repo add castai-helm https://castai.github.io/helm-charts
```
To install Audit Logs receiver's release:
  * set `castai.apiKey` property to your CAST AI [API Access key](https://docs.cast.ai/docs/authentication#obtaining-api-access-key)
  * deploy the chart:
```shell
helm install logs-receiver castai-helm/castai-audit-logs-receiver \ 
  --namespace=castai-logs \
  --create-namespace \ 
  --set castai.apiKey=<api_access_key>
  --set castai.apiURL="https://api.cast.ai"
```
Default installation uses [debug](https://github.com/open-telemetry/opentelemetry-collector/tree/main/exporter/debugexporter) as main log exporter but this can be changed by overriding chart's `config` property with desired collector's pipeline setup.  `collector-config.yaml` files for different exporter setups can be found in [examples](./examples/) directory for both reference and to create `values.yaml` file to pass to Helm chart.
Default image used in chart, which is `us-docker.pkg.dev/castai-hub/library/audit-logs-receiver`, is built with configuration from `builder-config.yaml` file from this repository. You can also build your own image with different extensions and exporters as described in previous sections and then override `image.repository` and `image.tag` properties in Helm chart.

Example Helm install with Loki configuration:
  * create your custom `values.yaml` with pipeline setup from [./examples/loki/collector-config.yaml](./examples/loki/collector-config.yaml):  
  * Make sure your loki config has `resource_attributes` set so they become labels in Loki to filter by : [./examples/loki/loki-config.yaml](./examples/loki/loki-config.yaml):
```shell
# values.yaml
config:
  exporters:
    otlp_http/loki:
      endpoint: http://localhost:3100/otlp

  processors:
    transform:
      log_statements:
        - context: log
          statements:
            # Move to resource attributes (these become Loki labels)
            - set(resource.attributes["eventType"], attributes["eventType"]) where attributes["eventType"] != nil
            - set(resource.attributes["id"], attributes["id"]) where attributes["id"] != nil
            - set(resource.attributes["initiatedBy"], attributes["initiatedBy"]["id"]) where attributes["initiatedBy"]["id"] != nil
            - set(resource.attributes["clusterId"], attributes["labels"]["clusterId"]) where attributes["labels"]["clusterId"] != nil

            # Convert all attributes to JSON string and set as body (always)
            - set(body, attributes)

  service:
    pipelines:
      logs:
        receivers: [castai_audit_logs]
        processors: [transform]
        exporters: [otlp_http/loki]
```
* deploy chart with `--values` flag set to `values.yaml`:
```shell
helm install logs-receiver castai-helm/castai-audit-logs-receiver \
  --namespace=castai-logs --create-namespace \
  --set castai.apiKey=<api_access_key>
  --set castai.apiURL="https://api.cast.ai" \
  --values values.yaml
```

Example Helm install with Datadog configuration:
* create your custom `values.yaml` with pipeline setup from [./examples/datadog/collector-config.yaml](./examples/datadog/collector-config.yaml):
```shell
config:
  receivers:
    castai_audit_logs:
      api:
        url: ${env:CASTAI_API_URL}
        key: ${env:CASTAI_API_KEY}
      poll_interval_sec: 10
      page_limit: 100
      storage:
        type: "persistent"
        filename: "./audit_logs_poll_data.json"
      filters:
        cluster_id: ${env:CASTAI_CLUSTER_ID}

  processors:
    resource:
      attributes:
        - key: deployment.environment
          value: "castai-audit"
          action: upsert
    batch:
      timeout: 1s
      send_batch_size: 1024

  exporters:
    datadog:
      hostname: "castai-collector"
      api:
        site: ${env:DD_SITE}
        key: ${env:DD_API_KEY}
      logs:
        use_compression: true  # Enable compression for logs

  service:
    pipelines:
      logs:
        receivers: [castai_audit_logs]
        processors: [resource, batch]
        exporters: [datadog]
```
* deploy chart with `--values` flag set to `values.yaml`:
```shell
helm install logs-receiver castai-helm/castai-audit-logs-receiver \
  --namespace=castai-logs --create-namespace \
  --set castai.apiKey=<api_access_key>
  --set castai.apiURL="https://api.cast.ai" \
  --set config.exporters.datadog.api.key=<DD_API_KEY> \
  --set config.exporters.datadog.api.site=<DD_SITE> \
  --values values.yaml
```

Example Helm install with splunk configuration:
* create your custom `values.yaml` with pipeline setup from [./examples/splunk/collector-config.yaml](./examples/splunk/collector-config.yaml):
```shell
config:
  receivers:
    castai_audit_logs:
      api:
        url: ${env:CASTAI_API_URL}
        key:  ${env:CASTAI_API_KEY}
      poll_interval_sec: 60
      page_limit: 100
      storage:
        type: "persistent"
        filename: "./audit_logs_poll_data.json"
      filters:
        cluster_id: ${env:CASTAI_CLUSTER_ID}

  processors:
    transform:
      error_mode: ignore
      log_statements:
        - context: log
          statements:
            - set(body, attributes) where IsMap(attributes)
            - set(attributes["source"], "castai-audit")
            - set(attributes["sourcetype"], "manual")

    attributes:
      actions:
        - key: "simple_message"
          value: "CAST AI Event"
          action: insert  

    batch:
      timeout: 10s
      send_batch_size: 1
    
    resource:
      attributes:
        - key: service.name
          value: castai-audit-logs-collector
          action: upsert

  exporters:
    debug:
      verbosity: detailed
    splunk_hec:
      token: ${env:SPLUNK_HEC_TOKEN}
      endpoint: ${env:SPLUNK_SITE}
      source: "castai-audit"
      sourcetype: "manual"
      index: "main"
      tls:
        insecure_skip_verify: true
      log_data_enabled: true
      timeout: 30s
      disable_compression: true

  service:
    telemetry:
      logs:
        level: "debug"
    pipelines:
      logs:
        receivers: [castai_audit_logs]
        processors: [transform, attributes, batch]  # Added transform first
        exporters: [splunk_hec]
```
* deploy chart with `--values` flag set to `values.yaml`:
```shell
helm install logs-receiver castai-helm/castai-audit-logs-receiver \
  --namespace=castai-logs --create-namespace \
  --set castai.apiKey=<api_access_key> \
  --set castai.clusterID=<clusterid> \
  --set castai.apiURL="https://api.cast.ai" \
  --set config.exporters.splunk_hec.token=<SPLUNK_HEC_TOKEN> \
  --set config.exporters.splunk_hec.endpoint=<SPLUNK_SITE> \
  --values values.yaml
```


You can use the `--debug --dry-run` flags to render the entire Helm template with the values from `values.yaml`. This allows you to inspect the full YAML output before applying it:

To see all chart values that can be customized, run:
```shell
helm show values castai-helm/castai-audit-logs-receiver
```

### Audit Logs V2 Receiver (Beta)

The v2 receiver (`castai_audit_logs_v2`) polls the CAST AI Audit API v2 and maps the richer v2 event schema to OpenTelemetry log records. It is in **beta**: it has been tested with friendly users against realistic workloads, and its configuration surface and attribute mapping are considered stable — any breaking changes will be announced in advance and accompanied by a migration note. The v1 receiver (`castai_audit_logs`) remains available, and is still the receiver deployed by the Helm chart by default.

On top of the seven filter dimensions (clusters, domains, resources, actions, sources, severity and full-text search), v2 supports:
- Optional inclusion of the full event body (`include_body`)
- Reliable checkpoint persistence and an initial `lookback` window
- Ingestion of a whole enterprise organization tree with a single receiver and a single API key (`enterprise`)

For setup, configuration, attribute mapping and examples, see the [V2 Receiver guide](./auditlogsreceiver/v2/README.md). For moving from v1, see the [V1 to V2 migration notes](./auditlogsreceiver/v2/README.md#v1-to-v2-migration-notes).

## License

Code is licensed under the [Apache License 2.0](LICENSE). See [NOTICE.md](NOTICE.md) for complete details, including software and third-party licenses and permissions.     
