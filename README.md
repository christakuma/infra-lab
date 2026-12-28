# infra-lab

A hands-on lab for learning infrastructure: a small Go service, run on Kubernetes (k3s) on my NixOS PC, then deployed to AWS with Terraform, with CI that plans infrastructure changes on every pull request.

> This README was written with AI assistance. My notes on what I learned and what broke are in [`LEARNING.md`](LEARNING.md).

## Why

The app is intentionally tiny. The goal isn't Go. Each feature exists to make infrastructure behavior visible, or to break it on purpose:

| Endpoint / behavior | What it demonstrates |
|---|---|
| `GET /` returns hostname, version, message, and whether a token is set | Which pod or server answered: load balancing, rolling updates |
| `GET /healthz` | Liveness probes |
| `GET /readyz` fails until `STARTUP_DELAY` seconds pass | Readiness probes: no traffic before the app is ready |
| SIGTERM: stop accepting, finish in-flight requests (10s max), exit | Graceful shutdown during rolling updates |
| `GET /work?ms=200` burns CPU | CPU limits and throttling |
| `GET /alloc?mb=50` holds memory for 10s | Memory limits and OOMKilled |
| `GET /slow` takes 5s to respond | In-flight requests during shutdown |
| `MESSAGE` and `API_TOKEN` from env | ConfigMaps vs Secrets, secrets in the cloud |

## Architecture

**At home: k3s on NixOS**

```mermaid
flowchart LR
    dev[git tag v0.2.0] --> gha[GitHub Actions<br/>release.yml]
    gha -->|build + push| ghcr[(GHCR<br/>private image)]
    subgraph pc[NixOS PC: k3s, single node]
        traefik[Traefik Ingress] --> svc[Service<br/>infra-lab]
        svc --> p1[pod]
        svc --> p2[pod]
        svc --> p3[pod]
        cm[ConfigMap: MESSAGE] -.-> p1
        sec[Secret: API_TOKEN] -.-> p1
    end
    ghcr -->|imagePullSecret| p1
    user[curl localhost] --> traefik
```

**In AWS: Terraform + EC2**

```mermaid
flowchart LR
    pr[Pull request] --> plan[GitHub Actions<br/>terraform-plan.yml]
    plan -->|OIDC token| sts[AWS STS]
    sts -->|short-lived, read-only creds| plan
    plan <-->|state + lock| s3[(S3 state bucket)]
    me[Me: terraform apply] <-->|state + lock| s3
    me --> aws
    subgraph aws[AWS us-east-2, default VPC]
        sg[Security group<br/>port 80 from my IP only] --> ec2[EC2 t3.micro<br/>Docker: app container]
        ec2 -->|instance role| ssm[(SSM Parameter Store<br/>GHCR token, API token)]
    end
    ec2 -->|docker pull| ghcr[(GHCR)]
```

Terraform builds the machine, Docker runs the app, and secrets never touch Terraform state or git.

## Repo layout

```
app/                     Go service + multi-stage Dockerfile (distroless, ~8MB)
k8s/                     Namespace, ConfigMap, Deployment, Service, Ingress
terraform/               Main stack: calls modules/app_host, S3 backend
terraform/modules/app_host/   Security group, IAM role, EC2 instance
terraform/bootstrap/     State bucket + GitHub OIDC role (local state, applied once)
.github/workflows/       release.yml (image on tag), terraform-plan.yml (plan on PR)
flake.nix                Nix devShell: go, kubectl, k9s, docker client, terraform, awscli2
LEARNING.md              What I built, in my own words, and what broke
```

## Run it

All tools come from the devShell:

```bash
nix develop
```

### 1. The app locally

```bash
cd app
STARTUP_DELAY=5 MESSAGE="hi" go run .
curl localhost:8080/
```

Or as a container:

```bash
docker build -t infra-lab --build-arg VERSION=dev app/
docker run --rm -p 8080:8080 -e STARTUP_DELAY=5 infra-lab
```

Env vars: `PORT` (default 8080), `MESSAGE`, `API_TOKEN` (only reported as set / not set), `STARTUP_DELAY` (seconds).

Releases: pushing a tag like `v0.2.0` builds the image and pushes `ghcr.io/christakuma/infra-lab:v0.2.0`. The version is baked into the binary with `-ldflags`, so `GET /` always reports the tag it was built from. Images use version tags, never `:latest`, so a deploy always names exactly what it runs.

### 2. Kubernetes (k3s on NixOS)

k3s is enabled in my NixOS system config (`services.k3s.enable = true; role = "server";`), not in this repo. The image is private, so the cluster needs a pull secret.

```bash
kubectl apply -f k8s/00-namespace.yaml

kubectl -n lab create secret docker-registry ghcr-pull \
  --docker-server=ghcr.io --docker-username=<github-user> --docker-password=<PAT with read:packages>
kubectl -n lab create secret generic infra-lab-secret --from-literal=API_TOKEN=<anything>

kubectl apply -f k8s/
curl http://localhost/
```

Secrets are created with `kubectl`, never committed. Things to try:

- `curl` in a loop: different hostnames answer (3 replicas behind a Service).
- `kubectl -n lab delete pod <name>`: a replacement appears (the Deployment's control loop).
- Change the image tag with a `curl` loop running: zero failed requests, thanks to the readiness probe and a `preStop` sleep that lets Traefik stop routing before SIGTERM.
- `kubectl -n lab rollout undo deployment/infra-lab`.

### 3. AWS with Terraform

Prerequisites: an AWS account with a budget alert, a non-root identity (I use short-lived `aws login` credentials), and two SecureString parameters created outside Terraform so their values never enter state:

```bash
aws ssm put-parameter --name /infra-lab/ghcr-token --type SecureString --value <PAT with read:packages>
aws ssm put-parameter --name /infra-lab/api-token  --type SecureString --value <anything>
```

One-time bootstrap (state bucket + CI role, local state):

```bash
cd terraform/bootstrap
terraform init && terraform apply
```

The main stack:

```bash
cd terraform
echo 'my_ip = "<your public IPv4>"' > terraform.tfvars
terraform init
terraform plan
terraform apply
curl http://$(terraform output -raw public_ip)/
terraform destroy
```

`user_data` runs once at first boot: it installs Docker, reads both tokens from SSM using the instance role, pulls the image, and logs out of GHCR so no credential stays on disk. Give it 1–3 minutes after `apply` before `curl` answers.

## CI

- **`release.yml`**: on a `v*` tag, builds the image and pushes it to GHCR using the built-in `GITHUB_TOKEN`.
- **`terraform-plan.yml`**: on pull requests touching `terraform/`, runs `fmt -check`, `validate`, and `plan`.
  - AWS access uses **GitHub OIDC**: no AWS keys are stored in GitHub. The role's trust policy only accepts tokens for pull requests from this exact repository (matched by owner and repo ID).
  - The role is **read-only** plus the state lock file. A PR can change the workflow file, so a PR must never get write access. `apply` stays manual, after review.

## Security choices

- State lives in a versioned, encrypted, non-public S3 bucket with S3-native locking (`use_lockfile`), protected by `prevent_destroy`.
- Secrets are in SSM Parameter Store, read at boot by a least-privilege instance role that can read only those two parameters. Terraform state only ever contains parameter names.
- The security group allows port 80 from a single `/32` address. No SSH is opened.
- `.tfstate`, `.tfvars`, `.terraform/`, and `.env` are gitignored; `.terraform.lock.hcl` and `flake.lock` are committed to pin versions.
- The container runs as non-root on a distroless image.

## Costs

Checked with the AWS Pricing API on 2026-12-28, us-east-2, on-demand:

| Item | Cost |
|---|---|
| EC2 t3.micro | $0.0104/hr |
| Public IPv4 address | $0.005/hr |
| 8 GB gp3 disk | ~$0.001/hr |
| **Running total** | **~$0.017/hr** |
| State bucket, IAM, OIDC provider | ~$0 |

Everything except the bootstrap is destroyed after each session.

## What I'd change for production

- A load balancer with TLS in front of multiple instances (or a managed Kubernetes cluster) instead of one public EC2 instance.
- A separate apply role trusted only for `main` or a protected environment with required reviewers, so merges apply automatically.
- Private subnets and no public IP on the instance.
- Secrets Manager with rotation, and the API token passed to the container without being visible in `docker inspect`.
- Monitoring and alerting (Prometheus/Grafana or CloudWatch), and a `/metrics` endpoint.
- Image signing and pinning images by digest.

## Not covered (yet)

Resource requests/limits, quotas, NetworkPolicy, and multi-node scheduling on k3s were planned but skipped to prioritize Terraform. The `/work` and `/alloc` endpoints exist for those experiments.
