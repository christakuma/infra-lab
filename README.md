# infra-lab
A hands-on lab for learning infrastructure: a small Go service, run on Kubernetes (k3s) on NixOS, then deployed to AWS with Terraform.

## Why
The app is intentionally tiny. While I learned a bit more about Go, the goal isn't Go. Each feature on the app exists to make infrastructure behavior visible or to break it on purpose:
- `GET /` returns hostname, version, and config: see load balancing and rolling updates
- `/healthz`, `/readyz`: liveness and readiness probes

## Status
- [x] Nix devShell
- [x] Go service: `/` with hostname, version, config 
- [x] Health endpoints, graceful shutdown, load endpoints
- [x] Kubernetes on NixOS (k3s)
- [x] AWS with Terraform
- [] Diagrams and proper explanation of entire project

## Run it
    nix develop
    cd app
    go run .
    curl localhost:8080/
Env vars: `PORT` (default 8080), `MESSAGE`, `API_TOKEN` (only reported as set / not set)
