# Contributing to Jevkit

Use a branch and open a pull request against `main`. Keep changes focused and update user-facing docs when behavior changes. The [build guide](docs/BUILD.md) has toolchain details.

```bash
git fetch origin
git switch -c my-change origin/main
make lint test
```

PR titles must follow [Conventional Commits](https://www.conventionalcommits.org/), which CI checks. For example, `feat: add a command` or `docs: explain redaction`. Describe what changed, why, and any compatibility effect in the PR. Before requesting review, run `make lint test` and check generated files with `make plugins` if you changed plugin templates.

Squash merge feature PRs and use their conventional PR title as the squash commit message.
