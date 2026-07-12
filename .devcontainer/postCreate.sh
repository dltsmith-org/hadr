#!/usr/bin/env bash
# hadr devcontainer post-create. Kept minimal on purpose.
set -u

# ~/.ssh is mounted read-only, so ssh cannot write known_hosts there → point it
# at a writable container path and auto-trust on first connect.
if [ -d "$HOME/.ssh" ]; then
  git config --global core.sshCommand \
    "ssh -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=$HOME/.ssh_known_hosts" || true
fi

# Git identity is not inherited from the host (no ~/.gitconfig mount) — set it
# once per container if missing, repo-local config also works.
if ! git config --global user.email >/dev/null 2>&1; then
  echo "NOTE: git identity unset — run: git config --global user.name \"You\" && git config --global user.email you@example.com"
fi

# gh auth does not carry over from the host keychain — only needed for PR/issue
# commands, not for SSH pushes.
command -v gh >/dev/null 2>&1 && ! gh auth status >/dev/null 2>&1 \
  && echo "NOTE: optional — gh auth login (only for gh pr / gh issue)."

go version || true
