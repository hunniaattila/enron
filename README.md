# Enron email metrics

This Go service streams the [May 2015 Enron email dataset](https://www.cs.cmu.edu/~enron/)
and ranks the ten most frequent senders. It keeps progress and results in
memory and requires no database.

| Request | What to expect |
| --- | --- |
| [`POST /start`](#start-ingestion) | Start a background download from CMU. |
| [`GET /status`](#check-ingestion-status) | Check the run state and message counts. |
| [`GET /top-senders`](#check-the-top-senders) | Retrieve rankings once the run succeeds. |
| `GET /healthz` | Check that the HTTP server responds. |

## Run locally

Choose [Go](#with-go), [Docker](#with-docker) or [Kubernetes](#with-kubernetes-kind).
Each option uses port 8080. Once the service is running, [start ingestion](#start-ingestion).
The service needs outbound HTTPS access to CMU for each run.

### With Go

With Go 1.26 or later, run `go run ./cmd/enron` from the repository root.
In another terminal, run `curl -i http://localhost:8080/healthz`.
The liveness check returns `200 OK` with an empty body, even if a download fails.

Run `go test -race ./...` to exercise the worker with synthetic archives.
The automated tests do not download the dataset.

### With Docker

From the repository root, build and start the service, then check its health.

```sh
docker build -t enron:local .
docker run --detach --name enron --read-only --stop-timeout 15 \
  --publish 127.0.0.1:8080:8080 enron:local
curl -i http://127.0.0.1:8080/healthz
```

The build stage compiles a static Go binary. The distroless runtime runs
it as a non-root user and includes CA certificates for the HTTPS download.
The service streams the archive in memory and needs no writable volume.

After trying the [API](#start-ingestion), stop and remove the container.

```sh
docker stop enron
docker inspect --format '{{.State.ExitCode}}' enron
docker rm enron
```

Expect exit code `0`. Docker sends SIGTERM directly to the Go process and
allows 15 seconds before forcing it to exit. The service uses up to ten
seconds for graceful shutdown.

### With Kubernetes (kind)

Use Docker, [kind](https://kind.sigs.k8s.io/docs/user/quick-start/) and
`kubectl` to run a disposable local cluster. Start in the repository root
with port 8080 free and no existing kind cluster named `enron`. The commands
use a separate kubeconfig so your current cluster context stays unchanged.

```sh
docker build -t enron:local .
cluster_dir=$(mktemp -d)
kind create cluster --name enron --kubeconfig "$cluster_dir/config"
kind load docker-image enron:local --name enron
kubectl --kubeconfig "$cluster_dir/config" apply -f k8s/
kubectl --kubeconfig "$cluster_dir/config" rollout status deployment/enron
kubectl --kubeconfig "$cluster_dir/config" port-forward service/enron 8080:8080
```

Leave the port-forward running and use the API commands below in another
terminal. For cleanup, press Ctrl+C in the first terminal and run
`kind delete cluster --name enron --kubeconfig "$cluster_dir/config"`.

The [Deployment](k8s/deployment.yaml) runs one replica because each process
owns its ingestion state. The `Recreate` strategy prevents overlapping
revisions during updates at the cost of brief downtime. Replacing the pod
clears progress and rankings, so start ingestion again with `POST /start`.

The [ClusterIP Service](k8s/service.yaml) gives other pods in the same
namespace a stable address at `http://enron:8080`. A local port-forward
selects a specific pod. Restart the port-forward if that pod is replaced.

## Start ingestion

Run `curl -i -X POST http://localhost:8080/start` to download and process the
CMU archive in the background. The server returns `202 Accepted` with
`Location: /status`. A second start during ingestion returns `409 Conflict`.
Starting again after completion or failure resets progress and rankings.
During shutdown, the route returns `503 Service Unavailable` if the
application context has already been cancelled.

## Check ingestion status

Run `curl http://localhost:8080/status` to get a JSON snapshot. Before the
first run, the response looks like this.

```json
{"state":"idle","finished":false,"processed":0,"malformed":0}
```

After starting ingestion, poll until `finished` is true. Check `state`
before fetching rankings. A `completed` run has results. For a `failed`
run, check the server logs and retry with `POST /start`. The `processed`
count includes malformed files.

## Check the top senders

Run `curl -i http://localhost:8080/top-senders`. While ingestion is idle,
running or failed, the endpoint returns `409 Conflict` with the current state.

```json
{"error":"rankings require a completed ingestion","state":"idle"}
```

After successful ingestion, the endpoint returns `200 OK` with up to ten
entries in rank order. A run with no eligible senders returns `[]`.
Here is an example with two senders.

```json
[{"sender":"alice@example.test","count":9},{"sender":"bob@example.test","count":3}]
```

## How ingestion works

1. [Service.Start](internal/ingestion/worker.go) reserves a run before launching
   the background worker. A second start during ingestion returns
   `ErrAlreadyRunning` and leaves the active run untouched.
2. [openDataset](internal/ingestion/download.go) accepts HTTP `200 OK` and
   closes rejected responses. The worker owns the successful response body
   and closes it on every return path.
3. [walkArchive](internal/ingestion/archive.go) opens and closes the gzip
   reader. It visits regular tar entries sequentially. The callback borrows
   the current file reader until it returns. Advancing to the next file skips
   the unread body. Those bytes still travel over the network and through
   the decompressor. Reading gzip to EOF verifies the checksum.
4. [countSenders](internal/ingestion/counts.go) keeps a private map in the
   worker and reports progress after each file. The map grows with the
   number of distinct senders. After the archive passes validation,
   [topSenders](internal/ingestion/ranking.go) sorts the counts once. If
   there are more than ten senders, it copies the top ten so the full
   sorted slice can be released.

### Lifecycle and limits

[Service](internal/ingestion/service.go) uses a mutex to protect state,
progress and published rankings. Each accepted start clears previous
progress and results. A new run can follow either success or failure.

| State | Finished | Progress | Rankings |
| --- | --- | --- | --- |
| `idle` | No | Zero | Unavailable |
| `running` | No | Live | Unavailable |
| `completed` | Yes | Final | Available |
| `failed` | Yes | Last reported | Unavailable |

Each download has a 30-minute limit, including time spent reading the
response body. This keeps a stalled download from blocking future runs.
A slow download can also reach the limit even while making progress.
If the download times out, the run fails and you can retry with `POST /start`.

The worker uses the application context, so closing the HTTP request leaves
the download running. SIGINT or SIGTERM cancels the download. The server
allows up to ten seconds in total for active HTTP requests to finish and
the worker to exit.

State lives in memory. Restarting the process loses all progress and
results. Each service instance can run one ingestion independently, so
multiple replicas could duplicate work and return different results.

## Counting rules

Each regular file counts once. A message in a sent folder and two inboxes
contributes three copies. Copies can have different Message-IDs, which
makes deduplication unreliable.

[readSender](internal/ingestion/sender.go) uses the first `From` value
returned by Go's `net/mail` parser. It preserves case and display names
and accepts consecutive dots that strict address validation would reject.

- Missing or empty `From` values count toward progress only.
- Header parsing is limited to 1 MiB per file, including the blank line
  separating headers from the body. This bounds how much input the parser
  can buffer for a line with no newline. Bodies can exceed this limit.
- Malformed or oversized headers count toward both processed and malformed
  totals. Processing continues without adding a sender.
- Download or archive errors fail the run and discard partial rankings.

Rankings use descending message count. Ties use ascending, case-sensitive
`From` values, including at the cutoff for tenth place.

## Full dataset validation

A manual run on Linux with Go 1.27.5 used `Service.Start` and `Service.Wait`
to stream the [CMU archive](https://www.cs.cmu.edu/~enron/enron_mail_20150507.tar.gz)
through the worker. The run completed and matched the expected file count.

| Measurement | Observed value |
| --- | ---: |
| Processed files | 517,401 |
| Files with malformed headers, included above | 27 |
| Elapsed time including download | 8 min 29 s |
| Peak resident memory of the test process | 40.7 MiB |

Timing depends on the network and host. The memory figure covers the
entire test process, measured without the race detector.

<details>
<summary>Top ten senders from this run</summary>

| Rank | Sender | Messages |
| ---: | --- | ---: |
| 1 | `kay.mann@enron.com` | 16,735 |
| 2 | `vince.kaminski@enron.com` | 14,368 |
| 3 | `jeff.dasovich@enron.com` | 11,411 |
| 4 | `pete.davis@enron.com` | 9,149 |
| 5 | `chris.germany@enron.com` | 8,801 |
| 6 | `sara.shackleton@enron.com` | 8,777 |
| 7 | `enron.announcements@enron.com` | 8,587 |
| 8 | `tana.jones@enron.com` | 8,490 |
| 9 | `steven.kean@enron.com` | 6,759 |
| 10 | `kate.symes@enron.com` | 5,438 |

</details>

## Performance profiling

A separate experiment with Go 1.26.12 timed the download of the first
16 MiB of the compressed archive. Replaying those bytes from memory through
[`countSenders`](internal/ingestion/counts.go) isolated processing time.
Each pass processed 17,478 files before reaching the expected end-of-stream
error. The partial archive produced no rankings.

| Measurement | Observed value |
| --- | ---: |
| Download time (one request) | 18.68 s |
| Local processing time (median of nine passes) | 389 ms |
| Gzip decompression (cumulative) | 68% of CPU samples |
| Sender map updates and progress reporting combined | <1% of CPU samples |

Go's `pprof` profiles covered 13 additional passes without concurrent status
requests. About 93% of allocated bytes came from `mail.ReadMessage` and
the functions it calls, including the buffers used to read email headers.

On this connection, downloading the sample took about 48 times as long as
processing it locally. These results support keeping header parsing
sequential. Parallel parsing would require buffering headers for workers
while gzip decompression would still run sequentially.
