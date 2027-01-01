#!/bin/bash
# Refuses a commit that carries things this public repository must not hold: compiled files, home paths, keys, big files.
# Why: two compiled Python files with a home path in them were once pushed, because nobody looked again after the first check.
# usage: clean.sh [commit]   (runs in CI, and before a push: ln -s ../../lab/clean.sh .git/hooks/pre-push)
set -u; cd "$(git rev-parse --show-toplevel)" || exit 2
C=HEAD; [[ ${1:-} =~ ^[0-9a-f]{7,40}$ ]] && C=$1          # git gives a hook the name of the remote as its first argument
U='/Us''ers/'; T='/pri''vate/'; K='BEGIN [A-Z ]*PRIVATE'' KEY'; bad=0
say() { [ -z "$2" ] || { echo "$1:"; echo "$2" | sed 's/^/  /'; bad=1; }; }
say "compiled or binary leftovers" "$(git ls-tree -r --name-only "$C" | grep -E '\.(pyc|pyo|o|a|so|test|exe)$|__pycache__/')"
say "home paths or keys"           "$(git grep -lE "${U}[A-Za-z]|${T}(tmp|var)|$K" "$C" -- | cut -d: -f2-)"
say "files over 10 MB"             "$(git ls-tree -r -l "$C" | awk '$4 > 10*1024*1024 { print $5, $4 }')"
# A script without its executable bit ends a run on GitHub after everything was set up, as happened with dead.sh.
say "scripts that series.sh cannot start" "$(git show "$C:lab/k3s/series.sh" | grep -oE '[$]H/[a-z0-9]+\.sh' | sort -u | while read -r f; do f=lab/k3s/${f#*/}; git ls-tree "$C" -- "$f" | grep -q '^100755' || echo "$f"; done)"
[ $bad = 0 ] && echo "clean: $(git ls-tree -r "$C" | wc -l | tr -d ' ') files in $C"; exit $bad
