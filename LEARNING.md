Just some things I either needed to lookup or figured out somehow

## 11/25: Nix devShell
- Scaffolded my dev shell. Setup my flake.nix, and ensured flake.lock was also included.
- Difference between devShell and my NixOS config:
    - Allows for separate environment from native config. A shell that "nix develop" starts will inherit from the current shell, including PATH. So anything, like git or VS Code, will remain accessible, but if a tool is in both, the devShell version takes priority.
    - Good for this project because we want consistent environments
- Purpose of flake.lock:
    - Pins the version of nixpkgs that we used, where we get tools like Go and kubectl. Ensures that flake.nix produces consistent versions. Without flake.lock, an update to nixpkgs could change or even break our devShell.


## 11/27: Go HTTP Service
- Built a small Go HTTP service in `app/` `GET /` returns hostname, app version, a message, and whether the API_STATUS token is set
- Mistakes:
    - At the start of my session, I attempted to run some go commands but got "bash: go: command not found." I did not have go installed in my system config, and go only existed in my devShell. I ran nix develop and was able to run my commands. Also took the time to add it to my system config anyways.