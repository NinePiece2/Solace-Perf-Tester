# Solace performance tester

This repository contains two Go applications for measuring persistent-message
throughput with a Solace event broker:

- `publisher` publishes a fixed-size random byte payload to a topic as quickly
  as the broker and client API allow.
- `subscriber` attaches to a pre-provisioned durable queue and consumes/
  automatically acknowledges its messages.

The publisher creates its random payload once and reuses it for each publish,
so payload generation does not dominate the broker throughput measurement.
The publisher reports client API submissions separately from broker receipts
confirming persistence. Subscriber TPS counts messages received by the
application.

## Run locally

Both apps use these broker settings:

| Variable | Default |
| --- | --- |
| `SOLACE_HOST` | `tcp://localhost:55555` |
| `SOLACE_VPN` | `default` |
| `SOLACE_USERNAME` | `default` |
| `SOLACE_PASSWORD` | `default` |
| `SOLACE_TRUST_STORE` | unset | Optional directory containing trusted broker CA certificates for TLS |
| `REPORT_INTERVAL` | `1s` |

Use a TLS broker endpoint such as `tcps://broker.example:55443` for TLS. Mount
the trust-store directory into both containers and set `SOLACE_TRUST_STORE` to
its container path. Certificate validation remains enabled.

Publisher-specific settings:

| Variable | Default | Description |
| --- | --- | --- |
| `TOPIC` | `perf/test` | Topic to publish persistent messages to |
| `MESSAGE_SIZE` | `1024` | Payload size in bytes |
| `DURATION` | unset | Optional run duration, such as `30s`; otherwise run until interrupted |
| `MESSAGE_COUNT` | `0` | Optional message limit; `0` means unlimited |

Subscriber-specific settings:

| Variable | Default | Description |
| --- | --- | --- |
| `QUEUE_NAME` | `perf-test-queue` | Existing durable queue to consume from |
| `QUEUE_ACCESS_TYPE` | `exclusive` | Existing queue access type: `exclusive` or `non-exclusive` |

Set `SOLACE_PASSWORD` in your environment without placing the value in shell
history or source files. Run the subscriber first, in one terminal:

```sh
SOLACE_HOST=tcps://broker.example:55443 \
SOLACE_VPN=default \
SOLACE_USERNAME=default \
SOLACE_TRUST_STORE=cacerts \
QUEUE_NAME=perf-test-queue \
QUEUE_ACCESS_TYPE=exclusive \
go run ./subscriber
```

Then run the publisher in another terminal:

```sh
SOLACE_HOST=tcps://broker.example:55443 \
SOLACE_VPN=default \
SOLACE_USERNAME=default \
SOLACE_TRUST_STORE=cacerts \
TOPIC=perf/test/sol MESSAGE_SIZE=1024 DURATION=30s \
go run ./publisher
```

Create the durable queue and its topic subscription on the broker before
starting the subscriber. The queue's topic subscription must match the
publisher's `TOPIC`, and its access type must match `QUEUE_ACCESS_TYPE`. The
subscriber does not create queues or topic subscriptions. Start it before the
publisher so it is ready to consume the test messages.

The publisher's `published` count is the number of successful client API
submissions; `broker_persisted` is the number confirmed persisted by the broker.
If `receipt_failures` is nonzero, the publisher exits with the first receipt
error. To receive a negative receipt for a topic with no matching subscription,
enable the broker client-profile setting that rejects messages to the sender on
no subscription match.

## Docker

Build both images from the repository root:

```sh
docker build -f publisher/Dockerfile -t solace-publisher .
docker build -f subscriber/Dockerfile -t solace-subscriber .
```

Start the subscriber in one terminal:

```sh
docker run --rm \
  -e SOLACE_HOST=tcps://broker.example:55443 \
  -e SOLACE_TRUST_STORE=/run/solace/trust \
  -v "$PWD/trust-store:/run/solace/trust:ro" \
  -e QUEUE_NAME=perf-test-queue \
  solace-subscriber
```

Then run the publisher in another terminal:

```sh
docker run --rm \
  -e SOLACE_HOST=tcps://broker.example:55443 \
  -e SOLACE_TRUST_STORE=/run/solace/trust \
  -v "$PWD/trust-store:/run/solace/trust:ro" -e TOPIC=perf/test \
  -e MESSAGE_SIZE=1024 -e DURATION=30s solace-publisher
```

The Solace Go client uses CGO and its bundled native client. The images use a
Distroless Debian 13 C/C++ runtime with OpenSSL and CA certificates.

## Kubernetes with Helm

The independent charts in `charts/publisher` and `charts/subscriber` deploy
each app as a Kubernetes `Deployment`. Configure `solace.host` to an address
reachable from the cluster. Create a password Secret and, when using a private
broker CA, a Secret containing the CA trust-store files:

```sh
kubectl create secret generic solace-auth --from-literal=password='your-password'
kubectl create secret generic solace-trust --from-file=./trust-store/
```

Create a durable queue on the broker and add the publisher topic as its
subscription before installing the subscriber. The chart does not provision
queues or topic subscriptions. Its default queue access type is exclusive;
set `subscriber.queueAccessType=non-exclusive` if the pre-created queue uses
non-exclusive access.

```sh
helm upgrade --install perf-subscriber charts/subscriber \
  --set solace.host=tcps://broker.example:55443 \
  --set subscriber.queueName=perf-test-queue \
  --set solace.existingPasswordSecret=solace-auth \
  --set solace.trustStore.secretName=solace-trust
```

Then install the publisher:

```sh
helm upgrade --install perf-publisher charts/publisher \
  --set solace.host=tcps://broker.example:55443 \
  --set publisher.topic=perf/test \
  --set solace.existingPasswordSecret=solace-auth \
  --set solace.trustStore.secretName=solace-trust \
  --set publisher.duration=30s
```

See each chart's `values.yaml` for configurable image, topic, queue, and
throughput settings. The subscriber defaults to one replica; use a
non-exclusive queue when increasing its replica count.
