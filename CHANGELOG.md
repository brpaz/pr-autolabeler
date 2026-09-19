# CHANGELOG

## v0.1.0 - 2026-09-19

### 🚀 Features

- honor GITHUB_API_URL and CI_API_V4_URL by [@brpaz](https://github.com/brpaz) ([611433d](https://github.com/brpaz/pr-autolabeler/commit/611433df751167132311e5d2acb0ef76035c372a))
- validate rules when loading the config by [@brpaz](https://github.com/brpaz) ([56a5f5f](https://github.com/brpaz/pr-autolabeler/commit/56a5f5f18ef4519837d3610704639a691f9e37c3))
- add Forgejo backend adapter and CLI wiring by [@brpaz](https://github.com/brpaz) ([f3abe7d](https://github.com/brpaz/pr-autolabeler/commit/f3abe7d810c42409a23001b7d08dc770640124de))
- add Gitea backend adapter and wire it into the CLI by [@brpaz](https://github.com/brpaz) ([eda574b](https://github.com/brpaz/pr-autolabeler/commit/eda574bd851cd22b52c9c21a4ba7510a740d0cc8))
- implement GitLab backend adapter and wire into CLI by [@brpaz](https://github.com/brpaz) ([8526d50](https://github.com/brpaz/pr-autolabeler/commit/8526d50ccbac73ca27ac32395e492b6aaeaacad6))
- add --dry-run flag by [@brpaz](https://github.com/brpaz) ([81b5858](https://github.com/brpaz/pr-autolabeler/commit/81b5858dbf384603cb80f150bbc23c01e0234b7b))
- wire CLI to run end-to-end against GitHub by [@brpaz](https://github.com/brpaz) ([ab9542e](https://github.com/brpaz/pr-autolabeler/commit/ab9542e6ba3680a1fc52584cd09e361236a1e2ee))
- add GitHub backend adapter by [@brpaz](https://github.com/brpaz) ([ba653fb](https://github.com/brpaz/pr-autolabeler/commit/ba653fb0cf37d305ad6d4a8bcb9e87d120c701d9))
- add backend-agnostic label decision engine by [@brpaz](https://github.com/brpaz) ([162f73a](https://github.com/brpaz/pr-autolabeler/commit/162f73af4b0e51e84c49f64c3ba29da01999b118))

### 🐛 Bug Fixes

- return label diff in sorted order by [@brpaz](https://github.com/brpaz) ([873d9d0](https://github.com/brpaz/pr-autolabeler/commit/873d9d0eef6043aa686700e3f5471ef84eae963c))
- repair CI workflow, goreleaser and Docker image by [@brpaz](https://github.com/brpaz) ([ab875f5](https://github.com/brpaz/pr-autolabeler/commit/ab875f58a09ace3b02cced45d03304e4656ad3b7))

### 📄 Documentation

- add usage, configuration and architecture docs by [@brpaz](https://github.com/brpaz) ([1dec726](https://github.com/brpaz/pr-autolabeler/commit/1dec7262e64c43595e595bca7602ade9a09b8955))
- mark ticket 04 done by [@brpaz](https://github.com/brpaz) ([b2a259c](https://github.com/brpaz/pr-autolabeler/commit/b2a259cdb17180a14e1ab8f8cf4ee823140b5d26))
- mark ticket 03 done by [@brpaz](https://github.com/brpaz) ([620e228](https://github.com/brpaz/pr-autolabeler/commit/620e2287621f3e768dfa10430c0ce04d093df4d5))
- mark ticket 02 done by [@brpaz](https://github.com/brpaz) ([30148ba](https://github.com/brpaz/pr-autolabeler/commit/30148ba33c4eded3cf6bb39c6c11667bf84dae4c))
- mark ticket 01 done by [@brpaz](https://github.com/brpaz) ([c6072f8](https://github.com/brpaz/pr-autolabeler/commit/c6072f8cdfe11d1d5cc32ae84d374bdfdc5120aa))
- generate GOMARKDOC.md for scaffolded packages by [@brpaz](https://github.com/brpaz) ([c50011a](https://github.com/brpaz/pr-autolabeler/commit/c50011a09f1d9e08de595c8f163889dc67be0014))
- add domain model, ADRs, and agent skill config by [@brpaz](https://github.com/brpaz) ([a4a35b9](https://github.com/brpaz/pr-autolabeler/commit/a4a35b9f4e5828032d9c68a51c840a99dcec64cd))

### ⚠️ Maintenance

- gitignore Claude Code agent worktrees by [@brpaz](https://github.com/brpaz) ([98a59df](https://github.com/brpaz/pr-autolabeler/commit/98a59dfd6d8014afdc1ec6be40ebf65730816add))
- scaffold CLI project from copier-go template by [@brpaz](https://github.com/brpaz) ([db58ff0](https://github.com/brpaz/pr-autolabeler/commit/db58ff0bf14e3b0a40c3cbea075dd343a775300c))

### Other

- replace release-drafter with draftsman by [@brpaz](https://github.com/brpaz) ([54baef5](https://github.com/brpaz/pr-autolabeler/commit/54baef56cb4f9fc1904d5a557a3117857e7a68bf))
- integrate Forgejo backend adapter (ticket 06) by [@brpaz](https://github.com/brpaz) ([7a02916](https://github.com/brpaz/pr-autolabeler/commit/7a0291612258956d2a2db28738b583df115eaa16))
- integrate Gitea backend adapter (ticket 07) by [@brpaz](https://github.com/brpaz) ([c30cf63](https://github.com/brpaz/pr-autolabeler/commit/c30cf6381a610e5049cda17ea8d812219a19cfe5))
- integrate GitLab backend adapter (ticket 05) by [@brpaz](https://github.com/brpaz) ([a19b319](https://github.com/brpaz/pr-autolabeler/commit/a19b31915bab90184c6ba92b4473867b8ec51d73))
