Just some things I either needed to lookup or figured out somehow

## 11/25: Nix devShell
- Scaffolded my dev shell. Setup my flake.nix, and ensured flake.lock was also included.
- Difference between devShell and my NixOS config:
    - Allows for separate environment from native config. A shell that "nix develop" starts will inherit from the current shell, including PATH. So anything, like git or VS Code, will remain accessible, but if a tool is in both, the devShell version takes priority.
    - Good for this project because we want consistent environments.
- Purpose of flake.lock:
    - Pins the version of nixpkgs that we used, where we get tools like Go and kubectl. Ensures that flake.nix produces consistent versions. Without flake.lock, an update to nixpkgs could change or even break our devShell.


## 11/27: Go HTTP Service
- Built a small Go HTTP service in `app/` `GET /` returns hostname, app version, a message, and whether the API_TOKEN is set
- Mistakes:
    - At the start of my session, I attempted to run some go commands but got "bash: go: command not found." I did not have go installed in my system config, and go only existed in my devShell. I ran nix develop and was able to run my commands. Also took the time to add it to my system config anyways.

## 11/29
- Built `/healthz` and `/readyz` endpoints, `/readyz` has a STARTUP_DELAY option that simulates a container's startup delay, refusing traffic until the time has passed.
- Implemented graceful shutdown on SIGTERM.

- Liveness vs readiness, and why I made both endpoints:
    - Kubernetes deals with a container according to these two states. A container that is reported as not "alive" is to be restarted, while a container that is reported as "not ready" must be prevented from taking any traffic.
- What is SIGTERM?
    - Basically, a polite request from the OS to a process to shutdown. The process is given a chance to cleanup before shutting down, while SIGKILL just kills it instantly. SIGINT #2 is Ctrl + C, if that helps with context.
- What does <- do in Go?
    - It's an operator for channels. Go uses channels as a pipe that goroutines use to pass values to each other. The arrow indicates direction of data flow. 
    - A receiver stops the code at that line until either the pipe is nonempty or the channel closes. This is how we keep the server running, rather than just running main once and shutting down.
- What is context in the context of Go?
    - A cancellation signal you pass to code, so it knows when to stop (through ctx.Done()). It can be triggered by you, by a timer, or by an OS signal.
- Mistakes:
    - Had some small issues converting the times to values I could work with. 
    - Had `startTimeDur` being calculated in the handlers rather than at the top of main (the initialization code). This sort of stuff needs to run only once, so it shouldn't be contained in handlers. Was more conscious of my placements after that.

## 12/1
- Working on the memory and CPU capping simulations. 
    - Built `/work`: runs a busy loop for N milliseconds, keeping one CPU core at ~100%. With no limit to CPU, it just uses CPU. If the container has a CPU limit and this goes over it, the kernel throttles it but doesn't kill it. It still finishes on time, but iterations drops because it got less CPU time.
    - Built `/alloc`: allocates N MB and writes it so Linux actually holds for 10 seconds. With no limit it just uses memory. If the container has a memory limit and this exceeds it, the kernel kills the process (OOMKilled) and Kubernetes restarts it.

## 12/3
- Wrote a multi-stage build Dockerfile, splitting compilation and runtime. Compilation requires some heavy tools, like the Go compiler and OS packages, while running the app only requires the finished binary. Stage 1 builds the app, and stage 2 simply receives the finished binary, allowing for a smaller image compared to a single stage approach (~8MB vs. ~800MB).
- Exec form ENTRYPOINT (`["/app"]`):
    - `docker stop` and Kubernetes send SIGTERM only to PID 1. Exec form runs my binary directly, so it's PID 1 and gets the signal, and graceful shutdown runs.
    - Shell form (`ENTRYPOINT /app`) runs `/bin/sh -c /app`, so the shell is PID 1 and doesn't forward SIGTERM. The app gets SIGKILLed after the grace period (10s Docker / 30s k8s) and in-flight requests drop.
    - Shell form is fine for quick commands. For servers, use exec form (or `exec` in the shell command).
- Mistakes/Struggles
    - .dockerignore paths are relative to build context, not repo root, fixed my paths appropriately.
    - "CGO_ENABLED = 0" broke the shell command due to the spaces.

## 12/8
- Wrote `release.yml`. Had some confusion on how a version tag gets into `GET /` so:
    - git tag v0.1.1 --> github.ref_name --> --build-arg VERSION --> ARG VERSION --> -ldflags -X main.version --> GET /
        - The git tag becomes a build argument, which the Go linker bakes into the binary, so the image tag and the version that `GET /` reports always match.
- k3s on NixOS implemented.
    - Control plane: The brain. Stores the desired state and runs loops to match it. 
        - API Server: Everything talks through this server (kubectl, controllers, kubelets)
        - Datastore (etcd/SQLite): Where the desired state is actually stored.
        - Scheduler: Picks the node a new pod goes on, but does not start it.
        - Controllers: A constant loop of - observe -> compare -> act (3 replicas wanted -> 2 exist right now -> make one)
    - Node: The muscle. The kubelet sees pods assigned to its node and has containerd run them. 
    - If the control plane were to go down, things would work fine except nothing self-heals or updates.
    - In k3s, the control plane is one process, while in standard k8s each control plane component is a separate process, typically run as static pods.
    - To turn them off (and free up RAM):
        - `sudo systemctl stop k3s` this stops k3s, but containers can keep running; `k3s-killall.sh` does a full stop. To turn off permanently, just set `services.k3s.enable = false` and rebuild.
- Deployment of the app
    - Three objects here:
        - Deployment: Keeps N copies of a pod running, replacing them gradually when the template changes. Allows for updates without downtime.
        - Service: A stable name and virtual IP in front of changing set of pods. Otherwise the IP would constantly be changing.
        - Ingress: HTTP routing rules (host and path -> Service), carried out by Traefik. Gets outside HTTP traffic to the right Service.
    - Probe settings:
        - Readiness is aggressive (every 2s, one failure = not ready) because the cost of a mistake is low: the pod just gets pulled out of the Service, and it flips back to ready quickly after STARTUP_DELAY. Liveness is patient (every 10s, 3 failures) because the cost is high: a restart. A slow GC pause or a busy /work call shouldn't kill a healthy pod.
- Mistakes
    - Had some issues with rolling updates. Producing new, updated, pods would work fine, but older pods would receive requests even as they've stopped listening. 
        - The pod-to-be-deleted gets SIGTERM and stops accepting connections right away, but Traefik hasn't heard of this yet, so it keeps sending requests for a moment. 
        - The fix was to essentially swap these. We want the router to forget the pod, then we want the pod to stop accepting connections. We do this with a preStop hook, basically just giving the router time to catchup and realize the pod has been disconnected.

# 12/10
- Made a `lab` namespace as a file and moved the app into `lab.`
- Moved MESSAGE into a ConfigMap and pointed the deployment at it with valueFrom -> configMapKeyRef
- Wired API_TOKEN in with secretKeyRef.
- Mistakes
    - curl right after apply hit an old pod mid-rollout.