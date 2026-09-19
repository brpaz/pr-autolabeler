# PR Autolabeler

![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/brpaz/pr-autolabeler?style=for-the-badge)
![Go Report Card](https://goreportcard.com/badge/github.com/brpaz/pr-autolabeler?style=for-the-badge)
[![GitHub Workflow Status](https://img.shields.io/github/actions/workflow/status/brpaz/pr-autolabeler/ci.yml?branch=main&style=for-the-badge)](https://github.com/brpaz/pr-autolabeler/actions)
[![License](https://img.shields.io/github/license/brpaz/pr-autolabeler?style=for-the-badge)](./LICENSE)

> CLI tool that automatically labels pull/merge requests based on config rules, across GitHub, GitLab, Forgejo, and Gitea.

## 🚀 Getting Started

### Installation

Pick one:

- **Release binary** — download the archive for your OS/arch from the [releases page](https://github.com/brpaz/pr-autolabeler/releases) and put `pr-autolabeler` on your `PATH`.
- **Go** — `go install github.com/brpaz/pr-autolabeler/cmd/pr-autolabeler@latest`
- **Docker** — `ghcr.io/brpaz/pr-autolabeler` (entrypoint is `pr-autolabeler`).

### Quick start

1. Add a `.pr-autolabeler.yml` at the repository root (see [Configuration](#configuration)).
2. Run `pr-autolabeler` from your CI job on pull/merge request events. Backend, repository and PR number are auto-detected from the CI environment; the auth token is read from the backend's token variable.
3. Preview a new config without changing anything: `pr-autolabeler --dry-run`.

## Configuration

The same file works unchanged on every backend. It contains no backend-specific keys.

```yaml
# .pr-autolabeler.yml
rules:
  - match:
      paths: ["api/**", "internal/http/**"] # changed-file globs (doublestar syntax)
    labels: ["area:api"]

  - match:
      title: "^(feat|feature)(\\(.+\\))?!?:" # regex on the PR title
    labels: ["type:feature"]

  - match:
      branch: "^fix/" # regex on the source branch name
    labels: ["type:fix"]

  - match:
      paths: ["docs/**"]
      title: "^docs:"
    labels: ["area:docs", "needs-review"] # a rule may apply several labels

# Optional: used only when a label has to be created on the backend.
labels:
  "area:api":
    color: "1d76db"
    description: "Changes to the API"
```

- A rule's `match` fields (`paths`, `title`, `branch`) are OR'd: any one matching is enough. At least one is required, as is at least one label.
- Every rule is evaluated on every run and all matching rules apply their labels (no first-match-wins).
- A renamed file matches against both its old and new path.
- Draft PRs are labeled exactly like ready-for-review PRs.
- **Managed labels**: every label named in a rule is owned by the tool. It is added when a rule matches and removed when no rule matches any more. Labels that don't appear in the config are never touched, whoever applied them.
- Labels that don't exist yet are created automatically, with the optional `color` and `description` from the top-level `labels:` map (or the backend's default color).
- Invalid YAML, unknown keys, bad regexes or bad globs fail the run before any backend call is made.

## Usage

```text
pr-autolabeler [--config FILE] [--backend NAME] [--repo OWNER/REPO] [--pr N]
               [--base-url URL] [--token TOKEN] [--dry-run]
```

| Flag         | Default               | Description                                                                                             |
| ------------ | --------------------- | ------------------------------------------------------------------------------------------------------- |
| `--config`   | `.pr-autolabeler.yml` | Path to the config file.                                                                                |
| `--backend`  | auto-detected         | `github`, `gitlab`, `forgejo` or `gitea`.                                                               |
| `--repo`     | auto-detected         | Repository as `owner/repo` (GitLab: `group/subgroup/project`).                                          |
| `--pr`       | auto-detected         | Pull/merge request number.                                                                              |
| `--base-url` | auto-detected         | Instance URL. Required for Forgejo/Gitea; API root for GitHub Enterprise Server and self-hosted GitLab. |
| `--token`    | from environment      | Overrides the backend's token variable.                                                                 |
| `--dry-run`  | off                   | Print the planned additions/removals; makes no changes.                                                 |

Flags take precedence over auto-detection. Any backend error (bad token, missing permission, rate limit, network) exits non-zero; there is no retry.

### Backends

| Backend | Detected from                        | Token variable  | Instance URL                           |
| ------- | ------------------------------------ | --------------- | -------------------------------------- |
| GitHub  | `GITHUB_ACTIONS`                     | `GITHUB_TOKEN`  | `GITHUB_API_URL` (GitHub Enterprise)   |
| GitLab  | `GITLAB_CI`                          | `GITLAB_TOKEN`  | `CI_API_V4_URL`                        |
| Forgejo | `FORGEJO_ACTIONS`                    | `FORGEJO_TOKEN` | `FORGEJO_API_URL`                      |
| Gitea   | `GITEA_ACTIONS`                      | `GITEA_TOKEN`   | `GITHUB_SERVER_URL` (set by Gitea)     |

### CI examples

**GitHub Actions**

```yaml
name: Label PR
on:
  pull_request:
    types: [opened, synchronize, reopened, edited]
permissions:
  contents: read
  pull-requests: write
jobs:
  label:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7 # the config file is read from the workspace
      - run: pr-autolabeler # install it first, e.g. with `go install`
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

> **Fork PRs on GitHub:** for `pull_request` events from forks, `GITHUB_TOKEN` is read-only, so label writes fail and the job exits non-zero (by design — it surfaces the problem instead of silently doing nothing). Run the job only for same-repo PRs, or use a token with write access.

**GitLab CI** — `GITLAB_TOKEN` must be a project access token with the `api` scope; the job token cannot edit merge requests.

```yaml
label-mr:
  image:
    name: ghcr.io/brpaz/pr-autolabeler:latest
    entrypoint: [""]
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"
  script:
    - pr-autolabeler
```

**Forgejo / Gitea Actions** — same shape as the GitHub workflow; export `FORGEJO_TOKEN` / `GITEA_TOKEN` with a token that can write to the repository's pull requests.

Design notes live in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/adr/](docs/adr/).

## 🤝 Contributing

All contributions are welcome. Please check [CONTRIBUTING.md](CONTRIBUTING.md) for details.

## 🫶 Support

If you find this project helpful and would like to support its development, there are a few ways you can contribute:

[![Sponsor me on GitHub](https://img.shields.io/badge/Sponsor-%E2%9D%A4-%23db61a2.svg?&logo=github&logoColor=red&&style=for-the-badge&labelColor=white)](https://github.com/sponsors/brpaz)

<a href="https://www.buymeacoffee.com/Z1Bu6asGV" target="_blank"><img src="https://www.buymeacoffee.com/assets/img/custom_images/orange_img.png" alt="Buy Me A Coffee" style="height: auto !important;width: auto !important;" ></a>

## 👱 Contributors

- [Bruno Paz](https://brunopaz.dev) - Creator and maintainer

## ❤️ Acknowledgements

## 📃 License

Distributed under the MIT License. See [LICENSE](LICENSE) file for details.

## 📩 Contact

- 📧 **Email**: [oss@brunopaz.dev](mailto:oss@brunopaz.dev)
- 🐞 **Issues**: [GitHub Issues](https://github.com/brpaz/pr-autolabeler/issues)
- 🖇️ **Source**: [https://github.com/brpaz/pr-autolabeler](https://github.com/brpaz/pr-autolabeler)
